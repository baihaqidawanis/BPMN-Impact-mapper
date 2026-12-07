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

// invisibleSkips returns the skip τ (R1) the rule book finds.
func invisibleSkips(pc *domain.ProcessContext) []domain.InvisibleTask {
	return invisibleTasksOf(pc, domain.InvisibleSkip)
}

func hasInvisibleSkip(pc *domain.ProcessContext) bool {
	return len(invisibleSkips(pc)) > 0
}

// skipContracts returns one contract per skip τ, in rule-book order.
func skipContracts(pc *domain.ProcessContext) []skipContract {
	var out []skipContract
	for _, tau := range invisibleSkips(pc) {
		out = append(out, skipContractOf(pc, tau))
	}
	return out
}

func extractSkipContract(pc *domain.ProcessContext) skipContract {
	if cs := skipContracts(pc); len(cs) > 0 {
		return cs[0]
	}
	return skipContract{}
}

func skipContractOf(pc *domain.ProcessContext, tau domain.InvisibleTask) skipContract {
	var c skipContract
	c.Decision = displayName(tau.Source)
	c.Target = displayName(tau.Target)
	f := tauFlow(pc, tau)
	c.Condition = tauCondition(f)
	c.Outcomes = extractUpperStatusTokens(tauFlowText(f))
	for _, a := range tau.Activities {
		switch a.Role {
		case "before":
			c.Before, c.BeforeTyp = displayName(a.ElementContext), a.Type
		case "skipped":
			c.Skipped = append(c.Skipped, displayName(a.ElementContext))
		}
	}
	if c.Before == "" {
		c.Before, c.BeforeTyp = activityBefore(pc.After, tau.Source.ID)
	}
	return c
}

// planMentionsMigration reports a plan whose steps name a schema migration, so
// the compact polish keeps the migration head facts it needs.
func planMentionsMigration(p FilePlan) bool {
	return forwardMigrationMention.MatchString(strings.Join(append(append([]string{}, p.ProposedChanges...), p.Steps...), "\n"))
}

// skipPlannerLine states each skip route to the file planner before its first
// turn, derived from the graph alone.
func skipPlannerLine(pc *domain.ProcessContext) string {
	var lines []string
	for _, c := range skipContracts(pc) {
		lines = append(lines, c.plannerLine())
	}
	return strings.Join(lines, "\n")
}

func (c skipContract) plannerLine() string {
	cond := c.Condition
	if cond == "" {
		cond = "the new branch"
	}
	skipped := c.skippedText("the steps on the other branch")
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

func (c skipContract) skippedText(fallback string) string {
	if s := quoteNames(c.Skipped); s != "" {
		return s
	}
	return fallback
}

// skipAssessmentGuidance is the Analyst guidance for each invisible skip.
func skipAssessmentGuidance(pc *domain.ProcessContext) string {
	var out string
	for _, c := range skipContracts(pc) {
		skipped := c.skippedText("the bypassed steps")
		owner := "the code that takes this decision"
		if c.Before != "" {
			owner = stepOwner(c.Before, c.BeforeTyp)
		}
		out += fmt.Sprintf(" Because this BPMN change adds an invisible skip (decision '%s' now goes straight to '%s' past %s), mark RELEVANT %s, together with its test, when inspected source shows it; mark the implementations of %s RELEVANT only when source shows they must react to the new route, otherwise WEAK.",
			c.Decision, c.Target, skipped, owner, skipped)
	}
	return out
}

// skipReviewerInstruction asks the reviewer to check each skip route.
func skipReviewerInstruction(pc *domain.ProcessContext) string {
	var out string
	for _, c := range skipContracts(pc) {
		out += fmt.Sprintf(" In an invisible skip at decision '%s', verify that %s do not run and leave no effects on the skip branch, still run unchanged on the other branches, and that the decision is implemented where the step before it runs.", c.Decision, c.skippedText("the bypassed steps"))
	}
	return out
}
