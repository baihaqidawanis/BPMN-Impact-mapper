package diff

import (
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// Invisible prime task rule book (skip, redo, switch).
//
// The activity-graph reduction of Sungkono et al. turns gateways into edge
// labels and inserts an invisible task (τ) where a choice reaches a later
// point with no named activity in between. BPMN has no τ element: users draw
// a direct sequence flow, or sometimes an unnamed or "τ"/"t" task. These rules
// recognise both forms on the after diagram, for new or rerouted flows only:
//
//	R1 skip:   an XOR split reaches an XOR join that its other branches reach
//	           through named activities, so those activities are skipped.
//	R2 redo:   an XOR split returns to an activity or gateway it already came
//	           from, so the activities in between are repeated.
//	R3 switch: an XOR split inside one branch of an earlier XOR split enters
//	           another branch of that split.
//	R4:        an unnamed or "τ"/"t"/"tau" task is read as the flow from its
//	           predecessor to its successor, then classified by R1-R3.
//
// A flow into an AND or OR gateway, or one that fits no rule, is a non-prime
// stack or a plain connector and gets no label. Named-task routing (a new task
// on the path) is not invisible and gets no label either.

const invisibleRuleVersion = "prime-tau-rulebook-v1"

// InvisibleRuleVersion identifies the rule book in method metadata.
func InvisibleRuleVersion() string { return invisibleRuleVersion }

const maxInvisibleActivities = 8

// AnnotateInvisibleTasks sets Context.InvisibleTask on the changes that
// introduce an invisible prime task: the new or rerouted flow itself, an
// explicit τ task, and the change of the gateway the τ leaves from.
func AnnotateInvisibleTasks(oldGraph, newGraph *domain.Graph, changes []domain.Change) {
	taus := detectInvisible(oldGraph, newGraph)
	if len(taus) == 0 {
		return
	}
	for i := range changes {
		element := changes[i].NewElement
		if element == nil {
			continue
		}
		tau := taus[element.ID]
		if tau == nil {
			continue
		}
		if changes[i].Context == nil {
			changes[i].Context = &domain.ChangeContext{}
		}
		copied := *tau
		copied.Activities = append([]domain.InvisibleActivity(nil), tau.Activities...)
		changes[i].Context.InvisibleTask = &copied
	}
}

// DetectedInvisibleTask is one invisible prime task for display, for example
// as a Canvas overlay. TaskID is set when the τ is drawn as a task (R4).
type DetectedInvisibleTask struct {
	domain.InvisibleTask
	TaskID string `json:"task_id,omitempty"`
}

// DetectInvisibleTasks applies the same rule book as AnnotateInvisibleTasks
// and lists each invisible task once, ordered by its first flow ID.
func DetectInvisibleTasks(oldGraph, newGraph *domain.Graph) []DetectedInvisibleTask {
	taus := detectInvisible(oldGraph, newGraph)
	seen := map[*domain.InvisibleTask]int{}
	var out []DetectedInvisibleTask
	keys := make([]string, 0, len(taus))
	for key := range taus {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		tau := taus[key]
		index, ok := seen[tau]
		if !ok {
			index = len(out)
			seen[tau] = index
			copied := *tau
			copied.Activities = append([]domain.InvisibleActivity(nil), tau.Activities...)
			out = append(out, DetectedInvisibleTask{InvisibleTask: copied})
		}
		if element := newGraph.Elements[key]; element != nil && explicitTau(element) {
			out[index].TaskID = key
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].FlowIDs[0] < out[j].FlowIDs[0] })
	return out
}

func detectInvisible(oldGraph, newGraph *domain.Graph) map[string]*domain.InvisibleTask {
	if oldGraph == nil || newGraph == nil {
		return nil
	}
	taus := map[string]*domain.InvisibleTask{} // keyed by element or flow ID
	for _, flowID := range sortedFlowIDs(newGraph) {
		flow := newGraph.Flows[flowID]
		if old := oldGraph.Flows[flowID]; old != nil && old.SourceRef == flow.SourceRef && old.TargetRef == flow.TargetRef {
			continue
		}
		if explicitTau(newGraph.Elements[flow.TargetRef]) || explicitTau(newGraph.Elements[flow.SourceRef]) {
			continue // handled as R4 below
		}
		if tau := classifyInvisible(newGraph, flow.SourceRef, flow.TargetRef, flowLabel(flow), map[string]bool{flowID: true}, nil); tau != nil {
			tau.FlowIDs = []string{flowID}
			tau.Description = flowDescription(flow)
			taus[flowID] = tau
			if taus[flow.SourceRef] == nil {
				taus[flow.SourceRef] = tau
			}
		}
	}
	for _, id := range sortedElementIDs(newGraph) {
		element := newGraph.Elements[id]
		if !explicitTau(element) || oldGraph.Elements[id] != nil {
			continue
		}
		in, out := newGraph.Incoming[id], newGraph.Outgoing[id]
		if len(in) != 1 || len(out) != 1 {
			continue
		}
		inFlow, outFlow := newGraph.Flows[in[0]], newGraph.Flows[out[0]]
		if inFlow == nil || outFlow == nil {
			continue
		}
		excluded := map[string]bool{inFlow.ID: true, outFlow.ID: true}
		tau := classifyInvisible(newGraph, inFlow.SourceRef, outFlow.TargetRef, flowLabel(inFlow), excluded, map[string]bool{id: true})
		if tau == nil {
			continue
		}
		tau.Rule = "R4/" + tau.Rule
		tau.FlowIDs = []string{inFlow.ID, outFlow.ID}
		tau.Description = strings.TrimSpace(element.Documentation + " " + flowDescription(inFlow))
		taus[id], taus[inFlow.ID], taus[outFlow.ID] = tau, tau, tau
		if taus[inFlow.SourceRef] == nil {
			taus[inFlow.SourceRef] = tau
		}
	}
	return taus
}

// explicitTau reports an activity drawn as an invisible task: no name, or a
// name that is only τ, t or tau.
func explicitTau(element *domain.Element) bool {
	if element == nil || !isTask(element.Type) || element.Type == "callActivity" || element.Type == "subProcess" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(element.Name)) {
	case "", "τ", "t", "tau":
		return true
	}
	return false
}

func flowDescription(flow *domain.Flow) string {
	parts := []string{flow.Name}
	if flow.Condition != "" && flow.Condition != flow.Name {
		parts = append(parts, flow.Condition)
	}
	parts = append(parts, flow.Documentation)
	return strings.Join(nonBlank(parts), ". ")
}

// classifyInvisible applies R1-R3 to a τ from source to target. Excluded
// flows and nodes are the τ itself, so reachability never uses it.
func classifyInvisible(graph *domain.Graph, sourceID, targetID, label string, excludedFlows, excludedNodes map[string]bool) *domain.InvisibleTask {
	source, target := graph.Elements[sourceID], graph.Elements[targetID]
	if source == nil || target == nil || source.Type != "exclusiveGateway" || len(graph.Outgoing[sourceID]) < 2 {
		return nil
	}
	if isGateway(target.Type) && target.Type != "exclusiveGateway" {
		return nil // a choice straight into AND/OR is a non-prime stack
	}
	walk := reachWalker{graph: graph, excludedFlows: excludedFlows, excludedNodes: excludedNodes}
	if !walk.reachableFromStart(targetID) {
		return nil // the target only exists for this flow: a named route, not τ
	}
	tau := &domain.InvisibleTask{Source: contextOf(source), Target: contextOf(target)}
	before := walk.nearestActivity(sourceID, true)

	// R2 redo: the target already leads to the source.
	if walk.reaches(targetID, sourceID) {
		tau.Kind, tau.Rule = domain.InvisibleRedo, "R2"
		repeated := walk.namedActivities([]string{targetID}, "repeated")
		tau.Activities = append(repeated, walk.activitiesBetween(targetID, sourceID, "repeated")...)
		return withBefore(tau, before)
	}
	// R1 skip: the target is a join the source's other branches reach.
	if isGateway(target.Type) && len(graph.Incoming[targetID]) > 1 && walk.reaches(sourceID, targetID) {
		skipped := walk.skippedActivities(sourceID, targetID, label)
		if len(skipped) > 0 {
			tau.Kind, tau.Rule = domain.InvisibleSkip, "R1"
			tau.Activities = skipped
			return withBefore(tau, before)
		}
	}
	// R3 switch: source and target sit on different branches of an earlier
	// XOR split.
	if split, ok := walk.separatingSplit(sourceID, targetID); ok {
		tau.Kind, tau.Rule = domain.InvisibleSwitch, "R3"
		from := walk.branchActivities(split, sourceID, "from")
		to := walk.downstreamActivities(targetID, "to")
		tau.Activities = append(from, to...)
		return withBefore(tau, before)
	}
	return nil
}

func flowLabel(flow *domain.Flow) string {
	return strings.TrimSpace(flow.Name + " " + flow.Condition)
}

// skippedActivities lists the activities a skip τ bypasses. A choice often has
// more branches than the one the τ replaces (for example a failure branch).
// The skipped branch is the one whose condition shares the decision words of
// the τ condition ("semua selisih nol" against "ada selisih nonnol"); polarity
// words such as ya/tidak do not count. Without shared words every branch is
// listed.
func (walk reachWalker) skippedActivities(sourceID, targetID, label string) []domain.InvisibleActivity {
	tauWords := decisionWords(label)
	type branch struct {
		score      int
		activities []domain.InvisibleActivity
	}
	var branches []branch
	best := 0
	outgoing := append([]string(nil), walk.graph.Outgoing[sourceID]...)
	sort.Strings(outgoing)
	for _, flowID := range outgoing {
		flow := walk.graph.Flows[flowID]
		if flow == nil || walk.excludedFlows[flowID] {
			continue
		}
		only := reachWalker{graph: walk.graph, excludedFlows: map[string]bool{}, excludedNodes: walk.excludedNodes}
		for id := range walk.excludedFlows {
			only.excludedFlows[id] = true
		}
		for _, other := range outgoing {
			if other != flowID {
				only.excludedFlows[other] = true
			}
		}
		activities := only.activitiesBetween(sourceID, targetID, "skipped")
		if len(activities) == 0 {
			continue
		}
		score := 0
		for word := range decisionWords(flowLabel(flow)) {
			if tauWords[word] {
				score++
			}
		}
		if score > best {
			best = score
		}
		branches = append(branches, branch{score, activities})
	}
	var result []domain.InvisibleActivity
	seen := map[string]bool{}
	for _, item := range branches {
		if item.score != best {
			continue
		}
		for _, activity := range item.activities {
			if !seen[activity.ID] {
				seen[activity.ID] = true
				result = append(result, activity)
			}
		}
	}
	return result
}

var polarityWords = map[string]bool{"ya": true, "tidak": true, "yes": true, "no": true, "not": true, "dan": true, "atau": true, "and": true, "or": true, "the": true, "yang": true, "dengan": true, "di": true, "ke": true, "dari": true, "untuk": true, "if": true, "is": true}

func decisionWords(text string) map[string]bool {
	words := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		if len(word) >= 2 && !polarityWords[word] {
			words[word] = true
		}
	}
	return words
}

func withBefore(tau *domain.InvisibleTask, before *domain.Element) *domain.InvisibleTask {
	if before != nil {
		duplicate := false
		for _, activity := range tau.Activities {
			duplicate = duplicate || activity.ID == before.ID
		}
		if !duplicate {
			tau.Activities = append([]domain.InvisibleActivity{activityOf(before, "before")}, tau.Activities...)
		}
	}
	if len(tau.Activities) > maxInvisibleActivities {
		tau.Activities = tau.Activities[:maxInvisibleActivities]
	}
	return tau
}

type reachWalker struct {
	graph         *domain.Graph
	excludedFlows map[string]bool
	excludedNodes map[string]bool
}

func (walk reachWalker) next(id string, backward bool) []string {
	flowIDs := walk.graph.Outgoing[id]
	if backward {
		flowIDs = walk.graph.Incoming[id]
	}
	var result []string
	for _, flowID := range flowIDs {
		flow := walk.graph.Flows[flowID]
		if flow == nil || walk.excludedFlows[flowID] {
			continue
		}
		other := flow.TargetRef
		if backward {
			other = flow.SourceRef
		}
		if !walk.excludedNodes[other] {
			result = append(result, other)
		}
	}
	sort.Strings(result)
	return result
}

// distances returns the BFS distance from start, forward or backward.
func (walk reachWalker) distances(start string, backward bool) map[string]int {
	seen := map[string]int{start: 0}
	queue := []string{start}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, other := range walk.next(current, backward) {
			if _, ok := seen[other]; !ok {
				seen[other] = seen[current] + 1
				queue = append(queue, other)
			}
		}
	}
	return seen
}

func (walk reachWalker) reaches(from, to string) bool {
	if from == to {
		return false
	}
	_, ok := walk.distances(from, false)[to]
	return ok
}

func (walk reachWalker) reachableFromStart(id string) bool {
	for _, element := range walk.graph.Elements {
		if element.Type == "startEvent" && !walk.excludedNodes[element.ID] {
			if _, ok := walk.distances(element.ID, false)[id]; ok {
				return true
			}
		}
	}
	return false
}

// activitiesBetween lists named activities on paths from one node to another,
// nearest first.
func (walk reachWalker) activitiesBetween(from, to, role string) []domain.InvisibleActivity {
	forward, backward := walk.distances(from, false), walk.distances(to, true)
	var ids []string
	for id := range forward {
		if _, ok := backward[id]; ok && id != from && id != to {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		if forward[ids[i]] != forward[ids[j]] {
			return forward[ids[i]] < forward[ids[j]]
		}
		return ids[i] < ids[j]
	})
	return walk.namedActivities(ids, role)
}

func (walk reachWalker) namedActivities(ids []string, role string) []domain.InvisibleActivity {
	var result []domain.InvisibleActivity
	seen := map[string]bool{}
	for _, id := range ids {
		element := walk.graph.Elements[id]
		if element == nil || !isTask(element.Type) || explicitTau(element) {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(element.Name))
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, activityOf(element, role))
	}
	return result
}

// nearestActivity is the closest named activity before (or after) a node.
func (walk reachWalker) nearestActivity(id string, backward bool) *domain.Element {
	distance := walk.distances(id, backward)
	var best *domain.Element
	bestDistance := 0
	for other, d := range distance {
		element := walk.graph.Elements[other]
		if other == id || element == nil || !isTask(element.Type) || explicitTau(element) {
			continue
		}
		if best == nil || d < bestDistance || (d == bestDistance && other < best.ID) {
			best, bestDistance = element, d
		}
	}
	return best
}

// separatingSplit finds the nearest earlier XOR split with one branch that
// leads to the source but not the target, and another branch that leads to
// the target but not the source.
func (walk reachWalker) separatingSplit(sourceID, targetID string) (string, bool) {
	upstream := walk.distances(sourceID, true)
	var splits []string
	for id := range upstream {
		element := walk.graph.Elements[id]
		if id != sourceID && element != nil && element.Type == "exclusiveGateway" && len(walk.next(id, false)) > 1 {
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
		toSource, toTarget := false, false
		for _, branch := range walk.next(split, false) {
			reach := walk.distances(branch, false)
			_, hasSource := reach[sourceID]
			_, hasTarget := reach[targetID]
			if branch == sourceID {
				hasSource = true
			}
			if branch == targetID {
				hasTarget = true
			}
			if hasSource && !hasTarget {
				toSource = true
			}
			if hasTarget && !hasSource {
				toTarget = true
			}
		}
		if toSource && toTarget {
			return split, true
		}
	}
	return "", false
}

// branchActivities lists the named activities between a split and the source.
func (walk reachWalker) branchActivities(split, sourceID, role string) []domain.InvisibleActivity {
	return walk.activitiesBetween(split, sourceID, role)
}

// downstreamActivities lists the first named activities after the target.
func (walk reachWalker) downstreamActivities(targetID, role string) []domain.InvisibleActivity {
	distance := walk.distances(targetID, false)
	var ids []string
	for id, d := range distance {
		if id != targetID && d <= 3 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		if distance[ids[i]] != distance[ids[j]] {
			return distance[ids[i]] < distance[ids[j]]
		}
		return ids[i] < ids[j]
	})
	result := walk.namedActivities(ids, role)
	if len(result) > 2 {
		result = result[:2]
	}
	return result
}

func contextOf(element *domain.Element) domain.ElementContext {
	return domain.ElementContext{ID: element.ID, Name: element.Name, Type: element.Type}
}

func activityOf(element *domain.Element, role string) domain.InvisibleActivity {
	return domain.InvisibleActivity{ElementContext: contextOf(element), Role: role, CalledElement: element.CalledElement}
}

func sortedFlowIDs(graph *domain.Graph) []string {
	ids := make([]string, 0, len(graph.Flows))
	for id := range graph.Flows {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func nonBlank(values []string) []string {
	var result []string
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			result = append(result, strings.TrimSpace(value))
		}
	}
	return result
}
