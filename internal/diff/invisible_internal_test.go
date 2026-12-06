package diff

import (
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func testGraph(elements map[string]string, flows [][3]string) *domain.Graph {
	graph := &domain.Graph{Elements: map[string]*domain.Element{}, Flows: map[string]*domain.Flow{}, Incoming: map[string][]string{}, Outgoing: map[string][]string{}}
	for id, kind := range elements {
		graph.Elements[id] = &domain.Element{ID: id, Name: id, Type: kind}
	}
	for _, flow := range flows {
		graph.Flows[flow[0]] = &domain.Flow{ID: flow[0], SourceRef: flow[1], TargetRef: flow[2]}
		graph.Outgoing[flow[1]] = append(graph.Outgoing[flow[1]], flow[0])
		graph.Incoming[flow[2]] = append(graph.Incoming[flow[2]], flow[0])
	}
	return graph
}

// A choice straight into a parallel block is a non-prime XOR-AND stack, the
// other thesis' scope: the prime rule book must not call it a skip.
func TestInvisibleRuleBookIgnoresNonPrimeStack(t *testing.T) {
	elements := map[string]string{"s": "startEvent", "x": "exclusiveGateway", "a": "task", "p": "parallelGateway", "b": "task", "c": "task", "q": "parallelGateway", "j": "exclusiveGateway", "e": "endEvent"}
	flows := [][3]string{{"f0", "s", "x"}, {"f1", "x", "a"}, {"f2", "a", "j"}, {"f3", "x", "p"}, {"f4", "p", "b"}, {"f5", "p", "c"}, {"f6", "b", "q"}, {"f7", "c", "q"}, {"f8", "q", "j"}, {"f9", "j", "e"}}
	graph := testGraph(elements, flows)
	if tau := classifyInvisible(graph, "x", "p", "", map[string]bool{"f3": true}, nil); tau != nil {
		t.Fatalf("XOR->AND labelled %s", tau.Kind)
	}
}

// A plain skip: the new flow x->j bypasses task a.
func TestInvisibleRuleBookPlainSkip(t *testing.T) {
	elements := map[string]string{"s": "startEvent", "x": "exclusiveGateway", "a": "task", "j": "exclusiveGateway", "e": "endEvent"}
	flows := [][3]string{{"f0", "s", "x"}, {"f1", "x", "a"}, {"f2", "a", "j"}, {"tau", "x", "j"}, {"f9", "j", "e"}}
	graph := testGraph(elements, flows)
	tau := classifyInvisible(graph, "x", "j", "", map[string]bool{"tau": true}, nil)
	if tau == nil || tau.Kind != domain.InvisibleSkip || len(tau.Activities) == 0 || tau.Activities[len(tau.Activities)-1].Name != "a" {
		t.Fatalf("plain skip: %+v", tau)
	}
}

func labelled(graph *domain.Graph, labels map[string]string) *domain.Graph {
	for id, label := range labels {
		graph.Flows[id].Name = label
	}
	return graph
}

// The skipped activities come from the branch that contrasts with the τ
// condition, not from a failure branch of the same choice.
func TestInvisibleRuleBookSkipIgnoresFailureBranch(t *testing.T) {
	elements := map[string]string{"s": "startEvent", "x": "exclusiveGateway", "review": "task", "prepare": "task", "j": "exclusiveGateway", "e": "endEvent"}
	flows := [][3]string{{"f0", "s", "x"}, {"ok", "x", "review"}, {"f2", "review", "j"}, {"fail", "x", "prepare"}, {"f4", "prepare", "j"}, {"tau", "x", "j"}, {"f9", "j", "e"}}
	graph := labelled(testGraph(elements, flows), map[string]string{"ok": "Ya; ada selisih nonnol", "fail": "Tidak; submit gagal", "tau": "Ya; semua selisih nol"})
	tau := classifyInvisible(graph, "x", "j", "Ya; semua selisih nol", map[string]bool{"tau": true}, nil)
	if tau == nil || tau.Kind != domain.InvisibleSkip {
		t.Fatalf("skip: %+v", tau)
	}
	for _, activity := range tau.Activities {
		if activity.Name == "prepare" {
			t.Fatalf("failure branch listed as skipped: %+v", tau.Activities)
		}
	}
}

// Outer XOR split o with branches A (inner XOR x, task a1) and B (task b1, b2)
// joining at j.
func switchGraph(extra [3]string) *domain.Graph {
	elements := map[string]string{"s": "startEvent", "o": "exclusiveGateway", "pre": "task", "x": "exclusiveGateway", "a1": "task", "b1": "task", "b2": "task", "j": "exclusiveGateway", "after": "task", "e": "endEvent"}
	flows := [][3]string{{"f0", "s", "o"}, {"fa", "o", "pre"}, {"f1", "pre", "x"}, {"f2", "x", "a1"}, {"f3", "a1", "j"}, {"fb", "o", "b1"}, {"f4", "b1", "b2"}, {"f5", "b2", "j"}, {"f6", "j", "after"}, {"f7", "after", "e"}, extra}
	return testGraph(elements, flows)
}

func TestInvisibleRuleBookSwitchBoundaries(t *testing.T) {
	cases := []struct {
		name  string
		extra [3]string
		want  string
	}{
		{"inner choice into the other branch is a switch", [3]string{"tau", "x", "b2"}, domain.InvisibleSwitch},
		{"inner choice back to its own branch is a redo", [3]string{"tau", "x", "pre"}, domain.InvisibleRedo},
		{"inner choice past the outer join is a skip", [3]string{"tau", "x", "j"}, domain.InvisibleSkip},
		{"outer choice into its own branch is no τ", [3]string{"tau", "o", "b2"}, ""},
		{"choice into an activity after the join is no τ", [3]string{"tau", "x", "after"}, ""},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			graph := switchGraph(item.extra)
			tau := classifyInvisible(graph, item.extra[1], item.extra[2], "", map[string]bool{"tau": true}, nil)
			got := ""
			if tau != nil {
				got = tau.Kind
			}
			if got != item.want {
				t.Fatalf("got %q, want %q (%+v)", got, item.want, tau)
			}
		})
	}
}

// A choice whose branches are parallel (AND split) is not a switch.
func TestInvisibleRuleBookSwitchNeedsExclusiveOuterSplit(t *testing.T) {
	graph := switchGraph([3]string{"tau", "x", "b2"})
	graph.Elements["o"].Type = "parallelGateway"
	if tau := classifyInvisible(graph, "x", "b2", "", map[string]bool{"tau": true}, nil); tau != nil && tau.Kind == domain.InvisibleSwitch {
		t.Fatalf("switch across an AND split: %+v", tau)
	}
}
