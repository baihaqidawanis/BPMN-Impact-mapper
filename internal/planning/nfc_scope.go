package planning

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// nfcContract describes a stored-choice non-free choice (NFC): a new system
// step records a choice in one request, the process answers, a user starts a
// later request, and a new decision there must follow the recorded choice
// instead of choosing freely. Every field comes from the BPMN graph.
type nfcContract struct {
	Record    string   // added system step that records the earlier choice
	RecordTyp string   // its BPMN type
	Boundary  string   // send step that ends the first request
	Later     string   // user step that starts the later request
	Decision  string   // added decision that must follow the recorded choice
	Read      string   // activity right before the decision
	ReadTyp   string   // its BPMN type
	Branches  []string // labels of the decision's branches
	Values    []string // upper-case tokens naming the recorded choices (enrichment)
}

var (
	// nfcDefaultChoiceRe reads a plan that lets a record without a stored
	// choice pass by a default.
	nfcDefaultChoiceRe = regexp.MustCompile(`(?i)\b(?:missing|empty|null|legacy|absent|unknown|no)\s+(?:[\w-]+\s+){0,2}(?:route|choice|path|tier|decision|value|level)s?\b[^.;\n]{0,90}\b(?:defaults?\s+to|falls?\s+back\s+to|treated\s+as|is\s+allowed|are\s+allowed|proceeds?)\b`)
	nfcStoreCue        = regexp.MustCompile(`(?i)\b(?:stor(?:e|es|ed|ing)|persist(?:s|ed|ing)?|sav(?:e|es|ed|ing)|record(?:s|ed|ing)?|writ(?:e|es|ing)|written|lock(?:s|ed|ing)?)\b`)
	nfcReadCue         = regexp.MustCompile(`(?i)\b(?:read(?:s|ing)?|load(?:s|ed|ing)?|fetch(?:es|ed|ing)?|retriev(?:e|es|ed|ing)|look(?:s|ed|ing)?\s+up)\b[^.;\n]{0,80}\b(?:stored|recorded|saved|locked|persisted)\b`)
	nfcMissingCue      = regexp.MustCompile(`(?i)\b(?:missing|empty|null|legacy|absent|without\s+(?:a|the)\s+(?:stored|recorded|saved|locked))\b`)
)

// hasCrossRequestStoredRouteNFC reports a stored-choice NFC (detector label
// nfc_stored_route).
func hasCrossRequestStoredRouteNFC(pc *domain.ProcessContext) bool {
	_, ok := storedChoiceNFC(pc)
	return ok
}

func extractNFCContract(pc *domain.ProcessContext) nfcContract {
	c, _ := storedChoiceNFC(pc)
	return c
}

// storedChoiceNFC finds, on the after diagram, an added XOR decision D with a
// path back through a user step U, a send step B and an added system step R
// (R → B → U → D). B ends the first request and U starts the later one, so a
// choice taken at R can only reach D through stored data. B and U may already
// exist; R and D are what the change adds. A redo τ is excluded: it returns
// to an earlier step instead of carrying a choice forward.
func storedChoiceNFC(pc *domain.ProcessContext) (nfcContract, bool) {
	var c nfcContract
	if patternRulesDisabled(pc) || pc == nil || pc.Before == nil || pc.After == nil || hasInvisibleRedo(pc) {
		return c, false
	}
	g := pc.After
	rev := map[string][]string{}
	out := map[string][]*domain.Flow{}
	for _, id := range sortedFlowKeys(g) {
		f := g.Flows[id]
		if f == nil || f.SourceRef == "" || f.TargetRef == "" {
			continue
		}
		rev[f.TargetRef] = append(rev[f.TargetRef], f.SourceRef)
		out[f.SourceRef] = append(out[f.SourceRef], f)
	}
	added := func(id string) bool { return g.Elements[id] != nil && pc.Before.Elements[id] == nil }
	// upstream lists nodes before id, nearest first, that match.
	upstream := func(id string, match func(*domain.Element) bool) []*domain.Element {
		dist := map[string]int{id: 0}
		queue := []string{id}
		var found []*domain.Element
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, prev := range rev[cur] {
				if _, ok := dist[prev]; ok {
					continue
				}
				dist[prev] = dist[cur] + 1
				queue = append(queue, prev)
				if el := g.Elements[prev]; el != nil && match(el) {
					found = append(found, el)
				}
			}
		}
		sort.SliceStable(found, func(i, j int) bool {
			if dist[found[i].ID] != dist[found[j].ID] {
				return dist[found[i].ID] < dist[found[j].ID]
			}
			return found[i].ID < found[j].ID
		})
		return found
	}
	isUserStep := func(el *domain.Element) bool { return isUserActivity(el.Type) || el.Type == "receiveTask" }
	isSend := func(el *domain.Element) bool { return el.Type == "sendTask" }
	isRecord := func(el *domain.Element) bool {
		return added(el.ID) && isNamedActivity(el) && !isUserStep(el) && !isSend(el)
	}
	ids := make([]string, 0, len(g.Elements))
	for id := range g.Elements {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		d := g.Elements[id]
		if d == nil || d.Type != "exclusiveGateway" || !added(id) || len(out[id]) < 2 {
			continue
		}
		for _, u := range upstream(id, isUserStep) {
			for _, b := range upstream(u.ID, isSend) {
				records := upstream(b.ID, isRecord)
				if len(records) == 0 {
					continue
				}
				r := records[0]
				c = nfcContract{
					Record: strings.TrimSpace(r.Name), RecordTyp: r.Type, Boundary: strings.TrimSpace(b.Name),
					Later: strings.TrimSpace(u.Name), Decision: displayName(domain.ElementContext{ID: d.ID, Name: d.Name}),
				}
				c.Read, c.ReadTyp = activityBefore(g, id)
				values := extractUpperStatusTokens(r.Name + " " + r.Documentation)
				for _, f := range out[id] {
					label := tauCondition(f)
					if label != "" {
						c.Branches = append(c.Branches, label)
					}
					values = append(values, extractUpperStatusTokens(label)...)
				}
				for _, v := range values {
					if !containsString(c.Values, v) {
						c.Values = append(c.Values, v)
					}
				}
				return c, true
			}
		}
	}
	return nfcContract{}, false
}

func sortedFlowKeys(g *domain.Graph) []string {
	ids := make([]string, 0, len(g.Flows))
	for id := range g.Flows {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// nfcPlannerLine states the stored-choice outcome to the file planner before
// its first turn, derived from the graph alone.
func nfcPlannerLine(pc *domain.ProcessContext) string {
	c, ok := storedChoiceNFC(pc)
	if !ok {
		return ""
	}
	read := c.Decision
	if c.Read != "" {
		read = c.Read
	}
	var b strings.Builder
	fmt.Fprintf(&b, "STORED CHOICE OUTCOME (from the BPMN change): '%s' records a choice in the first request; after '%s' the user starts a later request with '%s', and the new decision '%s' there must follow the recorded choice (a non-free choice), not choose again.", c.Record, c.Boundary, c.Later, c.Decision)
	if len(c.Values) > 0 {
		fmt.Fprintf(&b, " The BPMN names the choices %s.", strings.Join(c.Values, " / "))
	}
	fmt.Fprintf(&b, " Store the choice with the record when '%s' runs, in the same write as the rest of that step. '%s' reads the stored value; never recompute it at '%s' from current data or settings, so a record keeps the choice it was given even when those change.", c.Record, read, c.Decision)
	fmt.Fprintf(&b, " A record without a stored choice (created before this change, or damaged) is never decided by a default: '%s' stops it without changing anything and reports it.", c.Decision)
	if len(c.Branches) > 0 {
		fmt.Fprintf(&b, " The branches of '%s' (%s) keep the existing checks of the later request.", c.Decision, quoteNames(c.Branches))
	}
	fmt.Fprintf(&b, " Read the stored choice and take '%s' in the code that loads and changes the record in the later request, inside the same transaction as its write, so the choice cannot change between the check and the write. Code in front of it that never reads the record (an HTTP handler, a pass-through service) keeps its existing checks; change it only when inspected source shows it does not hand over something the decision needs, such as the actor's role. The tests to extend are those that run that record-changing code.", c.Decision)
	return b.String()
}

// nfcAssessmentGuidance is the Analyst guidance for a stored-choice NFC.
func nfcAssessmentGuidance(pc *domain.ProcessContext) string {
	c, ok := storedChoiceNFC(pc)
	if !ok {
		return ""
	}
	readOwner := "the code that takes the decision '" + c.Decision + "'"
	if c.Read != "" {
		readOwner = stepOwner(c.Read, c.ReadTyp)
	}
	return fmt.Sprintf(" Because this BPMN change adds a non-free choice (the decision '%s' in a later request must follow the choice that '%s' records), mark RELEVANT %s and %s, together with their tests, when inspected source shows them; the stored choice is read where the later request loads and changes the record, in the same transaction, so mark code in front of it that never reads the record (an HTTP handler, a pass-through service) RELEVANT only when source shows it does not hand over something the decision needs, such as the actor's role, otherwise WEAK; mark the storage definition of the record (schema or migration) RELEVANT only when source shows it has no place for the choice; mark client files RELEVANT only when source shows the user step '%s' must send something new, otherwise WEAK.",
		c.Decision, c.Record, stepOwner(c.Record, c.RecordTyp), readOwner, c.Later)
}

// nfcReviewerInstruction asks the reviewer to check the stored choice.
func nfcReviewerInstruction(pc *domain.ProcessContext) string {
	c, ok := storedChoiceNFC(pc)
	if !ok {
		return ""
	}
	return fmt.Sprintf(" In a non-free choice, verify that '%s' stores the choice with the record, that '%s' follows the stored value instead of recomputing it, that a record without a stored choice stops without changes instead of taking a default, and that the existing checks of the later request remain.", c.Record, c.Decision)
}

func validateCrossRequestNFCScope(pc *domain.ProcessContext, p FilePlan) error {
	return validateCrossRequestNFCScopeWithCaller(pc, p, false)
}

// validateCrossRequestNFCScopeWithCaller keeps the change out of domain files
// that no production code calls.
func validateCrossRequestNFCScopeWithCaller(pc *domain.ProcessContext, p FilePlan, domainHasProdCaller bool) error {
	if p.Action == domain.ActionNoAction || !hasCrossRequestStoredRouteNFC(pc) {
		return nil
	}
	lowerFile := strings.ToLower(strings.ReplaceAll(p.File, "\\", "/"))
	if (p.Layer == "domain" || strings.Contains("/"+lowerFile, "/domain/")) && !domainHasProdCaller {
		return fmt.Errorf("%w: %q proposes /domain/ edits for a non-free choice with no production callers in the call graph; return NO_CHANGE (NO_ACTION) with empty edits on uncalled /domain/ files and keep the change in the production code that records and reads the choice", ErrAgentPlanIncomplete, p.File)
	}
	return nil
}

// validateCrossRequestNFCRouting rejects a plan that decides a record without
// a stored choice by a default.
func validateCrossRequestNFCRouting(pc *domain.ProcessContext, plan FilePlan) error {
	if plan.Action == domain.ActionNoAction || plan.Layer == "documentation" || !hasCrossRequestStoredRouteNFC(pc) {
		return nil
	}
	c := extractNFCContract(pc)
	allText := append([]string{plan.Summary, plan.TargetBehavior, plan.DesignRationale}, append(append([]string{}, plan.ProposedChanges...), append(plan.Steps, plan.AcceptanceChecks...)...)...)
	for _, line := range allText {
		if loc := nfcDefaultChoiceRe.FindStringIndex(line); loc != nil {
			return fmt.Errorf("%w: %q lets a record without a stored choice pass by a default (offending text: %q); the decision '%s' must follow the choice '%s' recorded, so a record without one stops without changes and is reported", ErrAgentPlanIncomplete, plan.File, compactSnippet(line, 200), c.Decision, c.Record)
		}
	}
	return nil
}

// crossRequestNFCPolishIssues returns non-fatal completeness issues for the
// post-batch polish of a code plan (not a test) in a stored-choice NFC.
func crossRequestNFCPolishIssues(pc *domain.ProcessContext, plan FilePlan, _ []ProposalContract) []string {
	if (plan.Action != domain.ActionModify && plan.Action != domain.ActionAdd) || plan.Layer == "documentation" ||
		testFile(plan.File, plan.Layer) || clientSideFile(plan.File, plan.Module, plan.Layer) {
		return nil
	}
	c, ok := storedChoiceNFC(pc)
	if !ok {
		return nil
	}
	joined := strings.Join(append(append(append([]string{plan.Summary, plan.TargetBehavior}, plan.ProposedChanges...), plan.Steps...), plan.AcceptanceChecks...), "\n")
	var issues []string
	if !nfcStoreCue.MatchString(joined) && !nfcReadCue.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("Non-free choice incomplete (%s): state whether this file stores the choice when '%s' runs or reads the stored choice for '%s'.", plan.File, c.Record, c.Decision))
	}
	if nfcReadCue.MatchString(joined) && !nfcMissingCue.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("Non-free choice missing-value rule absent (%s): state that a record without a stored choice stops at '%s' without changes and is reported, never decided by a default.", plan.File, c.Decision))
	}
	return issues
}

func extractUpperStatusTokens(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range upperEnumToken.FindAllStringSubmatch(text, -1) {
		tok := m[1]
		if nonStatusUpperTokens[tok] || seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func countRelevantDecisions(decisions []CandidateDecision) int {
	n := 0
	for _, d := range decisions {
		if d.Verdict == VerdictRelevant {
			n++
		}
	}
	return n
}

// isPreferredNFCBackendWithTools checks whether a backend candidate is a
// plausible runtime owner in a stored-choice NFC: a domain file production does
// not reach is not, a reached one is (import graph where it holds the file,
// call-graph evidence otherwise), and a file in
// a sibling submodule that shares no word with the process is not.
func isPreferredNFCBackendWithTools(pc *domain.ProcessContext, tools SourceTools, c Candidate) bool {
	lower := strings.ToLower(strings.ReplaceAll(c.File, "\\", "/"))
	if strings.Contains("/"+lower, "/domain/") && !reachedByProduction(tools, c) {
		return false
	}
	if m := internalSubmodulePath.FindStringSubmatch(lower); len(m) >= 2 && !sharedInfraSubmodules[m[1]] {
		processWords := collectProcessWordPrefixes(pc)
		if len(processWords) > 0 && !matchesProcessPrefix(m[1], processWords) {
			return false
		}
	}
	return true
}
