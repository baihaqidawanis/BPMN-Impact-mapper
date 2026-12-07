package planning

import (
	"fmt"
	"path"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// InvisibleTaskRuleBook finds the invisible prime tasks (τ) between two
// process versions. The composition root installs the τ rule book of package
// diff (rules R1 to R4); planning holds no diff logic of its own. While it is
// nil no τ is reported, so no Skip, Redo or Switch guidance is given.
var InvisibleTaskRuleBook func(before, after *domain.Graph) []domain.InvisibleTask

// invisibleTasksOf returns the τ of one kind that the rule book finds between
// the two versions. The rule book is the only Skip, Redo and Switch detector:
// each pattern is recognised from the graph, in any language the labels are
// written in.
func invisibleTasksOf(pc *domain.ProcessContext, kind string) []domain.InvisibleTask {
	if patternRulesDisabled(pc) || pc == nil || pc.Before == nil || pc.After == nil || InvisibleTaskRuleBook == nil {
		return nil
	}
	var out []domain.InvisibleTask
	for _, tau := range InvisibleTaskRuleBook(pc.Before, pc.After) {
		if tau.Kind == kind {
			out = append(out, tau)
		}
	}
	return out
}

// tauFlow is the first new or rerouted flow of a τ (for R4 the flow into the
// drawn τ task, which carries the decision label).
func tauFlow(pc *domain.ProcessContext, tau domain.InvisibleTask) *domain.Flow {
	for _, id := range tau.FlowIDs {
		if f := pc.After.Flows[id]; f != nil {
			return f
		}
	}
	return nil
}

func tauCondition(f *domain.Flow) string {
	if f == nil {
		return ""
	}
	return strings.TrimSpace(firstNonBlank(f.Name, f.Condition))
}

func tauFlowText(f *domain.Flow) string {
	if f == nil {
		return ""
	}
	return f.Name + " " + f.Condition + " " + f.Documentation
}

// elementText is the name and documentation of a graph element.
func elementText(g *domain.Graph, id string) string {
	if g == nil {
		return ""
	}
	if el := g.Elements[id]; el != nil {
		return el.Name + " " + el.Documentation
	}
	return ""
}

// activityBefore is the closest named activity upstream of a node in g (ties
// broken by ID), with its BPMN type.
func activityBefore(g *domain.Graph, id string) (string, string) {
	if g == nil {
		return "", ""
	}
	rev := map[string][]string{}
	for _, f := range g.Flows {
		if f != nil {
			rev[f.TargetRef] = append(rev[f.TargetRef], f.SourceRef)
		}
	}
	seen := map[string]bool{id: true}
	frontier := []string{id}
	for len(frontier) > 0 {
		var next []string
		var best *domain.Element
		for _, cur := range frontier {
			for _, src := range rev[cur] {
				if seen[src] {
					continue
				}
				seen[src] = true
				el := g.Elements[src]
				if el != nil && isNamedActivity(el) {
					if best == nil || el.ID < best.ID {
						best = el
					}
					continue
				}
				next = append(next, src)
			}
		}
		if best != nil {
			return strings.TrimSpace(best.Name), best.Type
		}
		frontier = next
	}
	return "", ""
}

func isNamedActivity(el *domain.Element) bool {
	t := el.Type
	isActivity := t == "task" || strings.HasSuffix(t, "Task") || t == "callActivity" || t == "subProcess"
	switch strings.ToLower(strings.TrimSpace(el.Name)) {
	case "", "τ", "t", "tau":
		return false
	}
	return isActivity
}

// isUserActivity reports a BPMN activity performed by a person.
func isUserActivity(typ string) bool {
	return typ == "userTask" || typ == "manualTask"
}

func displayName(e domain.ElementContext) string {
	if strings.TrimSpace(e.Name) != "" {
		return strings.TrimSpace(e.Name)
	}
	return e.ID
}

func firstNonBlank(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func quoteNames(names []string) string {
	q := make([]string, 0, len(names))
	for _, n := range names {
		q = append(q, fmt.Sprintf("'%s'", n))
	}
	return strings.Join(q, ", ")
}

// stepOwner names the code that implements a BPMN activity, from its type only.
func stepOwner(name, typ string) string {
	switch typ {
	case "serviceTask", "scriptTask", "businessRuleTask", "sendTask", "receiveTask":
		return fmt.Sprintf("the backend code that performs the system step '%s'", name)
	case "userTask", "manualTask":
		return fmt.Sprintf("the code that completes the user step '%s' (and the server call that stores its result)", name)
	case "callActivity", "subProcess":
		return fmt.Sprintf("the code that completes the subprocess '%s'", name)
	}
	return fmt.Sprintf("the code that performs '%s'", name)
}

// clientSideFile reports a file that runs in the user's client. The repository
// index places files in a layer from their path and content (a script that
// imports a UI framework is frontend, one that serves HTTP is transport); a
// UI markup format (TSX, JSX, Vue, Svelte) is client code by definition. A
// plain script (.ts, .js) is not client code by its extension alone: in Node
// repositories the same extensions hold the server.
func clientSideFile(file, module, layer string) bool {
	lower := strings.ToLower(strings.ReplaceAll(file, "\\", "/"))
	if layer == "frontend" || module == "frontend" || strings.HasPrefix(lower, "frontend/") {
		return true
	}
	switch path.Ext(lower) {
	case ".tsx", ".jsx", ".vue", ".svelte":
		return true
	}
	return false
}

// testFile reports a test or spec file.
func testFile(file, layer string) bool {
	lower := strings.ToLower(strings.ReplaceAll(file, "\\", "/"))
	base := path.Base(lower)
	return layer == "test" || strings.Contains(base, ".spec.") || strings.Contains(base, ".test.") ||
		strings.HasSuffix(base, "_test.go") || strings.Contains("/"+lower, "/test/") || strings.Contains("/"+lower, "/tests/")
}
