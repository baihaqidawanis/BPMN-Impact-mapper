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
	RetryAction string
	PreStatus   string
	PostStatus  string
}

var (
	clientRetryDocCue = regexp.MustCompile(`(?i)\b(?:reload|refresh|muat\s+ulang|conflict|konflik|stale|usang|tanpa\s+perubahan|without\s+(?:state\s+)?change)\b`)
	autoResubmitCue   = regexp.MustCompile(`(?i)\b(?:automatically\s+(?:re-?submit|re-?publish|re-?confirm|retry|re-?send|post|submit|publish|trigger\s+(?:a\s+)?(?:new\s+)?(?:submit|publish|confirm|request))|auto-?(?:resubmit|retry|republish))\b`)
	backendFileStepRe = regexp.MustCompile(`(?i)\b[a-z0-9_./-]+\.go\b`)
	falseNoVerCheckRe = regexp.MustCompile(`(?i)\b(?:backend|server|store|domain|handler|method|code)\b[^.\n]{0,70}\b(?:does\s+not|doesn't|lacks?|missing|may\s+not)\b[^.\n]{0,50}\b(?:check|validate|verify|compare)\b[^.\n]{0,40}\bversion\b`)
	http409Cue        = regexp.MustCompile(`(?i)\b(?:409|conflict)\b`)
	sameRecordIDCue   = regexp.MustCompile(`(?i)\b(?:same\s+(?:\w+\s+){0,2}id|matching\s+(?:\w+\s+){0,2}id|by\s+(?:its\s+|the\s+)?id|\w+\.id|same\s+(?:pr|purchase\s+request|document|record|order|article|item))\b`)
	newerVersionCue   = regexp.MustCompile(`(?i)\b(?:newer\s+version|higher\s+version|incremented\s+version|greater\s+version|strictly\s+(?:newer|greater|higher)|version\s*>\s*|version\s+has\s+(?:advanced|increased|incremented))\b`)
	vagueVerChangeCue = regexp.MustCompile(`(?i)\bversion\s+(?:has\s+)?changed\b`)
	http403NonRetryRe = regexp.MustCompile(`(?i)\b403\b`)
	endpointPathCue   = regexp.MustCompile(`(?i)(?:GET\s+/[a-z0-9/_-]+|['"` + "`" + `"]/[a-z][a-z0-9/_-]{2,}['"` + "`" + `"])`)
	inventedGetIDCue  = regexp.MustCompile(`(?i)(?:GET\s+` + "`" + `?/(?:api/)?[a-z0-9/_-]+/(?:\{[^}]+\}|\$\{[^}]+\}|:[a-z0-9_]+)|/api/[a-z0-9/_-]+/(?:\{[^}]+\}|\$\{[^}]+\}|:[a-z0-9_]+))`)
	secondPostCheckRe = regexp.MustCompile(`(?i)\b(?:second|next|subsequent|manual|resubmit|republish|retry)\b[^.\n]{0,90}\b(?:post|request|submit|publish|confirm|action)\b[^.\n]{0,90}\b(?:refreshed|newer|updated)\s+version\b|\b(?:refreshed|newer|updated)\s+version\b[^.\n]{0,80}\bsame\s+(?:\w+\s+){0,2}id\b`)
	reloadFailStopCue = regexp.MustCompile(`(?i)\b(?:reload\s+fail(?:s|ed|ing)?|fail(?:ed|s|ing)?\s+(?:to\s+)?reload|fetch\s+fail(?:s|ed|ing)?|network\s+error)\b`)
	missingRecStopCue = regexp.MustCompile(`(?i)\b(?:missing|not\s+found|no\s+longer\s+exists?|absent)\b`)
	creationOnlyCue   = regexp.MustCompile(`(?i)\b(?:berhasil\s+dibuat|gagal\s+dibuat|created\s+successfully|create\s+draft)\b`)
	transitionTestCue = regexp.MustCompile(`(?i)\b(?:409|403|submit|publish|confirm|conflict|retry|stale|version)\b`)
	redoRequestVerbRe = regexp.MustCompile(`(?i)\brequest\s+(submit|publish|confirm|approve|release|post|send|archive|close)\b`)
	redoActionVerbRe  = regexp.MustCompile(`(?i)\b(submit|publish|confirm|approve|release|post|archive|close|dispatch)\b`)
)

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

	var addedUserID, existingUserID string
	elIDs := make([]string, 0, len(pc.After.Elements))
	for id := range pc.After.Elements {
		elIDs = append(elIDs, id)
	}
	sort.Strings(elIDs)
	for _, id := range elIDs {
		el := pc.After.Elements[id]
		if el == nil || el.Type != "userTask" || pc.Before.Elements[id] != nil {
			continue
		}
		if !clientRetryDocCue.MatchString(el.Name + "\n" + el.Documentation) {
			continue
		}
		for _, otherID := range elIDs {
			other := pc.After.Elements[otherID]
			if otherID == id || other == nil || other.Type != "userTask" || pc.Before.Elements[otherID] == nil {
				continue
			}
			if reaches(id, otherID) && reaches(otherID, id) {
				addedUserID = id
				existingUserID = otherID
				break
			}
		}
		if addedUserID != "" {
			break
		}
	}
	if addedUserID == "" {
		return c
	}

	// Extract RetryAction from existing userTask, process name, or added userTask doc.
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
		if au := pc.After.Elements[addedUserID]; au != nil {
			if m := redoRequestVerbRe.FindStringSubmatch(au.Documentation); len(m) == 2 {
				c.RetryAction = strings.ToLower(m[1])
			} else if m := redoActionVerbRe.FindStringSubmatch(au.Name + " " + au.Documentation); len(m) == 2 {
				c.RetryAction = strings.ToLower(m[1])
			}
		}
	}

	// Extract PreStatus from incoming retry flow condition or precondition serviceTask.
	for _, f := range pc.After.Flows {
		if f != nil && f.TargetRef == addedUserID {
			if toks := extractUpperStatusTokens(f.Condition + " " + f.Name); len(toks) > 0 {
				c.PreStatus = toks[0]
				break
			}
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
		if beforeGW && c.PreStatus == "" {
			c.PreStatus = toks[0]
		} else if !beforeGW && c.PostStatus == "" && toks[0] != c.PreStatus {
			c.PostStatus = toks[0]
		}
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
		retryAct = "resubmit"
	}
	return fmt.Sprintf(" In a user-lane retry loop where zero server serviceTasks were added or removed, client UI recovery reuses existing HTTP 409 conflict responses and read/list endpoints (reloading the same record ID, requiring %s status and a newer version before manual %s, stopping recovery if missing/status changed/unchanged-version/reload-error, and never offering retry on HTTP 403); do not require backend error-contract changes or mark NO_ACTION server/domain/backend-test files REVISE.",
		preStatus, retryAct)
}

// hasClientOnlyRetryLoop detects BPMN changes that introduce an added userTask
// on a directed cycle back to an existing userTask while adding or removing
// zero server serviceTasks. It is strictly false on acyclic changes (e.g. Skip)
// and on changes that add/remove server serviceTasks.
func hasClientOnlyRetryLoop(pc *domain.ProcessContext) bool {
	if pc == nil || pc.Before == nil || pc.After == nil {
		return false
	}
	for id, el := range pc.After.Elements {
		if el != nil && el.Type == "serviceTask" && pc.Before.Elements[id] == nil {
			return false
		}
	}
	for id, el := range pc.Before.Elements {
		if el != nil && el.Type == "serviceTask" && pc.After.Elements[id] == nil {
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
		if el == nil || el.Type != "userTask" || pc.Before.Elements[id] != nil {
			continue
		}
		docText := el.Name + "\n" + el.Documentation
		if !clientRetryDocCue.MatchString(docText) {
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
	return false
}

func validateClientRetryLoopScope(pc *domain.ProcessContext, candidate Candidate, p FilePlan) error {
	if !hasClientOnlyRetryLoop(pc) || p.Action == domain.ActionNoAction {
		return nil
	}
	lowerFile := strings.ToLower(strings.ReplaceAll(p.File, "\\", "/"))
	ext := path.Ext(lowerFile)
	if ext == ".go" || p.Layer == "domain" || p.Layer == "adapter" || strings.HasSuffix(lowerFile, "_test.go") {
		return fmt.Errorf("%w: %q proposes server/domain/backend-test edits in a client-only userTask retry loop where zero server serviceTasks were added or removed and the backend already enforces version and status preconditions with conflict responses; return NO_CHANGE (NO_ACTION) with empty edits on backend/domain/_test.go files and implement the reload-and-manual-retry flow in the client UI", ErrAgentPlanIncomplete, p.File)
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
	for _, text := range []string{plan.Summary, plan.CurrentBehavior, plan.DesignRationale} {
		if falseNoVerCheckRe.MatchString(text) {
			return fmt.Errorf("%w: %q inaccurately claims the backend lacks version validation (offending text: %q); the server store already locks the row and returns HTTP 409 on version mismatch or invalid %s status — describe existing 409 conflict behavior accurately and reuse it on the client", ErrAgentPlanIncomplete, plan.File, compactSnippet(text, 150), preStatus)
		}
	}
	allSteps := append(append([]string{}, plan.ProposedChanges...), plan.Steps...)
	for _, step := range allSteps {
		if matchUnnegated(autoResubmitCue, step) {
			return fmt.Errorf("%w: %q instructs automatic resubmission (offending text: %q); the BPMN retry node is a manual userTask — reload and display the refreshed record, then wait for explicit manual user confirmation to %s", ErrAgentPlanIncomplete, plan.File, compactSnippet(step, 150), retryAct)
		}
		if backendFileStepRe.MatchString(step) {
			return fmt.Errorf("%w: frontend plan %q includes backend .go file edits (offending text: %q); keep all steps scoped to %q reusing existing HTTP 409/list endpoints", ErrAgentPlanIncomplete, plan.File, compactSnippet(step, 150), plan.File)
		}
	}
	for _, check := range plan.AcceptanceChecks {
		if matchUnnegated(autoResubmitCue, check) {
			return fmt.Errorf("%w: %q acceptance check expects automatic resubmission (offending text: %q); require explicit manual user %s with the refreshed version and ensure a second conflict never triggers an automatic POST", ErrAgentPlanIncomplete, plan.File, compactSnippet(check, 150), retryAct)
		}
	}
	return nil
}

// clientRetryLoopPolishIssues returns non-fatal completeness issues for
// post-batch polish (with strict fallback) so batch planning never drops the
// owning frontend component while still polishing 409/same-ID/newer-version/403.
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
