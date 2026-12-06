package planning

import (
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func TestReviewSkipsPointersButNamesTheirChanges(t *testing.T) {
	store := "backend/internal/purchasing/adapter/postgres/store.go"
	draft := []FilePlan{
		{ChangeType: domain.AddGateway, ElementID: "ApprovalProductDecision", File: store, Action: domain.ActionModify, Summary: "Check products at approval."},
		{ChangeType: domain.AddGateway, ElementID: "RejectionJoin", File: store, Action: domain.ActionModify, Summary: consolidatedPointerPrefix + " (`" + store + "`); no separate edit."},
		{ChangeType: domain.AddTask, ElementID: "UseReviewerReason", File: "other.go", Action: domain.ActionModify, Summary: consolidatedPointerPrefix + " (`other.go`); no separate edit."},
	}
	kept := withoutCoveredPointers(draft)
	if len(kept) != 2 || kept[0].ElementID != "ApprovalProductDecision" || kept[1].ElementID != "UseReviewerReason" {
		t.Fatalf("kept = %+v; want the consolidated proposal and the pointer whose file has no owner", kept)
	}
	note := pointerCoverageNote(draft)
	if !strings.Contains(note, "RejectionJoin in "+store) {
		t.Fatalf("note does not name the covered change: %q", note)
	}
	if strings.Contains(note, "UseReviewerReason") {
		t.Fatalf("note names a pointer that is still reviewed: %q", note)
	}
	if pointerCoverageNote(kept[:1]) != "" {
		t.Fatal("a draft without pointers needs no coverage note")
	}
}

func TestTestFileGroupIsToldNotToEditProduction(t *testing.T) {
	test := "backend/test/integration/operations_test.go"
	b := EvidenceBundle{Changes: []ChangeInput{{ChangeType: domain.AddTask, ElementID: "CheckProductsAtApproval"}}}
	decisions := []CandidateDecision{{ChangeType: domain.AddTask, ElementID: "CheckProductsAtApproval", File: test, Verdict: VerdictRelevant}}
	lines := fileGroupFeedback(b, decisions, Candidate{File: test, Layer: "test"})
	if !strings.Contains(strings.Join(lines, "\n"), "TEST FILE SCOPE: "+test) {
		t.Fatalf("test file feedback lacks scope rule: %q", lines)
	}
	prod := "backend/internal/purchasing/adapter/postgres/store.go"
	decisions[0].File = prod
	lines = fileGroupFeedback(b, decisions, Candidate{File: prod, Layer: "adapter"})
	if strings.Contains(strings.Join(lines, "\n"), "TEST FILE SCOPE") {
		t.Fatalf("production file got the test scope rule: %q", lines)
	}
}
