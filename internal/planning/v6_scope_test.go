package planning

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func experimentPair(t *testing.T, parts ...string) *domain.ProcessContext {
	t.Helper()
	return fixturePairContext(t, filepath.Join(append([]string{"..", "..", "experiments"}, parts...)...))
}

func requireLine(t *testing.T, name, line string, wants, unwanted []string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(line, want) {
			t.Errorf("%s: line lacks %q: %s", name, want, line)
		}
	}
	for _, bad := range unwanted {
		if strings.Contains(line, bad) {
			t.Errorf("%s: line still says %q: %s", name, bad, line)
		}
	}
}

// A switch into the failure route the process already has ends as a failed
// request: the guidance must not call it a stored outcome, and an abort plan
// is correct there.
func TestSwitchIntoFailureRoute(t *testing.T) {
	pc := experimentPair(t, "simple-erp", "poc-patterns-v6", "switch-delivery-post-holdout")
	c := extractSwitchContract(pc)
	if !c.FailureRoute || len(c.Outcomes) != 0 {
		t.Fatalf("contract = %+v, want a failure route without outcome", c)
	}
	if !c.BeforeNew || !strings.HasPrefix(c.Anchor, "Delivery DRAFT") {
		t.Fatalf("anchor = %q (new=%t), want the existing delivery check", c.Anchor, c.BeforeNew)
	}
	requireLine(t, "delivery switch", switchPlannerLine(pc),
		[]string{"failure route the process already has", "runs before its first write", "which is new in this change", "system step 'Delivery DRAFT", "user interface needs no change"},
		[]string{"A switch is a completed route"})
	abort := FilePlan{File: "backend/internal/sales/adapter/postgres/store.go", Layer: "adapter", Action: domain.ActionModify,
		Summary: "When the customer is inactive (pelanggan SO nonaktif), return ErrConflict and roll back without commit."}
	if err := validateSwitchRouting(pc, abort); err != nil {
		t.Fatalf("abort plan rejected on a failure route: %v", err)
	}
	if issues := switchPolishIssues(pc, abort); len(issues) != 0 {
		t.Fatalf("stored-outcome polish issues on a failure route: %v", issues)
	}
}

// A switch into a stored rejection keeps the completed-route guidance.
func TestSwitchIntoStoredOutcomeUnchanged(t *testing.T) {
	pc := experimentPair(t, "simple-erp", "poc-patterns-tau", "switch-canonical")
	c := extractSwitchContract(pc)
	if c.FailureRoute {
		t.Fatalf("switch-canonical read as a failure route: %+v", c)
	}
	requireLine(t, "pr review switch", switchPlannerLine(pc),
		[]string{"A switch is a completed route", "REJECTED", "which is new in this change"}, nil)

	cuti := experimentPair(t, "simple-cuti", "switch-late-start")
	if extractSwitchContract(cuti).FailureRoute {
		t.Fatalf("simple-cuti switch read as a failure route")
	}
}

// A redo behind a check drawn in this change needs that check on the server;
// the user step only shows the failure answer.
func TestRedoBehindNewCheck(t *testing.T) {
	pc := experimentPair(t, "simple-cuti", "redo-overlap")
	c := extractRedoContract(pc)
	if !c.NewCheck() || !c.UserReentry {
		t.Fatalf("contract = %+v, want a new check that re-enters a user step", c)
	}
	if hasClientRouteRedo(pc) || !hasNewCheckRedo(pc) {
		t.Fatalf("client route = %t, new check = %t", hasClientRouteRedo(pc), hasNewCheckRedo(pc))
	}
	requireLine(t, "cuti redo", redoPlannerLine(pc),
		[]string{"is new in this change", "before anything is stored", "only when inspected source shows it cannot show the server's failure message"},
		[]string{"The redo adds no activity", "the route back belongs in the code that presents that step"})
	requireLine(t, "cuti redo analyst", redoAssessmentGuidance(pc), []string{"behind a new check"}, nil)
}

// A redo that only splits an existing failure (stale version) keeps the
// client route and says how the client tells the branch apart.
func TestRedoVersionRetryReadsRecordAgain(t *testing.T) {
	for _, dir := range [][]string{
		{"simple-erp", "poc-patterns-tau", "redo-pr-submit"},
		{"simple-erp", "poc-patterns-v6", "redo-po-issue-holdout"},
	} {
		pc := experimentPair(t, dir...)
		c := extractRedoContract(pc)
		if c.NewCheck() || !c.UserReentry || !c.HasVersionRetry {
			t.Fatalf("%s: contract = %+v, want a route-only version redo", dir[2], c)
		}
		if !hasClientRouteRedo(pc) || hasNewCheckRedo(pc) {
			t.Fatalf("%s: client route = %t, new check = %t", dir[2], hasClientRouteRedo(pc), hasNewCheckRedo(pc))
		}
		requireLine(t, dir[2], redoPlannerLine(pc),
			[]string{"The redo adds no activity", "reads the same record again", "is still DRAFT with a newer version", "only when inspected source shows the record cannot be read again"}, nil)
	}
}
