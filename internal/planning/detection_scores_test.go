package planning

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/diff"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// expectedPatterns is the manual annotation of every BPMN pair in
// experiments/: the pattern a modeller reading the diagram would name. A pair
// that is not listed holds no pattern (an ordinary change or a control).
// Named routes are real activities, not τ, so they hold no pattern; NFC L2
// carries its dependency in labels only and is annotated as NFC, so the
// detector's known miss is counted as a false negative.
var expectedPatterns = map[string]string{
	"simple-erp/poc-patterns/non-free-choice":       "nfc",
	"simple-erp/poc-patterns/non-free-choice-l2":    "nfc",
	"simple-erp/poc-patterns/xor-and-stack":         "switch",
	"simple-erp/poc-patterns-tau/redo-pr-submit":    "redo",
	"simple-erp/poc-patterns-tau/skip-l2-canonical": "skip",
	"simple-erp/poc-patterns-tau/switch-canonical":  "switch",
	// Held-out pairs of the v6 evaluation, annotated when they were built.
	"simple-erp/poc-patterns-v6/redo-po-issue-holdout":        "redo",
	"simple-erp/poc-patterns-v6/switch-delivery-post-holdout": "switch",
	// Held-out pairs of the v8 evaluation, annotated when they were built.
	"simple-erp/poc-patterns-v8/skip-master-status-holdout": "skip",
	"simple-erp/poc-patterns-v8/nfc-ap-invoice-holdout":     "nfc",
	// Held-out pairs of the v9 evaluation, annotated when they were built.
	// The add-task, add-gateway and control pairs hold no pattern.
	"simple-erp/poc-patterns-v9/skip-po-cancel-holdout":  "skip",
	"simple-erp/poc-patterns-v9/redo-ap-resolve-holdout": "redo",
	"simple-erp/poc-patterns-v9/switch-adj-post-holdout": "switch",
	"simple-erp/poc-patterns-v9/nfc-adj-create-holdout":  "nfc",
	// Held-out pairs of the v10 evaluation, as designed in 5a4cd21. The
	// add-task, add-gateway and control pairs hold no pattern.
	"simple-erp/poc-patterns-v10/skip-delivery-reverse-holdout":          "skip",
	"simple-erp/poc-patterns-v10/redo-settings-timezone-holdout":         "redo",
	"simple-erp/poc-patterns-v10/switch-ap-match-rounding-holdout":       "switch",
	"simple-erp/poc-patterns-v10/nfc-ap-payment-post-void-route-holdout": "nfc",
	// Held-out pairs of the v11 evaluation, annotated when they were built.
	// The control pair holds no pattern.
	"simple-erp/poc-patterns-v11/skip-adj-cancel-repeat-holdout":           "skip",
	"simple-erp/poc-patterns-v11/redo-pr-create-duplicate-product-holdout": "redo",
	"simple-erp/poc-patterns-v11/redo-gr-cancel-reason-length-holdout":     "redo",
	"simple-erp/poc-patterns-v11/switch-pr-copy-active-lines-holdout":      "switch",
	"simple-erp/poc-patterns-v11/switch-adj-reverse-approver-holdout":      "switch",
	"simple-erp/poc-patterns-v11/nfc-po-convert-issue-route-holdout":       "nfc",
	"simple-erp/poc-patterns-v11/nfc-gr-post-reverse-route-holdout":        "nfc",
	"pln-project-tracker/tau-skip":                                         "skip",
	"pln-project-tracker/tau-skip-drawn":                                   "skip",
	"pln-project-tracker/tau-redo":                                         "redo",
	"pln-project-tracker/tau-switch":                                       "switch",
	"pln-project-tracker/nfc-stored":                                       "nfc",
}

// supersededPairs were rebuilt so that before.bpmn is the canonical
// Simple-ERP file byte for byte (skip-l2-canonical, switch-canonical,
// current-staff-v3). The old pairs stay in place as the inputs of the
// freeze-eval-v3 runs and are not counted twice.
var supersededPairs = map[string]bool{
	"simple-erp/poc-patterns-tau/skip-l2":           true,
	"simple-erp/poc-patterns-tau/switch":            true,
	"simple-erp/current-staff-v2/add-and":           true,
	"simple-erp/current-staff-v2/add-task":          true,
	"simple-erp/current-staff-v2/add-xor":           true,
	"simple-erp/current-staff-v2/combined":          true,
	"simple-erp/current-staff-v2/unchanged-control": true,
}

var detectorPattern = map[string]string{
	"skip_invisible_bypass":   "skip",
	"redo_invisible_loop":     "redo",
	"switch_invisible_branch": "switch",
	"nfc_stored_route":        "nfc",
}

type bpmnPair struct {
	name          string
	before, after *domain.Graph
	dir           string
}

// heldOutRoot holds the cross-repository held-out pairs (Simple-Cuti). They
// were annotated before any detector or Mapper run on that repository and are
// scored on their own by TestDetectionHeldOutSimpleCuti, outside E1.
const heldOutRoot = "simple-cuti"

// experimentPairs lists the E1 pairs, or with heldOut the held-out pairs.
func experimentPairs(t *testing.T, heldOut bool) []bpmnPair {
	t.Helper()
	root := filepath.Join("..", "..", "experiments")
	var pairs []bpmnPair
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		b, errB := os.ReadFile(filepath.Join(p, "before.bpmn"))
		a, errA := os.ReadFile(filepath.Join(p, "after.bpmn"))
		if errB != nil || errA != nil {
			return nil
		}
		bg, err := bpmn.Parse(b, bpmn.Limits{})
		if err != nil {
			t.Fatalf("%s before: %v", p, err)
		}
		ag, err := bpmn.Parse(a, bpmn.Limits{})
		if err != nil {
			t.Fatalf("%s after: %v", p, err)
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "history/") || supersededPairs[rel] {
			return nil // superseded copies of current fixtures
		}
		if strings.HasPrefix(rel, heldOutRoot+"/") != heldOut {
			return nil
		}
		pairs = append(pairs, bpmnPair{name: rel, before: bg, after: ag, dir: p})
		return nil
	})
	if len(pairs) == 0 {
		t.Skip("no fixtures")
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].name < pairs[j].name })
	return pairs
}

// TestDetectionScores is the detection experiment (the counterpart of E1/E2 in
// the reference thesis): pattern detection precision, recall and F1 per
// pattern against the manual annotation, and BPMN change detection recall
// against the change cases of every reference.json. Run with -v for the
// tables that go into the book.
func TestDetectionScores(t *testing.T) {
	// The only accepted miss is the documented NFC L2 limitation.
	scoreDetection(t, experimentPairs(t, false), expectedPatterns, map[string]bool{"FN nfc on simple-erp/poc-patterns/non-free-choice-l2": true})
}

// heldOutPatterns annotates the Simple-Cuti pairs from the theory of each
// drawing (experiments/tools/build_simple_cuti_cases.py), fixed before the
// detectors were run on them.
var heldOutPatterns = map[string]string{
	"simple-cuti/skip-approve-repeat": "skip",
	"simple-cuti/redo-overlap":        "redo",
	"simple-cuti/switch-late-start":   "switch",
}

// TestDetectionHeldOutSimpleCuti is the cross-repository held-out
// counterpart of TestDetectionScores on a second Go + Next.js repository.
func TestDetectionHeldOutSimpleCuti(t *testing.T) {
	scoreDetection(t, experimentPairs(t, true), heldOutPatterns, nil)
}

func scoreDetection(t *testing.T, pairs []bpmnPair, expectedPatterns map[string]string, acceptedMisses map[string]bool) {
	t.Helper()
	for name := range expectedPatterns {
		found := false
		for _, p := range pairs {
			found = found || p.name == name
		}
		if !found {
			t.Fatalf("annotated pair %s is missing", name)
		}
	}
	type score struct{ tp, fp, fn int }
	scores := map[string]*score{}
	for _, k := range []string{"skip", "redo", "switch", "nfc"} {
		scores[k] = &score{}
	}
	var misses []string
	for _, p := range pairs {
		got := map[string]bool{}
		for _, d := range ActivePatternDetectors(&domain.ProcessContext{Before: p.before, After: p.after}) {
			if k, ok := detectorPattern[d]; ok {
				got[k] = true
			}
		}
		want := expectedPatterns[p.name]
		for k, s := range scores {
			switch {
			case got[k] && want == k:
				s.tp++
			case got[k]:
				s.fp++
				misses = append(misses, fmt.Sprintf("FP %s on %s", k, p.name))
			case want == k:
				s.fn++
				misses = append(misses, fmt.Sprintf("FN %s on %s", k, p.name))
			}
		}
	}
	ratio := func(a, b int) float64 {
		if b == 0 {
			return 1
		}
		return float64(a) / float64(b)
	}
	rows := []string{"| Pattern | TP | FP | FN | Precision | Recall | F1 |", "|---|---:|---:|---:|---:|---:|---:|"}
	for _, k := range []string{"skip", "redo", "switch", "nfc"} {
		s := scores[k]
		pr, rc := ratio(s.tp, s.tp+s.fp), ratio(s.tp, s.tp+s.fn)
		f1 := 0.0
		if pr+rc > 0 {
			f1 = 2 * pr * rc / (pr + rc)
		}
		rows = append(rows, fmt.Sprintf("| %s | %d | %d | %d | %.2f | %.2f | %.2f |", k, s.tp, s.fp, s.fn, pr, rc, f1))
	}
	t.Logf("pattern detection over %d pairs\n%s\nmisses: %v", len(pairs), strings.Join(rows, "\n"), misses)
	for _, m := range misses {
		if !acceptedMisses[m] {
			t.Errorf("unexpected detection error: %s", m)
		}
	}

	// Change detection: every change case a reference scores must be a
	// change the diff reports, and an unchanged control reports none.
	var refRows []string
	totalCases, foundCases := 0, 0
	for _, p := range pairs {
		data, err := os.ReadFile(filepath.Join(p.dir, "reference.json"))
		if err != nil {
			continue
		}
		var ref struct {
			Cases []struct {
				ChangeType string `json:"change_type"`
				ElementID  string `json:"element_id"`
			} `json:"cases"`
		}
		if err := json.Unmarshal(data, &ref); err != nil {
			t.Fatalf("%s reference: %v", p.name, err)
		}
		changes := diff.Compare(p.before, p.after)
		reported := map[string]bool{}
		for _, c := range changes {
			for _, el := range []*domain.Element{c.NewElement, c.OldElement} {
				if el != nil {
					reported[string(c.ChangeType)+"/"+el.ID] = true
				}
			}
		}
		found := 0
		for _, c := range ref.Cases {
			if reported[c.ChangeType+"/"+c.ElementID] {
				found++
			} else {
				t.Errorf("%s: reference case %s/%s not reported by the diff", p.name, c.ChangeType, c.ElementID)
			}
		}
		if len(ref.Cases) == 0 && len(changes) != 0 {
			t.Errorf("%s: unchanged control reports %d changes", p.name, len(changes))
		}
		totalCases += len(ref.Cases)
		foundCases += found
		refRows = append(refRows, fmt.Sprintf("| %s | %d | %d | %d |", p.name, len(changes), len(ref.Cases), found))
	}
	t.Logf("change detection: %d of %d reference cases reported\n| Pair | Diff changes | Reference cases | Reported |\n|---|---:|---:|---:|\n%s", foundCases, totalCases, strings.Join(refRows, "\n"))
}
