package planning

import (
	"context"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

type fakeRetargetTools struct {
	fakeDiscoveryTools
	decls map[string][]string
}

func (f fakeRetargetTools) GoFuncNames(file string) []string { return f.decls[file] }

func retargetTools(asked *[]ToolRequest) fakeRetargetTools {
	return fakeRetargetTools{
		fakeDiscoveryTools: fakeDiscoveryTools{
			fakeReachTools: fakeReachTools{reach: map[string][]string{
				"it/operations_test.go": {"svc/store.go", "svc/service.go", "svc/other.go"},
				"it/finance_test.go":    {"svc/store.go", "svc/service.go"},
				"it/reporting_test.go":  {"svc/store.go"},
				"svc/other_test.go":     {"svc/other.go"},
			}},
			reaching: map[string][]ReachingTest{
				"svc/store.go": {
					{File: "it/finance_test.go", Layer: "test", Direct: true, Reach: 10, Calls: []string{"PostReceipt", "ReverseReceipt"}},
					{File: "it/operations_test.go", Layer: "test", Direct: true, Reach: 24, Calls: []string{"CopyRequest", "PostReceipt"}, Through: []string{"TransitionAdjustment"}},
					{File: "it/reporting_test.go", Layer: "test", Direct: true, Reach: 5, Calls: []string{"CopyRequest"}},
				},
			},
			asked: asked,
		},
		decls: map[string][]string{"svc/store.go": {"CopyRequest", "PostReceipt", "ReverseReceipt", "TransitionAdjustment", "audit"}},
	}
}

func retargetBundle() EvidenceBundle {
	return EvidenceBundle{Changes: []ChangeInput{
		{ChangeType: domain.AddTask, ElementID: "Reject", Candidates: []Candidate{{File: "svc/store.go", Layer: "adapter"}, {File: "it/operations_test.go", Layer: "test"}}},
		{ChangeType: domain.AddGateway, ElementID: "Gate", Candidates: []Candidate{{File: "svc/store.go", Layer: "adapter"}, {File: "it/operations_test.go", Layer: "test"}}},
		{ChangeType: domain.ModifySequenceFlow, ElementID: "Flow"},
	}}
}

func storePlan(changeType domain.ChangeType, id string, text string) FilePlan {
	return FilePlan{ChangeType: changeType, ElementID: id, File: "svc/store.go", Layer: "adapter", Action: domain.ActionModify, ProposedChanges: []string{text}}
}

// The Analyst kept a test that reaches the planned store but calls none of
// the functions the store's plan edits; the existing test that calls the
// planned function by name joins every change that edits the store (with the
// source the host read for it), and the kept test is demoted.
func TestRetargetAddsTheCallerOfThePlannedFunction(t *testing.T) {
	var asked []ToolRequest
	bundle := retargetBundle()
	decisions := []CandidateDecision{
		{ChangeType: domain.AddTask, ElementID: "Reject", File: "svc/store.go", Verdict: VerdictRelevant},
		{ChangeType: domain.AddTask, ElementID: "Reject", File: "it/operations_test.go", Verdict: VerdictRelevant, Rationale: "analyst"},
		{ChangeType: domain.AddGateway, ElementID: "Gate", File: "svc/store.go", Verdict: VerdictRelevant},
		{ChangeType: domain.AddGateway, ElementID: "Gate", File: "it/operations_test.go", Verdict: VerdictReject},
	}
	plans := []FilePlan{
		storePlan(domain.AddTask, "Reject", "In `Store.ReverseReceipt`, reject a reversal older than 30 days; keep the `audit` call for the reversal."),
		storePlan(domain.AddGateway, "Gate", "Implemented by the consolidated MODIFY plan for `svc/store.go`."),
	}
	got := FocusedEngine{Tools: retargetTools(&asked)}.RetargetTests(context.Background(), &bundle, decisions, plans)
	if got[1].Verdict != VerdictWeak || !strings.HasPrefix(got[1].Rationale, "Call facts: this test calls none of ReverseReceipt, audit") || !strings.Contains(got[1].Rationale, "it/finance_test.go calls ReverseReceipt") {
		t.Fatalf("the kept test that does not call the planned function: %+v", got[1])
	}
	if got[3].Verdict != VerdictReject {
		t.Fatalf("a rejected verdict stays: %+v", got[3])
	}
	added := got[len(decisions):]
	if len(added) != 2 || added[0].ElementID != "Reject" || added[1].ElementID != "Gate" {
		t.Fatalf("the caller joins both changes that edit the store: %+v", added)
	}
	for _, d := range added {
		if d.File != "it/finance_test.go" || d.Verdict != VerdictRelevant || len(d.EvidenceIDs) != 1 || !strings.HasPrefix(d.Rationale, "Call facts: the plan for svc/store.go edits ReverseReceipt, audit; this existing test calls ReverseReceipt by name") {
			t.Fatalf("added decision %+v", d)
		}
	}
	for _, ch := range bundle.Changes[:2] {
		last := ch.Candidates[len(ch.Candidates)-1]
		if last.File != "it/finance_test.go" || last.Origin != DiscoveredTestOrigin || last.PairedWith != "svc/store.go" {
			t.Fatalf("change %s: added candidate %+v", ch.ElementID, last)
		}
	}
	if len(asked) != 1 || asked[0].File != "it/finance_test.go" || asked[0].Query != "ReverseReceipt" {
		t.Fatalf("the host reads the caller once, at the planned function: %+v", asked)
	}
	if decisions[1].Verdict != VerdictRelevant || len(decisions) != 4 {
		t.Fatal("input decisions were modified")
	}
}

// A kept test that calls a planned function anywhere in the revision covers
// the file, also through a service method of another name: nothing joins, and
// a change of the revision without its own test gets none either.
func TestRetargetKeepsACallerFromAnyChange(t *testing.T) {
	var asked []ToolRequest
	tools := retargetTools(&asked)
	for _, text := range []string{"Validate the line in `Store.PostReceipt`.", "Return the error from `TransitionAdjustment` before the update."} {
		bundle := retargetBundle()
		decisions := []CandidateDecision{
			{ChangeType: domain.AddTask, ElementID: "Reject", File: "svc/store.go", Verdict: VerdictRelevant},
			{ChangeType: domain.AddTask, ElementID: "Reject", File: "it/operations_test.go", Verdict: VerdictRelevant},
			{ChangeType: domain.AddGateway, ElementID: "Gate", File: "svc/store.go", Verdict: VerdictRelevant},
		}
		plans := []FilePlan{storePlan(domain.AddTask, "Reject", text), storePlan(domain.AddGateway, "Gate", text)}
		got := FocusedEngine{Tools: tools}.RetargetTests(context.Background(), &bundle, decisions, plans)
		if len(got) != len(decisions) || got[1].Verdict != VerdictRelevant {
			t.Fatalf("%q: the kept test calls the planned function: %+v", text, got)
		}
	}
	if len(asked) != 0 {
		t.Fatalf("nothing was read: %+v", asked)
	}
}

// Go tests follow what the plans edit: none checks a revision whose
// production edits are all frontend code, and a test that reaches none of the
// Go files its change edits is demoted. Plans that name no declared function
// and tools without declaration facts leave the call rule out.
func TestRetargetFollowsTheEditedFiles(t *testing.T) {
	var asked []ToolRequest
	tools := retargetTools(&asked)
	bundle := retargetBundle()
	decisions := []CandidateDecision{
		{ChangeType: domain.AddTask, ElementID: "Reject", File: "svc/store.go", Verdict: VerdictRelevant},
		{ChangeType: domain.AddTask, ElementID: "Reject", File: "web/panel.tsx", Verdict: VerdictRelevant},
		{ChangeType: domain.AddTask, ElementID: "Reject", File: "it/operations_test.go", Verdict: VerdictRelevant},
	}
	frontend := []FilePlan{
		{ChangeType: domain.AddTask, ElementID: "Reject", File: "svc/store.go", Layer: "adapter", Action: domain.ActionNoAction},
		{ChangeType: domain.AddTask, ElementID: "Reject", File: "web/panel.tsx", Module: "frontend", Layer: "frontend", Action: domain.ActionModify},
	}
	got := FocusedEngine{Tools: tools}.RetargetTests(context.Background(), &bundle, decisions, frontend)
	if got[2].Verdict != VerdictWeak || !strings.HasPrefix(got[2].Rationale, "File plans: every production edit of this revision is in frontend code") {
		t.Fatalf("a Go test of a frontend-only revision: %+v", got[2])
	}
	other := []CandidateDecision{
		{ChangeType: domain.AddTask, ElementID: "Reject", File: "svc/store.go", Verdict: VerdictRelevant},
		{ChangeType: domain.AddTask, ElementID: "Reject", File: "svc/other_test.go", Verdict: VerdictRelevant},
		{ChangeType: domain.AddTask, ElementID: "Reject", File: "it/reporting_test.go", Verdict: VerdictRelevant},
	}
	prose := []FilePlan{storePlan(domain.AddTask, "Reject", "Reject the request when the period is closed.")}
	got = FocusedEngine{Tools: tools}.RetargetTests(context.Background(), &bundle, other, prose)
	if got[1].Verdict != VerdictWeak || !strings.HasPrefix(got[1].Rationale, "File plans: this test reaches none of the Go production files edited") {
		t.Fatalf("a test that reaches no edited file: %+v", got[1])
	}
	if got[2].Verdict != VerdictRelevant || len(got) != len(other) {
		t.Fatalf("a plan that names no declared function keeps the reaching test: %+v", got)
	}
	named := []FilePlan{storePlan(domain.AddTask, "Reject", "In `Store.ReverseReceipt`, reject late reversals.")}
	withoutDecls := FocusedEngine{Tools: tools.fakeDiscoveryTools}
	if got := withoutDecls.RetargetTests(context.Background(), &bundle, other, named); got[2].Verdict != VerdictRelevant || len(got) != len(other) {
		t.Fatalf("without declaration facts the call rule is left out: %+v", got)
	}
	if got := (FocusedEngine{Tools: nil}).RetargetTests(context.Background(), &bundle, other, named); len(got) != len(other) || got[1].Verdict != VerdictRelevant {
		t.Fatal("without reach facts nothing changes")
	}
}

func TestPlannedGoFunctionsReadsCodeSpans(t *testing.T) {
	declared := map[string]bool{"ReverseReceipt": true, "store": true, "audit": true, "SetActive": true}
	plans := []FilePlan{
		{Symbol: "Store.SetActive", Summary: "Edit `backend/internal/store.go`.", ProposedChanges: []string{"In `Store.ReverseReceipt`, call audit before commit."}},
	}
	got := plannedGoFunctions(plans, declared)
	if len(got) != 2 || !got["ReverseReceipt"] || !got["SetActive"] {
		t.Fatalf("code spans and the plan symbol, not paths or prose: %v", got)
	}
}
