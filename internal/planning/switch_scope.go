package planning

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

type switchContract struct {
	PrimaryAction       string
	AltAction           string
	PreStatus           string
	PrimaryStatus       string
	AltStatus           string
	ConditionLabel      string
	ConditionPatterns   []string
	ConditionQueryTerms []string
	HasAutoReason       bool
	HasManualReason     bool
	HasDeactivateCheck  bool
	HasAudit            bool
	HasSelfReviewBypass bool
}

var (
	switchAbortNegationRe      = regexp.MustCompile(`(?i)\b(?:rather\s+than|instead\s+of|distinct\s+from|as\s+opposed\s+to|not\s+(?:an?\s+)?(?:HTTP\s+)?(?:error|409|conflict|failing)|without\s+(?:returning|(?:an?\s+)?(?:HTTP\s+)?(?:409|conflict|error))|does\s+not\s+return|doesn't\s+return|never\s+returns?|no\s+(?:error|409|conflict))\b`)
	switchAbortSeparateCauseRe = regexp.MustCompile(`(?i)\b(?:precondition|guard|stale\s+version|self[- ]review|non[- ]?[a-z_]+|db\s+(?:read|query|lookup|error)|database\s+(?:read|query|error)|read\s+fail|query\s+fail|lookup\s+fail)\b`)
	switchCrossGoEditRe        = regexp.MustCompile(`(?i)\b(?:in|modify|implement\b[^.;\n]{0,40}\bin)\s+` + "`" + `?([a-z0-9_./-]+\.go)` + "`" + `?`)
	switchWrong409AuthRe       = regexp.MustCompile(`(?i)\b(?:lacks?\s+(?:approval|review)\s+rights|wrong\s+role|unauthorized\s+role|!domain\.Can\w+)[^.;\n]{0,80}\b409\b`)
	switchAutoReasonCue        = regexp.MustCompile(`(?i)\b(?:automatic\s+(?:rejection\s+|hold\s+|switch\s+)?reason|alasan\s+otomatis|auto[- ]?(?:reject|hold|switch|reason))\b`)
	switchReadFailNoComCue     = regexp.MustCompile(`(?i)\b(?:read(?:ing)?\s+fail|query\s+fail|database\s+error|db\s+error|lookup\s+fail|pembacaan\s+gagal)[^.;\n]{0,80}\b(?:without\s+commit|no\s+commit|rollback|tanpa\s+commit|fail|error)\b`)
	switchPrecondGuardCue      = regexp.MustCompile(`(?i)\b(?:maker[- ]checker|self[- ]review|stale\s+version|409|conflict|precondition)\b`)
	switchCreateInactiveRe     = regexp.MustCompile(`(?i)\bcreat(?:e|es|ing)\s+(?:a\s+)?(?:new\s+)?(?:\w+\s+){0,2}(?:request|order|document|record|pr)\s+(?:with|containing)\s+(?:one|an?|at\s+least\s+one)\s+inactive\b`)
	switchDeactivateSeqCue     = regexp.MustCompile(`(?i)\b(?:deactivat(?:e|es|ed|ing)|mark(?:s|ed|ing)?\s+(?:one\s+|a\s+)?\w+\s+inactive|set(?:s|ting)?\s+` + "`" + `?active` + "`" + `?\s*(?:=|to)\s*false|nonaktifkan)\b`)
	switchDirectStoreHTTPRe    = regexp.MustCompile(`(?i)\b(?:Transition\w*[^.;\n]{0,120}\breturns?\s+(?:an?\s+)?(?:HTTP\s+)?(?:200|409)\b|returns?\s+HTTP\s+(?:200|409)\b[^.;\n]{0,80}\b(?:Transition\w*|store))`)

	switchReasonDocCue     = regexp.MustCompile(`(?i)\b(?:reason|alasan)\b`)
	switchInactiveDocCue   = regexp.MustCompile(`(?i)\b(?:inactive|nonaktif|deactivat|not\s+active)\b`)
	switchAuditDocCue      = regexp.MustCompile(`(?i)\baudit\b`)
	switchSelfReviewDocCue = regexp.MustCompile(`(?i)\b(?:self[- ]review|maker[- ]checker|bukan\s+creator)\b`)
	switchWordTokenRe      = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_-]{2,}`)
	switchConditionStop    = map[string]bool{
		"ada": true, "yang": true, "semua": true, "the": true, "any": true,
		"all": true, "has": true, "have": true, "are": true, "not": true,
		"with": true, "for": true, "from": true, "when": true, "this": true,
		"that": true, "one": true, "item": true, "line": true, "lines": true,
	}
	// Generic bilingual condition stem equivalents (Indonesian <-> English) so
	// Indonesian BPMN condition labels match English planner prose cleanly.
	switchConditionSynonyms = map[string][]string{
		"nonaktif": {"nonaktif", "inactive", `not\s+active`},
		"inactive": {"inactive", "nonaktif", `not\s+active`},
		"aktif":    {"active", "aktif"},
		"produk":   {"product", "produk"},
		"product":  {"product", "produk"},
		"kredit":   {"credit", "kredit"},
		"batas":    {"limit", "batas"},
		"melebihi": {"exceed(?:s|ed|ing)?", "melebihi", "over"},
		"exceeded": {"exceed(?:s|ed|ing)?", "over"},
		"exceed":   {"exceed(?:s|ed|ing)?", "over"},
		"kosong":   {"empty", "missing", "kosong"},
		"kurang":   {"insufficient", "below", "kurang"},
		"gagal":    {"fail(?:s|ed|ing)?", "gagal"},
		"stok":     {"stock", "inventory", "stok"},
		"saldo":    {"balance", "saldo"},
	}
)

func extractSwitchContract(pc *domain.ProcessContext) switchContract {
	var c switchContract
	if pc == nil || pc.Before == nil || pc.After == nil {
		return c
	}
	adj := map[string][]*domain.Flow{}
	rev := map[string][]*domain.Flow{}
	flowIDs := make([]string, 0, len(pc.After.Flows))
	for id := range pc.After.Flows {
		flowIDs = append(flowIDs, id)
	}
	sort.Strings(flowIDs)
	for _, id := range flowIDs {
		f := pc.After.Flows[id]
		if f == nil || f.SourceRef == "" || f.TargetRef == "" {
			continue
		}
		adj[f.SourceRef] = append(adj[f.SourceRef], f)
		rev[f.TargetRef] = append(rev[f.TargetRef], f)
	}
	isAdded := func(id string) bool {
		return pc.After.Elements[id] != nil && pc.Before.Elements[id] == nil
	}
	reaches := func(start, target string) bool {
		seen := map[string]bool{start: true}
		q := []string{start}
		for len(q) > 0 {
			cur := q[0]
			q = q[1:]
			for _, f := range adj[cur] {
				if f.TargetRef == target {
					return true
				}
				if !seen[f.TargetRef] {
					seen[f.TargetRef] = true
					q = append(q, f.TargetRef)
				}
			}
		}
		return false
	}

	// Find the converging join gateway merging an added branch into an existing serviceTask.
	var joinID, negTaskID string
	gwIDs := make([]string, 0)
	for id, el := range pc.After.Elements {
		if el != nil && el.Type == "exclusiveGateway" {
			gwIDs = append(gwIDs, id)
		}
	}
	sort.Strings(gwIDs)
	for _, gwID := range gwIDs {
		inFlows := rev[gwID]
		if len(inFlows) < 2 {
			continue
		}
		hasAddedIn := false
		for _, f := range inFlows {
			if isAdded(f.SourceRef) {
				hasAddedIn = true
				break
			}
		}
		if !hasAddedIn {
			continue
		}
		for _, f := range adj[gwID] {
			if target := pc.After.Elements[f.TargetRef]; target != nil && target.Type == "serviceTask" && !isAdded(f.TargetRef) {
				joinID = gwID
				negTaskID = f.TargetRef
				break
			}
		}
		if joinID != "" {
			break
		}
	}
	if joinID == "" {
		return c
	}

	// Extract AltStatus & manual-reason/audit hints from the existing target serviceTask.
	if neg := pc.After.Elements[negTaskID]; neg != nil {
		txt := neg.Name + " " + neg.Documentation
		if toks := extractUpperStatusTokens(txt); len(toks) > 0 {
			c.AltStatus = toks[0]
		}
		if switchReasonDocCue.MatchString(txt) {
			c.HasManualReason = true
		}
		if switchAuditDocCue.MatchString(txt) {
			c.HasAudit = true
		}
	}

	// Find the added diverging exclusiveGateway that has a branch reaching joinID
	// and another branch reaching an existing positive serviceTask.
	var addedDivID string
	var switchFlow *domain.Flow
	for _, id := range gwIDs {
		if !isAdded(id) || len(adj[id]) < 2 {
			continue
		}
		var toJoin, toPos *domain.Flow
		for _, f := range adj[id] {
			if f.TargetRef == joinID || reaches(f.TargetRef, joinID) {
				toJoin = f
			} else {
				toPos = f
			}
		}
		if toJoin != nil && toPos != nil {
			addedDivID = id
			switchFlow = toJoin
			if pos := pc.After.Elements[toPos.TargetRef]; pos != nil && pos.Type == "serviceTask" && !isAdded(pos.ID) {
				if toks := extractUpperStatusTokens(pos.Name + " " + pos.Documentation); len(toks) > 0 {
					c.PrimaryStatus = toks[0]
				}
			}
			break
		}
	}

	// Extract condition label, patterns, query terms, auto-reason, and deactivate cues.
	var condTexts []string
	if switchFlow != nil {
		if strings.TrimSpace(switchFlow.Condition) != "" {
			c.ConditionLabel = strings.TrimSpace(switchFlow.Condition)
			condTexts = append(condTexts, switchFlow.Condition)
		} else if strings.TrimSpace(switchFlow.Name) != "" {
			c.ConditionLabel = strings.TrimSpace(switchFlow.Name)
			condTexts = append(condTexts, switchFlow.Name)
		}
		// Inspect added prep serviceTask between addedDivID and joinID.
		if prep := pc.After.Elements[switchFlow.TargetRef]; prep != nil && isAdded(prep.ID) {
			ptxt := prep.Name + " " + prep.Documentation
			if switchReasonDocCue.MatchString(ptxt) {
				c.HasAutoReason = true
			}
			if switchInactiveDocCue.MatchString(ptxt) {
				c.HasDeactivateCheck = true
			}
		}
	}
	if addedDivID != "" {
		if divEl := pc.After.Elements[addedDivID]; divEl != nil {
			if c.ConditionLabel == "" {
				c.ConditionLabel = strings.TrimSpace(strings.TrimSuffix(divEl.Name, "?"))
			}
			condTexts = append(condTexts, divEl.Name, divEl.Documentation)
		}
		for _, f := range rev[addedDivID] {
			if chk := pc.After.Elements[f.SourceRef]; chk != nil && isAdded(chk.ID) {
				ctxt := chk.Name + " " + chk.Documentation
				if switchInactiveDocCue.MatchString(ctxt) {
					c.HasDeactivateCheck = true
				}
			}
		}
	}
	condJoined := strings.Join(condTexts, " ")
	if switchInactiveDocCue.MatchString(condJoined) {
		c.HasDeactivateCheck = true
	}
	c.ConditionPatterns, c.ConditionQueryTerms = buildSwitchConditionPatterns(condJoined, c.HasDeactivateCheck)

	// Find the existing diverging gateway upstream of addedDivID to extract PrimaryAction & AltAction.
	for _, gwID := range gwIDs {
		if isAdded(gwID) || len(adj[gwID]) < 2 {
			continue
		}
		var primaryFlow, altFlow *domain.Flow
		for _, f := range adj[gwID] {
			if addedDivID != "" && (f.TargetRef == addedDivID || reaches(f.TargetRef, addedDivID)) {
				primaryFlow = f
			} else if f.TargetRef == joinID || reaches(f.TargetRef, joinID) {
				altFlow = f
			}
		}
		if primaryFlow != nil {
			c.PrimaryAction = extractFlowActionVerb(primaryFlow)
			if altFlow != nil {
				c.AltAction = extractFlowActionVerb(altFlow)
				if altPrep := pc.After.Elements[altFlow.TargetRef]; altPrep != nil && isAdded(altPrep.ID) && switchReasonDocCue.MatchString(altPrep.Name+" "+altPrep.Documentation) {
					c.HasManualReason = true
				}
			}
			// Inspect existing precondition check serviceTask right before this gateway.
			for _, inF := range rev[gwID] {
				if chk := pc.After.Elements[inF.SourceRef]; chk != nil && !isAdded(chk.ID) && chk.Type == "serviceTask" {
					txt := chk.Name + " " + chk.Documentation
					if toks := extractUpperStatusTokens(txt); len(toks) > 0 {
						c.PreStatus = toks[0]
					}
					if switchSelfReviewDocCue.MatchString(txt) {
						c.HasSelfReviewBypass = true
					}
				}
			}
			break
		}
	}

	// Check if any existing downstream serviceTask mentions audit.
	for _, el := range pc.After.Elements {
		if el != nil && !isAdded(el.ID) && el.Type == "serviceTask" && switchAuditDocCue.MatchString(el.Name+" "+el.Documentation) {
			c.HasAudit = true
			break
		}
	}

	return c
}

func extractFlowActionVerb(f *domain.Flow) string {
	if f == nil {
		return ""
	}
	for _, src := range []string{f.Name, f.Condition} {
		words := switchWordTokenRe.FindAllString(strings.ToLower(src), -1)
		for _, w := range words {
			if !switchConditionStop[w] {
				return w
			}
		}
	}
	return ""
}

func buildSwitchConditionPatterns(text string, hasInactive bool) (patterns []string, queryTerms []string) {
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
	words := switchWordTokenRe.FindAllString(strings.ToLower(text), -1)
	var content []string
	for _, w := range words {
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
	if hasInactive {
		addQ("active")
		addPat(`inactive\s+\w+`)
		addPat(`\w+\s+(?:is\s+)?(?:not\s+active|inactive)`)
		addPat(`nonaktif`)
	}
	// Build adjacent content-word pair patterns (with bilingual synonyms) so phrases
	// like "credit limit exceeded" or "ada produk PR yang nonaktif" match cleanly.
	if len(content) >= 2 {
		for i := 0; i+1 < len(content) && i < 4; i++ {
			a, b := content[i], content[i+1]
			aAlts := []string{regexp.QuoteMeta(a)}
			if s, ok := switchConditionSynonyms[a]; ok {
				aAlts = s
			}
			bAlts := []string{regexp.QuoteMeta(b)}
			if s, ok := switchConditionSynonyms[b]; ok {
				bAlts = s
			}
			aRe := `(?:` + strings.Join(aAlts, "|") + `)`
			bRe := `(?:` + strings.Join(bAlts, "|") + `)`
			addPat(aRe + `(?:\s+\w+){0,2}\s+` + bRe)
			addPat(bRe + `(?:\s+\w+){0,2}\s+` + aRe)
		}
	} else if len(content) == 1 {
		if s, ok := switchConditionSynonyms[content[0]]; ok {
			addPat(`(?:` + strings.Join(s, "|") + `)`)
		} else {
			addPat(regexp.QuoteMeta(content[0]))
		}
	}
	return patterns, queryTerms
}

func hasSwitchAbortOnCondition(line string, c switchContract) bool {
	if len(c.ConditionPatterns) == 0 {
		return false
	}
	re := regexp.MustCompile(`(?i)\b(?:` + strings.Join(c.ConditionPatterns, "|") + `)[^.;\n]{0,140}\b(?:409|conflict|without\s+commit|no\s+review\s+is\s+recorded|block(?:s|ing)?\s+\w+\s+and\s+trigger(?:s|ing)?\s+a\s+409|before\s+any\s+state\s+change|immediately\s+return\s+(?:an?\s+)?error|returns?\s+(?:an?\s+)?error)\b`)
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
	if switchAbortSeparateCauseRe.MatchString(tail) {
		return false
	}
	return true
}

func serverSwitchReviewerInstructionFor(pc *domain.ProcessContext) string {
	c := extractSwitchContract(pc)
	altStatus := c.AltStatus
	if altStatus == "" {
		altStatus = "the target alternative status"
	}
	reasonClause := ""
	if c.HasAutoReason {
		reasonClause = " with an automatic reason"
	}
	auditClause := ""
	if c.HasAudit {
		auditClause = " and audit"
	}
	return fmt.Sprintf(" In a server-lane cross-branch switch with zero changed userTasks, implementation belongs in the backend store transition owner and its integration tests (reusing existing schema and API without new migrations or frontend UI edits); verify that the switched branch commits %s%s%s (NOT HTTP 409 without commit), while precondition or DB-read failures abort without commit, and do not mark NO_ACTION frontend/domain files REVISE.",
		altStatus, reasonClause, auditClause)
}

// serverSwitchPlannerLine states the switched-branch outcome to the file
// planner before its first turn. validateServerSwitchRouting rejects a plan
// that turns the switched branch into an error response; telling the planner
// up front avoids learning the rule through rejected turns.
func serverSwitchPlannerLine(pc *domain.ProcessContext) string {
	if !hasServerOnlyCrossBranchSwitch(pc) {
		return ""
	}
	c := extractSwitchContract(pc)
	primaryAct := c.PrimaryAction
	if primaryAct == "" {
		primaryAct = "the primary branch action"
	}
	altStatus := c.AltStatus
	if altStatus == "" {
		altStatus = "the alternative status"
	}
	condLabel := c.ConditionLabel
	if condLabel == "" {
		condLabel = "the switch condition"
	}
	extra := ""
	if c.HasAutoReason {
		extra += ", records an automatic reason"
	}
	if c.HasAudit {
		extra += ", writes the audit entry"
	}
	return fmt.Sprintf("SWITCH OUTCOME (from the BPMN change): when %q holds during '%s', the operation switches to %s: it writes status %s, increments the version once%s, commits, and returns success with the updated record. Never describe this branch as an error, a failed request or an HTTP 409 response, and never combine its committed outcome with an error. Only precondition failures (wrong status or version) and failures reading the data the condition needs abort without commit and return an error.", condLabel, primaryAct, altStatus, altStatus, extra)
}

// hasServerOnlyCrossBranchSwitch detects BPMN changes where zero userTasks
// changed, at least one server serviceTask and diverging exclusiveGateway were
// added, and a converging exclusiveGateway merges a flow from an added node
// with a flow from an existing diverging gateway directly into an existing
// serviceTask (a textbook Invisible Prime Task: Switch). It is strictly false
// on Skip (merges into a sendTask, not an existing serviceTask) and Redo
// (adds a userTask cycle with zero added serviceTasks).
func hasServerOnlyCrossBranchSwitch(pc *domain.ProcessContext) bool {
	if patternRulesDisabled(pc) {
		return false
	}
	if pc == nil || pc.Before == nil || pc.After == nil {
		return false
	}
	if hasChangedUserTask(pc) || hasHTTPBoundaryRejectionSwitch(pc) {
		return false
	}
	addedService := false
	addedDiverging := false
	for id, el := range pc.After.Elements {
		if el == nil || pc.Before.Elements[id] != nil {
			continue
		}
		if el.Type == "serviceTask" {
			addedService = true
		}
		if el.Type == "exclusiveGateway" {
			out := 0
			for _, f := range pc.After.Flows {
				if f != nil && f.SourceRef == id {
					out++
				}
			}
			if out >= 2 {
				addedDiverging = true
			}
		}
	}
	if !addedService || !addedDiverging {
		return false
	}
	for gwID, gw := range pc.After.Elements {
		if gw == nil || gw.Type != "exclusiveGateway" {
			continue
		}
		inCount := 0
		hasAddedIn := false
		for _, f := range pc.After.Flows {
			if f == nil || f.TargetRef != gwID {
				continue
			}
			inCount++
			if pc.Before.Elements[f.SourceRef] == nil {
				hasAddedIn = true
			}
		}
		if inCount < 2 || !hasAddedIn {
			continue
		}
		for _, f := range pc.After.Flows {
			if f == nil || f.SourceRef != gwID {
				continue
			}
			target := pc.After.Elements[f.TargetRef]
			if target != nil && target.Type == "serviceTask" && pc.Before.Elements[f.TargetRef] != nil {
				return true
			}
		}
	}
	return false
}

func validateServerSwitchScope(pc *domain.ProcessContext, p FilePlan) error {
	return validateServerSwitchScopeWithCaller(pc, p, false)
}

func validateServerSwitchScopeWithCaller(pc *domain.ProcessContext, p FilePlan, domainHasProdCaller bool) error {
	if !hasServerOnlyCrossBranchSwitch(pc) || p.Action == domain.ActionNoAction {
		return nil
	}
	lowerFile := strings.ToLower(strings.ReplaceAll(p.File, "\\", "/"))
	ext := path.Ext(lowerFile)
	isFrontend := p.Layer == "frontend" || strings.HasPrefix(lowerFile, "frontend/") ||
		ext == ".tsx" || ext == ".jsx" || ext == ".ts" || ext == ".vue" || ext == ".svelte"
	if isFrontend {
		return fmt.Errorf("%w: %q proposes frontend edits in a server-lane cross-branch switch where zero userTasks changed; return NO_CHANGE (NO_ACTION) with empty edits on frontend UI and e2e files and implement the server check in the backend store transition owner and integration tests", ErrAgentPlanIncomplete, p.File)
	}
	if (p.Layer == "domain" || strings.Contains("/"+lowerFile, "/domain/")) && !domainHasProdCaller {
		return fmt.Errorf("%w: %q proposes /domain/ edits in a server-lane cross-branch switch with no production callers in the call-graph; return NO_CHANGE (NO_ACTION) with empty edits on uncalled /domain/ files and keep the implementation in the production backend owner and tests", ErrAgentPlanIncomplete, p.File)
	}
	base := path.Base(lowerFile)
	if strings.Contains("/"+lowerFile, "/http/") || strings.HasSuffix(base, "handler.go") || strings.HasSuffix(base, "handler_test.go") {
		return fmt.Errorf("%w: %q proposes HTTP handler/handler_test edits in a server-lane cross-branch switch where the existing HTTP handler already forwards action, reason, and version to the store and returns HTTP 403/409; return NO_CHANGE (NO_ACTION) on HTTP handler files and keep edits in the persistence store and integration tests", ErrAgentPlanIncomplete, p.File)
	}
	return nil
}

func validateServerSwitchRouting(pc *domain.ProcessContext, plan FilePlan) error {
	if !hasServerOnlyCrossBranchSwitch(pc) || plan.Action == domain.ActionNoAction || plan.Layer == "documentation" {
		return nil
	}
	c := extractSwitchContract(pc)
	primaryAct := c.PrimaryAction
	if primaryAct == "" {
		primaryAct = "the primary branch action"
	}
	altAct := c.AltAction
	if altAct == "" {
		altAct = "the alternative branch action"
	}
	altStatus := c.AltStatus
	if altStatus == "" {
		altStatus = "the target alternative status"
	}
	condLabel := c.ConditionLabel
	if condLabel == "" {
		condLabel = "the switch condition"
	}

	var wrongSubmitActRe *regexp.Regexp
	if c.PrimaryAction != "" && c.PrimaryAction != "submit" && c.AltAction != "submit" {
		wrongSubmitActRe = regexp.MustCompile(`(?i)\b(?:action\s+['"` + "`" + `"]?submit['"` + "`" + `"]?(?:\s*\(mapped\s+to\s+` + regexp.QuoteMeta(c.PrimaryAction) + `\))?|called\s+with\s+(?:status|action)\s+['"` + "`" + `"]?submit['"` + "`" + `"]?|before\s+applying\s+the\s+['"` + "`" + `"]?submit['"` + "`" + `"]?\s+action|during\s+the\s+['"` + "`" + `"]?submit['"` + "`" + `"]?\s+action|in\s+the\s+['"` + "`" + `"]?submit['"` + "`" + `"]?\s+transition|with\s+['"` + "`" + `"]?submit['"` + "`" + `"]?\s+and\s+an?\s+\w+\s+(?:with|containing))`)
	}

	allText := append([]string{plan.Summary, plan.TargetBehavior, plan.DesignRationale}, append(append([]string{}, plan.ProposedChanges...), append(plan.Steps, plan.AcceptanceChecks...)...)...)
	checkLine := func(line string) error {
		if hasSwitchAbortOnCondition(line, c) {
			return fmt.Errorf("%w: %q treats the switched branch (%s) as an HTTP 409 abort without commit (offending text: %q); in the after BPMN, triggering %s during '%s' MUST switch to %s, increment version once, and commit the alternative outcome — only precondition failures or DB read errors abort without commit", ErrAgentPlanIncomplete, plan.File, condLabel, compactSnippet(line, 260), condLabel, primaryAct, altStatus)
		}
		if wrongSubmitActRe != nil && wrongSubmitActRe.MatchString(line) {
			return fmt.Errorf("%w: %q exercises the 'submit' action for a '%s'-branch switch (offending text: %q); target the '%s' action (and separately preserve manual '%s')", ErrAgentPlanIncomplete, plan.File, primaryAct, compactSnippet(line, 260), primaryAct, altAct)
		}
		if switchWrong409AuthRe.MatchString(line) {
			return fmt.Errorf("%w: %q claims unauthorized role access returns HTTP 409 (offending text: %q); role authorization failures return HTTP 403 while store precondition/conflict errors return HTTP 409", ErrAgentPlanIncomplete, plan.File, compactSnippet(line, 260))
		}
		return nil
	}
	for _, line := range allText {
		if err := checkLine(line); err != nil {
			return offendingSentenceError(line, checkLine, err)
		}
	}
	if plan.Layer == "test" || strings.HasSuffix(strings.ToLower(plan.File), "_test.go") {
		normTarget := strings.ToLower(strings.ReplaceAll(plan.File, "\\", "/"))
		for _, step := range append(append([]string{}, plan.ProposedChanges...), plan.Steps...) {
			if m := switchCrossGoEditRe.FindStringSubmatch(step); len(m) == 2 {
				ref := strings.ToLower(strings.ReplaceAll(m[1], "\\", "/"))
				if ref != normTarget && !strings.HasSuffix(ref, "_test.go") {
					return fmt.Errorf("%w: test plan %q instructs editing another Go file %q (offending text: %q); keep all steps scoped strictly to test cases inside %q", ErrAgentPlanIncomplete, plan.File, m[1], compactSnippet(step, 150), plan.File)
				}
			}
		}
	}
	return nil
}

// serverSwitchPolishIssues returns non-fatal completeness checks for post-batch
// polish (with strict fallback) on backend store and integration test plans.
func serverSwitchPolishIssues(pc *domain.ProcessContext, plan FilePlan) []string {
	if !hasServerOnlyCrossBranchSwitch(pc) || (plan.Action != domain.ActionModify && plan.Action != domain.ActionAdd) || plan.Layer == "documentation" {
		return nil
	}
	c := extractSwitchContract(pc)
	primaryAct := c.PrimaryAction
	if primaryAct == "" {
		primaryAct = "the primary branch action"
	}
	altAct := c.AltAction
	if altAct == "" {
		altAct = "the alternative branch action"
	}
	primaryStatus := c.PrimaryStatus
	if primaryStatus == "" {
		primaryStatus = "the primary target status"
	}
	altStatus := c.AltStatus
	if altStatus == "" {
		altStatus = "the alternative target status"
	}
	preStatus := c.PreStatus
	if preStatus == "" {
		preStatus = "the precondition status"
	}
	condLabel := c.ConditionLabel
	if condLabel == "" {
		condLabel = "the switch condition"
	}

	allSteps := append(append([]string{}, plan.ProposedChanges...), plan.Steps...)
	joined := strings.Join(append(allSteps, plan.AcceptanceChecks...), "\n")
	fullText := strings.Join([]string{plan.Summary, plan.TargetBehavior, plan.DesignRationale, joined}, "\n")
	isTestFile := plan.Layer == "test" || strings.HasSuffix(strings.ToLower(plan.File), "_test.go")
	var issues []string

	altStatusRe := regexp.QuoteMeta(altStatus)
	if c.AltStatus == "" {
		altStatusRe = `[A-Z][A-Z0-9_]{2,}`
	}
	ambiguousRollbackRe := regexp.MustCompile(`(?i)\b(?:(?:rolls?\s+back|rollback|aborts?)\s+or\s+(?:updates?|sets?|commits?|transitions?|rejects?|holds?)|(?:updates?|sets?|commits?|transitions?)\s+(?:the\s+(?:status|record|request|order)\s+)?to\s+` + altStatusRe + `\s+or\s+(?:rolls?\s+back|rollback|aborts?))\b`)
	if ambiguousRollbackRe.MatchString(fullText) {
		issues = append(issues, fmt.Sprintf("Server switch commit ambiguity (%s): remove ambiguous wording such as 'rolls back or updates to %s' in Summary, DesignRationale, steps, or checks; state unambiguously that triggering %s during '%s' ALWAYS commits %s (never rolls back), while ONLY precondition failures or DB read errors abort/rollback without commit.", plan.File, altStatus, condLabel, primaryAct, altStatus))
	}

	badErrParts := []string{
		`assert\b[^.\n]{0,120}\b(?:operation\s+fails|returns?\s+an?\s+error(?:\s+or\s+409)?|receives?\s+a?\s*409)`,
		`without\s+committing\s+the\s+(?:approval|confirmation|transition)`,
	}
	if c.PreStatus != "" && c.AltStatus != "" {
		badErrParts = append(badErrParts, `remains?\s+`+regexp.QuoteMeta(c.PreStatus)+`\s+or\s+transitions?\s+to\s+`+regexp.QuoteMeta(c.AltStatus))
	}
	badErrOr409TestRe := regexp.MustCompile(`(?i)\b(?:` + strings.Join(badErrParts, "|") + `)\b`)
	if badErrOr409TestRe.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("Server switch outcome contradiction (%s): remove any claim or assertion that '%s' when %s holds 'returns an error', 'returns 409', 'fails', 'remains %s', or 'returns without committing'; on %s during '%s', the store transition MUST succeed (`err == nil`) and commit `status = '%s'` (never setting %s). Test non-nil error without commit ONLY in separate cases for stale version, invalid precondition status, unauthorized actor, or DB read failure.", plan.File, primaryAct, condLabel, preStatus, condLabel, primaryAct, altStatus, primaryStatus))
	}

	if isTestFile && switchDirectStoreHTTPRe.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("Server switch test layer mismatch (%s): direct store transition calls return Go `(doc, err)` and persist DB state, NOT HTTP status codes (`HTTP 200`/`HTTP 409`); assert `err == nil` or a non-nil error (`ErrConflict`/DB error) plus persisted DB status, version, reason, and audit action (HTTP status codes belong only to HTTP handler tests).", plan.File))
	}

	if isTestFile && c.HasDeactivateCheck && (switchCreateInactiveRe.MatchString(joined) || !switchDeactivateSeqCue.MatchString(joined)) {
		issues = append(issues, fmt.Sprintf("Server switch test setup invalid (%s): do NOT create the record with an already-inactive item (creation may reject inactive items upfront); explicitly (1) create and advance the record while all referenced items are active, (2) deactivate one item while keeping another active, and (3) call '%s' and assert `err == nil` with committed `%s` status, version+1, and switched audit/reason.", plan.File, primaryAct, altStatus))
	}

	if c.PrimaryAction != "" {
		primaryActCue := regexp.MustCompile(`(?i)\b['"` + "`" + `"]?` + regexp.QuoteMeta(c.PrimaryAction) + `['"` + "`" + `"]?\b`)
		if !primaryActCue.MatchString(joined) {
			issues = append(issues, fmt.Sprintf("Server switch incomplete (%s): explicitly target the '%s' action for the %s check.", plan.File, c.PrimaryAction, condLabel))
		}
	}

	if c.HasAutoReason && !switchAutoReasonCue.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("Server switch incomplete (%s): explicitly specify committing %s with an automatic reason, incrementing version once, and recording the switched outcome when %s holds (without ever setting %s).", plan.File, altStatus, condLabel, primaryStatus))
	}

	if c.HasAudit {
		auditParts := []string{
			`audit\s+(?:log\s+)?(?:action|event)(?:\s+name)?`,
			`effective\s+(?:audit\s+)?action`,
			`action\s+(?:name|field)\s+(?:in|for)\s+(?:the\s+)?audit`,
		}
		if c.AltAction != "" {
			auditParts = append(auditParts, `(?:`+regexp.QuoteMeta(c.AltAction)+`|rejection|switched)\s+audit\s+action`)
		}
		if c.PrimaryAction != "" {
			auditParts = append(auditParts, `audit[^.;\n]{0,60}\b(?:action\s+(?:name|field)|not\s+['"`+"`"+`"]?`+regexp.QuoteMeta(c.PrimaryAction)+`['"`+"`"+`"]?)`)
		}
		auditActionCue := regexp.MustCompile(`(?i)\b(?:` + strings.Join(auditParts, "|") + `)\b`)
		if !auditActionCue.MatchString(joined) {
			if isTestFile {
				issues = append(issues, fmt.Sprintf("Server switch audit assertion incomplete (%s): explicitly assert in the test that the audit entry records the switched '%s' audit action (not the initial '%s' action), along with status %s.", plan.File, altAct, primaryAct, altStatus))
			} else {
				issues = append(issues, fmt.Sprintf("Server switch audit action incomplete (%s): explicitly switch the effective audit action name on automatic %s so the audit entry records the '%s' audit action (not the initial '%s' action), along with status %s.", plan.File, altStatus, altAct, primaryAct, altStatus))
			}
		}
	}

	if c.HasManualReason && c.AltAction != "" {
		altQ := regexp.QuoteMeta(c.AltAction)
		manualAltCue := regexp.MustCompile(`(?i)\b(?:manual\s+` + altQ + `|` + altQ + `\s+manual|reviewer(?:'s)?\s+(?:provided\s+)?reason|provided\s+reason)\b`)
		if !manualAltCue.MatchString(joined) {
			issues = append(issues, fmt.Sprintf("Server switch incomplete (%s): explicitly preserve manual '%s' using the caller/reviewer's provided reason (even when %s holds).", plan.File, c.AltAction, condLabel))
		}
	}

	if !switchReadFailNoComCue.MatchString(joined) || !switchPrecondGuardCue.MatchString(joined) {
		selfReviewNote := ""
		if c.HasSelfReviewBypass {
			selfReviewNote = ", while preserving any authorized self-review bypass from the existing guards"
		}
		issues = append(issues, fmt.Sprintf("Server switch incomplete (%s): explicitly specify that precondition failures (stale version, non-%s, unauthorized actor) and DB read failures fail without commit%s.", plan.File, preStatus, selfReviewNote))
	}
	return issues
}

type httpBoundarySwitchContract struct {
	HTTPStatus          string
	ConditionLabel      string
	ConditionQueryTerms []string
	NumericLimit        string
	HasUnicodeCharCount bool
	HasTrim             bool
	AllowsEmpty         bool
}

var (
	http400StatusCue       = regexp.MustCompile(`(?i)\b(?:http\s*(400|422)|status\s*(400|422)|(400)\s+bad\s+request|bad\s+request)\b`)
	httpRejectNoPersistCue = regexp.MustCompile(`(?i)\b(?:penolakan|reject(?:ion|ed)?|tidak\s+(?:di)?simpan|tidak\s+commit|not\s+(?:persisted|saved)|no\s+(?:commit|persist|write|db\s+write)|validation\s+error|pesan\s+validasi)\b`)
	httpUnicodeCharCue     = regexp.MustCompile(`(?i)\b(?:unicode|runes?|karakter\s+unicode|utf-?8\s+char)\b`)
	httpTrimCue            = regexp.MustCompile(`(?i)\b(?:trim(?:med|ming)?|spasi\s+tepi|leading\s+and\s+trailing\s+whitespace|whitespace)\b`)
	httpAllowsEmptyCue     = regexp.MustCompile(`(?i)\b(?:kosong\s+(?:tetap\s+)?opsional|empty\s+(?:is\s+|remains?\s+)?optional|blank\s+(?:is\s+|remains?\s+)?optional|kosong\s+atau|empty\s+or)\b`)
	httpNumericLimitRe     = regexp.MustCompile(`(?i)\b(\d+)\s*(?:karakter|char(?:acter)?s?|runes?|bytes?|digits?)\b`)
	httpGoByteLenRe        = regexp.MustCompile(`\blen\s*\(\s*(?:strings\.TrimSpace\s*\([^)]+\)|[a-zA-Z_][a-zA-Z0-9_.]*)\s*\)`)
	httpGoRuneCountCue     = regexp.MustCompile(`(?i)\b(?:utf8\.RuneCountInString|RuneCountInString|\[\]rune|unicode|rune(?:s)?|multi-?byte)\b`)
	http400MentionCue      = regexp.MustCompile(`(?i)\b(?:http\s*400|400\b|StatusBadRequest|bad\s+request)\b`)
	httpPreServiceCue      = regexp.MustCompile(`(?i)\b(?:before\s+(?:calling|invoking|delegating|reaching|persistence|saving|storing)|without\s+(?:calling|invoking|persisting|saving)|do\s+not\s+call\s+(?:the\s+)?service|never\s+(?:calls?|invokes?)\s+(?:the\s+)?service|no\s+(?:db|database)\s+(?:write|mutation|record|row)|not\s+persisted)\b`)
	httpWrong409On400Re    = regexp.MustCompile(`(?i)\b(?:exceed(?:s|ed|ing)?|too\s+long|over\s+the\s+limit|invalid\s+length)[^.;\n]{0,100}\b(?:409|StatusConflict|conflict)\b`)
	httpDelegateStoreRe    = regexp.MustCompile(`(?i)\b(?:in|modify|add\b[^.;\n]{0,40}\bin)\s+` + "`" + `?[\w./-]*(?:store|service)\.go` + "`" + `?`)
)

// hasHTTPBoundaryRejectionSwitch detects BPMN switches where zero userTasks
// changed, an added server check + diverging gateway precedes an existing
// persistence serviceTask, and its rejected branch merges into a converging
// gateway feeding a non-committing HTTP 400/422 rejection response task.
func hasHTTPBoundaryRejectionSwitch(pc *domain.ProcessContext) bool {
	if patternRulesDisabled(pc) {
		return false
	}
	if pc == nil || pc.Before == nil || pc.After == nil || hasChangedUserTask(pc) {
		return false
	}
	adj := map[string][]*domain.Flow{}
	rev := map[string][]*domain.Flow{}
	for _, f := range pc.After.Flows {
		if f == nil || f.SourceRef == "" || f.TargetRef == "" {
			continue
		}
		adj[f.SourceRef] = append(adj[f.SourceRef], f)
		rev[f.TargetRef] = append(rev[f.TargetRef], f)
	}
	isAdded := func(id string) bool {
		return pc.After.Elements[id] != nil && pc.Before.Elements[id] == nil
	}
	reaches := func(start, target string) bool {
		seen := map[string]bool{start: true}
		q := []string{start}
		for len(q) > 0 {
			cur := q[0]
			q = q[1:]
			for _, f := range adj[cur] {
				if f.TargetRef == target {
					return true
				}
				if !seen[f.TargetRef] {
					seen[f.TargetRef] = true
					q = append(q, f.TargetRef)
				}
			}
		}
		return false
	}
	hasAddedService := false
	var addedDivIDs []string
	for id, el := range pc.After.Elements {
		if el == nil || !isAdded(id) {
			continue
		}
		if el.Type == "serviceTask" {
			hasAddedService = true
		}
		if el.Type == "exclusiveGateway" && len(adj[id]) >= 2 {
			addedDivIDs = append(addedDivIDs, id)
		}
	}
	if !hasAddedService || len(addedDivIDs) == 0 {
		return false
	}
	for gwID, gw := range pc.After.Elements {
		if gw == nil || gw.Type != "exclusiveGateway" || len(rev[gwID]) < 2 {
			continue
		}
		var joinedText []string
		hasAddedIn := false
		for _, f := range rev[gwID] {
			if isAdded(f.SourceRef) {
				hasAddedIn = true
			}
			if src := pc.After.Elements[f.SourceRef]; src != nil {
				joinedText = append(joinedText, src.Name, src.Documentation)
			}
		}
		if !hasAddedIn {
			continue
		}
		for _, outF := range adj[gwID] {
			target := pc.After.Elements[outF.TargetRef]
			if target == nil || (target.Type != "task" && target.Type != "serviceTask") {
				continue
			}
			// Must not flow into an existing commit/audit persistence serviceTask.
			flowsIntoCommit := false
			for _, nextF := range adj[target.ID] {
				if nxt := pc.After.Elements[nextF.TargetRef]; nxt != nil && nxt.Type == "serviceTask" && !isAdded(nxt.ID) {
					if switchAuditDocCue.MatchString(nxt.Name + " " + nxt.Documentation) {
						flowsIntoCommit = true
						break
					}
				}
			}
			if flowsIntoCommit {
				continue
			}
			tText := target.Name + " " + target.Documentation
			baseCombined := tText + " " + strings.Join(joinedText, " ")
			// Confirm an added diverging gateway splits between an existing
			// persistence serviceTask and this rejection join.
			for _, divID := range addedDivIDs {
				reachesJoin := false
				reachesExistingService := false
				for _, df := range adj[divID] {
					if df.TargetRef == gwID || reaches(df.TargetRef, gwID) {
						reachesJoin = true
					} else if dest := pc.After.Elements[df.TargetRef]; dest != nil && dest.Type == "serviceTask" && !isAdded(dest.ID) {
						reachesExistingService = true
					}
				}
				if !reachesJoin || !reachesExistingService {
					continue
				}
				divTexts := []string{baseCombined}
				if divEl := pc.After.Elements[divID]; divEl != nil {
					divTexts = append(divTexts, divEl.Name, divEl.Documentation)
				}
				for _, inF := range rev[divID] {
					if chk := pc.After.Elements[inF.SourceRef]; chk != nil && isAdded(chk.ID) {
						divTexts = append(divTexts, chk.Name, chk.Documentation)
					}
				}
				combined := strings.Join(divTexts, " ")
				if matchUnnegated(http400StatusCue, combined) && httpRejectNoPersistCue.MatchString(combined) {
					return true
				}
			}
		}
	}
	return false
}

func extractHTTPBoundarySwitchContract(pc *domain.ProcessContext) httpBoundarySwitchContract {
	c := httpBoundarySwitchContract{HTTPStatus: "400"}
	if pc == nil || pc.Before == nil || pc.After == nil {
		return c
	}
	isAdded := func(id string) bool {
		return pc.After.Elements[id] != nil && pc.Before.Elements[id] == nil
	}
	var texts []string
	var condTexts []string
	elemIDs := make([]string, 0, len(pc.After.Elements))
	for id := range pc.After.Elements {
		elemIDs = append(elemIDs, id)
	}
	sort.Strings(elemIDs)
	for _, id := range elemIDs {
		el := pc.After.Elements[id]
		if el == nil {
			continue
		}
		before := pc.Before.Elements[id]
		changed := before == nil || before.Name != el.Name || before.Documentation != el.Documentation
		if !changed {
			continue
		}
		txt := el.Name + " " + el.Documentation
		texts = append(texts, txt)
		if isAdded(id) && el.Type == "exclusiveGateway" && c.ConditionLabel == "" {
			c.ConditionLabel = strings.TrimSpace(strings.TrimSuffix(el.Name, "?"))
			condTexts = append(condTexts, el.Name, el.Documentation)
		}
		if isAdded(id) && el.Type == "serviceTask" {
			condTexts = append(condTexts, el.Name, el.Documentation)
		}
	}
	flowIDs := make([]string, 0, len(pc.After.Flows))
	for id := range pc.After.Flows {
		flowIDs = append(flowIDs, id)
	}
	sort.Strings(flowIDs)
	for _, id := range flowIDs {
		f := pc.After.Flows[id]
		if f == nil || pc.Before.Flows[id] != nil {
			continue
		}
		if f.Condition != "" {
			texts = append(texts, f.Condition)
			condTexts = append(condTexts, f.Condition)
		}
	}
	all := strings.Join(texts, " ")
	if m := http400StatusCue.FindStringSubmatch(all); len(m) > 0 {
		for _, g := range m[1:] {
			if g != "" {
				c.HTTPStatus = g
				break
			}
		}
	}
	if m := httpNumericLimitRe.FindStringSubmatch(all); len(m) == 2 {
		c.NumericLimit = m[1]
	}
	c.HasUnicodeCharCount = httpUnicodeCharCue.MatchString(all)
	c.HasTrim = httpTrimCue.MatchString(all)
	c.AllowsEmpty = httpAllowsEmptyCue.MatchString(all)
	_, c.ConditionQueryTerms = buildSwitchConditionPatterns(strings.Join(condTexts, " "), false)
	return c
}

func isHTTPBoundaryFile(file string) bool {
	lower := strings.ToLower(strings.ReplaceAll(file, "\\", "/"))
	base := path.Base(lower)
	return strings.Contains("/"+lower, "/http/") ||
		strings.HasSuffix(base, "handler.go") || strings.HasSuffix(base, "handler_test.go") ||
		strings.HasSuffix(base, "controller.go") || strings.HasSuffix(base, "controller_test.go") ||
		strings.HasSuffix(base, "router.go") || strings.HasSuffix(base, "router_test.go")
}

func validateHTTPBoundarySwitchScope(pc *domain.ProcessContext, p FilePlan) error {
	if !hasHTTPBoundaryRejectionSwitch(pc) || p.Action == domain.ActionNoAction || p.Layer == "documentation" {
		return nil
	}
	lowerFile := strings.ToLower(strings.ReplaceAll(p.File, "\\", "/"))
	ext := path.Ext(lowerFile)
	base := path.Base(lowerFile)
	isFrontend := p.Layer == "frontend" || strings.HasPrefix(lowerFile, "frontend/") ||
		ext == ".tsx" || ext == ".jsx" || ext == ".ts" || ext == ".vue" || ext == ".svelte"
	if isFrontend {
		return fmt.Errorf("%w: %q proposes frontend edits in an HTTP-boundary rejection switch where zero userTasks changed; return NO_CHANGE (NO_ACTION) with empty edits on frontend files and implement the HTTP 400 validation in the HTTP handler and handler tests", ErrAgentPlanIncomplete, p.File)
	}
	if p.Layer == "domain" || strings.Contains("/"+lowerFile, "/domain/") {
		return fmt.Errorf("%w: %q proposes /domain/ edits in a pre-persistence HTTP-boundary rejection switch; return NO_CHANGE (NO_ACTION) on /domain/ files and implement the HTTP 400 check in the HTTP handler and handler tests", ErrAgentPlanIncomplete, p.File)
	}
	if strings.Contains("/"+lowerFile, "/postgres/") || strings.Contains("/"+lowerFile, "/persistence/") ||
		strings.Contains("/"+lowerFile, "/repository/") || base == "store.go" ||
		strings.Contains("/"+lowerFile, "/application/") || base == "service.go" {
		return fmt.Errorf("%w: %q proposes persistence/service-layer edits for a pre-persistence HTTP 400 rejection switch; do NOT duplicate the check in store/service (where errors often map to HTTP 409) — return NO_CHANGE (NO_ACTION) on %q and keep the HTTP 400 boundary check exclusively in the HTTP handler and handler tests", ErrAgentPlanIncomplete, p.File, p.File)
	}
	if strings.Contains("/"+lowerFile, "/integration/") || base == "operations_test.go" {
		return fmt.Errorf("%w: %q proposes backend store integration-test edits for an HTTP-boundary 400 rejection switch; return NO_CHANGE (NO_ACTION) on %q and keep HTTP 400 boundary regression tests in the HTTP handler test file", ErrAgentPlanIncomplete, p.File, p.File)
	}
	return nil
}

func validateHTTPBoundarySwitchRouting(pc *domain.ProcessContext, plan FilePlan) error {
	if !hasHTTPBoundaryRejectionSwitch(pc) || plan.Action == domain.ActionNoAction || plan.Layer == "documentation" {
		return nil
	}
	c := extractHTTPBoundarySwitchContract(pc)
	allText := append([]string{plan.Summary, plan.TargetBehavior, plan.DesignRationale}, append(append([]string{}, plan.ProposedChanges...), append(plan.Steps, plan.AcceptanceChecks...)...)...)
	for _, line := range allText {
		if httpWrong409On400Re.MatchString(line) && !switchAbortNegationRe.MatchString(line) {
			return fmt.Errorf("%w: %q maps the HTTP-boundary validation failure to HTTP 409 (offending text: %q); the after BPMN requires returning HTTP %s before calling the service/store without persisting", ErrAgentPlanIncomplete, plan.File, compactSnippet(line, 260), c.HTTPStatus)
		}
	}
	for _, step := range append(append([]string{}, plan.ProposedChanges...), plan.Steps...) {
		if httpDelegateStoreRe.MatchString(step) {
			return fmt.Errorf("%w: %q delegates the HTTP %s boundary check into store.go/service.go (offending text: %q); enforce the check directly in the HTTP handler before calling the service so it returns HTTP %s rather than a downstream 409", ErrAgentPlanIncomplete, plan.File, c.HTTPStatus, compactSnippet(step, 150), c.HTTPStatus)
		}
	}
	return nil
}

func httpBoundarySwitchPolishIssues(pc *domain.ProcessContext, plan FilePlan) []string {
	if !hasHTTPBoundaryRejectionSwitch(pc) || (plan.Action != domain.ActionModify && plan.Action != domain.ActionAdd) || plan.Layer == "documentation" {
		return nil
	}
	c := extractHTTPBoundarySwitchContract(pc)
	allSteps := append(append([]string{}, plan.ProposedChanges...), plan.Steps...)
	joined := strings.Join(append(allSteps, plan.AcceptanceChecks...), "\n")
	isTestFile := plan.Layer == "test" || strings.HasSuffix(strings.ToLower(plan.File), "_test.go")
	isGoFile := strings.HasSuffix(strings.ToLower(plan.File), ".go")
	var issues []string

	if !http400MentionCue.MatchString(joined) || !httpPreServiceCue.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("HTTP boundary switch incomplete (%s): explicitly return HTTP %s (http.StatusBadRequest) before calling the service/store so no record is persisted on validation failure.", plan.File, c.HTTPStatus))
	}
	if c.HasUnicodeCharCount && isGoFile {
		limitLabel := c.NumericLimit
		if limitLabel == "" {
			limitLabel = "the configured"
		}
		if httpGoByteLenRe.MatchString(joined) && !httpGoRuneCountCue.MatchString(joined) {
			issues = append(issues, fmt.Sprintf("Go Unicode character-count bug (%s): Go's `len(...)` counts UTF-8 bytes, NOT Unicode characters; replace `len(...)` with `utf8.RuneCountInString(strings.TrimSpace(...))` (or `len([]rune(...))`) so multi-byte Unicode characters are counted accurately.", plan.File))
		} else if !httpGoRuneCountCue.MatchString(joined) {
			if isTestFile {
				issues = append(issues, fmt.Sprintf("Unicode boundary test missing (%s): include a multi-byte Unicode character test case (exact limit %s Unicode runes passes even though UTF-8 byte length exceeds %s, and exceeding %s runes returns HTTP %s).", plan.File, limitLabel, limitLabel, limitLabel, c.HTTPStatus))
			} else {
				issues = append(issues, fmt.Sprintf("Unicode character-count implementation missing (%s): explicitly count Unicode runes using `utf8.RuneCountInString(...)` (not byte `len(...)`) when enforcing the %s-character limit.", plan.File, limitLabel))
			}
		}
	}
	if c.HasTrim && !httpTrimCue.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("HTTP boundary switch trim check missing (%s): explicitly trim leading/trailing whitespace before measuring the length.", plan.File))
	}
	if c.AllowsEmpty && !regexp.MustCompile(`(?i)\b(?:empty|blank|kosong|optional|opsional|""|'')\b`).MatchString(joined) {
		issues = append(issues, fmt.Sprintf("HTTP boundary switch optional-empty case missing (%s): explicitly preserve empty/blank values as optional and allowed.", plan.File))
	}
	return issues
}

func httpBoundarySwitchReviewerInstructionFor(pc *domain.ProcessContext) string {
	c := extractHTTPBoundarySwitchContract(pc)
	unicodeClause := ""
	if c.HasUnicodeCharCount {
		unicodeClause = " using Unicode rune counting (`utf8.RuneCountInString`, not UTF-8 byte `len()`)"
	}
	return fmt.Sprintf(" In a pre-persistence HTTP-boundary rejection switch with zero changed userTasks, implementation belongs exclusively in the HTTP handler and its handler tests (do NOT duplicate the check in service.go, store.go, /domain/, frontend UI, or store integration tests, and do not mark NO_ACTION on those files REVISE); verify the handler rejects invalid input with HTTP %s before calling the service%s without persisting data.",
		c.HTTPStatus, unicodeClause)
}
