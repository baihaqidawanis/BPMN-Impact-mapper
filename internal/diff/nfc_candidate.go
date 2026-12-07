package diff

import (
	"fmt"
	"sort"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// NonFreeChoiceCandidate marks a decision whose choice may depend on an
// earlier choice: a non-free choice (NFC). In BPMN such a dependency is drawn
// as a decision placed after the merge of an earlier decision's branches, its
// conditions then refer to what happened before the merge. The structure only
// shows where a dependency can hide, not that it exists, so a candidate is a
// note for human review and never changes the plan by itself.
type NonFreeChoiceCandidate struct {
	SplitID     string `json:"split_id"`
	SplitName   string `json:"split_name,omitempty"`
	JoinID      string `json:"join_id"`
	EarlierID   string `json:"earlier_id"`
	EarlierName string `json:"earlier_name,omitempty"`
}

// Message is the review note for the candidate.
func (c NonFreeChoiceCandidate) Message() string {
	split, earlier := nameOr(c.SplitName, c.SplitID), nameOr(c.EarlierName, c.EarlierID)
	return fmt.Sprintf("Decision '%s' follows the merge of the branches of the earlier decision '%s'. If its choice depends on which branch '%s' took (a non-free choice), that earlier choice must be kept and read at '%s'; the structure alone cannot tell, so this needs human review.", split, earlier, earlier, split)
}

// NonFreeChoiceCandidates lists the decisions touched by the change (added, or
// with a new or rerouted outgoing flow) that come right after an XOR join
// merging every branch of an earlier XOR split, with no other decision in
// between. Only the structure of the after diagram is read.
func NonFreeChoiceCandidates(oldGraph, newGraph *domain.Graph) []NonFreeChoiceCandidate {
	if oldGraph == nil || newGraph == nil {
		return nil
	}
	walk := reachWalker{graph: newGraph, excludedFlows: map[string]bool{}, excludedNodes: map[string]bool{}}
	var out []NonFreeChoiceCandidate
	for _, id := range sortedElementIDs(newGraph) {
		if !xorSplit(newGraph, id) || !touchedSplit(oldGraph, newGraph, id) {
			continue
		}
		for _, join := range walk.joinsRightBefore(id) {
			earlier, ok := walk.matchedSplit(join, id)
			if !ok {
				continue
			}
			out = append(out, NonFreeChoiceCandidate{
				SplitID: id, SplitName: newGraph.Elements[id].Name, JoinID: join,
				EarlierID: earlier, EarlierName: newGraph.Elements[earlier].Name,
			})
			break
		}
	}
	return out
}

func nameOr(name, id string) string {
	if name != "" {
		return name
	}
	return id
}

func xorSplit(g *domain.Graph, id string) bool {
	el := g.Elements[id]
	return el != nil && el.Type == "exclusiveGateway" && len(g.Outgoing[id]) >= 2
}

func xorJoin(g *domain.Graph, id string) bool {
	el := g.Elements[id]
	return el != nil && el.Type == "exclusiveGateway" && len(g.Incoming[id]) >= 2
}

func touchedSplit(oldGraph, newGraph *domain.Graph, id string) bool {
	if oldGraph.Elements[id] == nil {
		return true
	}
	for _, flowID := range newGraph.Outgoing[id] {
		flow, old := newGraph.Flows[flowID], oldGraph.Flows[flowID]
		if flow != nil && (old == nil || old.SourceRef != flow.SourceRef || old.TargetRef != flow.TargetRef) {
			return true
		}
	}
	return false
}

// joinsRightBefore walks back from a decision through activities and events
// and returns the XOR joins it meets first, nearest first. It does not pass
// another decision, so no other choice lies between a returned join and id.
func (walk reachWalker) joinsRightBefore(id string) []string {
	seen := map[string]bool{id: true}
	frontier := []string{id}
	var joins []string
	for len(frontier) > 0 {
		var next []string
		for _, cur := range frontier {
			for _, prev := range walk.next(cur, true) {
				if seen[prev] {
					continue
				}
				seen[prev] = true
				switch el := walk.graph.Elements[prev]; {
				case el == nil:
				case xorJoin(walk.graph, prev):
					joins = append(joins, prev)
				case isGateway(el.Type):
					// another decision or a parallel gateway ends the walk
				default:
					next = append(next, prev)
				}
			}
		}
		frontier = next
	}
	sort.Strings(joins)
	return joins
}

// matchedSplit finds the nearest XOR split upstream of join whose branches all
// reach join: the decision the join merges. The later decision must not lead
// back to it, so a redo loop is not read as two decisions in sequence.
func (walk reachWalker) matchedSplit(join, later string) (string, bool) {
	upstream := walk.distances(join, true)
	var splits []string
	for id := range upstream {
		if id != join && id != later && xorSplit(walk.graph, id) {
			splits = append(splits, id)
		}
	}
	sort.Slice(splits, func(i, j int) bool {
		if upstream[splits[i]] != upstream[splits[j]] {
			return upstream[splits[i]] < upstream[splits[j]]
		}
		return splits[i] < splits[j]
	})
	for _, split := range splits {
		if walk.reaches(later, split) {
			continue
		}
		all := true
		for _, branch := range walk.next(split, false) {
			if branch != join && !walk.reaches(branch, join) {
				all = false
				break
			}
		}
		if all {
			return split, true
		}
	}
	return "", false
}
