package planning

import (
	"context"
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

type fakeDiscoveryTools struct {
	fakeReachTools
	reaching map[string][]ReachingTest
	asked    *[]ToolRequest
}

func (f fakeDiscoveryTools) TestsReaching(file string) []ReachingTest { return f.reaching[file] }

func (f fakeDiscoveryTools) Execute(_ context.Context, q ToolRequest) (ToolResult, error) {
	*f.asked = append(*f.asked, q)
	return ToolResult{Candidates: []Candidate{{File: q.File, Evidence: []EvidenceItem{{ID: "src-" + q.File, Type: "SOURCE_TOOL", Location: q.File + ":9", Excerpt: "func TestReady(t *testing.T) { store.SetActive() }"}}}}}, nil
}

// When no test offered to the Analyst reaches a planned Go file, the host
// adds the existing test that does and calls the file: one that calls the
// planned symbol before one that calls another function, with the source it
// read for it, RELEVANT in the changes that plan the file. A test that calls
// nothing of the file is never added, nor is anything when an offered test
// reaches the file, for a script file, or without discovery facts.
func TestCoverageDiscoversTheTestThatExercisesPlannedCode(t *testing.T) {
	var asked []ToolRequest
	tools := fakeDiscoveryTools{
		fakeReachTools: fakeReachTools{reach: map[string][]string{"it/orders_test.go": {"orders/store.go"}}},
		reaching: map[string][]ReachingTest{
			"masters/store.go": {
				{File: "it/wiring_test.go", Module: "backend", Layer: "test", Direct: true, Reach: 5},
				{File: "it/flow_test.go", Module: "backend", Layer: "test", Direct: true, Reach: 30, Calls: []string{"Create"}},
				{File: "it/readiness_test.go", Module: "backend", Layer: "test", Direct: true, Reach: 12, Calls: []string{"SetActive"}},
			},
			"orders/store.go": {{File: "it/wiring_test.go", Direct: true, Reach: 5}},
			"web/panel.tsx":   {{File: "web/panel.test.tsx", Direct: true, Reach: 3}},
		},
		asked: &asked,
	}
	bundle := EvidenceBundle{Changes: []ChangeInput{
		{ChangeType: domain.ModifySequenceFlow, ElementID: "Skip", Candidates: []Candidate{{File: "masters/store.go", Symbol: "Store.SetActive", Layer: "adapter"}}},
		{ChangeType: domain.ModifyGatewayCondition, ElementID: "Gate", Candidates: []Candidate{{File: "masters/store.go", Layer: "adapter"}, {File: "it/orders_test.go", Layer: "test"}, {File: "web/panel.tsx", Layer: "frontend"}}},
	}}
	decisions := []CandidateDecision{
		{ChangeType: domain.ModifySequenceFlow, ElementID: "Skip", File: "masters/store.go", Symbol: "Store.SetActive", Verdict: VerdictRelevant},
		{ChangeType: domain.ModifyGatewayCondition, ElementID: "Gate", File: "masters/store.go", Verdict: VerdictRelevant},
		{ChangeType: domain.ModifyGatewayCondition, ElementID: "Gate", File: "it/orders_test.go", Verdict: VerdictWeak},
		{ChangeType: domain.ModifyGatewayCondition, ElementID: "Gate", File: "web/panel.tsx", Verdict: VerdictRelevant},
	}
	e := FocusedEngine{Tools: tools}
	got := e.discoverCoverageTests(context.Background(), &bundle, decisions)
	if len(got) != len(decisions)+2 {
		t.Fatalf("one discovered test, RELEVANT in both changes that plan the store: %+v", got[len(decisions):])
	}
	for _, d := range got[len(decisions):] {
		if d.File != "it/readiness_test.go" || d.Verdict != VerdictRelevant || len(d.EvidenceIDs) != 1 || d.EvidenceIDs[0] != "src-it/readiness_test.go" ||
			!strings.HasPrefix(d.Rationale, "Test coverage: masters/store.go") || !strings.Contains(d.Rationale, "calls SetActive") {
			t.Fatalf("discovered decision %+v", d)
		}
	}
	for _, ch := range bundle.Changes {
		last := ch.Candidates[len(ch.Candidates)-1]
		if last.File != "it/readiness_test.go" || last.Origin != DiscoveredTestOrigin || last.PairedWith != "masters/store.go" || len(last.Evidence) != 1 || last.Layer != "test" {
			t.Fatalf("change %s: discovered candidate %+v", ch.ElementID, last)
		}
	}
	if len(asked) != 1 || asked[0].Name != "inspect_source" || asked[0].File != "it/readiness_test.go" || asked[0].Query != "SetActive" {
		t.Fatalf("the host reads the discovered test once, at its calls: %+v", asked)
	}
	if decisions[0].Verdict != VerdictRelevant || len(decisions) != 4 {
		t.Fatal("input decisions were modified")
	}

	// An offered test that reaches the file means retrieval did its part.
	tools.fakeReachTools.reach["it/orders_test.go"] = []string{"orders/store.go", "masters/store.go"}
	again := EvidenceBundle{Changes: append([]ChangeInput(nil), bundle.Changes...)}
	again.Changes[1].Candidates = again.Changes[1].Candidates[:3]
	if out := e.discoverCoverageTests(context.Background(), &again, decisions); len(out) != len(decisions) {
		t.Fatalf("an offered test reaches the store: nothing to discover, got %+v", out[len(decisions):])
	}
	// A reaching test that calls nothing of the file is not evidence that it
	// exercises the planned behaviour.
	lone := EvidenceBundle{Changes: []ChangeInput{{ChangeType: domain.AddTask, ElementID: "T", Candidates: []Candidate{{File: "orders/store.go", Layer: "adapter"}}}}}
	only := []CandidateDecision{{ChangeType: domain.AddTask, ElementID: "T", File: "orders/store.go", Verdict: VerdictRelevant}}
	if out := e.discoverCoverageTests(context.Background(), &lone, only); len(out) != 1 {
		t.Fatalf("a test without calls into the file was discovered: %+v", out)
	}
	// Without discovery facts nothing is added.
	if out := (FocusedEngine{Tools: coverageReach}).discoverCoverageTests(context.Background(), &again, decisions); len(out) != len(decisions) {
		t.Fatal("discovered without discovery facts")
	}
}
