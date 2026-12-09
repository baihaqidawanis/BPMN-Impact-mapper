package planning

import (
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

type fakeClientTools struct {
	fakeReachTools
	clients map[string]map[string]map[string]bool
	decls   map[string][]string
}

func (f fakeClientTools) ClientReach(file string) (map[string]map[string]bool, bool) {
	reach, ok := f.clients[file]
	return reach, ok
}

func (f fakeClientTools) GoFuncNames(file string) []string { return f.decls[file] }

func clientTools() fakeClientTools {
	return fakeClientTools{
		clients: map[string]map[string]map[string]bool{
			"web/order-panel.tsx":   {"svc/orders.go": {"IssueOrder": true, "CancelOrder": true}},
			"web/request-panel.tsx": {"svc/orders.go": {"CreateRequest": true}},
			"web/sales-panel.tsx":   {"svc/sales.go": {"TransitionOrder": true}},
			"web/settings-page.tsx": {},
		},
		decls: map[string][]string{"svc/orders.go": {"CancelOrder", "CreateRequest", "IssueOrder"}, "svc/sales.go": {"TransitionOrder"}},
	}
}

func clientBundle(files ...string) EvidenceBundle {
	ch := ChangeInput{ChangeType: domain.ModifyGatewayCondition, ElementID: "Valid"}
	for _, f := range files {
		ch.Candidates = append(ch.Candidates, Candidate{File: f, Module: "frontend", Layer: "frontend"})
	}
	ch.Candidates = append(ch.Candidates, Candidate{File: "svc/orders.go", Module: "backend", Layer: "adapter"})
	return EvidenceBundle{Changes: []ChangeInput{ch}}
}

func clientDecisions(files ...string) []CandidateDecision {
	var out []CandidateDecision
	for _, f := range files {
		out = append(out, CandidateDecision{ChangeType: domain.ModifyGatewayCondition, ElementID: "Valid", File: f, Verdict: VerdictRelevant, Rationale: "analyst"})
	}
	return out
}

// A kept frontend file whose HTTP calls reach none of the functions the server
// plans edit is demoted when another kept frontend file reaches them; a file
// without route facts keeps its verdict.
func TestConnectFrontendDemotesAClientOfOtherServerCode(t *testing.T) {
	files := []string{"web/order-panel.tsx", "web/request-panel.tsx", "web/sales-panel.tsx", "web/unknown.tsx"}
	plans := []FilePlan{{ChangeType: domain.ModifyGatewayCondition, ElementID: "Valid", File: "svc/orders.go", Layer: "adapter", Action: domain.ActionModify, ProposedChanges: []string{"Reject the issue in `Store.IssueOrder`."}}}
	got := FocusedEngine{Tools: clientTools()}.ConnectFrontendTargets(clientBundle(files...), clientDecisions(files...), plans)
	want := []Verdict{VerdictRelevant, VerdictWeak, VerdictWeak, VerdictRelevant}
	for i, d := range got {
		if d.Verdict != want[i] {
			t.Fatalf("%s = %s, want %s", d.File, d.Verdict, want[i])
		}
	}
	if !strings.HasPrefix(got[1].Rationale, "Route facts: the API routes this file calls reach none of the functions the plans edit (IssueOrder in svc/orders.go).") {
		t.Fatalf("rationale %q", got[1].Rationale)
	}
}

// Without a connected kept frontend file, with no Go edit, or without route
// facts, nothing changes. A plan that names no function connects any client
// of the file.
func TestConnectFrontendKeepsVerdictsWithoutAConnectedClient(t *testing.T) {
	issue := []FilePlan{{ChangeType: domain.ModifyGatewayCondition, ElementID: "Valid", File: "svc/orders.go", Layer: "adapter", Action: domain.ActionModify, ProposedChanges: []string{"Reject the issue in `Store.IssueOrder`."}}}
	lone := []string{"web/request-panel.tsx"}
	if got := (FocusedEngine{Tools: clientTools()}).ConnectFrontendTargets(clientBundle(lone...), clientDecisions(lone...), issue); got[0].Verdict != VerdictRelevant {
		t.Fatal("the only kept client, unconnected: the server plan may be the miss")
	}
	both := []string{"web/request-panel.tsx", "web/sales-panel.tsx"}
	prose := []FilePlan{{ChangeType: domain.ModifyGatewayCondition, ElementID: "Valid", File: "svc/orders.go", Layer: "adapter", Action: domain.ActionModify, ProposedChanges: []string{"Reject an invalid request."}}}
	got := FocusedEngine{Tools: clientTools()}.ConnectFrontendTargets(clientBundle(both...), clientDecisions(both...), prose)
	if got[0].Verdict != VerdictRelevant || got[1].Verdict != VerdictWeak {
		t.Fatalf("a plan without names: any function of the file connects: %+v", got)
	}
	noAction := []FilePlan{{ChangeType: domain.ModifyGatewayCondition, ElementID: "Valid", File: "svc/orders.go", Layer: "adapter", Action: domain.ActionNoAction}}
	if got := (FocusedEngine{Tools: clientTools()}).ConnectFrontendTargets(clientBundle(both...), clientDecisions(both...), noAction); got[1].Verdict != VerdictRelevant {
		t.Fatal("no Go edit: nothing to connect to")
	}
	if got := (FocusedEngine{Tools: fakeReachTools{}}).ConnectFrontendTargets(clientBundle(both...), clientDecisions(both...), issue); got[1].Verdict != VerdictRelevant {
		t.Fatal("without route facts nothing changes")
	}
}

// indexedClientTools also answers which script files reach a Go function.
type indexedClientTools struct{ fakeClientTools }

func (f indexedClientTools) ClientFilesReaching(goFile, name string) []string {
	var out []string
	for file, reach := range f.clients {
		if reach[goFile][name] {
			out = append(out, file)
		}
	}
	return out
}

// The only kept client is unconnected, but another script file of the
// snapshot reaches the function the server plan names: the plan meets the
// client that runs the step, so the kept client is demoted. A plan whose
// named function no script file reaches keeps the verdict.
func TestConnectFrontendDemotesWhenAnotherClientReachesThePlan(t *testing.T) {
	lone := []string{"web/request-panel.tsx"}
	issue := []FilePlan{{ChangeType: domain.ModifyGatewayCondition, ElementID: "Valid", File: "svc/orders.go", Layer: "adapter", Action: domain.ActionModify, ProposedChanges: []string{"Reject the issue in `Store.IssueOrder`."}}}
	tools := indexedClientTools{clientTools()}
	got := FocusedEngine{Tools: tools}.ConnectFrontendTargets(clientBundle(lone...), clientDecisions(lone...), issue)
	if got[0].Verdict != VerdictWeak || !strings.HasPrefix(got[0].Rationale, "Route facts:") {
		t.Fatalf("request panel = %s (%q), want WEAK: the order panel reaches IssueOrder", got[0].Verdict, got[0].Rationale)
	}
	tools.decls = map[string][]string{"svc/orders.go": {"CancelOrder", "CreateRequest", "IssueOrder", "ArchiveOrder"}}
	archive := []FilePlan{{ChangeType: domain.ModifyGatewayCondition, ElementID: "Valid", File: "svc/orders.go", Layer: "adapter", Action: domain.ActionModify, ProposedChanges: []string{"Reject the archive in `Store.ArchiveOrder`."}}}
	if got := (FocusedEngine{Tools: tools}).ConnectFrontendTargets(clientBundle(lone...), clientDecisions(lone...), archive); got[0].Verdict != VerdictRelevant {
		t.Fatal("no script file reaches ArchiveOrder: the facts cannot tell which side misses")
	}
	prose := []FilePlan{{ChangeType: domain.ModifyGatewayCondition, ElementID: "Valid", File: "svc/orders.go", Layer: "adapter", Action: domain.ActionModify, ProposedChanges: []string{"Reject an invalid request."}}}
	if got := (FocusedEngine{Tools: tools}).ConnectFrontendTargets(clientBundle(lone...), clientDecisions(lone...), prose); got[0].Verdict != VerdictRelevant {
		t.Fatal("a plan that names no function gives no other client to compare with")
	}
}
