package planning

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// redoContract describes an invisible redo found by the τ rule book (R2: a new
// flow from an XOR split back to an activity that already leads to the split,
// so the activities in between run again). The structure comes from the
// graph; the version fields are enrichment read from the BPMN text and stay
// empty when the diagram does not mention a version.
type redoContract struct {
	Decision        string   // XOR split that now loops back
	Condition       string   // label or condition of the redo flow
	Target          string   // first repeated activity: where the loop re-enters
	TargetType      string   // its BPMN type
	Repeated        []string // activities that run again
	RepeatedSystem  []string // repeated activities performed by the system
	Statuses        []string // upper-case status tokens on the redo flow
	UserReentry     bool     // the loop re-enters a user activity
	HasVersionRetry bool     // the redo flow names a stale version
	VersionCheck    string   // repeated system activity whose text names the version check
}

var (
	// redoVersionDocCue reads a version or staleness condition in BPMN text
	// (English or Indonesian). It only enriches a redo the graph already shows.
	redoVersionDocCue = regexp.MustCompile(`(?i)\b(?:version|versi|stale|usang)\b`)
	autoResubmitCue   = regexp.MustCompile(`(?i)\b(?:automatically\s+(?:re-?submit|re-?publish|re-?confirm|re-?create|retry|re-?send|repeat|post|submit|publish|trigger\s+(?:a\s+)?(?:new\s+)?(?:submit|publish|confirm|create|request))|auto-?(?:resubmit|retry|republish|submit|post|repeat))\b`)
	falseNoVerCheckRe = regexp.MustCompile(`(?i)\b(?:backend|server|store|domain|handler|method|code|api|route)\b[^.\n]{0,70}\b(?:does\s+not|doesn't|lacks?|missing|may\s+not)\b[^.\n]{0,50}\b(?:check|validate|verify|compare)\b[^.\n]{0,40}\bversion\b`)
	newerVersionCue   = regexp.MustCompile(`(?i)\b(?:newer\s+version|higher\s+version|incremented\s+version|greater\s+version|strictly\s+(?:newer|greater|higher)|version\s*>\s*|version\s+has\s+(?:advanced|increased|incremented))`)
	vagueVerChangeCue = regexp.MustCompile(`(?i)\bversion\s+(?:has\s+)?changed\b`)
	reloadFailStopCue = regexp.MustCompile(`(?i)\b(?:reload\s+fail(?:s|ed|ing|ure)?|fail(?:ed|s|ing|ure)?\s+(?:to\s+)?(?:reload|re-?read|re-?fetch)|fetch\s+fail(?:s|ed|ing|ure)?|network\s+error|(?:read|fetch|load)\s+fail(?:s|ed|ing|ure)?)\b`)
	missingRecStopCue = regexp.MustCompile(`(?i)\b(?:missing|not\s+found|no\s+longer\s+(?:exists?|eligible|available)|absent|ineligible|deleted)\b`)
	redoFirstTryCue   = regexp.MustCompile(`(?i)\b(?:(?:first|normal|initial|regular|successful)\s+(?:valid\s+)?(?:attempt|submit\w*|request|action|try|call|save|post|publish|confirm\w*|create)|as\s+before)\b`)
	// skipRequestCue matches a step that withholds the request ("do not call
	// the API", "without sending the request").
	skipRequestCue = regexp.MustCompile(`(?i)\b(?:do\s+not|does\s+not|don't|never|without|skip|instead\s+of)\s+(?:\w+\s+){0,2}(?:call(?:ing)?|send(?:ing)?|mak(?:e|ing)|trigger(?:ing)?|hit(?:ting)?|issu(?:e|ing))\s+(?:\w+\s+){0,2}(?:api|request|post|server|endpoint)s?\b`)
	automaticCue   = regexp.MustCompile(`(?i)\bauto(?:matic(?:ally)?|-)`)
)

// invisibleRedos returns the redo τ (R2) the rule book finds.
func invisibleRedos(pc *domain.ProcessContext) []domain.InvisibleTask {
	return invisibleTasksOf(pc, domain.InvisibleRedo)
}

func hasInvisibleRedo(pc *domain.ProcessContext) bool {
	return len(invisibleRedos(pc)) > 0
}

// hasUserReentryRedo reports a redo whose loop re-enters a user activity: the
// person repeats the step, so the route back lives where that step is
// presented and nothing is repeated automatically.
func hasUserReentryRedo(pc *domain.ProcessContext) bool {
	return len(userReentryRedos(pc)) > 0
}

// redoContracts returns one contract per redo τ, in rule-book order.
func redoContracts(pc *domain.ProcessContext) []redoContract {
	var out []redoContract
	for _, tau := range invisibleRedos(pc) {
		out = append(out, redoContractOf(pc, tau))
	}
	return out
}

// userReentryRedos returns the redo contracts whose loop re-enters a user
// activity.
func userReentryRedos(pc *domain.ProcessContext) []redoContract {
	var out []redoContract
	for _, c := range redoContracts(pc) {
		if c.UserReentry {
			out = append(out, c)
		}
	}
	return out
}

func extractRedoContract(pc *domain.ProcessContext) redoContract {
	if cs := redoContracts(pc); len(cs) > 0 {
		return cs[0]
	}
	return redoContract{}
}

func redoContractOf(pc *domain.ProcessContext, tau domain.InvisibleTask) redoContract {
	var c redoContract
	c.Decision = displayName(tau.Source)
	f := tauFlow(pc, tau)
	c.Condition = tauCondition(f)
	flowText := tauFlowText(f)
	c.Statuses = extractUpperStatusTokens(flowText)
	c.HasVersionRetry = redoVersionDocCue.MatchString(flowText)
	for _, a := range tau.Activities {
		if a.Role != "repeated" {
			continue
		}
		name := displayName(a.ElementContext)
		if c.Target == "" {
			c.Target, c.TargetType = name, a.Type
		}
		c.Repeated = append(c.Repeated, name)
		if !isUserActivity(a.Type) {
			c.RepeatedSystem = append(c.RepeatedSystem, name)
			if c.HasVersionRetry && c.VersionCheck == "" && redoVersionDocCue.MatchString(elementText(pc.After, a.ID)) {
				c.VersionCheck = name
			}
		}
	}
	if c.Target == "" {
		c.Target, c.TargetType = displayName(tau.Target), tau.Target.Type
	}
	c.UserReentry = isUserActivity(c.TargetType)
	return c
}

// redoPlannerLine states the redo route to the file planner before its first
// turn, derived from the graph (and, for the version rule, from BPMN text).
func redoPlannerLine(pc *domain.ProcessContext) string {
	var lines []string
	for _, c := range redoContracts(pc) {
		lines = append(lines, c.plannerLine())
	}
	return strings.Join(lines, "\n")
}

func (c redoContract) plannerLine() string {
	cond := c.Condition
	if cond == "" {
		cond = "the new branch"
	}
	repeated := quoteNames(c.Repeated)
	if repeated == "" {
		repeated = "the steps in between"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "REDO OUTCOME (from the BPMN change): at decision '%s', the new branch %q returns to '%s', so %s run again. The redo adds no activity: the repeated steps keep their current behaviour, and the change is the route back.", c.Decision, cond, c.Target, repeated)
	if c.UserReentry {
		fmt.Fprintf(&b, " The loop re-enters the user step '%s', so the route back belongs in the code that presents that step: when '%s' takes this branch, show '%s' again with the current data and wait for the user to repeat it; nothing is repeated automatically.", c.Target, c.Decision, c.Target)
		if len(c.RepeatedSystem) > 0 {
			fmt.Fprintf(&b, " Keep the system steps it repeats (%s) as they are unless inspected source shows they cannot yet tell the client that this branch was taken.", quoteNames(c.RepeatedSystem))
		}
	} else {
		fmt.Fprintf(&b, " The loop re-enters the system step '%s', so the route back belongs in %s.", c.Target, stepOwner(c.Target, c.TargetType))
	}
	if c.HasVersionRetry {
		check := "the existing version check"
		if c.VersionCheck != "" {
			check = fmt.Sprintf("the existing version check in '%s'", c.VersionCheck)
		}
		fmt.Fprintf(&b, " The BPMN ties this branch to a stale version: send the version that was loaded, let %s decide staleness (never compare versions on the client and withhold the request), and repeat only with the refreshed data and its newer version.", check)
	}
	if len(c.Statuses) > 0 {
		fmt.Fprintf(&b, " The branch applies only while the record is still %s; if it no longer is, or the data cannot be read again, stop with an error instead of offering the step again.", strings.Join(c.Statuses, " / "))
	}
	fmt.Fprintf(&b, " The other branches of '%s', and a first attempt that passes it, behave as before.", c.Decision)
	return b.String()
}

// redoAssessmentGuidance is the Analyst guidance for an invisible redo.
func redoAssessmentGuidance(pc *domain.ProcessContext) string {
	var out string
	for _, c := range redoContracts(pc) {
		owner := stepOwner(c.Target, c.TargetType)
		if c.UserReentry {
			owner = fmt.Sprintf("the code that presents the user step '%s' and handles the answer of its server call", c.Target)
		}
		others := "the implementations of the repeated system steps"
		if len(c.RepeatedSystem) > 0 {
			others = "the implementations of " + quoteNames(c.RepeatedSystem)
		}
		out += fmt.Sprintf(" Because this BPMN change adds an invisible redo (decision '%s' now returns to '%s'), mark RELEVANT %s, together with its test, when inspected source shows it; mark %s RELEVANT only when source shows they must change to report the new branch, otherwise WEAK.",
			c.Decision, c.Target, owner, others)
	}
	return out
}

// redoReviewerInstruction asks the reviewer to check each redo route.
func redoReviewerInstruction(pc *domain.ProcessContext) string {
	var out string
	for _, c := range redoContracts(pc) {
		out += c.reviewerInstruction()
	}
	return out
}

func (c redoContract) reviewerInstruction() string {
	cond := c.Condition
	if cond == "" {
		cond = "the new branch"
	}
	s := fmt.Sprintf(" In an invisible redo at decision '%s', verify that the branch %q returns to '%s'", c.Decision, cond, c.Target)
	if c.UserReentry {
		s += " and waits for the user to repeat that step (no automatic repeat)"
	}
	s += ", that the repeated steps keep their behaviour, and that the other branches and a first attempt that passes the decision are unchanged"
	if c.HasVersionRetry {
		s += "; staleness is decided by the existing version check, not by the client"
	}
	return s + "."
}

// redoClientPlan reports a client-side code plan (not a test) in a redo that
// re-enters a user step: the plans the redo checks below apply to.
func redoClientPlan(pc *domain.ProcessContext, plan FilePlan) bool {
	return (plan.Action == domain.ActionModify || plan.Action == domain.ActionAdd) &&
		clientSideFile(plan.File, plan.Module, plan.Layer) && !testFile(plan.File, plan.Layer) &&
		hasUserReentryRedo(pc)
}

// validateRedoRouting rejects a client plan that contradicts the redo: a user
// step repeated automatically, or (when the BPMN ties the branch to a version)
// staleness decided on the client or a server version check denied although
// the diagram shows it.
func validateRedoRouting(pc *domain.ProcessContext, plan FilePlan) error {
	if !redoClientPlan(pc, plan) {
		return nil
	}
	for _, c := range userReentryRedos(pc) {
		if err := c.validateClientPlan(plan); err != nil {
			return err
		}
	}
	return nil
}

func (c redoContract) validateClientPlan(plan FilePlan) error {
	if c.HasVersionRetry && c.VersionCheck != "" {
		for _, text := range []string{plan.Summary, plan.CurrentBehavior, plan.DesignRationale} {
			if falseNoVerCheckRe.MatchString(text) {
				return fmt.Errorf("%w: %q claims the server lacks a version check (offending text: %q); the BPMN step '%s' already checks the version, so describe that check and reuse its answer on the client", ErrAgentPlanIncomplete, plan.File, compactSnippet(text, 150), c.VersionCheck)
			}
		}
	}
	for _, step := range append(append([]string{}, plan.ProposedChanges...), plan.Steps...) {
		if c.HasVersionRetry && redoVersionDocCue.MatchString(step) && skipRequestCue.MatchString(step) && !automaticCue.MatchString(step) {
			return fmt.Errorf("%w: %q decides staleness on the client and withholds the request (offending text: %q); the client only holds the version it loaded, so send the request and start the redo when the server reports the stale version", ErrAgentPlanIncomplete, plan.File, compactSnippet(step, 150))
		}
		if matchUnnegated(autoResubmitCue, step) {
			return fmt.Errorf("%w: %q repeats '%s' automatically (offending text: %q); the redo re-enters a user step, so show it again with the current data and wait for the user to repeat it", ErrAgentPlanIncomplete, plan.File, c.Target, compactSnippet(step, 150))
		}
	}
	for _, check := range plan.AcceptanceChecks {
		if matchUnnegated(autoResubmitCue, check) {
			return fmt.Errorf("%w: %q acceptance check expects an automatic repeat of '%s' (offending text: %q); require the user to repeat the step and check that no request is sent automatically", ErrAgentPlanIncomplete, plan.File, c.Target, compactSnippet(check, 150))
		}
	}
	return nil
}

// redoPolishIssues returns non-fatal completeness issues for the post-batch
// polish of a client plan in a redo that re-enters a user step.
func redoPolishIssues(pc *domain.ProcessContext, plan FilePlan) []string {
	if !redoClientPlan(pc, plan) {
		return nil
	}
	var issues []string
	for _, c := range userReentryRedos(pc) {
		issues = append(issues, c.polishIssues(plan)...)
	}
	return issues
}

func (c redoContract) polishIssues(plan FilePlan) []string {
	stepsText := strings.Join(append(append([]string{}, plan.ProposedChanges...), plan.Steps...), "\n")
	checksText := strings.Join(plan.AcceptanceChecks, "\n")
	joined := stepsText + "\n" + checksText
	cond := c.Condition
	if cond == "" {
		cond = "the new branch"
	}
	var issues []string
	if !redoFirstTryCue.MatchString(checksText) {
		issues = append(issues, fmt.Sprintf("Redo regression check missing (%s): in acceptance_checks, verify that a first attempt that passes '%s' behaves as before, and that the branch %q shows '%s' again for the user to repeat.", plan.File, c.Decision, cond, c.Target))
	}
	if !reloadFailStopCue.MatchString(joined) && !missingRecStopCue.MatchString(joined) {
		state := ""
		if len(c.Statuses) > 0 {
			state = " or no longer " + strings.Join(c.Statuses, " / ")
		}
		issues = append(issues, fmt.Sprintf("Redo stop rule missing (%s): state what happens when '%s' cannot be offered again (the data cannot be read again, the record is missing%s): recovery stops with an error and offers no repeat.", plan.File, c.Target, state))
	}
	if c.HasVersionRetry && (!newerVersionCue.MatchString(stepsText) || vagueVerChangeCue.MatchString(stepsText)) {
		issues = append(issues, fmt.Sprintf("Redo version rule incomplete (%s): repeat only with the refreshed record whose version is newer than the version that was sent (for example `refreshed.version > sentVersion`), not on a vague 'version changed'.", plan.File))
	}
	return issues
}
