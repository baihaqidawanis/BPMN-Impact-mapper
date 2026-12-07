package planning

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/diff"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// TestPatternDetectionMatrix is the deterministic detection experiment: for
// every BPMN pair in the pattern fixtures it records the invisible prime tasks
// the rule book labels and the structural detectors that fire. Named-task
// fixtures must carry no τ, each τ variant exactly its own kind, and every
// detector must stay on the pairs it was built for. Run with -v for the table.
func TestPatternDetectionMatrix(t *testing.T) {
	root := filepath.Join("..", "..", "experiments", "simple-erp")
	want := map[string]struct{ tau, detectors string }{
		// The named skip draws CloseWithoutAdjustment as a real activity: no τ, so
		// it runs through the generic pipeline like any added gateway and task.
		"poc-patterns/skip": {"", ""},
		// Request revision stores REVISION_REQUIRED on the server: not a client-only retry.
		"poc-patterns/redo":                      {"", ""},
		"poc-patterns/redo-pr-submit":            {"", "redo_client_retry"},
		"poc-patterns/redo-adjustment-submit":    {"", "redo_client_retry"},
		"poc-patterns/redo-gr-create-holdout":    {"", "redo_client_retry"},
		"poc-patterns/switch":                    {"", "switch_server_commit"},
		"poc-patterns/switch-ap-payment-holdout": {"", "switch_http_boundary"},
		"poc-patterns/non-free-choice":           {"", "nfc_stored_route"},
		"poc-patterns/non-free-choice-l2":        {"", ""},
		// SecondTierRejected jumps from the high-value approval path to the review's
		// rejection task: a switch. SecondTierApproved into Set PR APPROVED is also
		// labelled, although that task can be read as an implicit merge of both value
		// branches. No gateway feeds another gateway directly, so there is no stack.
		"poc-patterns/xor-and-stack":      {"switch", ""},
		"poc-patterns-tau/redo-pr-submit": {"redo", "redo_client_retry"},
		"poc-patterns-tau/switch":         {"switch", "switch_server_commit"},
		"poc-patterns-tau/skip-l2":        {"skip", "skip_invisible_bypass"},
	}
	var names []string
	for name := range want {
		names = append(names, name)
	}
	sort.Strings(names)
	var table []string
	for _, name := range names {
		read := func(file string) *domain.Graph {
			data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name), file))
			if err != nil {
				t.Skipf("fixture unavailable: %v", err)
			}
			graph, err := bpmn.Parse(data, bpmn.Limits{})
			if err != nil {
				t.Fatalf("%s/%s: %v", name, file, err)
			}
			return graph
		}
		before, after := read("before.bpmn"), read("after.bpmn")
		changes := diff.Compare(before, after)
		diff.AnnotateInvisibleTasks(before, after, changes)
		kinds := map[string]bool{}
		for _, c := range changes {
			if c.Context != nil && c.Context.InvisibleTask != nil {
				kinds[c.Context.InvisibleTask.Kind+"/"+c.Context.InvisibleTask.Rule] = true
			}
		}
		var tau []string
		for k := range kinds {
			tau = append(tau, k)
		}
		sort.Strings(tau)
		detectors := ActivePatternDetectors(&domain.ProcessContext{Before: before, After: after})
		gotTau := strings.Join(tau, ",")
		kindOnly := make([]string, 0, len(tau))
		for _, k := range tau {
			kindOnly = append(kindOnly, strings.SplitN(k, "/", 2)[0])
		}
		gotDetectors := strings.Join(detectors, ",")
		table = append(table, fmt.Sprintf("| %s | %d | %s | %s |", name, len(changes), orDash(gotTau), orDash(gotDetectors)))
		w := want[name]
		if strings.Join(kindOnly, ",") != w.tau {
			t.Errorf("%s: τ kinds = %q, want %q", name, strings.Join(kindOnly, ","), w.tau)
		}
		if gotDetectors != w.detectors {
			t.Errorf("%s: detectors = %q, want %q", name, gotDetectors, w.detectors)
		}
	}
	t.Log("\n| Pair | Changes | τ (kind/rule) | Detectors |\n|---|---:|---|---|\n" + strings.Join(table, "\n"))
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}
