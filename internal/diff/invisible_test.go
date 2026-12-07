package diff_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/diff"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func parseTauGraph(t *testing.T, data []byte) *domain.Graph {
	t.Helper()
	graph, err := bpmn.Parse(data, bpmn.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func invisibleChanges(t *testing.T, before, after []byte) []domain.Change {
	t.Helper()
	oldGraph, newGraph := parseTauGraph(t, before), parseTauGraph(t, after)
	changes := diff.Compare(oldGraph, newGraph)
	diff.AnnotateInvisibleTasks(oldGraph, newGraph, changes)
	return changes
}

func readPair(t *testing.T, dir string) ([]byte, []byte) {
	t.Helper()
	before, err := os.ReadFile(filepath.Join(dir, "before.bpmn"))
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(dir, "after.bpmn"))
	if err != nil {
		t.Fatal(err)
	}
	return before, after
}

func tauFor(changes []domain.Change, id string) *domain.InvisibleTask {
	for _, change := range changes {
		if change.NewElement != nil && change.NewElement.ID == id && change.Context != nil {
			return change.Context.InvisibleTask
		}
	}
	return nil
}

func activityNames(tau *domain.InvisibleTask, role string) []string {
	var names []string
	for _, activity := range tau.Activities {
		if role == "" || activity.Role == role {
			names = append(names, activity.Name)
		}
	}
	return names
}

func hasName(names []string, want string) bool {
	for _, name := range names {
		if name == want {
			return true
		}
	}
	return false
}

const tauFixtures = "../../experiments/simple-erp/poc-patterns-tau"

func TestInvisibleTaskRuleBookLabelsTauFixtures(t *testing.T) {
	cases := []struct {
		dir, kind, rule string
		ids             []string
		role, activity  string
	}{
		{"skip-l2", domain.InvisibleSkip, "R1", []string{"SkipReviewAndPost", "role_staff_l2_inv_adjustment_gate1"}, "skipped", "Review dan cek snapshot"},
		{"redo-pr-submit", domain.InvisibleRedo, "R2", []string{"RetryStalePR"}, "repeated", "Kirim PR untuk review"},
		{"switch", domain.InvisibleSwitch, "R3", []string{"SwitchToRejection", "ApprovalProductDecision"}, "to", "Set PR REJECTED dan simpan alasan"},
		// The same τ drawn on the canonical Simple-ERP diagrams, byte for byte.
		{"skip-l2-canonical", domain.InvisibleSkip, "R1", []string{"SkipReviewAndPost", "role_staff_l2_inv_adjustment_gate1"}, "skipped", "Review dan cek snapshot"},
		{"switch-canonical", domain.InvisibleSwitch, "R3", []string{"SwitchToRejection", "ApprovalProductDecision"}, "to", "Set PR REJECTED dan simpan alasan"},
	}
	for _, item := range cases {
		t.Run(item.dir, func(t *testing.T) {
			before, after := readPair(t, filepath.Join(tauFixtures, item.dir))
			changes := invisibleChanges(t, before, after)
			for _, id := range item.ids {
				tau := tauFor(changes, id)
				if tau == nil {
					t.Fatalf("%s: no invisible task on %s", item.dir, id)
				}
				if tau.Kind != item.kind || tau.Rule != item.rule {
					t.Fatalf("%s: got %s/%s, want %s/%s", id, tau.Kind, tau.Rule, item.kind, item.rule)
				}
				if names := activityNames(tau, item.role); !hasName(names, item.activity) {
					t.Fatalf("%s: %s activities %v lack %q", id, item.role, names, item.activity)
				}
			}
		})
	}
}

func TestInvisibleTaskRuleBookSkipNamesSkippedStagesAndSource(t *testing.T) {
	for _, dir := range []string{"skip-l2", "skip-l2-canonical"} {
		t.Run(dir, func(t *testing.T) { checkSkipStages(t, dir) })
	}
}

func checkSkipStages(t *testing.T, dir string) {
	before, after := readPair(t, filepath.Join(tauFixtures, dir))
	tau := tauFor(invisibleChanges(t, before, after), "SkipReviewAndPost")
	if tau == nil {
		t.Fatal("no skip label")
	}
	if !hasName(activityNames(tau, "skipped"), "Post selisih") || !hasName(activityNames(tau, "before"), "Submit adjustment") {
		t.Fatalf("skip activities %+v", tau.Activities)
	}
	// "Tidak; Submit belum berhasil" is the failure branch, not the skipped one.
	if hasName(activityNames(tau, "skipped"), "Siapkan hasil cabang") && !hasName(activityNames(tau, "skipped"), "Review dan cek snapshot") {
		t.Fatalf("failure branch chosen as skipped: %+v", tau.Activities)
	}
	if names := activityNames(tau, "skipped"); len(names) > 0 && names[0] != "Review dan cek snapshot" {
		t.Fatalf("skipped stages should start with Review, got %v", names)
	}
	if !strings.Contains(tau.Description, "melewati tahap Review dan Post") {
		t.Fatalf("flow documentation missing from description: %q", tau.Description)
	}
	for _, activity := range tau.Activities {
		if activity.Name == "Submit adjustment" && activity.CalledElement == "" {
			t.Fatal("callActivity before the skip lost its calledElement")
		}
	}
}

// Named-task routing is not invisible: none of the frozen fixtures may gain a
// label, so turning the rule book on cannot change their analysis.
func TestInvisibleTaskRuleBookLeavesNamedFixturesUnlabelled(t *testing.T) {
	for _, name := range []string{"skip", "redo-pr-submit", "redo-adjustment-submit", "redo-gr-create-holdout", "switch", "switch-ap-payment-holdout", "non-free-choice", "non-free-choice-l2"} {
		t.Run(name, func(t *testing.T) {
			before, after := readPair(t, filepath.Join("../../experiments/simple-erp/poc-patterns", name))
			for _, change := range invisibleChanges(t, before, after) {
				if change.Context != nil && change.Context.InvisibleTask != nil {
					element := change.NewElement
					t.Fatalf("%s labelled %s on %s", name, change.Context.InvisibleTask.Kind, element.ID)
				}
			}
		})
	}
}

// R4: a task drawn as "τ" on the switch route is read as the direct flow.
func TestInvisibleTaskRuleBookReadsExplicitTauTask(t *testing.T) {
	before, after := readPair(t, "../../experiments/simple-erp/poc-patterns/switch")
	drawn := strings.Replace(string(after), `name="Siapkan alasan penolakan otomatis"`, `name="τ"`, 1)
	if drawn == string(after) {
		t.Fatal("fixture task name not found")
	}
	changes := invisibleChanges(t, before, []byte(drawn))
	tau := tauFor(changes, "PrepareInactiveReason")
	if tau == nil || tau.Kind != domain.InvisibleSwitch || tau.Rule != "R4/R3" {
		t.Fatalf("explicit τ task: %+v", tau)
	}
	if gateway := tauFor(changes, "ApprovalProductDecision"); gateway == nil || gateway.Kind != domain.InvisibleSwitch {
		t.Fatal("gateway of the explicit τ task has no switch label")
	}
}
