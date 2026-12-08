package planning

import (
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func coverageBundle() EvidenceBundle {
	unit := func(id string, files ...string) ChangeInput {
		ch := ChangeInput{ChangeType: domain.AddTask, ElementID: id}
		for _, f := range files {
			ch.Candidates = append(ch.Candidates, Candidate{File: f, Layer: "application"})
		}
		return ch
	}
	return EvidenceBundle{Changes: []ChangeInput{
		unit("A", "svc/store.go", "it/other_test.go", "it/flow_test.go"),
		unit("B", "svc/store.go", "it/flow_test.go"),
		unit("C", "web/panel.tsx", "it/flow_test.go"),
	}}
}

func decision(id, file string, verdict Verdict) CandidateDecision {
	return CandidateDecision{ChangeType: domain.AddTask, ElementID: id, File: file, Verdict: verdict, Rationale: "analyst"}
}

var coverageReach = fakeReachTools{reach: map[string][]string{
	"it/flow_test.go":  {"svc/store.go"},
	"it/other_test.go": {"svc/other.go"},
}}

func TestCoveragePromotesAWeakTestThatReachesPlannedCode(t *testing.T) {
	decisions := []CandidateDecision{
		decision("A", "svc/store.go", VerdictRelevant),
		decision("A", "it/other_test.go", VerdictWeak), // does not reach store.go
		decision("A", "it/flow_test.go", VerdictWeak),
		decision("B", "svc/store.go", VerdictRelevant),
		decision("B", "it/flow_test.go", VerdictReject), // the Analyst rejected it here
		decision("C", "web/panel.tsx", VerdictRelevant),
		decision("C", "it/flow_test.go", VerdictWeak), // store.go is not planned for C
	}
	got := promoteCoverageTests(coverageBundle(), decisions, coverageReach)
	want := map[string]Verdict{"A/it/other_test.go": VerdictWeak, "A/it/flow_test.go": VerdictRelevant, "B/it/flow_test.go": VerdictReject, "C/it/flow_test.go": VerdictWeak}
	for _, d := range got {
		if v, ok := want[d.ElementID+"/"+d.File]; ok && d.Verdict != v {
			t.Fatalf("%s/%s = %s, want %s", d.ElementID, d.File, d.Verdict, v)
		}
		if d.ElementID == "A" && d.File == "it/flow_test.go" && !strings.HasPrefix(d.Rationale, "Test coverage: svc/store.go") {
			t.Fatalf("promotion rationale %q", d.Rationale)
		}
	}
	if decisions[2].Verdict != VerdictWeak {
		t.Fatal("input decisions were modified")
	}
}

func TestCoverageKeepsVerdictsWhenATestAlreadyCoversTheCode(t *testing.T) {
	decisions := []CandidateDecision{
		decision("A", "svc/store.go", VerdictRelevant),
		decision("A", "it/flow_test.go", VerdictWeak),
		decision("B", "svc/store.go", VerdictRelevant),
		decision("B", "it/flow_test.go", VerdictRelevant),
	}
	for i, d := range promoteCoverageTests(coverageBundle(), decisions, coverageReach) {
		if d.Verdict != decisions[i].Verdict {
			t.Fatalf("%s/%s changed to %s although a RELEVANT test covers store.go", d.ElementID, d.File, d.Verdict)
		}
	}
	// Without reach facts nothing is promoted.
	only := []CandidateDecision{decision("A", "svc/store.go", VerdictRelevant), decision("A", "it/flow_test.go", VerdictWeak)}
	if got := promoteCoverageTests(coverageBundle(), only, nil); got[1].Verdict != VerdictWeak {
		t.Fatal("promoted without reach facts")
	}
}
