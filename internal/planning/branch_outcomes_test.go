package planning

import (
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func outcomeGraph(elements []*domain.Element, flows []*domain.Flow) *domain.Graph {
	g := &domain.Graph{Elements: map[string]*domain.Element{}, Flows: map[string]*domain.Flow{}}
	for _, e := range elements {
		g.Elements[e.ID] = e
	}
	for _, f := range flows {
		g.Flows[f.ID] = f
	}
	return g
}

func TestBranchOutcomeTableMarksSiblingPaths(t *testing.T) {
	before := outcomeGraph([]*domain.Element{
		{ID: "Decide", Type: "exclusiveGateway", Name: "Decision?"},
		{ID: "Approve", Type: "serviceTask", Name: "Set APPROVED"},
		{ID: "Reject", Type: "serviceTask", Name: "Set REJECTED"},
		{ID: "End", Type: "endEvent", Name: "Done"},
	}, []*domain.Flow{
		{ID: "fa", SourceRef: "Decide", TargetRef: "Approve", Condition: "approve"},
		{ID: "fr", SourceRef: "Decide", TargetRef: "Reject", Condition: "reject"},
		{ID: "fae", SourceRef: "Approve", TargetRef: "End"},
		{ID: "fre", SourceRef: "Reject", TargetRef: "End"},
	})
	after := outcomeGraph([]*domain.Element{
		{ID: "Decide", Type: "exclusiveGateway", Name: "Decision?"},
		{ID: "Check", Type: "serviceTask", Name: "Check products"},
		{ID: "Active", Type: "exclusiveGateway", Name: "All active?"},
		{ID: "Auto", Type: "serviceTask", Name: "Prepare automatic reason"},
		{ID: "Join", Type: "exclusiveGateway"},
		{ID: "Approve", Type: "serviceTask", Name: "Set APPROVED"},
		{ID: "Reject", Type: "serviceTask", Name: "Set REJECTED"},
		{ID: "End", Type: "endEvent", Name: "Done"},
	}, []*domain.Flow{
		{ID: "fa", SourceRef: "Decide", TargetRef: "Check", Condition: "approve"},
		{ID: "fr", SourceRef: "Decide", TargetRef: "Join", Condition: "reject"},
		{ID: "fc", SourceRef: "Check", TargetRef: "Active"},
		{ID: "fy", SourceRef: "Active", TargetRef: "Approve", Condition: "yes"},
		{ID: "fn", SourceRef: "Active", TargetRef: "Auto", Condition: "no"},
		{ID: "fj", SourceRef: "Auto", TargetRef: "Join"},
		{ID: "fjr", SourceRef: "Join", TargetRef: "Reject"},
		{ID: "fae", SourceRef: "Approve", TargetRef: "End"},
		{ID: "fre", SourceRef: "Reject", TargetRef: "End"},
	})
	rows := branchOutcomeTable(&domain.ProcessContext{Before: before, After: after}, []string{"Check"})
	text := strings.Join(rows, "\n")
	want := []string{
		`gateway "Decision?" [reject] -> "Set REJECTED" -> end "Done" => UNCHANGED`,
		`gateway "Decision?" [approve] -> "Check products" -> gateway "All active?" => CHANGED; before -> "Set APPROVED" -> end "Done"`,
		`gateway "All active?" [no] -> "Prepare automatic reason" -> "Set REJECTED" -> end "Done" => NEW`,
		`gateway "All active?" [yes] -> "Set APPROVED" -> end "Done" => NEW`,
	}
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Fatalf("missing row %q in\n%s", w, text)
		}
	}
	if strings.Contains(text, "Join") {
		t.Fatalf("unnamed joins are walked through, not printed:\n%s", text)
	}
	if got := branchOutcomeTable(nil, []string{"Check"}); got != nil {
		t.Fatalf("no process context gives no table: %v", got)
	}
}

func TestBranchOutcomeTableReportsRemovedPath(t *testing.T) {
	before := outcomeGraph([]*domain.Element{
		{ID: "G", Type: "exclusiveGateway", Name: "Route?"},
		{ID: "A", Type: "task", Name: "A"}, {ID: "B", Type: "task", Name: "B"}, {ID: "C", Type: "task", Name: "C"},
	}, []*domain.Flow{
		{ID: "f1", SourceRef: "G", TargetRef: "A", Condition: "a"},
		{ID: "f2", SourceRef: "G", TargetRef: "B", Condition: "b"},
		{ID: "f3", SourceRef: "G", TargetRef: "C", Condition: "c"},
	})
	after := outcomeGraph([]*domain.Element{
		{ID: "G", Type: "exclusiveGateway", Name: "Route?"},
		{ID: "A", Type: "task", Name: "A"}, {ID: "B", Type: "task", Name: "B"},
	}, []*domain.Flow{
		{ID: "f1", SourceRef: "G", TargetRef: "A", Condition: "a"},
		{ID: "f2", SourceRef: "G", TargetRef: "B", Condition: "b"},
	})
	text := strings.Join(branchOutcomeTable(&domain.ProcessContext{Before: before, After: after}, []string{"f3"}), "\n")
	if !strings.Contains(text, `[c] -> "C" => REMOVED`) || !strings.Contains(text, `[a] -> "A" => UNCHANGED`) {
		t.Fatalf("unexpected table:\n%s", text)
	}
}
