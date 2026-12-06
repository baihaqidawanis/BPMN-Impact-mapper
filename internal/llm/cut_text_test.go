package llm

import (
	"strings"
	"testing"
)

func TestCloseCutTextEndsAtLastSentence(t *testing.T) {
	head := strings.Repeat("The store locks the row and checks the version first. ", 10)
	cut := (head + "The audit action must be recorded as reject so that the history shows the outcome and the")[:600]
	got := closeCutText(cut)
	if !strings.HasSuffix(got, "first.") || len(got) >= len(cut) {
		t.Fatalf("cut text not closed at a sentence: %q", got[len(got)-40:])
	}
	short := "A short rationale without a full stop"
	if closeCutText(short) != short {
		t.Fatal("short text changed")
	}
	full := strings.Repeat("x", 650) + "."
	if closeCutText(full) != full {
		t.Fatal("complete long text changed")
	}
	noBoundary := strings.Repeat("word ", 130)[:600]
	if !strings.HasSuffix(closeCutText(noBoundary), "…") {
		t.Fatal("cut without a sentence boundary not marked")
	}
}

func TestTidyPlanTextDropsPromptIndexes(t *testing.T) {
	cases := map[string]string{
		"The file `store.go` (target_index 1) contains the method.":    "The file `store.go` contains the method.",
		"See the test (evidence_indices 0, 3) for the current guard.":  "See the test for the current guard.",
		"Keep the target index scope (a sentence about scope) intact.": "Keep the target index scope (a sentence about scope) intact.",
	}
	for in, want := range cases {
		if got := tidyPlanText(in); got != want {
			t.Fatalf("tidyPlanText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTidyPlanTextDropsPipelineMeta(t *testing.T) {
	cases := map[string]string{
		"Pass the reason to the submit call (currently missing based on feedback).":                                              "Pass the reason to the submit call.",
		"Return an error when the reason is empty. This aligns with the feedback rejecting signature changes.":                   "Return an error when the reason is empty.",
		"Keep the approval path. The previous draft incorrectly suggested an error; commit REJECTED instead. Audit the outcome.": "Keep the approval path. Audit the outcome.",
		"Verify the retry as defined in the `related_proposals` for the component. Reload the list on 409.":                      "Verify the retry as defined in the related proposals for the component. Reload the list on 409.",
		"The `run` function (evidence_index 0, 2) handles the POST. The target_index 0 points to the Go file.":                   "The `run` function handles the POST.",
		"Show visual feedback when the reason field is empty. Reload the draft version from store.go before retrying.":           "Show visual feedback when the reason field is empty. Reload the draft version from store.go before retrying.",
		"Based on feedback, change it.": "Based on feedback, change it.",
	}
	for in, want := range cases {
		if got := tidyPlanText(in); got != want {
			t.Errorf("tidyPlanText(%q) = %q, want %q", in, got, want)
		}
	}
}
