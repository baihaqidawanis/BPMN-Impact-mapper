package planning

import (
	"fmt"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// skipContract describes an invisible skip found by the τ rule book (R1: a new
// flow from an XOR split straight into a join that the split's other branches
// reach through activities). Every field comes from the BPMN graph; nothing is
// read from evaluation material or tied to a domain vocabulary.
type skipContract struct {
	Decision  string   // name of the XOR split that now offers the skip
	Condition string   // label or condition of the skip flow
	Target    string   // name of the join the skip goes to
	Skipped   []string // activities that no longer run on the skip branch
	Before    string   // activity directly before the decision
	BeforeTyp string   // its BPMN type
	Outcomes  []string // upper-case status tokens on the skip flow
}

// InvisibleTaskRuleBook finds the invisible prime tasks (τ) between two
// process versions. The composition root installs the τ rule book of package
// diff (rules R1 to R4); planning holds no diff logic of its own. While it is
// nil no skip τ is reported.
var InvisibleTaskRuleBook func(before, after *domain.Graph) []domain.InvisibleTask

// invisibleSkips returns the skip τ the rule book finds between the two
// versions. It is the only Skip detector: the pattern is recognised from the
// graph, in any language the labels are written in.
func invisibleSkips(pc *domain.ProcessContext) []domain.InvisibleTask {
	if patternRulesDisabled(pc) || pc == nil || pc.Before == nil || pc.After == nil || InvisibleTaskRuleBook == nil {
		return nil
	}
	var out []domain.InvisibleTask
	for _, tau := range InvisibleTaskRuleBook(pc.Before, pc.After) {
		if tau.Kind == domain.InvisibleSkip {
			out = append(out, tau)
		}
	}
	return out
}

func hasInvisibleSkip(pc *domain.ProcessContext) bool {
	return len(invisibleSkips(pc)) > 0
}

func extractSkipContract(pc *domain.ProcessContext) skipContract {
	var c skipContract
	skips := invisibleSkips(pc)
	if len(skips) == 0 {
		return c
	}
	tau := skips[0]
	c.Decision = displayName(tau.Source)
	c.Target = displayName(tau.Target)
	for _, id := range tau.FlowIDs {
		if f := pc.After.Flows[id]; f != nil {
			c.Condition = strings.TrimSpace(firstNonBlank(f.Name, f.Condition))
			c.Outcomes = extractUpperStatusTokens(f.Name + " " + f.Condition + " " + f.Documentation)
			break
		}
	}
	for _, a := range tau.Activities {
		switch a.Role {
		case "before":
			c.Before, c.BeforeTyp = displayName(a.ElementContext), a.Type
		case "skipped":
			c.Skipped = append(c.Skipped, displayName(a.ElementContext))
		}
	}
	return c
}

// planMentionsMigration reports a plan whose steps name a schema migration, so
// the compact polish keeps the migration head facts it needs.
func planMentionsMigration(p FilePlan) bool {
	return forwardMigrationMention.MatchString(strings.Join(append(append([]string{}, p.ProposedChanges...), p.Steps...), "\n"))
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

// skipPlannerLine states the skip route to the file planner before its first
// turn, derived from the graph alone.
func skipPlannerLine(pc *domain.ProcessContext) string {
	if !hasInvisibleSkip(pc) {
		return ""
	}
	c := extractSkipContract(pc)
	cond := c.Condition
	if cond == "" {
		cond = "the new branch"
	}
	skipped := quoteNames(c.Skipped)
	if skipped == "" {
		skipped = "the steps on the other branch"
	}
	owner := ""
	if c.Before != "" {
		owner = fmt.Sprintf(" The decision is taken right after '%s', so it belongs in %s.", c.Before, stepOwner(c.Before, c.BeforeTyp))
	}
	outcome := ""
	if len(c.Outcomes) > 0 {
		outcome = fmt.Sprintf(" The BPMN gives the skip branch the outcome %s.", strings.Join(c.Outcomes, " / "))
	}
	return fmt.Sprintf("SKIP OUTCOME (from the BPMN change): at decision '%s', the new branch %q goes straight to '%s', so %s do not run on that branch, while the other branches of '%s' still run them as before.%s%s A skip is a route of the process, not a removed step: keep the skipped steps unchanged for the other branches, make none of their effects (writes, status changes, notifications) happen on the skip branch, and keep existing precondition failures on their own branches.",
		c.Decision, cond, c.Target, skipped, c.Decision, owner, outcome)
}

// skipAssessmentGuidance is the Analyst guidance for an invisible skip.
func skipAssessmentGuidance(pc *domain.ProcessContext) string {
	c := extractSkipContract(pc)
	skipped := quoteNames(c.Skipped)
	if skipped == "" {
		skipped = "the bypassed steps"
	}
	owner := "the code that takes this decision"
	if c.Before != "" {
		owner = stepOwner(c.Before, c.BeforeTyp)
	}
	return fmt.Sprintf(" Because this BPMN change adds an invisible skip (decision '%s' now goes straight to '%s' past %s), mark RELEVANT %s, together with its test, when inspected source shows it; mark the implementations of %s RELEVANT only when source shows they must react to the new route, otherwise WEAK.",
		c.Decision, c.Target, skipped, owner, skipped)
}

// skipReviewerInstruction asks the reviewer to check the skip route.
func skipReviewerInstruction(pc *domain.ProcessContext) string {
	c := extractSkipContract(pc)
	skipped := quoteNames(c.Skipped)
	if skipped == "" {
		skipped = "the bypassed steps"
	}
	return fmt.Sprintf(" In an invisible skip at decision '%s', verify that %s do not run and leave no effects on the skip branch, still run unchanged on the other branches, and that the decision is implemented where the step before it runs.", c.Decision, skipped)
}
