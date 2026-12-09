package planning

import (
	"context"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

type fakeReachTools struct {
	production map[string]bool     // file -> reached from an entry point (known)
	reach      map[string][]string // test file -> reached production files (known)
}

func (fakeReachTools) Identity() string { return "fake-reach" }
func (fakeReachTools) Execute(context.Context, ToolRequest) (ToolResult, error) {
	return ToolResult{}, nil
}
func (f fakeReachTools) ProductionReach(file string) (bool, bool) {
	reached, ok := f.production[file]
	return reached, ok
}
func (f fakeReachTools) TestReach(file string) (map[string]bool, bool) {
	files, ok := f.reach[file]
	if !ok {
		return nil, false
	}
	out := map[string]bool{}
	for _, x := range files {
		out[x] = true
	}
	return out, true
}

// The reach rules use only the import graph: no folder name, no case word.
// Code no entry point reaches is dropped, a test is dropped when it reaches
// none of the planned production files, and files the graph does not hold are
// kept.
func TestReachFactsDemoteUnreachedTargetsOnly(t *testing.T) {
	tools := fakeReachTools{
		production: map[string]bool{
			"svc/store.go":    true,
			"svc/entity.go":   false, // no entry point imports it, only its test
			"cmd/api/main.go": true,
		},
		reach: map[string][]string{
			"it/flow_test.go":    {"svc/store.go", "svc/service.go"},
			"svc/http/h_test.go": {"svc/http/h.go"},
			"svc/entity_test.go": {"svc/entity.go"},
		},
	}
	change := ChangeInput{ChangeType: domain.AddGateway, ElementID: "G"}
	for _, f := range []string{"svc/store.go", "svc/entity.go", "web/panel.tsx", "it/flow_test.go", "svc/http/h_test.go", "svc/entity_test.go", "web/e2e/app.spec.ts"} {
		change.Candidates = append(change.Candidates, Candidate{File: f})
	}
	bundle := EvidenceBundle{Changes: []ChangeInput{change}}
	var decisions []CandidateDecision
	for _, c := range change.Candidates {
		decisions = append(decisions, CandidateDecision{ChangeType: change.ChangeType, ElementID: change.ElementID, File: c.File, Verdict: VerdictRelevant, Rationale: "analyst"})
	}
	got := map[string]CandidateDecision{}
	for _, d := range demoteUnreachedTargets(bundle, decisions, tools) {
		got[d.File] = d
	}
	want := map[string]Verdict{
		"svc/store.go":        VerdictRelevant,
		"svc/entity.go":       VerdictWeak,     // no entry point reaches it
		"web/panel.tsx":       VerdictRelevant, // not in the graph
		"it/flow_test.go":     VerdictRelevant, // reaches store.go
		"svc/http/h_test.go":  VerdictWeak,     // reaches no planned file
		"svc/entity_test.go":  VerdictWeak,     // reaches only demoted code
		"web/e2e/app.spec.ts": VerdictRelevant, // not in the graph
	}
	for file, verdict := range want {
		if got[file].Verdict != verdict {
			t.Errorf("%s: verdict %s, want %s", file, got[file].Verdict, verdict)
		}
	}
	if !strings.HasPrefix(got["svc/entity.go"].Rationale, unreachedCodeRationale) || !strings.HasPrefix(got["svc/http/h_test.go"].Rationale, unreachedRationale) {
		t.Fatalf("demotions must say why: %q / %q", got["svc/entity.go"].Rationale, got["svc/http/h_test.go"].Rationale)
	}

	// Seeding drops the same files before the Analyst reads them.
	kept, dropped := reachFilter(tools, change.Candidates)
	if len(kept) != 4 || len(dropped) != 3 {
		t.Fatalf("seed filter kept %v dropped %v", kept, dropped)
	}

	// With no production target left there is nothing to compare: tests stay.
	onlyTests := []CandidateDecision{{File: "svc/http/h_test.go", Verdict: VerdictRelevant}}
	if out := demoteUnreachedTargets(bundle, onlyTests, tools); out[0].Verdict != VerdictRelevant {
		t.Fatalf("a test-only plan must keep its tests: %v", out[0])
	}
	// Tools without reach facts change nothing.
	if out := demoteUnreachedTargets(bundle, decisions, emptyFocusedTools{}); out[1].Verdict != VerdictRelevant {
		t.Fatalf("no reach facts, no demotion: %v", out[1])
	}
}

// Where the import graph holds a file it decides whether production reaches
// it; a file it does not hold counts as reached; tools without reach facts
// keep the call-graph evidence rule.
func TestReachedByProductionPrefersImportFacts(t *testing.T) {
	tools := fakeReachTools{production: map[string]bool{"svc/domain/order.go": true, "svc/domain/legacy.go": false}}
	for file, want := range map[string]bool{
		"svc/domain/order.go":  true,
		"svc/domain/legacy.go": false,
		"web/domain/order.ts":  true, // not in the graph: no fact says otherwise
	} {
		if got := reachedByProduction(tools, Candidate{File: file}); got != want {
			t.Errorf("%s: reached %v, want %v", file, got, want)
		}
	}
	if reachedByProduction(emptyFocusedTools{}, Candidate{File: "svc/domain/order.go"}) {
		t.Fatal("without reach facts and without caller evidence a domain file is not reached")
	}
	called := Candidate{File: "svc/domain/order.go", Evidence: []EvidenceItem{{Type: "CALLED_BY", Location: "svc/app/service.go:12"}}}
	if !reachedByProduction(emptyFocusedTools{}, called) {
		t.Fatal("without reach facts, production caller evidence still counts")
	}
}

// A test is judged per BPMN change: in a change it stays RELEVANT only when
// it reaches a production file planned for that change, so a file another
// change plans no longer keeps it alive. A change that plans no production
// file is compared with the whole revision.
func TestReachFactsJudgeTestsPerChange(t *testing.T) {
	tools := fakeReachTools{
		production: map[string]bool{"masters/store.go": true, "orders/store.go": true},
		reach: map[string][]string{
			"it/orders_test.go":  {"orders/store.go"},
			"it/masters_test.go": {"masters/store.go"},
		},
	}
	d := func(change domain.ChangeType, id, file string) CandidateDecision {
		return CandidateDecision{ChangeType: change, ElementID: id, File: file, Verdict: VerdictRelevant, Rationale: "analyst"}
	}
	decisions := []CandidateDecision{
		d(domain.ModifySequenceFlow, "Skip", "orders/store.go"), // planned in another change
		d(domain.ModifySequenceFlow, "Skip", "it/orders_test.go"),
		d(domain.ModifyGatewayCondition, "Gate", "masters/store.go"),
		d(domain.ModifyGatewayCondition, "Gate", "it/orders_test.go"), // reaches only the other change's file
		d(domain.AddTask, "Note", "it/masters_test.go"),               // no production file in this change
	}
	got := demoteUnreachedTargets(EvidenceBundle{}, decisions, tools)
	for i, want := range []Verdict{VerdictRelevant, VerdictRelevant, VerdictRelevant, VerdictWeak, VerdictRelevant} {
		if got[i].Verdict != want {
			t.Errorf("%s/%s: verdict %s, want %s", got[i].ElementID, got[i].File, got[i].Verdict, want)
		}
	}
	if !strings.HasPrefix(got[3].Rationale, unreachedRationale) {
		t.Fatalf("per-change demotion must say why: %q", got[3].Rationale)
	}
	// In a change with no production file, a test that reaches nothing the
	// revision plans is demoted with the revision rationale.
	lone := []CandidateDecision{d(domain.AddTask, "Note", "it/masters_test.go"), d(domain.AddTask, "Other", "orders/store.go")}
	tools.reach["it/masters_test.go"] = []string{"masters/other.go"}
	if out := demoteUnreachedTargets(EvidenceBundle{}, lone, tools); out[0].Verdict != VerdictWeak || !strings.HasPrefix(out[0].Rationale, unreachedRevRationale) {
		t.Fatalf("revision fallback: %+v", out[0])
	}
}
