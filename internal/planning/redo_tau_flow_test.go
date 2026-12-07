package planning

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func tauProcessContext(t *testing.T, dir string) *domain.ProcessContext {
	t.Helper()
	root := filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns-tau", dir)
	read := func(name string) *domain.Graph {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Skipf("tau fixture unavailable: %v", err)
		}
		graph, err := bpmn.Parse(data, bpmn.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		return graph
	}
	return &domain.ProcessContext{Before: read("before.bpmn"), After: read("after.bpmn")}
}

// An invisible redo is drawn as a bare flow back to the existing userTask;
// the client retry detector must fire on it as it does for a named retry task.
func TestClientRetryLoopDetectsInvisibleRedoFlow(t *testing.T) {
	pc := tauProcessContext(t, "redo-pr-submit")
	if !hasClientOnlyRetryLoop(pc) {
		t.Fatal("invisible redo flow RetryStalePR not detected as client retry loop")
	}
	c := extractRedoContract(pc)
	if !c.HasVersionRetry || c.RetryAction != "submit" || !containsString(c.PreStatuses, "DRAFT") {
		t.Fatalf("redo contract = %+v", c)
	}
	backend := FilePlan{File: "backend/internal/purchasing/adapter/postgres/store.go", Layer: "adapter", Action: domain.ActionModify}
	if err := validateClientRetryLoopScope(pc, Candidate{}, backend); err == nil {
		t.Fatal("backend edit accepted in a client-only invisible redo loop")
	}
	pc.DisablePatternRules = true
	if hasClientOnlyRetryLoop(pc) {
		t.Fatal("ablation must switch the detector off")
	}
}

// The file planner gets the retry-loop outcome on its first turn, derived from
// the BPMN change; other patterns and an unchanged process give no line.
func TestClientRetryPlannerLineForInvisibleRedo(t *testing.T) {
	line := clientRetryPlannerLine(tauProcessContext(t, "redo-pr-submit"))
	for _, want := range []string{"REDO OUTCOME", "'submit'", "HTTP 409", "same record by its ID", "still DRAFT", "strictly greater", "HTTP 403", "reload fails", "MODIFY"} {
		if !strings.Contains(line, want) {
			t.Fatalf("line lacks %q: %s", want, line)
		}
	}
	if matchUnnegated(autoResubmitCue, line) {
		t.Fatalf("line reads as automatic resubmission: %s", line)
	}
	for _, dir := range []string{"switch", "skip-l2"} {
		if got := clientRetryPlannerLine(tauProcessContext(t, dir)); got != "" {
			t.Fatalf("%s: unexpected redo line %q", dir, got)
		}
	}
	if clientRetryPlannerLine(nil) != "" {
		t.Fatal("nil context must give no line")
	}
	for _, dir := range []string{"non-free-choice", "non-free-choice-l2", "skip", "switch", "switch-ap-payment-holdout", "xor-and-stack"} {
		if got := clientRetryPlannerLine(namedPatternContext(t, dir)); got != "" {
			t.Fatalf("%s: unexpected redo line %q", dir, got)
		}
	}
	if got := clientRetryPlannerLine(namedPatternContext(t, "redo-gr-create-holdout")); !strings.Contains(got, "REDO OUTCOME") {
		t.Fatalf("held-out redo gives no line: %q", got)
	}
}

func namedPatternContext(t *testing.T, dir string) *domain.ProcessContext {
	t.Helper()
	root := filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns", dir)
	read := func(name string) *domain.Graph {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Skipf("pattern fixture unavailable: %v", err)
		}
		graph, err := bpmn.Parse(data, bpmn.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		return graph
	}
	return &domain.ProcessContext{Before: read("before.bpmn"), After: read("after.bpmn")}
}

// Switch and skip invisible tasks target gateways, not a userTask, so the
// redo detector stays silent on them.
func TestClientRetryLoopIgnoresOtherInvisibleTasks(t *testing.T) {
	for _, dir := range []string{"switch", "skip-l2"} {
		if hasClientOnlyRetryLoop(tauProcessContext(t, dir)) {
			t.Fatalf("%s: redo detector fired", dir)
		}
	}
}

// A new flow back to a userTask that writes server state is not a client retry.
func TestClientRetryLoopFlowRejectsServerWriteCue(t *testing.T) {
	pc := tauProcessContext(t, "redo-pr-submit")
	flow := *pc.After.Flows["RetryStalePR"]
	flow.Documentation = "Simpan draft baru lalu commit sebelum Staff mengirim ulang."
	flow.Name, flow.Condition = "Versi usang", "versi usang"
	pc.After.Flows["RetryStalePR"] = &flow
	if hasClientOnlyRetryLoop(pc) {
		t.Fatal("server-write flow treated as client retry")
	}
}

// Fast mode gives the Analyst one turn; the redo guidance must be available
// up front, not only in the inspecting strategies' reassessment.
func TestPatternAssessmentGuidanceForInvisibleRedo(t *testing.T) {
	guidance := patternAssessmentGuidance(tauProcessContext(t, "redo-pr-submit"))
	if !strings.Contains(guidance, "frontend UI component RELEVANT") {
		t.Fatalf("guidance = %q", guidance)
	}
	if got := patternAssessmentGuidance(&domain.ProcessContext{}); got != "" {
		t.Fatalf("empty context guidance = %q", got)
	}
}

func TestPatternAssessmentGuidanceForEachTauPattern(t *testing.T) {
	for dir, want := range map[string]string{
		"skip-l2":        "invisible skip (decision 'Adjustment SUBMITTED?'",
		"switch":         "server-lane cross-branch switch",
		"redo-pr-submit": "frontend UI component RELEVANT",
	} {
		if guidance := patternAssessmentGuidance(tauProcessContext(t, dir)); !strings.Contains(guidance, want) {
			t.Fatalf("%s guidance = %q", dir, guidance)
		}
	}
	pc := tauProcessContext(t, "skip-l2")
	pc.DisablePatternRules = true
	if got := patternAssessmentGuidance(pc); got != "" {
		t.Fatalf("ablation must silence pattern guidance, got %q", got)
	}
}
