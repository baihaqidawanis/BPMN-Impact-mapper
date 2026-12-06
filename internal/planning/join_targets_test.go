package planning

import (
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func joinFixture() EvidenceBundle {
	return EvidenceBundle{Changes: []ChangeInput{
		{ChangeType: domain.AddGateway, ElementID: "Decide", After: &ElementInput{ID: "Decide", Type: "exclusiveGateway", GatewayDirection: "Diverging"}},
		{ChangeType: domain.AddGateway, ElementID: "Join", After: &ElementInput{ID: "Join", Type: "exclusiveGateway", GatewayDirection: "Converging"}},
	}}
}

func TestJoinKeepsSharedFilesAndDemotesItsOwn(t *testing.T) {
	decisions := []CandidateDecision{
		{ChangeType: domain.AddGateway, ElementID: "Decide", File: "store.go", Verdict: VerdictRelevant, Rationale: "owns the decision"},
		{ChangeType: domain.AddGateway, ElementID: "Join", File: "store.go", Verdict: VerdictRelevant, Rationale: "merge point"},
		{ChangeType: domain.AddGateway, ElementID: "Join", File: "reporting_test.go", Verdict: VerdictRelevant, Rationale: "audit test"},
	}
	out := demoteJoinOnlyTargets(joinFixture(), decisions)
	if out[0].Verdict != VerdictRelevant || out[1].Verdict != VerdictRelevant {
		t.Fatalf("shared targets must stay relevant: %+v", out)
	}
	if out[2].Verdict != VerdictWeak || out[2].Rationale == decisions[2].Rationale {
		t.Fatalf("a file only the join targets must be demoted with a reason: %+v", out[2])
	}
	if decisions[2].Verdict != VerdictRelevant {
		t.Fatal("the caller's decisions must not be mutated")
	}
}

func TestJoinAloneKeepsItsTargets(t *testing.T) {
	decisions := []CandidateDecision{
		{ChangeType: domain.AddGateway, ElementID: "Join", File: "reporting_test.go", Verdict: VerdictRelevant, Rationale: "audit test"},
	}
	if out := demoteJoinOnlyTargets(joinFixture(), decisions); out[0].Verdict != VerdictRelevant {
		t.Fatalf("a join no other change shares a file with keeps its plan: %+v", out)
	}
}

func TestDivergingOrParallelGatewayIsNotAJoin(t *testing.T) {
	b := joinFixture()
	b.Changes[1].After.Type = "parallelGateway"
	decisions := []CandidateDecision{
		{ChangeType: domain.AddGateway, ElementID: "Decide", File: "store.go", Verdict: VerdictRelevant, Rationale: "owns the decision"},
		{ChangeType: domain.AddGateway, ElementID: "Join", File: "worker.go", Verdict: VerdictRelevant, Rationale: "synchronises branches"},
	}
	if out := demoteJoinOnlyTargets(b, decisions); out[1].Verdict != VerdictRelevant {
		t.Fatal("a parallel join synchronises branches and keeps its targets")
	}
}

func TestSwitchTauJoinIsDetectedFromTheGraph(t *testing.T) {
	pc := tauProcessContext(t, "switch")
	ch := ChangeInput{ChangeType: domain.AddGateway, ElementID: "DecisionAuditJoin", After: &ElementInput{ID: "DecisionAuditJoin", Type: "exclusiveGateway"}}
	if !isExclusiveJoin(pc, ch) {
		t.Fatal("two incoming flows and one outgoing make an exclusive join")
	}
	ch.ElementID, ch.After.ID = "ApprovalProductDecision", "ApprovalProductDecision"
	if isExclusiveJoin(pc, ch) {
		t.Fatal("the switch decision splits; it is not a join")
	}
}
