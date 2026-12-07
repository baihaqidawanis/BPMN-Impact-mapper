package diff

import (
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func nfcGraph(elements map[string]string, flows [][3]string) *domain.Graph {
	g := &domain.Graph{Elements: map[string]*domain.Element{}, Flows: map[string]*domain.Flow{}, Incoming: map[string][]string{}, Outgoing: map[string][]string{}}
	for id, spec := range elements {
		typ, name, _ := strings.Cut(spec, ":")
		g.Elements[id] = &domain.Element{ID: id, Type: typ, Name: name}
	}
	for _, f := range flows {
		g.Flows[f[0]] = &domain.Flow{ID: f[0], SourceRef: f[1], TargetRef: f[2]}
		g.Outgoing[f[1]] = append(g.Outgoing[f[1]], f[0])
		g.Incoming[f[2]] = append(g.Incoming[f[2]], f[0])
	}
	return g
}

// A classic non-free choice: the shipping decision splits into two routes,
// they merge, and a later decision (added by the change) re-separates them.
func TestNonFreeChoiceCandidateAfterAMerge(t *testing.T) {
	elements := map[string]string{
		"start": "startEvent:", "ship": "exclusiveGateway:Express?", "fast": "serviceTask:Book courier",
		"slow": "serviceTask:Book post", "join": "exclusiveGateway:", "pack": "userTask:Pack order",
		"end": "endEvent:",
	}
	flows := [][3]string{{"f1", "start", "ship"}, {"f2", "ship", "fast"}, {"f3", "ship", "slow"}, {"f4", "fast", "join"}, {"f5", "slow", "join"}, {"f6", "join", "pack"}, {"f7", "pack", "end"}}
	before := nfcGraph(elements, flows)
	elements["label"] = "exclusiveGateway:Label type?"
	elements["fastLabel"] = "serviceTask:Print express label"
	elements["slowLabel"] = "serviceTask:Print post label"
	elements["join2"] = "exclusiveGateway:"
	after := nfcGraph(elements, [][3]string{{"f1", "start", "ship"}, {"f2", "ship", "fast"}, {"f3", "ship", "slow"}, {"f4", "fast", "join"}, {"f5", "slow", "join"}, {"f6", "join", "pack"},
		{"f7", "pack", "label"}, {"f8", "label", "fastLabel"}, {"f9", "label", "slowLabel"}, {"f10", "fastLabel", "join2"}, {"f11", "slowLabel", "join2"}, {"f12", "join2", "end"}})
	got := NonFreeChoiceCandidates(before, after)
	if len(got) != 1 || got[0].SplitID != "label" || got[0].EarlierID != "ship" || got[0].JoinID != "join" {
		t.Fatalf("candidates = %+v", got)
	}
	if msg := got[0].Message(); !strings.Contains(msg, "'Label type?'") || !strings.Contains(msg, "'Express?'") || !strings.Contains(msg, "human review") {
		t.Fatalf("message = %s", msg)
	}
	// The same diagram before and after: no decision is touched, no note.
	if got := NonFreeChoiceCandidates(after, after); len(got) != 0 {
		t.Fatalf("untouched diagram gave %+v", got)
	}
}

// A decision whose branch loops back to the earlier decision is a redo, not
// two decisions in sequence.
func TestNonFreeChoiceCandidateIgnoresALoop(t *testing.T) {
	elements := map[string]string{
		"start": "startEvent:", "check": "exclusiveGateway:Valid?", "a": "serviceTask:A", "b": "serviceTask:B",
		"join": "exclusiveGateway:", "work": "userTask:Work", "end": "endEvent:",
	}
	before := nfcGraph(elements, [][3]string{{"f1", "start", "check"}, {"f2", "check", "a"}, {"f3", "check", "b"}, {"f4", "a", "join"}, {"f5", "b", "join"}, {"f6", "join", "work"}, {"f7", "work", "end"}})
	elements["again"] = "exclusiveGateway:Again?"
	after := nfcGraph(elements, [][3]string{{"f1", "start", "check"}, {"f2", "check", "a"}, {"f3", "check", "b"}, {"f4", "a", "join"}, {"f5", "b", "join"}, {"f6", "join", "work"},
		{"f7", "work", "again"}, {"f8", "again", "end"}, {"f9", "again", "check"}})
	if got := NonFreeChoiceCandidates(before, after); len(got) != 0 {
		t.Fatalf("loop read as a non-free choice: %+v", got)
	}
}
