package planning

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

type redoContract struct {
	RetryAction     string
	PreStatus       string
	PreStatuses     []string
	PostStatus      string
	HasVersionRetry bool
}

var (
	clientRetryDocCue  = regexp.MustCompile(`(?i)\b(?:reload|refresh|muat\s+ulang|baca\s+ulang|tampilkan\s+pilihan|display\s+(?:latest|updated|available)|conflict|konflik|stale|usang|koreksi|correction|tanpa\s+perubahan|without\s+(?:state\s+)?change)\b`)
	redoServerWriteCue = regexp.MustCompile(`(?i)\b(?:insert\b|update\b|delete\b|save\b|simpan\b|menyimpan\b|set\s+[A-Z][A-Z0-9_]{2,}|ubah\s+\w+\s+menjadi|commit\b|audit\b|lock\b|tetapkan\b|kunci\b|tolak\s+request)\b`)
	redoVersionDocCue  = regexp.MustCompile(`(?i)\b(?:version|versi|stale|usang)\b`)
	autoResubmitCue    = regexp.MustCompile(`(?i)\b(?:automatically\s+(?:re-?submit|re-?publish|re-?confirm|re-?create|retry|re-?send|post|submit|publish|trigger\s+(?:a\s+)?(?:new\s+)?(?:submit|publish|confirm|create|request))|auto-?(?:resubmit|retry|republish|submit|post))\b`)
	backendFileStepRe  = regexp.MustCompile(`(?i)\b[a-z0-9_./-]+\.go\b`)
	falseNoVerCheckRe  = regexp.MustCompile(`(?i)\b(?:backend|server|store|domain|handler|method|code)\b[^.\n]{0,70}\b(?:does\s+not|doesn't|lacks?|missing|may\s+not)\b[^.\n]{0,50}\b(?:check|validate|verify|compare)\b[^.\n]{0,40}\bversion\b`)
	http409Cue         = regexp.MustCompile(`(?i)\b(?:409|conflict)\b`)
	sameRecordIDCue    = regexp.MustCompile(`(?i)\b(?:same\s+(?:\w+\s+){0,2}(?:id|order|po|record|document|pr|request)|matching\s+(?:\w+\s+){0,2}id|by\s+(?:its\s+|the\s+)?id|\w+\.id|\w+OrderId|select[A-Z]\w+)\b`)
	newerVersionCue    = regexp.MustCompile(`(?i)\b(?:newer\s+version|higher\s+version|incremented\s+version|greater\s+version|strictly\s+(?:newer|greater|higher)|version\s*>\s*|version\s+has\s+(?:advanced|increased|incremented))\b`)
	vagueVerChangeCue  = regexp.MustCompile(`(?i)\bversion\s+(?:has\s+)?changed\b`)
	http403NonRetryRe  = regexp.MustCompile(`(?i)\b403\b`)
	endpointPathCue    = regexp.MustCompile(`(?i)(?:GET\s+/[a-z0-9/_{}$-]+|['"` + "`" + `"]/[a-z][a-z0-9/_{}$-]{2,}['"` + "`" + `"]|\bselect[A-Z]\w+\b)`)
	inventedGetIDCue   = regexp.MustCompile(`(?i)(?:GET\s+` + "`" + `?/(?:api/)?[a-z0-9/_-]+/(?:\{[^}]+\}|\$\{[^}]+\}|:[a-z0-9_]+)|/api/[a-z0-9/_-]+/(?:\{[^}]+\}|\$\{[^}]+\}|:[a-z0-9_]+))`)
	inventedAPIPrefix  = regexp.MustCompile(`(?i)(?:/api/[a-z0-9/_-]+|correction_not_available|correction_available)`)
	secondPostCheckRe  = regexp.MustCompile(`(?i)\b(?:second|next|subsequent|manual|resubmit|republish|retry)\b[^.\n]{0,90}\b(?:post|request|submit|publish|confirm|create|action)\b[^.\n]{0,90}\b(?:refreshed|newer|updated|corrected)\s+(?:version|data|lines?|selection|quantities?|options?)\b|\b(?:refreshed|newer|updated)\s+version\b[^.\n]{0,80}\bsame\s+(?:\w+\s+){0,2}id\b`)
	reloadFailStopCue  = regexp.MustCompile(`(?i)\b(?:reload\s+fail(?:s|ed|ing|ure)?|fail(?:ed|s|ing|ure)?\s+(?:to\s+)?reload|fetch\s+fail(?:s|ed|ing|ure)?|network\s+error|detail\s+(?:read|fetch|load)\s+fail(?:s|ed|ing|ure)?)\b`)
	missingRecStopCue  = regexp.MustCompile(`(?i)\b(?:missing|not\s+found|no\s+longer\s+(?:exists?|eligible|available)|absent|ineligible|no\s+(?:valid\s+)?correction)\b`)
	staleSelectionCue  = regexp.MustCompile(`(?i)\b(?:switch(?:es|ed|ing)?\s+(?:to\s+)?(?:a\s+)?(?:different|another)\s+\w+|chang(?:es|ed|ing)\s+(?:the\s+)?selected\s+\w+|stale\s+(?:response|selection|request)|in[- ]?flight|race\s+condition|still\s+matches?\s+(?:the\s+)?(?:current|active)\s+\w+)\b`)
	creationOnlyCue    = regexp.MustCompile(`(?i)\b(?:berhasil\s+dibuat|gagal\s+dibuat|created\s+successfully|create\s+draft)\b`)
	transitionTestCue  = regexp.MustCompile(`(?i)\b(?:409|403|submit|publish|confirm|create|conflict|retry|stale|version)\b`)
	redoRequestVerbRe  = regexp.MustCompile(`(?i)\brequest\s+(submit|publish|confirm|create|approve|release|post|send|archive|close)\b`)
	redoActionVerbRe   = regexp.MustCompile(`(?i)\b(submit|publish|confirm|create|approve|release|post|archive|close|dispatch)\b`)
	redoCreateIndoCue  = regexp.MustCompile(`(?i)\b(?:pembuatan|buat|catat)\b`)
	// skipRequestCue matches a step that withholds the action request
	// ("do not call the API", "without sending the request", "ensuring they do
	// not trigger API calls").
	skipRequestCue = regexp.MustCompile(`(?i)\b(?:do\s+not|does\s+not|don't|never|without|skip|instead\s+of)\s+(?:\w+\s+){0,2}(?:call(?:ing)?|send(?:ing)?|mak(?:e|ing)|trigger(?:ing)?|hit(?:ting)?|issu(?:e|ing))\s+(?:\w+\s+){0,2}(?:api|request|post|server|endpoint)s?\b`)
	automaticCue   = regexp.MustCompile(`(?i)\bauto(?:matic(?:ally)?|-)`)
)

// redoRetryFlows returns new or rerouted sequence flows that close a retry
// cycle straight back to an existing userTask without a drawn activity: the
// invisible redo task (tau, R2) of the activity graph. The flow text must
// carry a client retry/reload cue and no server-write cue, mirroring the
// checks applied to an explicit retry activity.
func redoRetryFlows(pc *domain.ProcessContext, reaches func(from, target string) bool) []*domain.Flow {
	if pc == nil || pc.Before == nil || pc.After == nil {
		return nil
	}
	ids := make([]string, 0, len(pc.After.Flows))
	for id := range pc.After.Flows {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []*domain.Flow
	for _, id := range ids {
		f := pc.After.Flows[id]
		if f == nil || f.SourceRef == "" || f.TargetRef == "" {
			continue
		}
		if old := pc.Before.Flows[id]; old != nil && old.TargetRef == f.TargetRef && old.SourceRef == f.SourceRef {
			continue
		}
		target := pc.After.Elements[f.TargetRef]
		if target == nil || target.Type != "userTask" || pc.Before.Elements[f.TargetRef] == nil {
			continue
		}
		if !reaches(f.TargetRef, f.SourceRef) {
			continue
		}
		text := f.Name + "\n" + f.Condition + "\n" + f.Documentation
		if !clientRetryDocCue.MatchString(text) || redoServerWriteCue.MatchString(text) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func extractRedoContract(pc *domain.ProcessContext) redoContract {
	var c redoContract
	if pc == nil || pc.Before == nil || pc.After == nil {
		return c
	}
	adj := map[string][]string{}
	for _, f := range pc.After.Flows {
		if f != nil && f.SourceRef != "" && f.TargetRef != "" {
			adj[f.SourceRef] = append(adj[f.SourceRef], f.TargetRef)
		}
	}
	reaches := func(from, target string) bool {
		seen := map[string]bool{}
		queue := append([]string(nil), adj[from]...)
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			if cur == target {
				return true
			}
			if seen[cur] {
				continue
			}
			seen[cur] = true
			queue = append(queue, adj[cur]...)
		}
		return false
	}

	var addedCycleIDs []string
	var existingUserID string
	elIDs := make([]string, 0, len(pc.After.Elements))
	for id := range pc.After.Elements {
		elIDs = append(elIDs, id)
	}
	sort.Strings(elIDs)
	for _, id := range elIDs {
		el := pc.After.Elements[id]
		if el == nil || (el.Type != "userTask" && el.Type != "serviceTask") || pc.Before.Elements[id] != nil {
			continue
		}
		docText := el.Name + "\n" + el.Documentation
		if !clientRetryDocCue.MatchString(docText) || redoServerWriteCue.MatchString(docText) {
			continue
		}
		for _, otherID := range elIDs {
			other := pc.After.Elements[otherID]
			if otherID == id || other == nil || other.Type != "userTask" || pc.Before.Elements[otherID] == nil {
				continue
			}
			if reaches(id, otherID) && reaches(otherID, id) {
				addedCycleIDs = append(addedCycleIDs, id)
				if existingUserID == "" {
					existingUserID = otherID
				}
				break
			}
		}
	}
	retryFlows := []*domain.Flow(nil)
	if len(addedCycleIDs) == 0 {
		retryFlows = redoRetryFlows(pc, reaches)
		if len(retryFlows) > 0 {
			existingUserID = retryFlows[0].TargetRef
		}
	}
	if (len(addedCycleIDs) == 0 && len(retryFlows) == 0) || existingUserID == "" {
		return c
	}

	// Detect whether the retry cycle is version-conflict based or input/parent-record correction based.
	var cycleText strings.Builder
	for _, id := range addedCycleIDs {
		if el := pc.After.Elements[id]; el != nil {
			cycleText.WriteString(el.Name + "\n" + el.Documentation + "\n")
		}
		for _, f := range pc.After.Flows {
			if f != nil && (f.TargetRef == id || f.SourceRef == id) {
				cycleText.WriteString(f.Name + " " + f.Condition + "\n")
			}
		}
	}
	for _, f := range retryFlows {
		cycleText.WriteString(f.Name + " " + f.Condition + "\n" + f.Documentation + "\n")
	}
	cycleStr := cycleText.String()
	c.HasVersionRetry = redoVersionDocCue.MatchString(cycleStr)

	// Extract RetryAction from existing userTask, process name, or added cycle node docs.
	if u := pc.After.Elements[existingUserID]; u != nil {
		if m := redoActionVerbRe.FindStringSubmatch(u.Name + " " + u.Documentation); len(m) == 2 {
			c.RetryAction = strings.ToLower(m[1])
		}
	}
	if c.RetryAction == "" {
		procIDs := make([]string, 0, len(pc.Before.ProcessNames))
		for pid := range pc.Before.ProcessNames {
			procIDs = append(procIDs, pid)
		}
		sort.Strings(procIDs)
		for _, pid := range procIDs {
			if m := redoActionVerbRe.FindStringSubmatch(pc.Before.ProcessNames[pid]); len(m) == 2 {
				c.RetryAction = strings.ToLower(m[1])
				break
			}
		}
	}
	if c.RetryAction == "" {
		if m := redoRequestVerbRe.FindStringSubmatch(cycleStr); len(m) == 2 {
			c.RetryAction = strings.ToLower(m[1])
		} else if m := redoActionVerbRe.FindStringSubmatch(cycleStr); len(m) == 2 {
			c.RetryAction = strings.ToLower(m[1])
		} else if redoCreateIndoCue.MatchString(cycleStr) {
			c.RetryAction = "create"
		} else {
			for _, name := range pc.Before.ProcessNames {
				if redoCreateIndoCue.MatchString(name) {
					c.RetryAction = "create"
					break
				}
			}
		}
	}

	// Extract PreStatuses from incoming retry flow condition or precondition serviceTask.
	seenPre := map[string]bool{}
	addPre := func(tok string) {
		if tok != "" && !seenPre[tok] {
			seenPre[tok] = true
			c.PreStatuses = append(c.PreStatuses, tok)
		}
	}
	for _, id := range addedCycleIDs {
		for _, f := range pc.After.Flows {
			if f != nil && f.TargetRef == id {
				for _, tok := range extractUpperStatusTokens(f.Condition + " " + f.Name) {
					addPre(tok)
				}
			}
		}
	}
	for _, f := range retryFlows {
		for _, tok := range extractUpperStatusTokens(f.Condition + " " + f.Name) {
			addPre(tok)
		}
	}
	for _, id := range elIDs {
		el := pc.After.Elements[id]
		if el == nil || el.Type != "serviceTask" || pc.Before.Elements[id] == nil {
			continue
		}
		toks := extractUpperStatusTokens(el.Name + " " + el.Documentation)
		if len(toks) == 0 {
			continue
		}
		beforeGW := false
		for _, nxt := range adj[id] {
			if nxtEl := pc.After.Elements[nxt]; nxtEl != nil && nxtEl.Type == "exclusiveGateway" && len(adj[nxt]) >= 2 {
				beforeGW = true
				break
			}
		}
		if beforeGW {
			for _, tok := range toks {
				addPre(tok)
			}
		} else if c.PostStatus == "" && !seenPre[toks[0]] {
			c.PostStatus = toks[0]
		}
	}
	if len(c.PreStatuses) > 0 {
		c.PreStatus = strings.Join(c.PreStatuses, " / ")
	}
	return c
}

func clientRetryReviewerInstructionFor(pc *domain.ProcessContext) string {
	c := extractRedoContract(pc)
	preStatus := c.PreStatus
	if preStatus == "" {
		preStatus = "active pre-transition"
	}
	retryAct := c.RetryAction
	if retryAct == "" {
		retryAct = "retry"
	}
	if c.HasVersionRetry {
		return fmt.Sprintf(" In a client-side retry loop where zero server write/commit serviceTasks were added or removed, client UI recovery reuses existing HTTP 409 conflict responses and read/list endpoints (reloading the same record ID, requiring %s status and a newer version before manual %s, detecting staleness only from the server's 409 and never from a client-side version comparison that withholds the request, stopping recovery if missing/status changed/unchanged-version/reload-error, and never offering retry on HTTP 403); do not require backend error-contract changes or mark NO_ACTION server/domain/backend-test files REVISE.",
			preStatus, retryAct)
	}
	return fmt.Sprintf(" In a client-side correction/retry loop where zero server write/commit serviceTasks were added or removed, client UI recovery reuses existing HTTP 409 conflict responses and existing read/detail endpoints (reloading the same parent/target record ID on 409 during %s, checking %s status and valid correctable options before manual retry without auto-POST, stopping recovery on HTTP 403, reload error, ineligible status, or if the user switched selection while the reload was in flight); do not invent new backend error contracts or mark NO_ACTION server/domain/backend-test files REVISE.",
		retryAct, preStatus)
}

// clientRetryPlannerLine states the retry-loop outcome to the file planner
// before its first turn. The reviewer and the post-batch polish check the same
// contract (clientRetryReviewerInstructionFor, clientRetryLoopPolishIssues);
// telling the planner up front keeps the reload, version and stop rules from
// being learned only through rejected turns or a discarded polish.
func clientRetryPlannerLine(pc *domain.ProcessContext) string {
	if !hasClientOnlyRetryLoop(pc) {
		return ""
	}
	c := extractRedoContract(pc)
	preStatus := c.PreStatus
	if preStatus == "" {
		preStatus = "the pre-transition status"
	}
	retryAct := c.RetryAction
	if retryAct == "" {
		retryAct = "the retried action"
	}
	if c.HasVersionRetry {
		return fmt.Sprintf("REDO OUTCOME (from the BPMN change): the loop is a client-side recovery that reuses the existing backend unchanged. Always send '%s' with the version the client loaded; only the server's HTTP 409 marks the record stale. Scope the recovery to the '%s' action only. On that 409 the UI keeps the existing failure notice, reloads the same record by its ID through the collection/read endpoint this component already calls, and enables a manual '%s' again only when the reloaded record is still %s with a version strictly greater than the version that was sent; the manual retry sends the same record ID with the refreshed version. If the reload fails, the record is missing, its status is no longer %s, or its version is unchanged, recovery stops with an error and offers no retry. HTTP 403 never reloads or offers a retry, nothing is resubmitted automatically, and a normal first '%s' behaves as before. Plan this as a change (MODIFY) of the client component; backend files stay NO_ACTION.",
			retryAct, retryAct, retryAct, preStatus, preStatus, retryAct)
	}
	return fmt.Sprintf("REDO OUTCOME (from the BPMN change): the loop is a client-side correction that reuses the existing backend unchanged. Scope the recovery to the '%s' action only. On HTTP 409 during '%s' the UI reloads the same parent/source record by its ID through the read/detail endpoint this component already calls, checks that it is still %s with valid correctable options, shows them, and waits for a manual '%s' (never an automatic POST). Recovery stops on HTTP 403, a reload failure, an ineligible status or no valid correction, and ignores a reload result when the user switched to another record while it was in flight. A normal first '%s' behaves as before. Plan this as a change (MODIFY) of the client component; backend files stay NO_ACTION.",
		retryAct, retryAct, preStatus, retryAct, retryAct)
}

// hasClientOnlyRetryLoop detects BPMN changes that introduce a client-side
// reload/correction retry cycle back to an existing userTask without adding
// server state-mutation serviceTasks or sendTasks:
//   - zero removed serviceTasks and zero added sendTasks (isolates NFC),
//   - zero added serviceTasks with server state-mutation cues (isolates Skip,
//     Switch, NFC, and server-side revision loops),
//   - at least one added userTask or read-only/UI serviceTask with a retry /
//     reload / correction cue lying on a directed cycle back to an existing
//     userTask.
func hasClientOnlyRetryLoop(pc *domain.ProcessContext) bool {
	if patternRulesDisabled(pc) {
		return false
	}
	if pc == nil || pc.Before == nil || pc.After == nil {
		return false
	}
	for id, el := range pc.Before.Elements {
		if el != nil && el.Type == "serviceTask" && pc.After.Elements[id] == nil {
			return false
		}
	}
	for id, el := range pc.After.Elements {
		if el == nil || pc.Before.Elements[id] != nil {
			continue
		}
		if el.Type == "sendTask" {
			return false
		}
		if el.Type == "serviceTask" && redoServerWriteCue.MatchString(el.Name+"\n"+el.Documentation) {
			return false
		}
	}
	adj := map[string][]string{}
	for _, f := range pc.After.Flows {
		if f != nil && f.SourceRef != "" && f.TargetRef != "" {
			adj[f.SourceRef] = append(adj[f.SourceRef], f.TargetRef)
		}
	}
	reaches := func(from, target string) bool {
		seen := map[string]bool{}
		queue := append([]string(nil), adj[from]...)
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			if cur == target {
				return true
			}
			if seen[cur] {
				continue
			}
			seen[cur] = true
			queue = append(queue, adj[cur]...)
		}
		return false
	}
	for id, el := range pc.After.Elements {
		if el == nil || (el.Type != "userTask" && el.Type != "serviceTask") || pc.Before.Elements[id] != nil {
			continue
		}
		docText := el.Name + "\n" + el.Documentation
		if !clientRetryDocCue.MatchString(docText) || redoServerWriteCue.MatchString(docText) {
			continue
		}
		for otherID, other := range pc.After.Elements {
			if otherID == id || other == nil || other.Type != "userTask" || pc.Before.Elements[otherID] == nil {
				continue
			}
			if reaches(id, otherID) && reaches(otherID, id) {
				return true
			}
		}
	}
	return len(redoRetryFlows(pc, reaches)) > 0
}

func validateClientRetryLoopScope(pc *domain.ProcessContext, candidate Candidate, p FilePlan) error {
	if !hasClientOnlyRetryLoop(pc) || p.Action == domain.ActionNoAction {
		return nil
	}
	lowerFile := strings.ToLower(strings.ReplaceAll(p.File, "\\", "/"))
	ext := path.Ext(lowerFile)
	if ext == ".go" || p.Layer == "domain" || p.Layer == "adapter" || strings.HasSuffix(lowerFile, "_test.go") {
		return fmt.Errorf("%w: %q proposes server/domain/backend-test edits in a client-side retry/correction loop where zero server write/commit serviceTasks were added or removed and the backend already enforces preconditions with HTTP 409 conflict responses and exposes read/detail endpoints; return NO_CHANGE (NO_ACTION) with empty edits on backend/domain/_test.go files and implement the reload-and-manual-retry flow in the client UI", ErrAgentPlanIncomplete, p.File)
	}
	isFrontendSpec := strings.Contains(lowerFile, ".spec.") || strings.Contains(lowerFile, ".test.")
	if isFrontendSpec {
		base := path.Base(lowerFile)
		if idx := strings.IndexByte(base, '.'); idx > 0 {
			base = base[:idx]
		}
		prefixes := collectProcessWordPrefixes(pc)
		if !matchesProcessPrefix(base, prefixes) {
			var evText strings.Builder
			for _, ev := range candidate.Evidence {
				evText.WriteString(ev.Excerpt)
				evText.WriteByte('\n')
			}
			s := evText.String()
			if creationOnlyCue.MatchString(s) && !transitionTestCue.MatchString(s) {
				return fmt.Errorf("%w: %q is an unrelated route creation smoke test that does not exercise the workflow transition action; return NO_CHANGE (NO_ACTION) on this spec and cover the client retry cases in the owning UI component's verification/regression tests", ErrAgentPlanIncomplete, p.File)
			}
		}
	}
	return nil
}

func validateClientRetryLoopRouting(pc *domain.ProcessContext, plan FilePlan) error {
	if !hasClientOnlyRetryLoop(pc) || (plan.Action != domain.ActionModify && plan.Action != domain.ActionAdd) {
		return nil
	}
	lowerFile := strings.ToLower(strings.ReplaceAll(plan.File, "\\", "/"))
	ext := path.Ext(lowerFile)
	isFrontendComponent := (plan.Layer == "frontend" || ext == ".tsx" || ext == ".jsx" || ext == ".vue" || ext == ".svelte") &&
		!strings.Contains(lowerFile, ".spec.") && !strings.Contains(lowerFile, ".test.")
	if !isFrontendComponent {
		return nil
	}
	c := extractRedoContract(pc)
	preStatus := c.PreStatus
	if preStatus == "" {
		preStatus = "the expected precondition"
	}
	retryAct := c.RetryAction
	if retryAct == "" {
		retryAct = "retry"
	}
	if c.HasVersionRetry {
		for _, text := range []string{plan.Summary, plan.CurrentBehavior, plan.DesignRationale} {
			if falseNoVerCheckRe.MatchString(text) {
				return fmt.Errorf("%w: %q inaccurately claims the backend lacks version validation (offending text: %q); the server store already locks the row and returns HTTP 409 on version mismatch or invalid %s status — describe existing 409 conflict behavior accurately and reuse it on the client", ErrAgentPlanIncomplete, plan.File, compactSnippet(text, 150), preStatus)
			}
		}
	}
	allSteps := append(append([]string{}, plan.ProposedChanges...), plan.Steps...)
	for _, step := range allSteps {
		if c.HasVersionRetry && redoVersionDocCue.MatchString(step) && skipRequestCue.MatchString(step) && !automaticCue.MatchString(step) {
			return fmt.Errorf("%w: %q decides staleness on the client and withholds the request (offending text: %q); the client only holds the version it loaded, so a stale version is known only from the server's HTTP 409 — always send the existing %s request with the loaded version and start the reload/manual-retry recovery when it answers 409", ErrAgentPlanIncomplete, plan.File, compactSnippet(step, 150), retryAct)
		}
		if matchUnnegated(autoResubmitCue, step) {
			return fmt.Errorf("%w: %q instructs automatic resubmission (offending text: %q); the BPMN retry loop requires manual user confirmation — reload and display the refreshed data/options, then wait for explicit manual user action to %s", ErrAgentPlanIncomplete, plan.File, compactSnippet(step, 150), retryAct)
		}
		if backendFileStepRe.MatchString(step) {
			return fmt.Errorf("%w: frontend plan %q includes backend .go file edits (offending text: %q); keep all steps scoped to %q reusing existing HTTP 409 and read/detail endpoints", ErrAgentPlanIncomplete, plan.File, compactSnippet(step, 150), plan.File)
		}
	}
	for _, check := range plan.AcceptanceChecks {
		if matchUnnegated(autoResubmitCue, check) {
			return fmt.Errorf("%w: %q acceptance check expects automatic resubmission (offending text: %q); require explicit manual user %s with the refreshed/corrected input and ensure a conflict never triggers an automatic POST", ErrAgentPlanIncomplete, plan.File, compactSnippet(check, 150), retryAct)
		}
	}
	return nil
}

// clientRetryLoopPolishIssues returns non-fatal completeness issues for
// post-batch polish (with strict fallback) so batch planning never drops the
// owning frontend component while still polishing 409/same-ID/guards/403.
func clientRetryLoopPolishIssues(pc *domain.ProcessContext, plan FilePlan) []string {
	if !hasClientOnlyRetryLoop(pc) || (plan.Action != domain.ActionModify && plan.Action != domain.ActionAdd) {
		return nil
	}
	lowerFile := strings.ToLower(strings.ReplaceAll(plan.File, "\\", "/"))
	ext := path.Ext(lowerFile)
	isFrontendComponent := (plan.Layer == "frontend" || ext == ".tsx" || ext == ".jsx" || ext == ".vue" || ext == ".svelte") &&
		!strings.Contains(lowerFile, ".spec.") && !strings.Contains(lowerFile, ".test.")
	if !isFrontendComponent {
		return nil
	}
	c := extractRedoContract(pc)
	preStatus := c.PreStatus
	if preStatus == "" {
		preStatus = "the pre-transition status"
	}
	postStatus := c.PostStatus
	if postStatus == "" {
		postStatus = "the target status"
	}
	retryAct := c.RetryAction
	if retryAct == "" {
		retryAct = "the retried action"
	}

	allSteps := append(append([]string{}, plan.ProposedChanges...), plan.Steps...)
	stepsText := strings.Join(allSteps, "\n")
	checksText := strings.Join(plan.AcceptanceChecks, "\n")
	joined := stepsText + "\n" + checksText
	var issues []string

	if c.HasVersionRetry {
		if !http409Cue.MatchString(stepsText) || !sameRecordIDCue.MatchString(stepsText) || !endpointPathCue.MatchString(stepsText) || inventedGetIDCue.MatchString(stepsText) {
			issues = append(issues, fmt.Sprintf("Client retry endpoint/reload invalid or incomplete (%s): do NOT invent a single-record GET-by-ID path like `GET /.../{id}` or `/api/.../{id}`; reuse the exact collection GET endpoint already called in this component's existing fetch (without `/api/` or `/{id}` suffix) and locate the matching record by its ID in the returned list.", plan.File))
		}
		if !newerVersionCue.MatchString(stepsText) || vagueVerChangeCue.MatchString(stepsText) || !newerVersionCue.MatchString(checksText) {
			issues = append(issues, fmt.Sprintf("Client retry version guard inconsistent (%s): in BOTH proposed_changes/steps AND acceptance_checks, do NOT write vague 'version has changed' — require strictly `refreshed.version > submittedVersion` (a newer/incremented version) AND status still %s before enabling manual retry.", plan.File, preStatus))
		}
		if c.RetryAction != "" {
			actQ := regexp.QuoteMeta(c.RetryAction)
			actionScopedCue := regexp.MustCompile(`(?i)(?:\bonly\s+(?:for|on|when)\s+(?:the\s+)?['"` + "`" + `"]?` + actQ + `['"` + "`" + `"]?|\bname\s*===?\s*['"` + "`" + `"]` + actQ + `['"` + "`" + `"]|\bother\s+actions?\s+(?:remain|stay|continue|unchanged)\b|\bnon-?` + actQ + `\s+actions?\b)`)
			if !actionScopedCue.MatchString(stepsText) {
				issues = append(issues, fmt.Sprintf("Client retry action scope missing (%s): explicitly scope the HTTP 409 conflict-reload guard ONLY to the '%s' action (e.g. `name === %q`) so other actions and normal first-try requests remain unchanged.", plan.File, c.RetryAction, c.RetryAction))
			}
		}
		firstActRe := `(?i)\b(?:first\s+(?:valid\s+)?(?:submit|publish|confirm|transition|request|action)|normal\s+(?:first\s+)?(?:submit|publish|confirm|transition|request|action)|initial\s+(?:valid\s+)?(?:submit|publish|confirm|transition|request|action)|successful\s+first\s+(?:submi|publish|confirm|transition))`
		if c.RetryAction != "" {
			actQ := regexp.QuoteMeta(c.RetryAction)
			firstActRe = `(?i)\b(?:first\s+(?:valid\s+)?` + actQ + `|normal\s+(?:first\s+)?` + actQ + `|initial\s+(?:valid\s+)?` + actQ + `|successful\s+first\s+` + actQ + `)`
		}
		firstSuccessRe := regexp.MustCompile(firstActRe)
		if !secondPostCheckRe.MatchString(checksText) || !firstSuccessRe.MatchString(checksText) {
			issues = append(issues, fmt.Sprintf("Client retry success checks incomplete (%s): in acceptance_checks, explicitly verify BOTH (1) a normal first valid '%s' succeeds directly to %s as before, AND (2) after 409 reload, manual '%s' sends a second POST using the same record ID and the refreshed newer version (with no automatic POST on first or repeated conflict).", plan.File, retryAct, postStatus, retryAct))
		}
		if !http403NonRetryRe.MatchString(joined) || !reloadFailStopCue.MatchString(joined) || !missingRecStopCue.MatchString(joined) {
			issues = append(issues, fmt.Sprintf("Client retry failure/stop checks incomplete (%s): explicitly specify in proposed_changes and acceptance_checks that recovery stops and reports conflict if the reload fails, the reloaded record is missing/not found, status left %s, or version is unchanged — and HTTP 403 Forbidden never triggers reload or offers retry.", plan.File, preStatus))
		}
		return issues
	}

	// Input / parent-record correction retry loop (e.g. creation conflict reloading
	// the parent record's latest status & selectable lines via existing GET endpoint).
	if !http409Cue.MatchString(stepsText) || !sameRecordIDCue.MatchString(stepsText) || !endpointPathCue.MatchString(stepsText) || inventedAPIPrefix.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("Client correction reload incomplete (%s): do NOT invent new backend error codes or `/api/` paths; on HTTP 409 during '%s', reuse this component's existing GET/detail read helper/endpoint to reload the SAME parent/source record ID.", plan.File, retryAct))
	}
	missingPre := false
	for _, st := range c.PreStatuses {
		if !regexp.MustCompile(`\b` + regexp.QuoteMeta(st) + `\b`).MatchString(joined) {
			missingPre = true
			break
		}
	}
	if missingPre {
		issues = append(issues, fmt.Sprintf("Client correction eligibility guard incomplete (%s): explicitly check that the reloaded parent/source record is still in an eligible status (%s) and has valid correctable options before displaying updated choices for manual retry (never auto-POSTing).", plan.File, preStatus))
	}
	if c.RetryAction != "" {
		actQ := regexp.QuoteMeta(c.RetryAction)
		actionScopedCue := regexp.MustCompile(`(?i)(?:\bonly\s+(?:for|on|when)\s+(?:the\s+)?['"` + "`" + `"]?` + actQ + `['"` + "`" + `"]?|\bother\s+actions?\s+(?:remain|stay|continue|unchanged)\b|\bnon-?` + actQ + `\s+actions?\b|\bpreserving\b[^.\n]{0,60}\b(?:post|cancel|reverse|other\s+actions?)\b)`)
		if !actionScopedCue.MatchString(joined) {
			issues = append(issues, fmt.Sprintf("Client correction action scope missing (%s): explicitly scope the HTTP 409 reload-and-correction flow ONLY to the '%s' action so normal first-try '%s' (creating %s) and other actions remain unchanged.", plan.File, c.RetryAction, c.RetryAction, postStatus))
		}
	}
	if !http403NonRetryRe.MatchString(joined) || !reloadFailStopCue.MatchString(joined) || !missingRecStopCue.MatchString(joined) || !staleSelectionCue.MatchString(joined) {
		issues = append(issues, fmt.Sprintf("Client correction stop/race guards incomplete (%s): explicitly specify and test that recovery stops on HTTP 403, network/reload failure, ineligible status (not %s), or no valid correction — AND ignores stale reload results if the user switched to another record while the reload was in flight.", plan.File, preStatus))
	}
	return issues
}
