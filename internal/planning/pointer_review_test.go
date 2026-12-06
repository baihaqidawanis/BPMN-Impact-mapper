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

func TestTestFilePlannerSeesProductionChecks(t *testing.T) {
	prod := FilePlan{ChangeType: domain.AddTask, ElementID: "CheckItems", File: "backend/internal/orders/store.go", Layer: "adapter", Action: domain.ActionModify,
		TargetBehavior: "Approve with an inactive item commits REJECTED.", AcceptanceChecks: []string{"Approve with an inactive item returns 200 and stores REJECTED."}}
	other := FilePlan{ChangeType: domain.AddTask, ElementID: "CheckItems", File: "backend/test/integration/orders_test.go", Layer: "test", Action: domain.ActionModify,
		AcceptanceChecks: []string{"The test expects REJECTED."}}
	related := BuildProposalContracts([]FilePlan{prod, other}, nil)
	if len(related[0].AcceptanceChecks) != 0 {
		t.Fatal("plain contracts must stay without acceptance checks")
	}
	got := withProductionChecks(related, []FilePlan{prod, other})
	if len(got[0].AcceptanceChecks) != 1 || got[0].AcceptanceChecks[0] != prod.AcceptanceChecks[0] {
		t.Fatalf("production contract checks = %#v", got[0].AcceptanceChecks)
	}
	if len(got[1].AcceptanceChecks) != 0 || len(related[0].AcceptanceChecks) != 0 {
		t.Fatalf("test contract got checks or input was modified: %#v / %#v", got[1].AcceptanceChecks, related[0].AcceptanceChecks)
	}
	for _, c := range []Candidate{{File: "frontend/tests/panel.test.tsx", Module: "frontend"}, {File: "backend/test/integration/orders_test.go"}} {
		if !testPlanTarget(c) {
			t.Fatalf("%s is a test target", c.File)
		}
	}
	if testPlanTarget(Candidate{File: "backend/internal/orders/store.go", Layer: "adapter"}) {
		t.Fatal("store.go is not a test target")
	}
	lines := strings.Join(fileGroupFeedback(EvidenceBundle{}, []CandidateDecision{{File: other.File}}, Candidate{File: other.File, Layer: "test"}), "\n")
	if !strings.Contains(lines, "never expect an error where it returns success") {
		t.Fatalf("test scope lacks the outcome rule: %s", lines)
	}
}
