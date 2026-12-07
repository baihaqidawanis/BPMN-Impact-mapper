package planning

import (
	"context"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

type fakeReachTools struct {
	callers map[string][2]int   // file -> production, test importers (known)
	reach   map[string][]string // test file -> reached production files (known)
}

func (fakeReachTools) Identity() string { return "fake-reach" }
func (fakeReachTools) Execute(context.Context, ToolRequest) (ToolResult, error) {
	return ToolResult{}, nil
}
func (f fakeReachTools) FileCallers(file string) (int, int, bool) {
	c, ok := f.callers[file]
	return c[0], c[1], ok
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
// Code only tests reach is dropped, a test is dropped when it reaches none of
// the planned production files, and files the graph does not hold are kept.
func TestReachFactsDemoteUnreachedTargetsOnly(t *testing.T) {
	tools := fakeReachTools{
		callers: map[string][2]int{
			"svc/store.go":      {3, 2},
			"svc/entity.go":     {0, 1}, // only its own test imports it
			"svc/entrypoint.go": {1, 0},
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
		"svc/entity.go":       VerdictWeak,     // only tests reach it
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
	if !strings.HasPrefix(got["svc/entity.go"].Rationale, testOnlyRationale) || !strings.HasPrefix(got["svc/http/h_test.go"].Rationale, unreachedRationale) {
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
