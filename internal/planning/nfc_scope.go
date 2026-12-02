package planning

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

type nfcRolePair struct {
	Route string
	Role  string
}

type nfcContract struct {
	PreStatus     string
	LockStatus    string
	SubmitAction  string
	ReviewActions []string
	RejectAction  string
	RouteTokens   []string
	LowRoute      string
	HighRoute     string
	RolePairs     []nfcRolePair
	HasThreshold  bool
	HasReason     bool
}

var (
	nfcFallbackLegacyRe    = regexp.MustCompile(`(?i)\b(?:missing|empty|null|legacy|invalid|unknown)\s+(?:(?:approval|stored|locked)\s+)?route[^.;\n]{0,90}\b(?:defaults?\s+to|falls?\s+back\s+to|treated\s+as|allowed|proceeds?)\b`)
	nfcCrossGoEditRe       = regexp.MustCompile(`(?i)\b(?:in|modify|implement\b[^.;\n]{0,40}\bin)\s+` + "`" + `?([a-z0-9_./-]+\.go)` + "`" + `?`)
	nfcThresholdBoundCue   = regexp.MustCompile(`(?i)(?:>=|≥|at\s+or\s+above|reaches?\s+(?:the\s+)?(?:threshold|limit)|exact(?:ly)?\s+(?:at\s+)?(?:the\s+)?(?:threshold|limit)|tepat\s+(?:pada|di)\s+(?:ambang|batas))`)
	nfcImmutabilityCue     = regexp.MustCompile(`(?i)\b(?:(?:threshold|limit|config(?:uration)?)\s+change|chang(?:e|es|ing)\s+(?:the\s+)?(?:configured\s+)?(?:threshold|limit)|perubahan\s+(?:ambang|batas)|(?:ambang|batas)\s+yang\s+berubah|subsequent\s+(?:submit|submission|confirm|confirmation)|new\s+(?:submit|submission|confirm|confirmation|record)|already[- ](?:submitted|locked|confirmed))\b`)
	nfcMissingRouteRejCue  = regexp.MustCompile(`(?i)\b(?:missing|empty|null|legacy|invalid|unknown)\s+(?:or\s+(?:invalid|empty|null)\s+)?(?:stored\s+|locked\s+|approval\s+)?route[^.;\n]{0,120}\b(?:reject|deny|fail|error|without\s+mutat|no\s+mutat|unchanged|without\s+commit|tanpa\s+mutasi)`)
	nfcForwardMigCue       = regexp.MustCompile(`(?i)\b(?:forward\s+(?:sql\s+)?migration|new\s+(?:sql\s+)?migration|\b000\d{3,}_[a-z0-9_]+\.up\.sql\b|alter\s+table\b[^.;\n]{0,80}\badd\s+column\b)`)
	nfcDownMigCue          = regexp.MustCompile(`(?i)\b(?:\.down\.sql|rollback\s+(?:migration|script|plan)|drop\s+column)\b`)
	nfcDirectStoreHTTPRe   = regexp.MustCompile(`(?i)(?:\b(?:returns?|fails?\s+with|rejects?\s+with)\s+(?:an?\s+)?(?:HTTP\s+)?(?:200\s+OK|403(?:\s+Forbidden)?|409(?:\s+Conflict)?)\b|\b403\s*/\s*ErrConflict\b|\bErrConflict\s*/\s*403\b|\(\s*e\.?g\.?,?\s*(?:HTTP\s+)?(?:403(?:\s+Forbidden)?|409(?:\s+Conflict)?)\b|\bTransition\w*[^.;\n]{0,120}\breturns?\s+(?:an?\s+)?(?:HTTP\s+)?(?:200|403|409)\b)`)
	nfcSameIDResubmitRe    = regexp.MustCompile(`(?i)\b(?:subsequent\s+(?:submissions?|confirmations?)\s+of\s+the\s+same\s+(?:\w+\s+){0,2}(?:id|record|request|order|document)|resubmit(?:ting)?\s+(?:the\s+)?same\s+(?:\w+\s+){0,2}(?:id|record|request|order|document))\b`)
	nfcThresholdSourceCue  = regexp.MustCompile(`(?i)\b(?:config(?:uration)?\s+(?:field|struct|value|param|setting|env|variable)|env(?:ironment)?\s+var|settings?\s+table|store\s+(?:field|config|struct)|constructor|injected\s+(?:threshold|limit)|configurable\s+(?:threshold|limit)\s+(?:field|parameter|setting|source|value\s+on))\b`)
	nfcTestImplLeakRe      = regexp.MustCompile(`(?i)\b(?:implement\s+(?:a\s+)?new\s+function\b[^.;\n]{0,60}\bservice\s+layer|implement\s+logic\s+in\s+` + "`" + `?[a-z0-9_.]*Transition\w*` + "`" + `?` + `|modify\s+(?:the\s+)?` + "`" + `?Transition\w*` + "`" + `?\s+(?:function|method)\s+to\s+(?:call|validate|check|query)|add\s+a\s+database\s+write\s+operation\s+within\s+the\s+same\s+transaction)\b`)
	nfcManualRejectReasonC = regexp.MustCompile(`(?i)\b(?:manual\s+(?:reject|decline|cancel)|reviewer(?:'s)?\s+(?:provided\s+)?reason|rejection\s+reason|reason\s+(?:is\s+)?(?:saved|stored|preserved))\b`)
	nfcFailOutcomeCue      = regexp.MustCompile(`(?i)\b(?:fails?|is\s+rejected|rejected\s+(?:with|during|without)|rejection\s+error|returns?\s+(?:an?\s+)?error|errconflict|denied|invalid|missing|null|mismatched|unauthorized)\b`)
	nfcLineTotalCalcCue    = regexp.MustCompile(`(?i)\b(?:sum\s*\(|quantity\s*[*×x]\s*(?:estimated_|unit_)?price|multiply(?:ing)?\s+quantity\b|sum(?:ming)?\s+(?:the\s+)?(?:quantity|line[- ]?item\s+(?:totals?|amounts?)))\b`)
	nfcActorRoleLookupCue  = regexp.MustCompile(`(?i)\b(?:query(?:ing)?\s+(?:the\s+)?` + "`" + `?users` + "`" + `?|select\s+role\s+from\s+users|look\s*up\s+(?:the\s+)?actor(?:'s)?\s+role|fetch(?:ing)?\s+(?:the\s+)?actor(?:'s)?\s+role|resolve\s+(?:the\s+)?actor(?:'s)?\s+role)\b`)
	nfcRegressionGuardCue  = regexp.MustCompile(`(?i)\b(?:stale\s+version|version\s+mismatch|wrong\s+status|invalid\s+status|non[- ]?(?:draft|submitted|open|pending))\b`)
	nfcNoAuditOnFailCue    = regexp.MustCompile(`(?i)\b(?:no\s+(?:new\s+)?audit|without\s+(?:an?\s+)?audit|audit\s+(?:log\s+|entry\s+)?(?:is\s+)?not\s+(?:written|created|logged|recorded))\b`)
	nfcDefaultThresholdCue = regexp.MustCompile(`(?i)\b(?:default\s+(?:value|threshold|limit|of)?|fallback\s+threshold|test\s+override|env(?:ironment)?\s+var(?:iable)?\s+override)\b`)
	nfcLegacyNullRowCue    = regexp.MustCompile(`(?i)\b(?:legacy|pre-?existing|already[- ](?:submitted|locked|confirmed)|nullable\s+(?:route|approval_route|review_route|column))\b`)

	nfcThresholdDocCue   = regexp.MustCompile(`(?i)\b(?:threshold|ambang|limit|batas|>=|≥|di\s+bawah|below|mencapai|at\s+or\s+above)\b`)
	nfcReviewActPairRe   = regexp.MustCompile(`(?i)\b(approve|accept|verify|authorize|confirm|release)\s+(?:atau|maupun|or|and|/|&)\s+(reject|decline|deny|cancel|refuse)\b`)
	nfcSubmitVerbRe      = regexp.MustCompile(`(?i)\b(?:saat|on|during)\s+(submit|confirm|publish|send|request|apply|post|initiate)\b`)
	nfcProcessActionVerb = regexp.MustCompile(`(?i)\b(submit|confirm|publish|approve|review|create|apply|post|release|dispatch|send)\b`)
	nfcRejectWordCue     = regexp.MustCompile(`(?i)\b(reject|decline|deny|refuse)\b`)
	nfcReasonDocCue      = regexp.MustCompile(`(?i)\b(?:reason|alasan)\b`)
	nfcNonRouteUpper     = map[string]bool{
		"DRAFT": true, "SUBMITTED": true, "APPROVED": true, "REJECTED": true,
		"PENDING": true, "PENDING_REVIEW": true, "OPEN": true, "CLOSED": true,
		"CANCELLED": true, "CANCELED": true, "POSTED": true, "PUBLISHED": true,
		"CHECK": true, "SELECT": true, "UPDATE": true, "INSERT": true, "DELETE": true,
		"WHERE": true, "FROM": true, "INTO": true, "AND": true, "NOT": true,
		"FOR": true, "ERP": true, "PUR": true, "REQ": true, "INV": true,
	}
	nfcRoleStopWords = map[string]bool{
		"dan": true, "and": true, "atau": true, "or": true, "only": true,
		"hanya": true, "allowed": true, "validasi": true, "validation": true,
		"untuk": true, "for": true, "yang": true, "with": true, "role": true,
		"jalur": true, "route": true, "status": true, "can": true, "may": true,
		"must": true, "boleh": true, "diizinkan": true, "lolos": true,
	}
)

func extractNFCContract(pc *domain.ProcessContext) nfcContract {
	var c nfcContract
	if pc == nil || pc.Before == nil || pc.After == nil {
		return c
	}
	adj := map[string][]string{}
	rev := map[string][]string{}
	for _, f := range pc.After.Flows {
		if f == nil || f.SourceRef == "" || f.TargetRef == "" {
			continue
		}
		adj[f.SourceRef] = append(adj[f.SourceRef], f.TargetRef)
		rev[f.TargetRef] = append(rev[f.TargetRef], f.SourceRef)
	}
	isAdded := func(id string) bool {
		return pc.After.Elements[id] != nil && pc.Before.Elements[id] == nil
	}
	collectReachable := func(start string, graph map[string][]string) []*domain.Element {
		seen := map[string]bool{start: true}
		queue := []string{start}
		var out []*domain.Element
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, nxt := range graph[cur] {
				if seen[nxt] {
					continue
				}
				seen[nxt] = true
				if el := pc.After.Elements[nxt]; el != nil {
					out = append(out, el)
				}
				queue = append(queue, nxt)
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
		return out
	}

	// Locate the sendTask bridging upstream submit and downstream review.
	var bridgeSendID, reviewUserID string
	sendIDs := make([]string, 0)
	for id, el := range pc.After.Elements {
		if el != nil && el.Type == "sendTask" && isAdded(id) {
			sendIDs = append(sendIDs, id)
		}
	}
	sort.Strings(sendIDs)
	for _, sendID := range sendIDs {
		up := collectReachable(sendID, rev)
		hasUpSvc := false
		for _, el := range up {
			if el.Type == "serviceTask" && isAdded(el.ID) {
				hasUpSvc = true
				break
			}
		}
		if !hasUpSvc {
			continue
		}
		for _, nxt := range adj[sendID] {
			userEl := pc.After.Elements[nxt]
			if userEl == nil || userEl.Type != "userTask" || !isAdded(nxt) {
				continue
			}
			down := collectReachable(nxt, adj)
			hasDownSvc, hasDownGW := false, false
			for _, el := range down {
				if el.Type == "serviceTask" && isAdded(el.ID) {
					hasDownSvc = true
				}
				if el.Type == "exclusiveGateway" && isAdded(el.ID) && len(adj[el.ID]) >= 2 {
					hasDownGW = true
				}
			}
			if hasDownSvc && hasDownGW {
				bridgeSendID = sendID
				reviewUserID = nxt
				break
			}
		}
		if bridgeSendID != "" {
			break
		}
	}
	if bridgeSendID == "" {
		return c
	}

	upNodes := collectReachable(bridgeSendID, rev)
	downNodes := collectReachable(reviewUserID, adj)
	downSet := map[string]bool{reviewUserID: true}
	for _, el := range downNodes {
		downSet[el.ID] = true
	}

	// Extract existing pre-status and lock-status from upstream existing serviceTasks.
	var upAddedText, downAddedText strings.Builder
	existingStatusTokens := []string{}
	for _, el := range upNodes {
		txt := el.Name + "\n" + el.Documentation
		if isAdded(el.ID) {
			if el.Type == "serviceTask" {
				upAddedText.WriteString(txt)
				upAddedText.WriteByte('\n')
			}
		} else if el.Type == "serviceTask" {
			for _, tok := range extractUpperStatusTokens(txt) {
				if !containsString(existingStatusTokens, tok) {
					existingStatusTokens = append(existingStatusTokens, tok)
				}
			}
		}
	}
	// Classify check vs effect existing serviceTasks by whether they precede a diverging gateway.
	for _, el := range upNodes {
		if isAdded(el.ID) || el.Type != "serviceTask" {
			continue
		}
		toks := extractUpperStatusTokens(el.Name + " " + el.Documentation)
		if len(toks) == 0 {
			continue
		}
		beforeGW := false
		for _, nxt := range adj[el.ID] {
			if nxtEl := pc.After.Elements[nxt]; nxtEl != nil && nxtEl.Type == "exclusiveGateway" && len(adj[nxt]) >= 2 {
				beforeGW = true
				break
			}
		}
		if beforeGW && c.PreStatus == "" {
			c.PreStatus = toks[0]
		} else if !beforeGW && c.LockStatus == "" && toks[0] != c.PreStatus {
			c.LockStatus = toks[0]
		}
	}
	if c.LockStatus == "" {
		for _, tok := range extractUpperStatusTokens(upAddedText.String()) {
			if tok != c.PreStatus && (nfcNonRouteUpper[tok] || strings.HasSuffix(tok, "ED") || strings.Contains(tok, "REVIEW")) {
				c.LockStatus = tok
				break
			}
		}
	}

	// Collect downstream added element + outgoing flow condition text.
	if uEl := pc.After.Elements[reviewUserID]; uEl != nil {
		downAddedText.WriteString(uEl.Name + "\n" + uEl.Documentation + "\n")
	}
	for _, el := range downNodes {
		if isAdded(el.ID) {
			downAddedText.WriteString(el.Name + "\n" + el.Documentation + "\n")
		}
	}
	flowIDs := make([]string, 0, len(pc.After.Flows))
	for id := range pc.After.Flows {
		flowIDs = append(flowIDs, id)
	}
	sort.Strings(flowIDs)
	for _, fid := range flowIDs {
		f := pc.After.Flows[fid]
		if f == nil || !downSet[f.SourceRef] {
			continue
		}
		if f.Condition != "" || f.Name != "" {
			downAddedText.WriteString(f.Name + " " + f.Condition + "\n")
		}
	}

	upStr := upAddedText.String()
	downStr := downAddedText.String()
	c.HasThreshold = nfcThresholdDocCue.MatchString(upStr)
	c.HasReason = nfcReasonDocCue.MatchString(downStr) || nfcRejectWordCue.MatchString(downStr)

	// Extract submit action from upstream added doc, existing userTask, or process name.
	if m := nfcSubmitVerbRe.FindStringSubmatch(upStr); len(m) == 2 {
		c.SubmitAction = strings.ToLower(m[1])
	}
	if c.SubmitAction == "" {
		for _, name := range pc.Before.ProcessNames {
			if m := nfcProcessActionVerb.FindStringSubmatch(name); len(m) == 2 {
				c.SubmitAction = strings.ToLower(m[1])
				break
			}
		}
	}
	if c.SubmitAction == "" {
		for _, el := range upNodes {
			if !isAdded(el.ID) && el.Type == "userTask" {
				if m := nfcProcessActionVerb.FindStringSubmatch(el.Name + " " + el.Documentation); len(m) == 2 {
					c.SubmitAction = strings.ToLower(m[1])
					break
				}
			}
		}
	}

	// Extract downstream review action pair (e.g. approve/reject or accept/decline).
	if m := nfcReviewActPairRe.FindStringSubmatch(downStr); len(m) == 3 {
		a1, a2 := strings.ToLower(m[1]), strings.ToLower(m[2])
		c.ReviewActions = []string{a1, a2}
		c.RejectAction = a2
	}

	// Extract ordered route tokens from upstream added serviceTask and downstream text.
	exclude := map[string]bool{}
	for k, v := range nonStatusUpperTokens {
		exclude[k] = v
	}
	for k, v := range nfcNonRouteUpper {
		exclude[k] = v
	}
	if c.PreStatus != "" {
		exclude[c.PreStatus] = true
	}
	if c.LockStatus != "" {
		exclude[c.LockStatus] = true
	}
	seenRoute := map[string]bool{}
	addRoutes := func(text string) {
		for _, m := range upperEnumToken.FindAllStringSubmatch(text, -1) {
			tok := m[1]
			if exclude[tok] || seenRoute[tok] {
				continue
			}
			// Ignore pure code-like tokens with digits only at end like PUR_002 unless paired with route words.
			if strings.Contains(tok, "-") {
				continue
			}
			seenRoute[tok] = true
			c.RouteTokens = append(c.RouteTokens, tok)
		}
	}
	addRoutes(upStr)
	addRoutes(downStr)
	if len(c.RouteTokens) >= 2 {
		c.LowRoute = c.RouteTokens[0]
		c.HighRoute = c.RouteTokens[1]
	}

	// Extract route -> role pairs from downstream text.
	for _, route := range c.RouteTokens {
		if role := extractRoleForRoute(downStr, route); role != "" {
			c.RolePairs = append(c.RolePairs, nfcRolePair{Route: route, Role: role})
		}
	}
	return c
}

func extractRoleForRoute(text, route string) string {
	re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(route) + `\b\s*(?:hanya\s+untuk|only\s+(?:for|by)|dan\s+role|and\s+role|for\s+role|for|->|=>|:)\s*([A-Za-z][A-Za-z0-9_]*(?:\s+[A-Za-z][A-Za-z0-9_]*){0,2})`)
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		raw := strings.TrimSpace(m[1])
		words := strings.Fields(raw)
		var kept []string
		for _, w := range words {
			clean := strings.Trim(w, ",.;:()[]{}")
			if clean == "" || nfcRoleStopWords[strings.ToLower(clean)] {
				break
			}
			kept = append(kept, clean)
			if len(kept) == 2 {
				break
			}
		}
		if len(kept) > 0 {
			return strings.Join(kept, " ")
		}
	}
	return ""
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

func roleTokenPattern(role string) string {
	parts := strings.Fields(strings.ReplaceAll(role, "_", " "))
	if len(parts) == 0 {
		return ""
	}
	quoted := make([]string, len(parts))
	for i, p := range parts {
		quoted[i] = regexp.QuoteMeta(p)
	}
	return `\b` + strings.Join(quoted, `[_ ]+`) + `\b`
}

func nfcRoleMappingSummary(pairs []nfcRolePair) string {
	if len(pairs) == 0 {
		return "each locked route allowed ONLY for its designated reviewer role"
	}
	parts := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		parts = append(parts, fmt.Sprintf("%s -> %s only", pair.Route, strings.ToUpper(strings.ReplaceAll(pair.Role, " ", "_"))))
	}
	return strings.Join(parts, ", ")
}

func crossRequestNFCReviewerInstructionFor(pc *domain.ProcessContext) string {
	c := extractNFCContract(pc)
	submitAct := c.SubmitAction
	if submitAct == "" {
		submitAct = "the initial submit transition"
	}
	lockStatus := c.LockStatus
	if lockStatus == "" {
		lockStatus = "the submitted status"
	}
	routeClause := "atomically computes and persists the locked route"
	if c.HasThreshold && c.LowRoute != "" && c.HighRoute != "" {
		routeClause = fmt.Sprintf("atomically computes the total (< threshold -> %s, >= threshold -> %s) and persists the locked route", c.LowRoute, c.HighRoute)
	} else if len(c.RouteTokens) >= 2 {
		routeClause = fmt.Sprintf("atomically computes and persists the locked route (%s)", strings.Join(c.RouteTokens, "/"))
	}
	reviewActs := "all review actions"
	if len(c.ReviewActions) == 2 {
		reviewActs = fmt.Sprintf("BOTH %s and %s", c.ReviewActions[0], c.ReviewActions[1])
	}
	roleClause := nfcRoleMappingSummary(c.RolePairs)
	immutClause := "changing configuration/threshold later never alters already-locked records"
	if c.LockStatus != "" {
		immutClause = fmt.Sprintf("changing configuration/threshold later never alters already-%s records", c.LockStatus)
	}
	return fmt.Sprintf(" In a cross-request stored-route authorization (Non-Free-Choice) flow, verify that: (1) %s preserves existing submit authorization without restricting submission to a single role, and %s with %s + version+1 in one transaction, requiring a new forward SQL migration (and rollback plan) for the route column without editing historical migrations; (2) %s; (3) %s load the locked route and enforce strict role matching (%s), rejecting mismatched roles or missing/NULL/invalid legacy routes without mutating status or version; and (4) existing guards (status, version, rejection reason, maker-checker) remain intact. Do not mark NO_ACTION frontend/domain files REVISE, and do not reject storage proposals for scheduling a forward SQL migration.",
		submitAct, routeClause, lockStatus, immutClause, reviewActs, roleClause)
}

func nfcSingleRoleSubmitRestrictRe(submitAct string) *regexp.Regexp {
	submitQ := regexp.QuoteMeta(submitAct)
	return regexp.MustCompile(`(?i)(?:\b[a-z0-9_-]+-only\s+(?:` + submitQ + `|submission|confirmation)\b|\benforce\s+[a-z0-9_]+\s+role\s+(?:validation|check)\b|\bonly\s+[a-z0-9_]+\s+(?:members?|actors?|users?|roles?)?\s+(?:can|may)\s+(?:initiate\s+(?:the\s+)?)?` + submitQ + `\b|\b(?:validate|verify|check|ensure)\b[^.;\n]{0,60}\b(?:submitting|confirming|initiating)\s+(?:actor|user)\b[^.;\n]{0,40}\b(?:is|has|corresponds?\s+to)\b|\b` + submitQ + `\b[^.;\n]{0,110}\b(?:verify|validate|check)\s+(?:that\s+)?(?:the\s+)?` + "`" + `?(?:actor|user)` + "`" + `?\s+(?:is\s+an?\s+|has\s+|corresponds?\s+to\s+an?\s+)[a-z0-9_]+(?:\s+(?:member|role|privileges?))|\b(?:` + submitQ + `|submission|confirmation)\b[^.;\n]{0,60}\b(?:by|with)\s+(?:an?\s+)?non-[a-z0-9_]+\s+(?:actor|user|role)\b|\b` + submitQ + `\b[^.;\n]{0,80}\bwith\s+(?:an?\s+)?mismatched\s+(?:actor\s+|user\s+)?role\b)`)
}

func nfcReviewSetsLockStatusRe(c nfcContract) *regexp.Regexp {
	if c.LockStatus == "" || len(c.ReviewActions) == 0 {
		return nil
	}
	lockQ := regexp.QuoteMeta(c.LockStatus)
	revAlts := make([]string, len(c.ReviewActions))
	for i, a := range c.ReviewActions {
		revAlts[i] = regexp.QuoteMeta(a)
	}
	revAlt := strings.Join(revAlts, "|")
	return regexp.MustCompile(`(?i)(?:\b(?:update(?:s|d|ing)?|set(?:s|ting)?|transition(?:s|ed|ing)?)\s+(?:the\s+)?(?:[a-z0-9_]+\s+){0,2}status\s+to\s+['"` + "`" + `"]?` + lockQ + `['"` + "`" + `"]?[^.;\n]{0,130}\b(?:` + revAlt + `)\b|\b(?:` + revAlt + `)\b[^.;\n]{0,130}\b(?:status\s+(?:is\s+)?(?:updated|set|changed)\s+to|status\s+becomes|update(?:s|d|ing)?\s+(?:the\s+)?(?:[a-z0-9_]+\s+){0,2}status\s+to)\s+['"` + "`" + `"]?` + lockQ + `['"` + "`" + `"]?\b)`)
}

func nfcRoleCheckAtSubmitRe(c nfcContract, submitAct string) *regexp.Regexp {
	submitQ := regexp.QuoteMeta(submitAct)
	submitTerms := []string{submitQ}
	if c.LockStatus != "" {
		submitTerms = append(submitTerms, regexp.QuoteMeta(c.LockStatus))
	}
	submitTerms = append(submitTerms, "submission")
	submitAlt := strings.Join(submitTerms, "|")

	parts := []string{
		`(?:validate|check|verify)\b[^.;\n]{0,130}\b(?:actor(?:'s)?\s+)?role\b[^.;\n]{0,110}\b(?:before\s+(?:allowing\s+(?:` + submitAlt + `)|transitioning\s+(?:[a-z0-9_]+\s+){0,4}to\s+(?:` + submitAlt + `)|setting\s+(?:the\s+)?status\s+to\s+(?:` + submitAlt + `))|during\s+['"` + "`" + `"]?` + submitQ + `['"` + "`" + `"]?)`,
		`['"` + "`" + `"]?` + submitQ + `['"` + "`" + `"]?\s+(?:branch|case|action)\b[^.;\n]{0,220}\b(?:validate|verify|check)\s+(?:that\s+)?(?:the\s+)?(?:actor(?:'s)?|user(?:'s)?)\s+role\b`,
		`['"` + "`" + `"]?` + submitQ + `['"` + "`" + `"]?\s+(?:branch|case)\b[^.;\n]{0,120}\bload\s+(?:the\s+)?locked\b`,
		`(?:mismatched\s+(?:actor\s+|user\s+)?role|role\s+mismatch)[^.;\n]{0,90}\b(?:rejected|denied|fails?)\s+(?:during|on|at)\s+['"` + "`" + `"]?` + submitQ + `['"` + "`" + `"]?`,
		`role[- ]vs[- ]route\s+validation[^.;\n]{0,140}\b(?:` + submitAlt + `)\b`,
		submitQ + `\b[^.;\n]{0,70}\bwith\s+(?:an?\s+)?(?:valid|invalid|missing|specific|stored|pre-?existing)\s+(?:or\s+(?:missing|invalid)\s+)?(?:stored\s+)?(?:approval\s+)?route\b`,
	}
	if c.LockStatus != "" {
		lockQ := regexp.QuoteMeta(c.LockStatus)
		parts = append(parts,
			`(?:status\s+change\s+to|transition\s+to)\s+['"`+"`"+`"]?`+lockQ+`['"`+"`"+`"]?[^.;\n]{0,90}\bproceeds?\s+only\s+after\s+(?:this\s+)?route\s+validation\b`)
	}
	if len(c.ReviewActions) > 0 {
		parts = append(parts,
			`(?:applies?\s+to|enforcement\s+on)\s+['"`+"`"+`"]?`+submitQ+`['"`+"`"+`"]?\s*,\s*['"`+"`"+`"]?`+regexp.QuoteMeta(c.ReviewActions[0])+`['"`+"`"+`"]?`)
	}
	if len(c.RouteTokens) > 0 {
		routeAlts := make([]string, len(c.RouteTokens))
		for i, rt := range c.RouteTokens {
			routeAlts[i] = regexp.QuoteMeta(rt)
		}
		routeAlt := strings.Join(routeAlts, "|")
		parts = append(parts,
			submitQ+`\b[^.;\n]{0,70}\bwith\s+(?:an?\s+)?(?:valid\s+|stored\s+)?(?:`+routeAlt+`)\s+route\b`)
		if len(c.RolePairs) > 0 {
			roleAlts := make([]string, len(c.RolePairs))
			for i, rp := range c.RolePairs {
				roleAlts[i] = roleTokenPattern(rp.Role)
			}
			roleAlt := strings.Join(roleAlts, "|")
			parts = append(parts,
				`(?:route\s+)?(?:`+routeAlt+`)[^.;\n]{0,70}\bis\s+(?:submitted|confirmed)\s+by\s+a\s+(?:`+roleAlt+`)`,
				`(?:`+submitQ+`|`+submitQ+`ting|submitting|confirming)\b[^.;\n]{0,140}\b(?:validates?|checks?|verifies?)\s+(?:that\s+)?(?:the\s+)?(?:actor|user)\s+is\s+(?:`+roleAlt+`)`)
		}
	}
	return regexp.MustCompile(`(?i)(?:` + strings.Join(parts, "|") + `)`)
}

// hasCrossRequestStoredRouteNFC detects a BPMN Non-Free-Choice change where a
// cross-request stored decision couples an earlier server submit step to a
// later review request:
//   - NOT a client-only retry loop (Redo),
//   - at least one added serviceTask upstream of an added sendTask,
//   - an added sendTask flowing to an added userTask (subsequent request),
//   - downstream of that added userTask, an added serviceTask flowing to an
//     added diverging exclusiveGateway (out >= 2).
//
// Strictly false on Skip (0 added sendTask/userTask), Redo (0 added
// sendTask/serviceTask), and Switch (0 added sendTask/userTask).
func hasCrossRequestStoredRouteNFC(pc *domain.ProcessContext) bool {
	if patternRulesDisabled(pc) {
		return false
	}
	if pc == nil || pc.Before == nil || pc.After == nil {
		return false
	}
	if hasClientOnlyRetryLoop(pc) {
		return false
	}
	adj := map[string][]string{}
	rev := map[string][]string{}
	for _, f := range pc.After.Flows {
		if f == nil || f.SourceRef == "" || f.TargetRef == "" {
			continue
		}
		adj[f.SourceRef] = append(adj[f.SourceRef], f.TargetRef)
		rev[f.TargetRef] = append(rev[f.TargetRef], f.SourceRef)
	}
	isAdded := func(id string) bool {
		return pc.After.Elements[id] != nil && pc.Before.Elements[id] == nil
	}
	reachable := func(start string, graph map[string][]string, match func(id string, el *domain.Element) bool) bool {
		seen := map[string]bool{start: true}
		queue := []string{start}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, nxt := range graph[cur] {
				if seen[nxt] {
					continue
				}
				seen[nxt] = true
				if el := pc.After.Elements[nxt]; el != nil && match(nxt, el) {
					return true
				}
				queue = append(queue, nxt)
			}
		}
		return false
	}
	for sendID, sendEl := range pc.After.Elements {
		if sendEl == nil || sendEl.Type != "sendTask" || !isAdded(sendID) {
			continue
		}
		hasUpstreamAddedSvc := reachable(sendID, rev, func(id string, el *domain.Element) bool {
			return el.Type == "serviceTask" && isAdded(id)
		})
		if !hasUpstreamAddedSvc {
			continue
		}
		for _, nxt := range adj[sendID] {
			userEl := pc.After.Elements[nxt]
			if userEl == nil || userEl.Type != "userTask" || !isAdded(nxt) {
				continue
			}
			hasDownstreamSvc := reachable(nxt, adj, func(id string, el *domain.Element) bool {
				return el.Type == "serviceTask" && isAdded(id)
			})
			hasDownstreamDivGW := reachable(nxt, adj, func(id string, el *domain.Element) bool {
				return el.Type == "exclusiveGateway" && isAdded(id) && len(adj[id]) >= 2
			})
			if hasDownstreamSvc && hasDownstreamDivGW {
				return true
			}
		}
	}
	return false
}

func validateCrossRequestNFCScope(pc *domain.ProcessContext, p FilePlan) error {
	return validateCrossRequestNFCScopeWithCaller(pc, p, false)
}

func validateCrossRequestNFCScopeWithCaller(pc *domain.ProcessContext, p FilePlan, domainHasProdCaller bool) error {
	if !hasCrossRequestStoredRouteNFC(pc) || p.Action == domain.ActionNoAction {
		return nil
	}
	lowerFile := strings.ToLower(strings.ReplaceAll(p.File, "\\", "/"))
	ext := path.Ext(lowerFile)
	isFrontend := p.Layer == "frontend" || strings.HasPrefix(lowerFile, "frontend/") ||
		ext == ".tsx" || ext == ".jsx" || ext == ".ts" || ext == ".vue" || ext == ".svelte"
	if isFrontend {
		return fmt.Errorf("%w: %q proposes frontend edits in a cross-request stored-route authorization (NFC) change that reuses the existing review command; return NO_CHANGE (NO_ACTION) on frontend files and implement route persistence and authorization in the backend persistence store, configuration, forward SQL migration, and backend integration tests", ErrAgentPlanIncomplete, p.File)
	}
	if (p.Layer == "domain" || strings.Contains("/"+lowerFile, "/domain/")) && !domainHasProdCaller {
		return fmt.Errorf("%w: %q proposes /domain/ edits in a cross-request stored-route authorization (NFC) change with no production callers in the call-graph; return NO_CHANGE (NO_ACTION) on uncalled /domain/ files and keep edits in the production backend owner, configuration, and tests", ErrAgentPlanIncomplete, p.File)
	}
	base := path.Base(lowerFile)
	if strings.Contains("/"+lowerFile, "/http/") || strings.HasSuffix(base, "handler.go") || strings.HasSuffix(base, "handler_test.go") {
		return fmt.Errorf("%w: %q proposes HTTP handler edits in a cross-request stored-route authorization (NFC) change where the existing HTTP handler already forwards action, actor, reason, and version to the service/store; return NO_CHANGE (NO_ACTION) on HTTP handler files and enforce the locked route in the persistence store and integration tests", ErrAgentPlanIncomplete, p.File)
	}
	if strings.Contains("/"+lowerFile, "/platform/authorization/") || strings.Contains("/"+lowerFile, "/authorization/") {
		return fmt.Errorf("%w: %q proposes editing a shared cross-module authorization helper for a single entity's locked-route rule; do NOT change shared authorization helper signatures used by other modules — return NO_CHANGE (NO_ACTION) and enforce the entity's locked-route check inside its own persistence store transaction while keeping existing self-review checks intact", ErrAgentPlanIncomplete, p.File)
	}
	return nil
}

func validateCrossRequestNFCRouting(pc *domain.ProcessContext, plan FilePlan) error {
	if !hasCrossRequestStoredRouteNFC(pc) || plan.Action == domain.ActionNoAction || plan.Layer == "documentation" {
		return nil
	}
	c := extractNFCContract(pc)
	submitAct := c.SubmitAction
	if submitAct == "" {
		submitAct = "submit"
	}
	lockStatus := c.LockStatus
	if lockStatus == "" {
		lockStatus = "the submitted status"
	}
	preStatus := c.PreStatus
	if preStatus == "" {
		preStatus = "initial"
	}

	var wrongBoundaryRe *regexp.Regexp
	if c.HasThreshold && c.LowRoute != "" && c.HighRoute != "" {
		lowQ := regexp.QuoteMeta(c.LowRoute)
		highQ := regexp.QuoteMeta(c.HighRoute)
		wrongBoundaryRe = regexp.MustCompile(`(?i)\b(?:(?:equal(?:s|\s+to)?|at)\s+(?:the\s+)?(?:threshold|limit)[^.;\n]{0,60}\b` + lowQ + `\b|total\s*<=\s*(?:threshold|limit)[^.;\n]{0,40}\b` + lowQ + `\b|strictly\s+greater\s+than\s+(?:the\s+)?(?:threshold|limit)[^.;\n]{0,40}\b` + highQ + `\b|total\s*>\s*(?:threshold|limit)\b[^.;\n]{0,40}\b` + highQ + `\b)`)
	}

	var skipSecondActRe *regexp.Regexp
	if len(c.ReviewActions) == 2 {
		a1 := regexp.QuoteMeta(c.ReviewActions[0])
		a2 := regexp.QuoteMeta(c.ReviewActions[1])
		skipSecondActRe = regexp.MustCompile(`(?i)\b(?:` + a2 + `(?:ion)?\s+(?:action|path|branch|requests?)?\s+(?:skips?|bypasses?|does\s+not\s+check|ignores?)\s+(?:the\s+)?(?:locked|stored|approval)\s+route|only\s+(?:on|during|for)\s+['"` + "`" + `"]?` + a1 + `['"` + "`" + `"]?\s*(?:and\s+)?not\s+['"` + "`" + `"]?` + a2 + `['"` + "`" + `"]?)`)
	}

	submitTerms := []string{regexp.QuoteMeta(submitAct)}
	if c.LockStatus != "" {
		submitTerms = append(submitTerms, regexp.QuoteMeta(c.LockStatus))
	}
	submitTerms = append(submitTerms, "submission")
	submitAlt := strings.Join(submitTerms, "|")

	roleCheckAtSubmitRe := nfcRoleCheckAtSubmitRe(c, submitAct)
	singleRoleSubmitRe := nfcSingleRoleSubmitRestrictRe(submitAct)
	reviewSetsLockRe := nfcReviewSetsLockStatusRe(c)
	falseExistingRoleAtSubmitRe := regexp.MustCompile(`(?i)\b(?:remove\s+(?:the\s+)?(?:conditional\s+logic\s+that\s+validates?|role[- ]vs[- ]route\s+check|role\s+validation)[^.;\n]{0,90}\b(?:` + submitAlt + `)\b|currently\s+(?:validates?|checks?|conflates?)\b[^.;\n]{0,110}\b(?:actor(?:'s)?\s+)?role[^.;\n]{0,90}\b(?:` + submitAlt + `)\b)`)

	reviewActAlts := []string{"review"}
	for _, a := range c.ReviewActions {
		reviewActAlts = append(reviewActAlts, regexp.QuoteMeta(a))
	}
	validReviewPair := ""
	if len(c.ReviewActions) == 2 {
		a1, a2 := regexp.QuoteMeta(c.ReviewActions[0]), regexp.QuoteMeta(c.ReviewActions[1])
		validReviewPair = a1 + `\s*/\s*` + a2 + `|` + a1 + `\s+or\s+` + a2 + `|`
	}
	validReviewNoMutateRe := regexp.MustCompile(`(?i)\b(?:` + validReviewPair + `valid\s+(?:['"` + "`" + `"]?(?:` + strings.Join(reviewActAlts, "|") + `)['"` + "`" + `"]?))[^.;\n]{0,140}\b(?:succeeds?\s+)?without\s+(?:changing|mutating|updating)\s+(?:status|version|state)\b`)

	allText := append([]string{plan.Summary, plan.CurrentBehavior, plan.TargetBehavior, plan.DesignRationale}, append(append([]string{}, plan.ProposedChanges...), append(plan.Steps, plan.AcceptanceChecks...)...)...)
	checkLine := func(line string) error {
		if wrongBoundaryRe != nil && wrongBoundaryRe.MatchString(line) && !negationCue.MatchString(line) {
			return fmt.Errorf("%w: %q reverses the threshold boundary (offending text: %q); total strictly below threshold (< threshold) MUST lock %s, while total equal to or above threshold (>= threshold) MUST lock %s", ErrAgentPlanIncomplete, plan.File, compactSnippet(line, 260), c.LowRoute, c.HighRoute)
		}
		if nfcFallbackLegacyRe.MatchString(line) && !negationCue.MatchString(line) {
			return fmt.Errorf("%w: %q allows a missing/NULL/invalid stored route to fall back or proceed (offending text: %q); any missing, empty, NULL, or invalid stored route MUST reject the review request without mutating status or version", ErrAgentPlanIncomplete, plan.File, compactSnippet(line, 260))
		}
		if skipSecondActRe != nil && matchUnnegated(skipSecondActRe, line) {
			return fmt.Errorf("%w: %q skips locked-route enforcement on '%s' (offending text: %q); BOTH '%s' and '%s' MUST read the locked route and verify role authorization before mutating state", ErrAgentPlanIncomplete, plan.File, c.ReviewActions[1], compactSnippet(line, 260), c.ReviewActions[0], c.ReviewActions[1])
		}
		if matchUnnegated(roleCheckAtSubmitRe, line) || matchUnnegated(singleRoleSubmitRe, line) {
			routeLabel := "the locked route"
			if len(c.RouteTokens) >= 2 {
				routeLabel = strings.Join(c.RouteTokens, "/")
			}
			reviewLabel := "downstream review actions"
			if len(c.ReviewActions) == 2 {
				reviewLabel = fmt.Sprintf("'%s' and '%s'", c.ReviewActions[0], c.ReviewActions[1])
			}
			return fmt.Errorf("%w: %q adds a submitter-role restriction or role-vs-route check during '%s' (offending text: %q); preserve existing submit authorization intact (do NOT restrict '%s' to a single role or block already-authorized submitters) — '%s' ONLY keeps existing %s/version checks and computes + locks %s alongside %s + version+1, while role-vs-route matching runs ONLY on %s", ErrAgentPlanIncomplete, plan.File, submitAct, compactSnippet(line, 260), submitAct, submitAct, preStatus, routeLabel, lockStatus, reviewLabel)
		}
		if falseExistingRoleAtSubmitRe.MatchString(line) {
			return fmt.Errorf("%w: %q misreads current source by claiming existing '%s' code already validates actor role against a route or must remove such logic (offending text: %q); existing '%s' only checks %s status and version — keep that guard intact and ADD route computation and persistence alongside %s", ErrAgentPlanIncomplete, plan.File, submitAct, compactSnippet(line, 260), submitAct, preStatus, lockStatus)
		}
		if reviewSetsLockRe != nil && matchUnnegated(reviewSetsLockRe, line) {
			reviewLabel := strings.Join(c.ReviewActions, "/")
			return fmt.Errorf("%w: %q transitions '%s' requests to %s (offending text: %q); ONLY '%s' transitions a %s record to %s while locking the route — separate '%s' requests operate on an already-%s record and commit their own review outcome status and review audit", ErrAgentPlanIncomplete, plan.File, reviewLabel, lockStatus, compactSnippet(line, 260), submitAct, preStatus, lockStatus, reviewLabel, lockStatus)
		}
		if matchUnnegated(validReviewNoMutateRe, line) && !nfcFailOutcomeCue.MatchString(line) {
			reviewLabel := "review"
			if len(c.ReviewActions) == 2 {
				reviewLabel = fmt.Sprintf("'%s'/'%s'", c.ReviewActions[0], c.ReviewActions[1])
			}
			return fmt.Errorf("%w: %q claims a valid %s succeeds without changing status or version (offending text: %q); a valid review by the matching role MUST commit the target status, increment version once, store the reviewer's provided reason when rejecting, and record audit — status and version remain unchanged ONLY when the review request is rejected/fails", ErrAgentPlanIncomplete, plan.File, reviewLabel, compactSnippet(line, 260))
		}
		if matchUnnegated(nfcSameIDResubmitRe, line) {
			return fmt.Errorf("%w: %q refers to resubmitting the same already-locked record ID to pick up a new threshold (offending text: %q); configuration/threshold changes apply ONLY to NEW records/submissions while already-%s records keep their original locked route", ErrAgentPlanIncomplete, plan.File, compactSnippet(line, 260), lockStatus)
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
			if m := nfcCrossGoEditRe.FindStringSubmatch(step); len(m) == 2 {
				ref := strings.ToLower(strings.ReplaceAll(m[1], "\\", "/"))
				if ref != normTarget && !strings.HasSuffix(ref, "_test.go") {
					return fmt.Errorf("%w: test plan %q instructs editing another Go file %q (offending text: %q); keep all steps scoped strictly to test cases inside %q", ErrAgentPlanIncomplete, plan.File, m[1], compactSnippet(step, 150), plan.File)
				}
			}
		}
	}
	return nil
}

// crossRequestNFCPolishIssues returns non-fatal completeness checks for
// post-batch polish (with strict fallback) on backend store and integration
// test plans in a cross-request stored-route NFC scenario.
func crossRequestNFCPolishIssues(pc *domain.ProcessContext, plan FilePlan, related []ProposalContract) []string {
	if !hasCrossRequestStoredRouteNFC(pc) || (plan.Action != domain.ActionModify && plan.Action != domain.ActionAdd) || plan.Layer == "documentation" {
		return nil
	}
	c := extractNFCContract(pc)
	submitAct := c.SubmitAction
	if submitAct == "" {
		submitAct = "submit"
	}
	lockStatus := c.LockStatus
	if lockStatus == "" {
		lockStatus = "the locked status"
	}

	allSteps := append(append([]string{}, plan.ProposedChanges...), plan.Steps...)
	joined := strings.Join(append(allSteps, plan.AcceptanceChecks...), "\n")
	fullText := strings.Join([]string{plan.Summary, plan.TargetBehavior, plan.DesignRationale, joined}, "\n")
	isTestFile := plan.Layer == "test" || strings.HasSuffix(strings.ToLower(plan.File), "_test.go")
	lowerFile := strings.ToLower(strings.ReplaceAll(plan.File, "\\", "/"))
	isStoreFile := !isTestFile && (strings.Contains(lowerFile, "/postgres/") || strings.HasSuffix(path.Base(lowerFile), "store.go"))
	var issues []string

	if isStoreFile && (!nfcForwardMigCue.MatchString(fullText) || !nfcDownMigCue.MatchString(fullText)) {
		nextHint := "a new forward migration numbered higher than the highest existing migration"
		for _, rel := range related {
			if strings.HasSuffix(strings.ToLower(rel.File), ".up.sql") {
				nextHint = fmt.Sprintf("a new forward migration numbered higher than %s (e.g., next sequential .up.sql) plus a .down.sql rollback script", path.Base(rel.File))
				break
			}
		}
		checkHint := ""
		if len(c.RouteTokens) >= 2 {
			checkHint = fmt.Sprintf(" (CHECK values %s, leaving historical migrations untouched)", strings.Join(c.RouteTokens, "/"))
		} else {
			checkHint = " (leaving historical migrations untouched)"
		}
		issues = append(issues, fmt.Sprintf("NFC schema prerequisite incomplete (%s): explicitly schedule %s to add the persisted route column%s before updating the store queries.", plan.File, nextHint, checkHint))
	}

	if len(c.RouteTokens) >= 2 {
		missingRouteTok := false
		for _, tok := range c.RouteTokens {
			re := regexp.MustCompile(`\b` + regexp.QuoteMeta(tok) + `\b`)
			if !re.MatchString(fullText) {
				missingRouteTok = true
				break
			}
		}
		if c.HasThreshold {
			if missingRouteTok || !nfcThresholdBoundCue.MatchString(fullText) {
				issues = append(issues, fmt.Sprintf("NFC threshold predicate incomplete (%s): explicitly specify locking %s when the total is strictly below the configured threshold (< threshold) and %s when the total is at or above the threshold (>= threshold, including exact equality) inside the same '%s' transaction as %s and version+1.", plan.File, c.LowRoute, c.HighRoute, submitAct, lockStatus))
			}
		} else if missingRouteTok {
			issues = append(issues, fmt.Sprintf("NFC route values incomplete (%s): explicitly specify computing and locking the route values (%s) inside the same '%s' transaction as %s and version+1.", plan.File, strings.Join(c.RouteTokens, "/"), submitAct, lockStatus))
		}
	}

	if c.HasThreshold {
		if !nfcImmutabilityCue.MatchString(fullText) || nfcSameIDResubmitRe.MatchString(fullText) {
			issues = append(issues, fmt.Sprintf("NFC threshold immutability incomplete (%s): explicitly state (and test) that changing the configured threshold after '%s' does NOT alter the locked route of already-%s records and applies ONLY to NEW records/submissions (do NOT claim the same already-locked ID is resubmitted).", plan.File, submitAct, lockStatus))
		}
		if isStoreFile && (!nfcThresholdSourceCue.MatchString(fullText) || !nfcDefaultThresholdCue.MatchString(fullText)) {
			issues = append(issues, fmt.Sprintf("NFC threshold configuration source incomplete (%s): explicitly specify where the configurable threshold is read from at '%s' time (e.g., a store field/config value loaded from app configuration/env or a settings table column) AND state its default value and test override mechanism.", plan.File, submitAct))
		}
		if isStoreFile && !nfcLineTotalCalcCue.MatchString(fullText) {
			issues = append(issues, fmt.Sprintf("NFC total computation incomplete (%s): explicitly specify how the record total is calculated inside the '%s' transaction (e.g., querying the line items and summing quantity * price) before comparing against the configured threshold.", plan.File, submitAct))
		}
	}

	if isStoreFile && len(c.RolePairs) > 0 && !nfcActorRoleLookupCue.MatchString(fullText) {
		issues = append(issues, fmt.Sprintf("NFC actor role lookup incomplete (%s): explicitly specify resolving the actor's role from the actor ID inside the review transaction (e.g., querying the users table by actor ID) before comparing against the locked route.", plan.File))
	}

	needReviewCheck := len(c.ReviewActions) == 2 || len(c.RolePairs) > 0
	if needReviewCheck {
		missingReviewAct := false
		if len(c.ReviewActions) == 2 {
			a1, a2 := regexp.QuoteMeta(c.ReviewActions[0]), regexp.QuoteMeta(c.ReviewActions[1])
			bothRe := regexp.MustCompile(`(?i)\b(?:both\s+['"` + "`" + `"]?` + a1 + `['"` + "`" + `"]?\s+and\s+['"` + "`" + `"]?` + a2 + `['"` + "`" + `"]?|['"` + "`" + `"]?` + a1 + `['"` + "`" + `"]?\s*(?:and|or|/|&|maupun|atau)\s*['"` + "`" + `"]?` + a2 + `['"` + "`" + `"]?)`)
			missingReviewAct = !bothRe.MatchString(fullText)
		}
		missingRole := false
		for _, rp := range c.RolePairs {
			re := regexp.MustCompile(`(?i)` + roleTokenPattern(rp.Role))
			if !re.MatchString(fullText) {
				missingRole = true
				break
			}
		}
		if missingReviewAct || missingRole {
			actDesc := "all review actions"
			if len(c.ReviewActions) == 2 {
				actDesc = fmt.Sprintf("BOTH '%s' and '%s' actions", c.ReviewActions[0], c.ReviewActions[1])
			}
			issues = append(issues, fmt.Sprintf("NFC review authorization incomplete (%s): explicitly enforce the locked route on %s with strict role mapping — %s (rejecting mismatched roles without mutating status or version).", plan.File, actDesc, nfcRoleMappingSummary(c.RolePairs)))
		}
	}

	if revLockRe := nfcReviewSetsLockStatusRe(c); revLockRe != nil && matchUnnegated(revLockRe, fullText) {
		issues = append(issues, fmt.Sprintf("NFC review target status wrong (%s): remove any claim that '%s' updates status to %s; ONLY '%s' transitions to %s while locking the route — '%s' operate on an already-%s record and commit their own review target status and review audit.", plan.File, strings.Join(c.ReviewActions, "/"), lockStatus, submitAct, lockStatus, strings.Join(c.ReviewActions, "/"), lockStatus))
	}
	if matchUnnegated(nfcSingleRoleSubmitRestrictRe(submitAct), fullText) || matchUnnegated(nfcRoleCheckAtSubmitRe(c, submitAct), fullText) {
		issues = append(issues, fmt.Sprintf("NFC submit-vs-review conflation (%s): remove any instruction or test that checks a pre-existing stored route or restricts '%s' by role before transitioning to %s; '%s' preserves existing submit authorization intact and COMPUTES + LOCKS the route alongside %s + version+1, while reading the locked route and verifying reviewer role runs ONLY on downstream review actions.", plan.File, submitAct, lockStatus, submitAct, lockStatus))
	}
	if !nfcMissingRouteRejCue.MatchString(fullText) || (isStoreFile && !nfcLegacyNullRowCue.MatchString(fullText)) {
		issues = append(issues, fmt.Sprintf("NFC legacy/missing route guard incomplete (%s): explicitly specify that the new route column is nullable (so pre-existing already-%s legacy rows have NULL route without destructive backfill) and that records with a missing, NULL, empty, or invalid stored route are rejected during review without mutating status or version, while preserving existing status, version, rejection reason, and maker-checker guards.", plan.File, lockStatus))
	}
	if isTestFile && len(c.RolePairs) >= 2 {
		lowPair := c.RolePairs[0]
		lowRolePat := roleTokenPattern(lowPair.Role)
		lowRouteQ := regexp.QuoteMeta(lowPair.Route)
		lowSuccessRe := regexp.MustCompile(`(?i)(?:` + lowRolePat + `[^.;\n]{0,120}\b(?:succeeds?|successfully|allowed|approves?|accepts?|updates?\s+status)[^.;\n]{0,120}\b` + lowRouteQ + `\b|\b` + lowRouteQ + `\b[^.;\n]{0,120}\b` + lowRolePat + `[^.;\n]{0,120}\b(?:succeeds?|successfully|allowed|updates?\s+status)|\b` + lowRouteQ + `\b[^.;\n]{0,80}\b(?:allows?\s+only|only\s+for)\s+` + lowRolePat + `)`)
		if !lowSuccessRe.MatchString(fullText) {
			issues = append(issues, fmt.Sprintf("NFC test positive %s case missing (%s): explicitly include a positive test verifying that %s succeeds on a %s-routed record (committing the review status and incrementing version), in addition to testing %s on %s and negative mismatch cases.", lowPair.Route, plan.File, lowPair.Role, lowPair.Route, c.RolePairs[1].Role, c.RolePairs[1].Route))
		}
	}
	if isTestFile && nfcTestImplLeakRe.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("NFC test scope leak (%s): remove instructions to implement or modify backend service/store functions from this test file plan; keep every step strictly scoped to test cases inside %s.", plan.File, plan.File))
	}
	if isTestFile && c.RejectAction != "" && c.HasReason && !nfcManualRejectReasonC.MatchString(fullText) {
		issues = append(issues, fmt.Sprintf("NFC test manual %s incomplete (%s): explicitly include a test case verifying that a valid '%s' by the matching role commits the rejected status, increments version once, and preserves the reviewer's provided reason (distinct from failed review requests which leave status/version unchanged).", c.RejectAction, plan.File, c.RejectAction))
	}
	if isTestFile && (!nfcRegressionGuardCue.MatchString(fullText) || !nfcNoAuditOnFailCue.MatchString(fullText)) {
		issues = append(issues, fmt.Sprintf("NFC test regression coverage incomplete (%s): explicitly include regression checks for stale version, invalid precondition status, and confirming no audit entry is written when a transition fails.", plan.File))
	}
	if (isTestFile || isStoreFile) && nfcDirectStoreHTTPRe.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("NFC error contract mismatch (%s): store transition methods and direct store integration tests return Go `(doc, err)` (e.g. `ErrConflict`), NOT HTTP status codes (`HTTP 200`/`403 Forbidden`/`409 Conflict` or `403/ErrConflict`); keep the error contract consistent with `ErrConflict` / non-nil Go error (HTTP status mapping belongs only to HTTP handler tests).", plan.File))
	}
	return issues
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

// isPreferredNFCBackend checks whether a backend candidate is a plausible
// runtime owner for a cross-request stored-route NFC flow. Uncalled /domain/
// files are skipped, whereas production-called /domain/ models (Rich Domain /
// DDD repositories) are permitted via static call-graph evidence.
func isPreferredNFCBackend(pc *domain.ProcessContext, c Candidate) bool {
	return isPreferredNFCBackendWithTools(pc, nil, c)
}

func isPreferredNFCBackendWithTools(pc *domain.ProcessContext, tools SourceTools, c Candidate) bool {
	lower := strings.ToLower(strings.ReplaceAll(c.File, "\\", "/"))
	base := path.Base(lower)
	if strings.Contains("/"+lower, "/domain/") && !candidateHasProductionCaller(tools, c) {
		return false
	}
	if strings.Contains("/"+lower, "/http/") ||
		strings.HasSuffix(base, "handler.go") ||
		strings.HasSuffix(base, "handler_test.go") ||
		strings.Contains("/"+lower, "/platform/authorization/") ||
		strings.Contains("/"+lower, "/authorization/") {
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
