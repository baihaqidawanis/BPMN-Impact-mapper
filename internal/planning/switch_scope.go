package planning

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// switchContract describes an invisible switch found by the τ rule book (R3: a
// new flow from an XOR split inside one branch of an earlier split into
// another branch of that split). Every field comes from the BPMN graph; the
// condition patterns read the switch label with a small dictionary of common
// Indonesian and English words so a label in either language can be matched
// against plan prose.
type switchContract struct {
	Decision            string   // XOR split on the current branch that now switches
	Condition           string   // label or condition of the switch flow
	Target              string   // where the switch enters the other branch
	To                  []string // activities that run after the switch
	Before              string   // activity directly before the decision
	BeforeTyp           string   // its BPMN type
	Outcomes            []string // upper-case status tokens of the switched outcome
	UserStep            bool     // a user activity takes the decision or runs after the switch
	FailureRoute        bool     // the switch enters the failure route the process already has
	BeforeNew           bool     // the activity before the decision is new in this change
	Anchor              string   // closest activity before the decision that the before graph has
	AnchorTyp           string   // its BPMN type
	ConditionPatterns   []string
	ConditionQueryTerms []string
}

var (
	switchAbortNegationRe      = regexp.MustCompile(`(?i)\b(?:rather\s+than|instead\s+of|distinct\s+from|as\s+opposed\s+to|not\s+(?:an?\s+)?(?:HTTP\s+)?(?:error|409|conflict|failing)|without\s+(?:returning|(?:an?\s+)?(?:HTTP\s+)?(?:409|conflict|error))|does\s+not\s+return|doesn't\s+return|never\s+returns?|no\s+(?:error|409|conflict))\b`)
	switchAbortSeparateCauseRe = regexp.MustCompile(`(?i)\b(?:precondition|guard|stale\s+version|non[- ]?[a-z_]+|db\s+(?:read|query|lookup|error)|database\s+(?:read|query|error)|read\s+fail|query\s+fail|lookup\s+fail)\b`)
	switchExistingFailureCue   = regexp.MustCompile(`(?i)\b(?:preconditions?|existing\s+(?:checks?|failures?|errors?|guards?|validations?)|(?:read|query|lookup|database|db)\s+(?:fail\w*|errors?))\b`)
	switchWordTokenRe          = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_-]{2,}`)
	// switchFailureRouteCue reads a failure route on the branch a switch
	// enters, in Indonesian or English labels ("Tidak; Ditolak / gagal; tidak
	// commit", "fails, no commit"). A stored rejection ("Set PR REJECTED") is
	// an outcome of the process, not a failure.
	switchFailureRouteCue = regexp.MustCompile(`(?i)\b(?:gagal|fail(?:s|ed|ure|ing)?|errors?|tidak\s+(?:di)?commit|tanpa\s+commit|no\s+commit|not\s+committed|roll(?:s|ed)?\s*back)\b`)
	switchConditionStop   = map[string]bool{
		"ada": true, "yang": true, "semua": true, "the": true, "any": true,
		"all": true, "has": true, "have": true, "are": true, "not": true,
		"with": true, "for": true, "from": true, "when": true, "this": true,
		"that": true, "one": true, "item": true, "line": true, "lines": true,
		"dan": true, "atau": true, "dengan": true, "untuk": true, "pada": true,
	}
	// switchConditionSynonyms pairs common Indonesian and English words so an
	// Indonesian BPMN label matches English plan prose. It is a language aid
	// for general vocabulary, not a list of case conditions.
	switchConditionSynonyms = map[string][]string{
		"nonaktif":  {"nonaktif", "inactive", `not\s+active`},
		"inactive":  {"inactive", "nonaktif", `not\s+active`},
		"aktif":     {"active", "aktif"},
		"produk":    {"product", "produk"},
		"product":   {"product", "produk"},
		"barang":    {"item", "goods", "barang"},
		"kredit":    {"credit", "kredit"},
		"batas":     {"limit", "batas"},
		"melebihi":  {"exceed(?:s|ed|ing)?", "melebihi", "over"},
		"exceeded":  {"exceed(?:s|ed|ing)?", "over"},
		"exceed":    {"exceed(?:s|ed|ing)?", "over"},
		"kosong":    {"empty", "missing", "kosong"},
		"kurang":    {"insufficient", "below", "kurang"},
		"gagal":     {"fail(?:s|ed|ing)?", "gagal"},
		"stok":      {"stock", "inventory", "stok"},
		"saldo":     {"balance", "saldo"},
		"jumlah":    {"amount", "quantity", "jumlah"},
		"harga":     {"price", "harga"},
		"tanggal":   {"date", "tanggal"},
		"selesai":   {"done", "finished", "complete(?:d)?", "selesai"},
		"terlambat": {"late", "overdue", "terlambat"},
	}
)

// invisibleSwitches returns the switch τ (R3) the rule book finds.
func invisibleSwitches(pc *domain.ProcessContext) []domain.InvisibleTask {
	return invisibleTasksOf(pc, domain.InvisibleSwitch)
}

func hasInvisibleSwitch(pc *domain.ProcessContext) bool {
	return len(invisibleSwitches(pc)) > 0
}

// hasSystemSwitch reports a switch with no user activity at the decision or
// after it: the BPMN change touches no user step, so the user interface needs
// no change.
func hasSystemSwitch(pc *domain.ProcessContext) bool {
	cs := switchContracts(pc)
	if len(cs) == 0 {
		return false
	}
	for _, c := range cs {
		if c.UserStep {
			return false
		}
	}
	return true
}

// switchContracts returns one contract per switch τ, in rule-book order.
func switchContracts(pc *domain.ProcessContext) []switchContract {
	var out []switchContract
	for _, tau := range invisibleSwitches(pc) {
		out = append(out, switchContractOf(pc, tau))
	}
	return out
}

func extractSwitchContract(pc *domain.ProcessContext) switchContract {
	if cs := switchContracts(pc); len(cs) > 0 {
		return cs[0]
	}
	return switchContract{}
}

func switchContractOf(pc *domain.ProcessContext, tau domain.InvisibleTask) switchContract {
	var c switchContract
	c.Decision = displayName(tau.Source)
	f := tauFlow(pc, tau)
	c.Condition = tauCondition(f)
	c.Outcomes = extractUpperStatusTokens(tauFlowText(f))
	beforeID := ""
	for _, a := range tau.Activities {
		switch a.Role {
		case "before":
			c.Before, c.BeforeTyp, beforeID = displayName(a.ElementContext), a.Type, a.ID
			c.UserStep = c.UserStep || isUserActivity(a.Type)
		case "to":
			c.To = append(c.To, displayName(a.ElementContext))
			c.UserStep = c.UserStep || isUserActivity(a.Type)
		}
	}
	if c.Before == "" {
		// The rule book lists the activity before the decision as part of
		// the current branch ("from"); read it from the graph.
		if el := upstreamActivity(pc.After, tau.Source.ID, func(*domain.Element) bool { return true }); el != nil {
			c.Before, c.BeforeTyp, beforeID = strings.TrimSpace(el.Name), el.Type, el.ID
			c.UserStep = c.UserStep || isUserActivity(c.BeforeTyp)
		}
	}
	if isNewElement(pc, beforeID) {
		// A step drawn in this change has no code yet: the decision goes
		// with the code of the existing step before it.
		if el := existingActivityBefore(pc.After, pc.Before, tau.Source.ID); el != nil {
			c.BeforeNew = true
			c.Anchor, c.AnchorTyp = strings.TrimSpace(el.Name), el.Type
		}
	}
	if switchFailureRouteCue.MatchString(switchTargetText(pc, tau)) {
		c.FailureRoute = true
		c.Outcomes = nil
	}
	c.Target = displayName(tau.Target)
	if strings.Contains(strings.ToLower(tau.Target.Type), "gateway") {
		if len(c.To) > 0 {
			c.Target = c.To[0]
		}
	} else {
		// The switch enters an activity directly: it is the first step run.
		c.To = append([]string{c.Target}, c.To...)
		c.UserStep = c.UserStep || isUserActivity(tau.Target.Type)
	}
	if len(c.Outcomes) == 0 && len(c.To) > 0 && !c.FailureRoute {
		// Without a status on the flow, the first switched step names it.
		c.Outcomes = extractUpperStatusTokens(c.To[0])
	}
	condText := c.Condition + " " + strings.TrimSuffix(strings.TrimSpace(tau.Source.Name), "?")
	c.ConditionPatterns, c.ConditionQueryTerms = buildSwitchConditionPatterns(condText)
	if label := strings.TrimSpace(c.Condition); len([]rune(label)) >= 3 {
		// The planner line quotes the label as written, so a plan that
		// copies it is matched in any language the dictionary lacks.
		c.ConditionPatterns = append([]string{regexp.QuoteMeta(label)}, c.ConditionPatterns...)
	}
	return c
}

func buildSwitchConditionPatterns(text string) (patterns []string, queryTerms []string) {
	seenPat := map[string]bool{}
	seenQ := map[string]bool{}
	addPat := func(p string) {
		if p != "" && !seenPat[p] {
			seenPat[p] = true
			patterns = append(patterns, p)
		}
	}
	addQ := func(q string) {
		if q != "" && !seenQ[q] {
			seenQ[q] = true
			queryTerms = append(queryTerms, q)
		}
	}
	var content []string
	for _, w := range switchWordTokenRe.FindAllString(strings.ToLower(text), -1) {
		if switchConditionStop[w] {
			continue
		}
		if !containsString(content, w) {
			content = append(content, w)
		}
		if syns, ok := switchConditionSynonyms[w]; ok {
			addQ(syns[0])
		} else {
			addQ(w)
		}
	}
	alts := func(w string) string {
		if s, ok := switchConditionSynonyms[w]; ok {
			return `(?:` + strings.Join(s, "|") + `)`
		}
		return `(?:` + regexp.QuoteMeta(w) + `)`
	}
	// Adjacent content-word pairs in either order, so "ada produk nonaktif"
	// matches "inactive product" and "product is inactive".
	if len(content) >= 2 {
		for i := 0; i+1 < len(content) && i < 4; i++ {
			a, b := alts(content[i]), alts(content[i+1])
			addPat(a + `(?:\s+\w+){0,2}\s+` + b)
			addPat(b + `(?:\s+\w+){0,2}\s+` + a)
		}
	} else if len(content) == 1 {
		addPat(alts(content[0]))
	}
	return patterns, queryTerms
}

func hasSwitchAbortOnCondition(line string, c switchContract) bool {
	if len(c.ConditionPatterns) == 0 {
		return false
	}
	re := regexp.MustCompile(`(?i)\b(?:` + strings.Join(c.ConditionPatterns, "|") + `)[^.;\n]{0,140}\b(?:409|conflict|without\s+commit|before\s+any\s+state\s+change|immediately\s+return\s+(?:an?\s+)?error|returns?\s+(?:an?\s+)?error|rolls?\s+back|abort(?:s|ed)?)\b`)
	loc := re.FindStringIndex(line)
	if loc == nil {
		return false
	}
	matched := line[loc[0]:loc[1]]
	if switchAbortNegationRe.MatchString(matched) || switchAbortSeparateCauseRe.MatchString(matched) {
		return false
	}
	tail := line[loc[1]:]
	if idx := strings.IndexAny(tail, ".;\n"); idx >= 0 {
		tail = tail[:idx]
	}
	if len(tail) > 90 {
		tail = tail[:90]
	}
	return !switchAbortSeparateCauseRe.MatchString(tail)
}

// switchTargetText is the text of the branch a switch enters: the target
// element, the other flows into it, and for a join the elements those flows
// come from.
func switchTargetText(pc *domain.ProcessContext, tau domain.InvisibleTask) string {
	g := pc.After
	own := map[string]bool{}
	for _, id := range tau.FlowIDs {
		own[id] = true
	}
	join := false
	if el := g.Elements[tau.Target.ID]; el != nil {
		join = strings.Contains(strings.ToLower(el.Type), "gateway")
	}
	parts := []string{elementText(g, tau.Target.ID)}
	ids := make([]string, 0, len(g.Flows))
	for id := range g.Flows {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		f := g.Flows[id]
		if f == nil || own[id] || f.TargetRef != tau.Target.ID {
			continue
		}
		parts = append(parts, f.Name, f.Condition, f.Documentation)
		if join {
			parts = append(parts, elementText(g, f.SourceRef))
		}
	}
	return strings.Join(parts, " ")
}

// owner names the code that takes the decision: the code of the step right
// before it, or, when that step is new in this change, the code of the
// existing step before it.
func (c switchContract) owner() string {
	if c.BeforeNew {
		return newStepOwner(c.Anchor, c.AnchorTyp)
	}
	if c.Before != "" {
		return stepOwner(c.Before, c.BeforeTyp)
	}
	return "the code that takes this decision"
}

func (c switchContract) outcomeText() string {
	if len(c.Outcomes) == 0 {
		return ""
	}
	return strings.Join(c.Outcomes, " / ")
}

// switchPlannerLine states the switch route to the file planner before its
// first turn, derived from the graph alone.
func switchPlannerLine(pc *domain.ProcessContext) string {
	var lines []string
	for _, c := range switchContracts(pc) {
		lines = append(lines, c.plannerLine())
	}
	return strings.Join(lines, "\n")
}

func (c switchContract) plannerLine() string {
	cond := c.Condition
	if cond == "" {
		cond = "the new branch"
	}
	to := quoteNames(c.To)
	if to == "" {
		to = "the steps of that branch"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "SWITCH OUTCOME (from the BPMN change): at decision '%s', the new branch %q leaves the current branch and continues at '%s' on another branch of the process, so %s run there", c.Decision, cond, c.Target, to)
	if c.FailureRoute {
		b.WriteString(". That branch is the failure route the process already has: on the new branch the request fails like the existing failures, so nothing of the current branch is stored (no status, version, record or audit change) and the existing failure answer is returned. The decision is a new precondition of the current branch and runs before its first write.")
	} else {
		if o := c.outcomeText(); o != "" {
			fmt.Fprintf(&b, " and give the outcome %s", o)
		}
		b.WriteString(". A switch is a completed route: on this branch the process ends with that branch's outcome, stored the way that branch stores it, not with an error, a failed request or a rollback. Only the failures the process already had, and a failure to read the data the decision needs, stay errors.")
	}
	if c.BeforeNew {
		fmt.Fprintf(&b, " The decision follows '%s', which is new in this change and has no code yet: put both in %s.", c.Before, c.owner())
	} else if c.Before != "" {
		fmt.Fprintf(&b, " The decision is taken right after '%s', so it belongs in %s.", c.Before, c.owner())
	}
	if !c.UserStep {
		b.WriteString(" No user step takes the decision or runs after it, so the user interface needs no change.")
	}
	fmt.Fprintf(&b, " The existing route into '%s' and the other branches of '%s' behave as before.", c.Target, c.Decision)
	return b.String()
}

// switchAssessmentGuidance is the Analyst guidance for an invisible switch.
func switchAssessmentGuidance(pc *domain.ProcessContext) string {
	var out string
	for _, c := range switchContracts(pc) {
		out += c.assessmentGuidance()
	}
	return out
}

func (c switchContract) assessmentGuidance() string {
	owner := c.owner()
	to := quoteNames(c.To)
	if to == "" {
		to = "the steps of the other branch"
	}
	s := fmt.Sprintf(" Because this BPMN change adds an invisible switch (decision '%s' now continues at '%s' on another branch), mark RELEVANT %s, together with its test, when inspected source shows it; mark the implementations of %s RELEVANT only when source shows they must accept the new entry, otherwise WEAK.",
		c.Decision, c.Target, owner, to)
	if !c.UserStep {
		s += " No user step is involved, so mark client user-interface files WEAK."
	}
	return s
}

// switchReviewerInstruction asks the reviewer to check the switch route.
func switchReviewerInstruction(pc *domain.ProcessContext) string {
	var out string
	for _, c := range switchContracts(pc) {
		out += c.reviewerInstruction()
	}
	return out
}

func (c switchContract) reviewerInstruction() string {
	cond := c.Condition
	if cond == "" {
		cond = "the new branch"
	}
	outcome := "that branch's outcome"
	if o := c.outcomeText(); o != "" {
		outcome = "the outcome " + o
	}
	s := fmt.Sprintf(" In an invisible switch at decision '%s', verify that the branch %q continues at '%s' and completes %s (stored, not reported as an error or rolled back), that only the existing failures and a failure to read the decision's data abort, and that the existing route into '%s' is unchanged.",
		c.Decision, cond, c.Target, outcome, c.Target)
	if c.FailureRoute {
		s = fmt.Sprintf(" In an invisible switch at decision '%s', verify that the branch %q ends on the existing failure route '%s' like the existing failures: the check runs before the first write of the current branch, nothing is stored, and the current branch and the existing route into '%s' are otherwise unchanged.",
			c.Decision, cond, c.Target, c.Target)
	}
	if !c.UserStep {
		s += " No user step is involved: do not require user-interface changes or mark NO_ACTION client files REVISE."
	}
	return s
}

func validateSwitchScope(pc *domain.ProcessContext, p FilePlan) error {
	return validateSwitchScopeWithCaller(pc, p, false)
}

// validateSwitchScopeWithCaller keeps a system switch out of client files and
// out of domain files that no production code calls.
func validateSwitchScopeWithCaller(pc *domain.ProcessContext, p FilePlan, domainHasProdCaller bool) error {
	if p.Action == domain.ActionNoAction || !hasInvisibleSwitch(pc) {
		return nil
	}
	c := extractSwitchContract(pc)
	if hasSystemSwitch(pc) && clientSideFile(p.File, p.Module, p.Layer) {
		return fmt.Errorf("%w: %q proposes client edits for an invisible switch at decision '%s' where no user step takes the decision or runs after it; return NO_CHANGE (NO_ACTION) with empty edits on client files and implement the switch where the decision is taken", ErrAgentPlanIncomplete, p.File, c.Decision)
	}
	lowerFile := strings.ToLower(strings.ReplaceAll(p.File, "\\", "/"))
	if (p.Layer == "domain" || strings.Contains("/"+lowerFile, "/domain/")) && !domainHasProdCaller {
		return fmt.Errorf("%w: %q proposes /domain/ edits for an invisible switch with no production callers in the call graph; return NO_CHANGE (NO_ACTION) with empty edits on uncalled /domain/ files and keep the change in the production code that takes the decision", ErrAgentPlanIncomplete, p.File)
	}
	return nil
}

// validateSwitchRouting rejects a plan that turns the switched branch into an
// error, a rollback or an abort.
func validateSwitchRouting(pc *domain.ProcessContext, plan FilePlan) error {
	if plan.Action == domain.ActionNoAction || plan.Layer == "documentation" {
		return nil
	}
	for _, c := range switchContracts(pc) {
		if err := c.validateRouting(plan); err != nil {
			return err
		}
	}
	return nil
}

func (c switchContract) validateRouting(plan FilePlan) error {
	if c.FailureRoute {
		// The switched branch is the failure route: an error there is correct.
		return nil
	}
	cond := c.Condition
	if cond == "" {
		cond = "the switch condition"
	}
	checkLine := func(line string) error {
		if hasSwitchAbortOnCondition(line, c) {
			return fmt.Errorf("%w: %q treats the switched branch (%s) as an error or abort (offending text: %q); in the after BPMN this branch continues at '%s' and completes that branch's outcome — only the existing failures and a failure to read the decision's data abort", ErrAgentPlanIncomplete, plan.File, cond, compactSnippet(line, 260), c.Target)
		}
		return nil
	}
	allText := append([]string{plan.Summary, plan.TargetBehavior, plan.DesignRationale}, append(append([]string{}, plan.ProposedChanges...), append(plan.Steps, plan.AcceptanceChecks...)...)...)
	for _, line := range allText {
		if err := checkLine(line); err != nil {
			return offendingSentenceError(line, checkLine, err)
		}
	}
	return nil
}

// switchPolishIssues returns non-fatal completeness issues for the post-batch
// polish of a plan in an invisible switch.
func switchPolishIssues(pc *domain.ProcessContext, plan FilePlan) []string {
	if (plan.Action != domain.ActionModify && plan.Action != domain.ActionAdd) || plan.Layer == "documentation" {
		return nil
	}
	var issues []string
	for _, c := range switchContracts(pc) {
		issues = append(issues, c.polishIssues(plan)...)
	}
	return issues
}

func (c switchContract) polishIssues(plan FilePlan) []string {
	if c.FailureRoute {
		// The stored-outcome checks below do not apply to a failure route.
		return nil
	}
	cond := c.Condition
	if cond == "" {
		cond = "the switch condition"
	}
	outcome := c.outcomeText()
	outcomeRe := `[A-Z][A-Z0-9_]{2,}`
	if len(c.Outcomes) > 0 {
		outcomeRe = regexp.QuoteMeta(c.Outcomes[0])
	}
	if outcome == "" {
		outcome = "the outcome of '" + c.Target + "'"
	}
	joined := strings.Join(append(append(append([]string{}, plan.ProposedChanges...), plan.Steps...), plan.AcceptanceChecks...), "\n")
	fullText := strings.Join([]string{plan.Summary, plan.TargetBehavior, plan.DesignRationale, joined}, "\n")
	var issues []string

	ambiguousRollbackRe := regexp.MustCompile(`(?i)\b(?:(?:rolls?\s+back|rollback|aborts?)\s+or\s+(?:updates?|sets?|commits?|transitions?|rejects?|holds?|stores?)|(?:updates?|sets?|commits?|transitions?|stores?)\s+(?:the\s+(?:status|record|request|order)\s+)?to\s+` + outcomeRe + `\s+or\s+(?:rolls?\s+back|rollback|aborts?))\b`)
	if ambiguousRollbackRe.MatchString(fullText) {
		issues = append(issues, fmt.Sprintf("Switch outcome ambiguous (%s): remove wording such as 'rolls back or updates to %s'; when %s holds at '%s', the process always completes %s and stores it, while only the existing failures and a failure to read the decision's data roll back.", plan.File, outcome, cond, c.Decision, outcome))
	}
	contradictionRe := regexp.MustCompile(`(?i)\b(?:assert\b[^.\n]{0,120}\b(?:operation\s+fails|returns?\s+an?\s+error(?:\s+or\s+409)?|receives?\s+a?\s*409)|without\s+committing\s+the\s+(?:approval|confirmation|transition|change|update))\b`)
	if contradictionRe.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("Switch outcome contradiction (%s): remove any claim or assertion that the branch %q fails, returns an error or does not store its result; it completes %s. Test failures only in separate cases for the existing failures and for a failure to read the decision's data.", plan.File, cond, outcome))
	}
	if !switchExistingFailureCue.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("Switch failure cases missing (%s): state that the existing failures (preconditions) and a failure to read the data '%s' needs still end without storing anything, separately from the switched branch.", plan.File, c.Decision))
	}
	return issues
}
