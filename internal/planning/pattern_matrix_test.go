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
		// Named routes draw the skip, redo or switch as a real activity: no τ,
		// so they run through the generic pipeline like any added gateway and
		// task. This includes the held-out redo (GR create) and switch (AP
		// payment) pairs.
		"poc-patterns/skip":                      {"", ""},
		"poc-patterns/redo":                      {"", ""},
		"poc-patterns/redo-pr-submit":            {"", ""},
		"poc-patterns/redo-adjustment-submit":    {"", ""},
		"poc-patterns/redo-gr-create-holdout":    {"", ""},
		"poc-patterns/switch":                    {"", ""},
		"poc-patterns/switch-ap-payment-holdout": {"", ""},
		"poc-patterns/non-free-choice":           {"", "nfc_stored_route"},
		"poc-patterns/non-free-choice-l2":        {"", ""},
		// SecondTierRejected jumps from the high-value approval path to the review's
		// rejection task: a switch. SecondTierApproved into Set PR APPROVED is also
		// labelled, although that task can be read as an implicit merge of both value
		// branches. No gateway feeds another gateway directly, so there is no stack.
		// The switch guidance follows the rule book here too.
		"poc-patterns/xor-and-stack":      {"switch", "switch_invisible_branch"},
		"poc-patterns-tau/redo-pr-submit": {"redo", "redo_invisible_loop"},
		"poc-patterns-tau/switch":         {"switch", "switch_invisible_branch"},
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

// TestPatternDetectionOnAnotherRepository repeats the detection experiment on
// the PLN Project Tracker process, whose τ variants use unusual mixed
// English/Indonesian labels (experiments/tools/build_pln_tau_variants.py).
// The rule book and the guidance it drives must follow the structure, not the
// vocabulary of the first case study.
func TestPatternDetectionOnAnotherRepository(t *testing.T) {
	root := filepath.Join("..", "..", "experiments", "pln-project-tracker")
	cases := []struct {
		dir, tau, detectors string
		line                func(*domain.ProcessContext) string
		wants               []string
	}{
		// The named skip draws "Pertahankan progres tersimpan" as an activity.
		{"daily-progress-skip", "", "", skipPlannerLine, nil},
		{"tau-skip", "skip/R1", "skip_invisible_bypass", skipPlannerLine,
			[]string{"'Content berubah?'", `"No diff, skip save"`, "'Simpan progres harian'", "system step 'Cek diff isi progres'"}},
		{"tau-skip-drawn", "skip/R4/R1", "skip_invisible_bypass", skipPlannerLine,
			[]string{"'Content berubah?'", "'Simpan progres harian'"}},
		{"tau-redo", "redo/R2", "redo_invisible_loop", redoPlannerLine,
			[]string{"'Boleh disimpan?'", "returns to 'Ubah progres harian'", "re-enters the user step", "version check in 'Periksa permintaan dan versi data'"}},
		{"tau-switch", "switch/R3", "switch_invisible_branch", switchPlannerLine,
			[]string{"'Overdue?'", "continues at 'Siapkan respons penolakan'", "'Kirim hasil perubahan'", "'Cek target date', which is new in this change", "system step 'Periksa permintaan dan versi data'", "user interface needs no change"}},
		// A stored-choice NFC across a request boundary that already existed.
		{"nfc-stored", "", "nfc_stored_route", nfcPlannerLine,
			[]string{"'Tandai jalur verifikasi FAST atau FULL'", "after 'Kirim hasil perubahan'", "'Verifikasi progres oleh atasan'", "'Jalur cocok?'", "'Baca jalur tersimpan' reads the stored value", "FAST / FULL"}},
	}
	for _, tc := range cases {
		pc := fixturePairContext(t, filepath.Join(root, tc.dir))
		var got []string
		for _, tau := range InvisibleTaskRuleBook(pc.Before, pc.After) {
			got = append(got, tau.Kind+"/"+tau.Rule)
		}
		if strings.Join(got, ",") != tc.tau {
			t.Errorf("%s: τ = %v, want %q", tc.dir, got, tc.tau)
		}
		if d := strings.Join(ActivePatternDetectors(pc), ","); d != tc.detectors {
			t.Errorf("%s: detectors = %q, want %q", tc.dir, d, tc.detectors)
		}
		line := tc.line(pc)
		if len(tc.wants) == 0 && line != "" {
			t.Errorf("%s: unexpected line %q", tc.dir, line)
		}
		for _, want := range tc.wants {
			if !strings.Contains(line, want) {
				t.Errorf("%s: line lacks %q: %s", tc.dir, want, line)
			}
		}
	}
}

func TestNonFreeChoiceCandidateBecomesAReviewNote(t *testing.T) {
	b := EvidenceBundle{Warnings: []domain.Warning{{Code: "INDEX_FALLBACK", Message: "x"}, {Code: "NFC_CANDIDATE", Message: "Decision 'B' follows the merge of 'A'."}}}
	notes := warningReviewNotes(b)
	if len(notes) != 1 || !strings.Contains(notes[0], "needs human review") || !strings.Contains(notes[0], "'B'") {
		t.Fatalf("notes = %v", notes)
	}
	if !agentIncomplete(b) {
		t.Fatal("an analysis note must keep the plan in review")
	}
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}
