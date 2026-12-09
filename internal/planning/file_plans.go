package planning

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// Ultra Light planning strategies, chosen per run.
//
//   - detailed: every BPMN change is planned in its own batch and same-file
//     drafts are merged afterwards (protocol v9). Richest per-change detail.
//   - standard: targets are decided per change, then every source file is
//     planned once for all the changes it serves (protocol v10).
//   - fast: standard, but the host reads the source before the Analyst's
//     single turn (no reassessment, no test recheck) and the combined review
//     runs once without a correction round.
const (
	StrategyDetailed = "detailed"
	StrategyStandard = "standard"
	StrategyFast     = "fast"

	// v14 (v8 evaluation): paired files reach the Analyst through the reserve
	// supplement, file planning gives a planned production file a test
	// (promoteCoverageTests), and an inspection that matches no label word
	// reads from the retrieval line instead of the file head.
	// v15 (v9 evaluation): tests are kept per BPMN change by their reach,
	// script tests get reach facts from their imports, and a planned Go file
	// that no offered test reaches gets the existing test that does
	// (discoverCoverageTests).
	// v16 (v10 evaluation): frontend files are planned after the server code
	// and kept only when their routes reach the planned functions
	// (ConnectFrontendTargets); tests are chosen from the production plans
	// and call facts before they are planned (RetargetTests).
	// v17 (v11 evaluation): the run keeps the reach facts of its planner
	// children for the export, a runtime edit of a domain method no production
	// code names is rejected, a seeded domain test brings the production
	// file of its package, and the source of that pair is read.
	UltraLightChangeProtocol = "focused-ultra-light-v17-entry-reach"
	UltraLightFileProtocol   = "focused-ultra-light-v17-file-plans"
	UltraLightFastProtocol   = "focused-ultra-light-v17-fast"
)

// ValidStrategy reports whether s names an Ultra Light strategy.
func ValidStrategy(s string) bool {
	return s == StrategyDetailed || s == StrategyStandard || s == StrategyFast
}

// UltraLightProtocol is the planning protocol recorded for an Ultra Light run.
// An empty strategy is the original per-change engine.
func UltraLightProtocol(strategy string) string {
	switch strategy {
	case StrategyStandard:
		return UltraLightFileProtocol
	case StrategyFast:
		return UltraLightFastProtocol
	}
	return UltraLightChangeProtocol
}

func (e FocusedEngine) fileGrouped() bool {
	return e.UltraLight && (e.Strategy == StrategyStandard || e.Strategy == StrategyFast)
}

func (e FocusedEngine) fast() bool {
	return e.UltraLight && e.Strategy == StrategyFast
}

type focusedPause func(message string, cause error, details ...string) (AgentSession, error)

// fileGroup is one source file and the RELEVANT decisions of every BPMN change
// that targets it, in BPMN change order.
type fileGroup struct {
	File      string
	Decisions []CandidateDecision
	Rank      int // fileGroupRank: implementation, schema, test, documentation
}

const (
	// clientGroupRank: frontend code and schema evidence, planned after the
	// server code.
	clientGroupRank = 1
	// testGroupRank is the first fileGroupRank planned after the production
	// files: tests, then documentation.
	testGroupRank = 2
)

// precollectSource runs, before any model turn, the inspections the Analyst
// would get after its first verdicts (every seed treated as uncertain) and
// attaches the source to the matching seeds. Discovered files are not added.
func (e FocusedEngine) precollectSource(ctx context.Context, input EvidenceBundle, limit int) (EvidenceBundle, []ToolObservation) {
	if len(input.Changes) != 1 || len(input.Changes[0].Candidates) == 0 || limit <= 0 {
		return input, nil
	}
	change := input.Changes[0]
	seeds := append([]Candidate(nil), change.Candidates...)
	var uncertain []CandidateDecision
	for _, c := range seeds {
		uncertain = append(uncertain, CandidateDecision{ChangeType: change.ChangeType, ElementID: change.ElementID, File: c.File, Symbol: c.Symbol, Verdict: VerdictWeak})
	}
	var read []ToolObservation
	// A redo whose condition names no stale version routes a failed check of
	// the request back to the user, so the function that runs those checks
	// has to change; a version retry is answered by the existing version
	// check. The condition is read, not the documentation, which may mention
	// the version only as data the failure leaves alone.
	readSeededFunction := hasClientRouteRedo(input.ProcessContext) &&
		!redoVersionDocCue.MatchString(extractRedoContract(input.ProcessContext).Condition)
	requests := weakSourceRequests(input, uncertain, limit)
	requests = append(requests, pairedDomainReads(change, requests)...)
	for _, q := range requests {
		if ctx.Err() != nil {
			break
		}
		result, err := e.Tools.Execute(ctx, q)
		if err != nil {
			read = append(read, ToolObservation{Request: q, Result: ToolResult{Candidates: []Candidate{}, Error: "Source lookup rejected or unavailable; no evidence was added."}})
			continue
		}
		if q.Name == "inspect_source" && result.HeadFallback {
			// No label word occurs in the file (labels and code in different
			// languages, for instance), so the window is the file head, which
			// says nothing about behaviour. Read from the line retrieval
			// matched instead; the head is kept in the record only.
			if line := retrievalAnchorLine(seeds, q.File); line > 0 && ctx.Err() == nil {
				anchor := ToolRequest{Name: "read_source", File: q.File, StartLine: line}
				if found, err := e.Tools.Execute(ctx, anchor); err == nil && len(found.Candidates) > 0 {
					read = append(read, ToolObservation{Request: q, Result: result})
					q, result = anchor, found
				}
			}
		}
		attached := attachSourceResult(seeds, q, result)
		read = append(read, ToolObservation{Request: q, Result: result})
		if attached || !readSeededFunction || q.Name != "inspect_source" || ctx.Err() != nil {
			continue
		}
		// The inspected lines span several functions, so the file window
		// attaches to no seed when the file is seeded as one function only.
		// Read that function instead, or its plan has no source to edit.
		if symbol := soleSeedFunction(seeds, q.File); symbol != "" {
			fn := ToolRequest{Name: "read_function", File: q.File, Symbol: symbol}
			if found, err := e.Tools.Execute(ctx, fn); err == nil {
				attachSourceResult(seeds, fn, found)
				read = append(read, ToolObservation{Request: fn, Result: found})
			}
		}
	}
	input.Changes = []ChangeInput{change}
	input.Changes[0].Candidates = seeds
	input.ContextID, _ = ComputeContextID(input)
	return input, read
}

// pairedDomainReads inspects, beyond the per-role reads, each seeded
// production file of a domain package whose unit test is also seeded, and
// that test (the pair pairDomainTests seeds). The other seeds of the change
// take the per-role reads, so without this the domain rule and its test reach
// the Analyst and the Planner as retrieval excerpts only, and a plan cannot
// edit a file whose source no tool has read.
func pairedDomainReads(change ChangeInput, requests []ToolRequest) []ToolRequest {
	read := map[string]bool{}
	for _, q := range requests {
		if q.Name == "inspect_source" || q.Name == "read_source" || q.Name == "read_function" {
			read[q.File] = true
		}
	}
	paired := func(role string) map[string]bool {
		dirs := map[string]bool{}
		for _, c := range change.Candidates {
			if lightFileRole(c.File, c.Module, c.Layer) == role && isDomainSourcePath(c.File, c.Layer) {
				dirs[path.Dir(filepathSlash(c.File))] = true
			}
		}
		return dirs
	}
	testDirs, ruleDirs := paired("test"), paired("backend")
	var out []ToolRequest
	for _, c := range change.Candidates {
		role, dir := lightFileRole(c.File, c.Module, c.Layer), path.Dir(filepathSlash(c.File))
		if read[c.File] || !isDomainSourcePath(c.File, c.Layer) || !testDirs[dir] || !ruleDirs[dir] ||
			(role != "backend" && role != "test") {
			continue
		}
		query := ""
		for _, word := range strings.Fields(strings.Join([]string{c.Symbol, change.ElementName, change.ElementID}, " ")) {
			if len(query)+len(word)+1 <= 200 {
				query = strings.TrimSpace(query + " " + word)
			}
		}
		if query == "" {
			continue
		}
		out = append(out, ToolRequest{Name: "inspect_source", File: c.File, Query: query})
		read[c.File] = true
	}
	return out
}

// attachSourceResult merges each candidate of a source tool result into the
// seed it matches and reports whether any matched.
func attachSourceResult(seeds []Candidate, q ToolRequest, result ToolResult) bool {
	sourceRead := q.Name == "read_source" || q.Name == "inspect_source" || q.Name == "read_function"
	attached := false
	for _, found := range result.Candidates {
		if k := matchingSeed(seeds, found, q.Name); k >= 0 {
			seeds[k].Evidence = MergeAgentEvidence(append([]EvidenceItem(nil), seeds[k].Evidence...), found.Evidence, sourceRead)
			attached = true
		}
	}
	return attached
}

// soleSeedFunction is the symbol of file's only seed when that seed names a
// function, or "" (no seed, a file-level seed, or several seeds of file).
func soleSeedFunction(seeds []Candidate, file string) string {
	symbol, n := "", 0
	for _, c := range seeds {
		if c.File == file {
			symbol, n = c.Symbol, n+1
		}
	}
	if n != 1 {
		return ""
	}
	return symbol
}

// matchingSeed mirrors how a source tool result is attached during analysis:
// the exact target, a named function to its file-level seed, or a file window
// to the one function that owns every inspected line.
func matchingSeed(seeds []Candidate, found Candidate, tool string) int {
	for k, c := range seeds {
		if candidateKey(c.File, c.Symbol) == candidateKey(found.File, found.Symbol) {
			return k
		}
	}
	if found.Symbol != "" {
		for k, c := range seeds {
			if c.File == found.File && c.Symbol == "" {
				return k
			}
		}
	}
	if found.Symbol == "" && tool == "inspect_source" {
		if sole := soleASTScopeOwner(found.Evidence); sole != "" {
			for k, c := range seeds {
				if c.File == found.File && c.Symbol == sole {
					return k
				}
			}
		}
	}
	return -1
}

// retrievalAnchorLine is the line of the first retrieval excerpt (BM25,
// semantic or any other non-source-tool item) that a seed of file carries in
// that file, or 0. Retrieval found the change's words, bridged ones
// included, on that line.
func retrievalAnchorLine(seeds []Candidate, file string) int {
	for _, c := range seeds {
		if c.File != file {
			continue
		}
		for _, e := range c.Evidence {
			rest, ok := strings.CutPrefix(e.Location, file+":")
			if !ok || sourceEvidenceType(e.Type) {
				continue
			}
			if i := strings.IndexByte(rest, ':'); i >= 0 {
				rest = rest[:i]
			}
			if line, err := strconv.Atoi(rest); err == nil && line > 0 {
				return line
			}
		}
	}
	return 0
}

func sourceEvidenceType(t string) bool {
	switch t {
	case "SOURCE_TOOL", "FULL_SOURCE_CHUNK", "AST_SOURCE_SCOPE", "AST_CALL_LITERALS", "AST_TEST_CALL", "SOURCE_DECLARATION", "AST_DECLARATION_FACT":
		return true
	}
	return false
}

// rememberSourceEvidence keeps the source an earlier analysis read for a
// target, so a later change that seeds the same file/function starts with it.
// The host still inspects each change with its own query: the earlier read is
// extra context, never a reason to skip inspection.
// Only evidence a source tool added counts; retrieval seeds already carry
// their own excerpts.
func rememberSourceEvidence(seen map[string][]EvidenceItem, c Candidate, seeded map[string]bool) {
	key := candidateKey(c.File, c.Symbol)
	for _, e := range c.Evidence {
		if seeded[e.ID] || !sourceEvidenceType(e.Type) || strings.TrimSpace(e.Excerpt) == "" || len(seen[key]) >= 6 {
			continue
		}
		dup := false
		for _, old := range seen[key] {
			dup = dup || old.ID == e.ID
		}
		if !dup {
			seen[key] = append(seen[key], e)
		}
	}
}

func prepackSourceEvidence(seeds []Candidate, seen map[string][]EvidenceItem) []Candidate {
	out := make([]Candidate, len(seeds))
	for i, c := range seeds {
		if items := seen[candidateKey(c.File, c.Symbol)]; len(items) > 0 {
			c.Evidence = MergeAgentEvidence(append([]EvidenceItem(nil), c.Evidence...), items, false)
		}
		out[i] = c
	}
	return out
}

// planningContextPlans are the read-only facts every planning call receives:
// the highest migration per directory and the exact columns of touched tables.
func (e FocusedEngine) planningContextPlans(input EvidenceBundle) []FilePlan {
	var plans []FilePlan
	if catalog, ok := e.Tools.(MigrationHeadCatalog); ok {
		for _, headFile := range catalog.MigrationHeads() {
			plans = append(plans, FilePlan{File: headFile, Action: domain.ActionNoAction, TargetBehavior: "Highest existing numbered migration in this directory; any new forward migration must use a higher number."})
		}
	}
	if catalog, ok := e.Tools.(SchemaTableCatalog); ok {
		plans = append(plans, SchemaContextPlans(input, catalog.SchemaTables())...)
	}
	if catalog, ok := e.Tools.(HTTPErrorCatalog); ok {
		plans = append(plans, HTTPErrorContextPlans(input, catalog.HTTPErrorContracts())...)
	}
	return plans
}

// relevantPseudoPlans stands in for drafts when deciding whether a change
// still lacks an implementation or test role after analysis.
func relevantPseudoPlans(change ChangeInput, decisions []CandidateDecision) []FilePlan {
	var plans []FilePlan
	for _, d := range decisions {
		if d.Verdict != VerdictRelevant || d.ChangeType != change.ChangeType || d.ElementID != change.ElementID {
			continue
		}
		for _, c := range change.Candidates {
			if c.File == d.File && c.Symbol == d.Symbol {
				plans = append(plans, FilePlan{ChangeType: d.ChangeType, ElementID: d.ElementID, File: c.File, Symbol: c.Symbol, Module: c.Module, Layer: c.Layer, Action: domain.ActionModify})
				break
			}
		}
	}
	return plans
}

func fileGroupRank(c Candidate) int {
	if c.Layer == "documentation" {
		return 3
	}
	switch lightFileRole(c.File, c.Module, c.Layer) {
	case "migration", "frontend":
		// Client code follows the server plans it calls (ConnectFrontendTargets).
		return clientGroupRank
	case "test", "frontend_test":
		return testGroupRank
	}
	return 0
}

// fileGroups orders implementation files first, then schema evidence, tests
// and documentation, so later plans see the contracts of earlier ones.
func fileGroups(b EvidenceBundle, decisions []CandidateDecision) []fileGroup {
	allowed := allowedPlanningTargets(b, decisions)
	index := map[string]int{}
	var groups []fileGroup
	rank := map[string]int{}
	for _, ch := range b.Changes {
		for _, d := range decisions {
			if d.Verdict != VerdictRelevant || d.ChangeType != ch.ChangeType || d.ElementID != ch.ElementID {
				continue
			}
			c, ok := allowed[planKey(d.ChangeType, d.ElementID, d.File, d.Symbol)]
			if !ok {
				continue
			}
			i, ok := index[d.File]
			if !ok {
				i = len(groups)
				index[d.File] = i
				rank[d.File] = fileGroupRank(c)
				groups = append(groups, fileGroup{File: d.File, Rank: rank[d.File]})
			}
			groups[i].Decisions = append(groups[i].Decisions, d)
		}
	}
	sort.SliceStable(groups, func(i, j int) bool { return rank[groups[i].File] < rank[groups[j].File] })
	return groups
}

func findDecisionCandidate(b EvidenceBundle, d CandidateDecision) (int, int, bool) {
	for ci, ch := range b.Changes {
		if ch.ChangeType != d.ChangeType || ch.ElementID != d.ElementID {
			continue
		}
		for k, c := range ch.Candidates {
			if c.File == d.File && c.Symbol == d.Symbol {
				return ci, k, true
			}
		}
	}
	return 0, 0, false
}

func changeTitle(b EvidenceBundle, changeType domain.ChangeType, elementID string) string {
	for _, ch := range b.Changes {
		if ch.ChangeType == changeType && ch.ElementID == elementID && ch.ElementName != "" {
			return fmt.Sprintf("%q (%s)", ch.ElementName, elementID)
		}
	}
	return elementID
}

// testPlanTarget reports whether a planning target holds tests only.
func testPlanTarget(c Candidate) bool {
	role := lightFileRole(c.File, c.Module, c.Layer)
	return role == "test" || role == "frontend_test"
}

// withProductionChecks gives a test-file planner the acceptance checks of the
// production proposals it tests, so its assertions follow the outcomes those
// proposals state. Other planners and reviewers keep the shorter contracts.
func withProductionChecks(related []ProposalContract, plans []FilePlan) []ProposalContract {
	checks := map[string][]string{}
	for _, p := range plans {
		if p.Action == domain.ActionNoAction || testPlanTarget(Candidate{File: p.File, Module: p.Module, Layer: p.Layer}) {
			continue
		}
		key := string(p.ChangeType) + "\x00" + p.ElementID + "\x00" + p.File + "\x00" + p.Symbol
		checks[key] = cleanStrings(p.AcceptanceChecks)
	}
	out := append([]ProposalContract(nil), related...)
	for i, c := range out {
		if list := checks[string(c.ChangeType)+"\x00"+c.ElementID+"\x00"+c.File+"\x00"+c.Symbol]; len(list) > 0 {
			out[i].AcceptanceChecks = append([]string(nil), list...)
		}
	}
	return out
}

// documentedRuleLines quotes the documentation that each changed element or
// flow adds or rewrites (at most four sentences per change). The text comes
// from the BPMN input, so it is the modeller's own statement of the change,
// not an evaluation reference.
func documentedRuleLines(b EvidenceBundle, decisions []CandidateDecision) []string {
	seen := map[string]bool{}
	var out []string
	total := 0
	for _, d := range decisions {
		key := string(d.ChangeType) + "\x00" + d.ElementID
		if seen[key] {
			continue
		}
		seen[key] = true
		var rules []string
		for _, sentence := range planSentences(changedDocumentation(b, d.ChangeType, d.ElementID)) {
			sentence = strings.TrimSpace(sentence)
			if sentence != "" && len(rules) < 4 {
				rules = append(rules, strconv.Quote(strings.TrimSuffix(sentence, ".")+"."))
			}
		}
		if len(rules) == 0 {
			continue
		}
		line := changeTitle(b, d.ChangeType, d.ElementID) + ": " + strings.Join(rules, " ")
		if total+len(line) > 1200 {
			break
		}
		total += len(line)
		out = append(out, line+";")
	}
	return out
}

// changedDocumentation returns the after-revision documentation of a changed
// element or flow when the change adds it or rewrites it; unchanged text is
// existing behaviour and returns "".
func changedDocumentation(b EvidenceBundle, changeType domain.ChangeType, elementID string) string {
	var before, after string
	for _, c := range b.Changes {
		if c.ChangeType != changeType || c.ElementID != elementID {
			continue
		}
		if c.Before != nil {
			before = c.Before.Documentation
		}
		if c.After != nil {
			after = c.After.Documentation
		}
		break
	}
	// A changed flow's element input carries its label or condition; its
	// documentation lives on the flow in the process graphs.
	if pc := b.ProcessContext; pc != nil && pc.After != nil && pc.After.Flows[elementID] != nil {
		after = pc.After.Flows[elementID].Documentation
		before = ""
		if pc.Before != nil && pc.Before.Flows[elementID] != nil {
			before = pc.Before.Flows[elementID].Documentation
		}
	}
	if strings.TrimSpace(after) == strings.TrimSpace(before) {
		return ""
	}
	return after
}

// changeTypeChecklist lists what a plan for each change type must settle.
// It names obligations of the BPMN change type, never project-specific code.
var changeTypeChecklist = map[domain.ChangeType]string{
	domain.AddTask:                "say what the new step reads and writes, where it runs inside the existing operation (same transaction and order), its result on success, and what happens when it fails (return the error, commit nothing); give an acceptance check for success and for failure.",
	domain.RemoveTask:             "remove the step's code path and its side effects (writes, audit entries, notifications) without breaking callers, and update the tests that assert it; give an acceptance check that the step no longer happens.",
	domain.ModifyTaskLabel:        "change user-visible text or codes only where the cited source exposes the label; otherwise plan NO_ACTION with evidence.",
	domain.ModifyTaskType:         "say who now triggers the step (user action through UI/API, or the system automatically) and which endpoint, permission or background call appears or disappears.",
	domain.ModifyActorRole:        "change the authorization check for the new role and remove access for the old one; give acceptance checks for an allowed and a denied role.",
	domain.AddGateway:             "state the condition and the data it reads; for every outgoing branch state the resulting status or outcome and every field the source writes on that path (status, reason, reviewer or actor, timestamps, audit entry); cover the case where evaluating the condition fails (read or query error: return the error, commit nothing); keep the existing branches' behaviour; give one acceptance check per branch plus the failure case.",
	domain.RemoveGateway:          "say which path becomes unconditional, remove the branch-specific outcome and its writes, and update the tests of the removed branch.",
	domain.ModifyGatewayCondition: "state the old and new condition and the data it reads, the outcome of each branch under the new condition, and the failure case of evaluating it; give an acceptance check per branch.",
	domain.ModifyGatewaySemantics: "say which branches must now run (exclusive, parallel or inclusive) and how completion of the required branches is checked before continuing.",
	domain.ModifySequenceFlow:     "state the new order of operations, the guard that enforces it (status precondition), and an acceptance check that the old order is rejected or no longer happens.",
	domain.AddDataRequirement:     "cover the field in request validation, persistence and response, with acceptance checks for missing and invalid input.",
	domain.RemoveDataRequirement:  "stop requiring the field in validation and processing while existing stored data stays readable; give an acceptance check that requests without it succeed.",
	domain.AddState:               "add the status value where statuses are defined and constrained (a new forward migration, never an edit of a historical one), and state the transitions into and out of it.",
	domain.ModifyTerminalOutcome:  "state the final status written, what is recorded with it (reason, actor, audit entry), and the tests that assert the new end state.",
}

var (
	sqlUpdateRe   = regexp.MustCompile(`(?is)\bUPDATE\s+([a-z_][a-z0-9_.]*)\s+SET\s+(.+?)(?:\bWHERE\b|\bRETURNING\b|$)`)
	sqlInsertRe   = regexp.MustCompile(`(?is)\bINSERT\s+INTO\s+([a-z_][a-z0-9_.]*)\s*\(([^)]*)\)`)
	setColumnRe   = regexp.MustCompile(`(?i)(?:^|,)\s*([a-z_][a-z0-9_]*)\s*=`)
	lineNumberRe  = regexp.MustCompile(`(?m)^\s*\d+\s*[:|]\s?`)
	identColumnRe = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
)

// sourceWriteFacts lists the table columns that cited SQL writes, so a plan
// does not claim a field "is not recorded" on a path the source covers.
func sourceWriteFacts(evidence []EvidenceItem) []string {
	cols := map[string][]string{}
	var tables []string
	add := func(table, col string) {
		table, col = strings.ToLower(table), strings.ToLower(strings.TrimSpace(col))
		if !identColumnRe.MatchString(col) {
			return
		}
		if _, ok := cols[table]; !ok {
			tables = append(tables, table)
		}
		for _, c := range cols[table] {
			if c == col {
				return
			}
		}
		cols[table] = append(cols[table], col)
	}
	for _, e := range evidence {
		text := lineNumberRe.ReplaceAllString(e.Excerpt, "")
		for _, m := range sqlUpdateRe.FindAllStringSubmatch(text, -1) {
			for _, c := range setColumnRe.FindAllStringSubmatch(m[2], -1) {
				add(m[1], c[1])
			}
		}
		for _, m := range sqlInsertRe.FindAllStringSubmatch(text, -1) {
			for _, c := range strings.Split(m[2], ",") {
				add(m[1], c)
			}
		}
	}
	var facts []string
	for _, t := range tables {
		if len(cols[t]) > 0 {
			facts = append(facts, fmt.Sprintf("%s: %s", t, strings.Join(cols[t], ", ")))
		}
	}
	return facts
}

func fileGroupFeedback(b EvidenceBundle, decisions []CandidateDecision, primary Candidate) []string {
	p := decisions[0]
	var lines []string
	if len(decisions) > 1 {
		var items []string
		for n, d := range decisions {
			target := ""
			if d.Symbol != "" {
				target = " at " + d.Symbol
			}
			rationale := singleLine(d.Rationale)
			if r := []rune(rationale); len(r) > 300 {
				rationale = string(r[:300]) + " ..."
			}
			items = append(items, fmt.Sprintf("(%d) %s %s%s: %s", n+1, d.ChangeType, changeTitle(b, d.ChangeType, d.ElementID), target, rationale))
		}
		symbol := ""
		if p.Symbol != "" {
			symbol = " symbol=" + p.Symbol
		}
		lines = append(lines, fmt.Sprintf("FILE-LEVEL PLAN: %s is the source owner for %d BPMN changes of ONE process revision: %s. Return exactly ONE plan, for change_type=%s element_id=%s file=%s%s, that implements every listed change together in this file; the host links the other changes to that plan, so return no separate item for them. Use one consistent set of names, error values, status values and audit codes across all edits, follow the cited source and the schema facts in related_proposals, keep unchanged sibling branches unchanged, name every listed change (by its BPMN name) in at least one proposed change and one acceptance check (combine related ones rather than dropping any), and stay within 8 proposed_changes, 8 acceptance_checks and 20 steps.", p.File, len(decisions), strings.Join(items, "; "), p.ChangeType, p.ElementID, p.File, symbol))
	}
	if testPlanTarget(primary) {
		// validateTestCrossFileEdit rejects a test plan that tells the reader to
		// edit production code; say so before the first turn, not after it.
		lines = append(lines, fmt.Sprintf("TEST FILE SCOPE: %s holds tests only. Plan only test code in this file: fixtures and setup, the call to the existing entry point, and the asserted outcomes. The production behavior is planned in a separate production-file proposal (see related_proposals); refer to it as the behavior under test and never write that a production file is to be modified, edited, updated or implemented. Assert the outcome that proposal states for each scenario (success or error, the status code when the test goes through an HTTP handler, stored state, audit), as listed in its target_behavior and acceptance_checks; never expect an error where it returns success, or the reverse.", p.File))
	}
	seen := map[string]bool{}
	for _, d := range decisions {
		check, ok := changeTypeChecklist[d.ChangeType]
		key := string(d.ChangeType) + "\x00" + d.ElementID
		if !ok || seen[key] {
			continue
		}
		seen[key] = true
		lines = append(lines, fmt.Sprintf("CHECKLIST %s %s: %s", d.ChangeType, changeTitle(b, d.ChangeType, d.ElementID), check))
	}
	if rules := documentedRuleLines(b, decisions); len(rules) > 0 {
		lines = append(lines, "BPMN DOCUMENTED RULES (documentation that the changed elements add or rewrite): "+strings.Join(rules, " ")+" Each quoted statement is a requirement of its change. Cover every statement this file owns in proposed_changes and acceptance_checks; when a statement names a failure and its outcome, plan that outcome and check it. Leave a statement that another file owns to that file's proposal.")
	}
	if facts := sourceWriteFacts(primary.Evidence); len(facts) > 0 {
		lines = append(lines, fmt.Sprintf("SOURCE WRITE FACTS: the cited SQL in %s writes %s. Do not state that one of these columns is not written or not recorded on a path that runs this statement; say what each changed path writes.", primary.File, strings.Join(facts, "; ")))
	}
	return lines
}

// directCallTestLine tells the planner of a Go test file without an HTTP layer
// what its assertions can observe. Production proposals often state the HTTP
// status a handler returns; a test that calls the store or service directly
// sees only the returned error.
func directCallTestLine(file string) string {
	return fmt.Sprintf("TEST LAYER FACT (parsed from source): no Go file in the package of %s imports net/http or an HTTP framework, so its tests call Go functions and methods directly and receive their returned values and errors; no HTTP response or status code exists in this file. Assert a failure as a returned error (err != nil, errors.Is, or the error message) together with the unchanged stored state, and a success as a nil error with the returned or stored result. Where a related proposal states an HTTP status for a scenario, assert the error or success that produces it instead of the status code.", file)
}

// directCallTestNote is the reviewer's form of the same fact.
func directCallTestNote(files []string) string {
	if len(files) == 0 {
		return ""
	}
	return fmt.Sprintf("TEST LAYER FACT (parsed from source): %s call Go functions directly and have no HTTP layer; a returned error (or nil) with the stored state is the complete outcome there, and it agrees with a production proposal's HTTP status for the same scenario when the error-or-success outcome matches. Do not ask these tests to assert HTTP status codes. ", quotedList(files))
}

func pointerEvidenceIDs(c Candidate, d CandidateDecision) []string {
	have := map[string]bool{}
	for _, e := range c.Evidence {
		have[e.ID] = true
	}
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		if have[id] && !seen[id] && len(out) < 6 {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, e := range c.Evidence {
		if sourceEvidenceType(e.Type) && strings.TrimSpace(e.Excerpt) != "" {
			add(e.ID)
			break
		}
	}
	for _, id := range d.EvidenceIDs {
		add(id)
	}
	if len(out) == 0 && len(c.Evidence) > 0 {
		add(c.Evidence[0].ID)
	}
	return out
}

// derivedFilePlan links another change's decision on the same file to the
// file's plan: a pointer for an edit, the same no-change finding otherwise.
func (e FocusedEngine) derivedFilePlan(s *AgentSession, canonical FilePlan, d CandidateDecision) (FilePlan, bool) {
	ci, k, ok := findDecisionCandidate(s.Bundle, d)
	if !ok {
		return FilePlan{}, false
	}
	cand := s.Bundle.Changes[ci].Candidates[k]
	base := canonical
	base.ChangeType, base.ElementID, base.Symbol = d.ChangeType, d.ElementID, d.Symbol
	base.Module, base.Layer = cand.Module, cand.Layer
	if strings.TrimSpace(d.Rationale) != "" {
		base.DesignRationale = d.Rationale
	}
	base.EvidenceIDs = pointerEvidenceIDs(cand, d)
	p := base
	switch canonical.Action {
	case domain.ActionModify, domain.ActionAdd, domain.ActionRemove:
		p = consolidatedPointer(base, canonical, changeTitle(s.Bundle, canonical.ChangeType, canonical.ElementID))
	}
	one := []FilePlan{p}
	if err := validatePlansWithTools(s.Bundle, consistencyDecisions(s.Decisions, one), "", one, e.Tools); err != nil {
		return p, false
	}
	return p, true
}

// fileGroupEvidence is the evidence a file-level Planner sees: what the
// Analyst cited for each change on this file first, the primary target's
// citations always kept (they validate its decision), then the remaining
// items up to the usual eight.
func fileGroupEvidence(b EvidenceBundle, decisions []CandidateDecision) []EvidenceItem {
	var pools [][]EvidenceItem
	var wants []map[string]bool
	for _, d := range decisions {
		ci, k, ok := findDecisionCandidate(b, d)
		if !ok {
			continue
		}
		want := map[string]bool{}
		for _, id := range d.EvidenceIDs {
			want[id] = true
		}
		pools = append(pools, b.Changes[ci].Candidates[k].Evidence)
		wants = append(wants, want)
	}
	var out []EvidenceItem
	seen := map[string]bool{}
	add := func(e EvidenceItem, limit int) {
		if !seen[e.ID] && len(out) < limit {
			seen[e.ID] = true
			out = append(out, e)
		}
	}
	const limit = 8
	for n, pool := range pools {
		for _, e := range pool {
			if wants[n][e.ID] {
				if n == 0 {
					add(e, len(pool)+limit) // the primary decision's citations are never dropped
				} else {
					add(e, limit)
				}
			}
		}
	}
	for _, pool := range pools {
		for _, e := range pool {
			add(e, limit)
		}
	}
	return out
}

// planFileTarget runs one Planner session for decisions[0]'s target. The
// other decisions are changes served by the same file; their BPMN changes are
// in the bundle as context and their source evidence joins the primary target.
// A non-nil error is an interruption that must pause the whole run.
func (e FocusedEngine) planFileTarget(ctx context.Context, id string, s *AgentSession, decisions []CandidateDecision) (*FilePlan, error) {
	primary := decisions[0]
	ci, k, ok := findDecisionCandidate(s.Bundle, primary)
	if !ok {
		return nil, nil
	}
	cand := s.Bundle.Changes[ci].Candidates[k]
	if len(decisions) > 1 {
		cand.Evidence = fileGroupEvidence(s.Bundle, decisions)
		// The run keeps every item it had plus the merged ones, so a plan
		// citing either still validates against the assembled bundle.
		mergeFocusedCandidate(&s.Bundle.Changes[ci], cand)
	}
	inGroup := map[string]bool{}
	for _, d := range decisions {
		inGroup[string(d.ChangeType)+"\x00"+d.ElementID] = true
	}
	input := s.Bundle
	input.Changes = nil
	for i, ch := range s.Bundle.Changes {
		if !inGroup[string(ch.ChangeType)+"\x00"+ch.ElementID] {
			continue
		}
		c := ch
		c.Candidates = nil
		if i == ci {
			c.Candidates = []Candidate{cand}
		}
		input.Changes = append(input.Changes, c)
	}
	input.ContextID, _ = ComputeContextID(input)
	feedback := fileGroupFeedback(s.Bundle, decisions, cand)
	if catalog, ok := e.Tools.(GoMemberCatalog); ok && testPlanTarget(cand) && catalog.GoMemberIndex().DirectCallTest(filepathSlash(cand.File)) {
		feedback = append(feedback, directCallTestLine(cand.File))
	}
	if line := switchPlannerLine(s.Bundle.ProcessContext); line != "" {
		feedback = append(feedback, line)
	}
	if line := redoPlannerLine(s.Bundle.ProcessContext); line != "" {
		feedback = append(feedback, line)
	}
	if line := skipPlannerLine(s.Bundle.ProcessContext); line != "" {
		feedback = append(feedback, line)
	}
	if line := nfcPlannerLine(s.Bundle.ProcessContext); line != "" {
		feedback = append(feedback, line)
	}
	var others []FilePlan
	for _, p := range s.Draft {
		if p.File != primary.File {
			others = append(others, p)
		}
	}
	related := BuildProposalContracts(append(others, e.planningContextPlans(input)...), nil)
	if testPlanTarget(cand) {
		related = withProductionChecks(related, others)
	}
	budget := AgentBudget{MaxTurns: 4, MaxTools: 0, MaxRevisions: 0, MaxDiscoveries: 0}
	run := func(in EvidenceBundle, childID string) (AgentSession, error) {
		var child AgentSession
		var err error
		for attempt := 0; ; attempt++ {
			child, err = (AgentEngine{
				Model:            e.Model,
				Tools:            e.Tools,
				Store:            e.Store,
				InitialDecisions: []CandidateDecision{primary},
				InitialFeedback:  feedback,
				RelatedProposals: related,
				DeferReview:      true,
				Budget:           budget,
			}).Run(ctx, childID, in)
			if !errors.Is(err, ErrAgentModelOutput) || child.Status != "PAUSED" || attempt >= 2 || child.Turns >= budget.MaxTurns || ctx.Err() != nil {
				return child, err
			}
		}
	}
	// id (at most 40) + "-fp-" + 12 + "c" (compact) + "-replan" stays within 64.
	childID := fmt.Sprintf("%s-fp-%s", id, agentDigest([]any{"file-plan-v1", input.ContextID, decisions, feedback, related})[:12])
	s.ActiveChildID = childID
	child, err := run(input, childID)
	s.Turns += child.Turns
	if (err != nil || !child.AwaitingCombinedReview) && capacityLimitedChild(child, err) && input.ProcessContext != nil && ctx.Err() == nil {
		compact := input
		compact.ProcessContext = nil
		compact.ContextID, _ = ComputeContextID(compact)
		childID += "c"
		child, err = run(compact, childID)
		s.Turns += child.Turns
	}
	if err != nil && child.Status == "PAUSED" && !errors.Is(err, ErrAgentModelOutput) && !errors.Is(err, ErrAgentContextLimit) && !errors.Is(err, ErrAgentOutputLimit) {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if !child.AwaitingCombinedReview {
		if len(decisions) > 1 {
			// A rejected file group is split into one plan per change by the
			// caller; a group replan costs a full turn budget and has not
			// recovered such groups in recorded runs.
			return nil, nil
		}
		replanned, ok := e.replanRejectedBatch(ctx, childID, child, related)
		s.Turns += replanned.Turns
		if !ok {
			return nil, nil
		}
		child = replanned
	}
	for _, p := range child.Draft {
		if p.ChangeType == primary.ChangeType && p.ElementID == primary.ElementID && p.File == primary.File && p.Symbol == primary.Symbol {
			adoptCalledTargets(s, child)
			plan := p
			return &plan, nil
		}
	}
	return nil, nil
}

// changeAnalysis is what the Analyst sessions of one BPMN change produced.
// It is merged into the run in change order, so parallel analysis gives the
// same assembled session as sequential analysis with the same waves.
type changeAnalysis struct {
	candidates    []Candidate
	decisions     []CandidateDecision
	observations  []ToolObservation
	issues        []string
	seeded        map[string]bool
	turns, tools  int
	batches       int
	prepared      int
	needingReview int
	processed     int
	extraBatches  int
	pauseMessage  string
	pauseErr      error
	pauseFeedback []string
	pauseRole     AgentRole
}

func cloneSourceSeen(seen map[string][]EvidenceItem) map[string][]EvidenceItem {
	out := make(map[string][]EvidenceItem, len(seen))
	for k, v := range seen {
		out[k] = append([]EvidenceItem(nil), v...)
	}
	return out
}

// analyzeChange runs the Analyst batches of one change (with a capacity split
// and one reserve supplement). seen is private to this call. onBatch, when
// set, is told about each batch before it runs (sequential progress only).
func (e FocusedEngine) analyzeChange(ctx context.Context, id string, i int, original EvidenceBundle, budget AgentBudget, seen map[string][]EvidenceItem, onBatch func(childID string) error) changeAnalysis {
	change := original.Changes[i]
	pc := original.ProcessContext
	r := changeAnalysis{seeded: map[string]bool{}}
	for _, c := range change.Candidates {
		for _, ev := range c.Evidence {
			r.seeded[ev.ID] = true
		}
	}
	local := change
	local.Candidates = append([]Candidate(nil), change.Candidates...)
	for k := range local.Candidates {
		// mergeFocusedCandidate appends evidence; never into the shared bundle.
		local.Candidates[k].Evidence = append([]EvidenceItem(nil), local.Candidates[k].Evidence...)
	}
	initial, reserve := e.seedCandidatesWithContext(pc, change.Candidates)
	batches := focusedSeedBatches(initial)
	supplemented := false
	for position := 0; position < len(batches); position++ {
		if cause := ctx.Err(); cause != nil {
			r.pauseMessage, r.pauseErr = "Focused review interrupted; completed candidate batches are preserved.", cause
			return r
		}
		seeds := prepackSourceEvidence(batches[position], seen)
		childID := fmt.Sprintf("%s-fa-%d-%s", id, i, agentDigest(seeds)[:8])
		if onBatch != nil {
			if err := onBatch(childID); err != nil {
				r.pauseMessage, r.pauseErr = "Focused review checkpoint failed.", err
				return r
			}
		}
		input := original
		input.Changes = []ChangeInput{change}
		input.Changes[0].Candidates = append([]Candidate(nil), seeds...)
		input.ContextID, _ = ComputeContextID(input)
		analyst := AgentEngine{Model: e.Model, Tools: e.Tools, Store: e.Store, Budget: budget, AnalysisOnly: true, InspectWeak: len(seeds) > 0, RelatedProposals: BuildProposalContracts(e.planningContextPlans(input), nil)}
		if e.fast() {
			// The host reads what inspection would have read, before the
			// Analyst's single turn; the Analyst gets no tools of its own.
			var read []ToolObservation
			input, read = e.precollectSource(ctx, input, budget.MaxTools)
			r.tools += len(read)
			for _, o := range read {
				o.Request.ChangeIndex = i
				r.observations = append(r.observations, o)
			}
			analyst.InspectWeak = false
			analyst.Budget = AgentBudget{MaxTurns: 3, MaxTools: 0, MaxRevisions: 0, MaxDiscoveries: 0}
			if guidance := strings.TrimSpace(patternAssessmentGuidance(pc)); guidance != "" && len(read) > 0 {
				// The single turn sees the host-read source; give it the pattern
				// guidance the inspecting strategies add when they reassess.
				analyst.InitialFeedback = []string{"Assess the candidates using the source read above. " + guidance}
			}
			childID = fmt.Sprintf("%s-ff-%d-%s", id, i, agentDigest(input.Changes[0].Candidates)[:8])
		}
		child, runErr := analyst.Run(ctx, childID, input)
		r.turns += child.Turns
		r.tools += child.Tools
		for _, o := range child.Observations {
			o.Request.ChangeIndex = i
			r.observations = append(r.observations, o)
		}
		if capacityLimitedChild(child, runErr) && len(seeds) > 1 {
			middle := len(seeds) / 2
			next := [][]Candidate{batches[position][:middle], batches[position][middle:]}
			batches = append(append(batches[:position:position], next...), batches[position+1:]...)
			r.extraBatches++
			position--
			continue
		}
		if runErr != nil && child.Status != "NEEDS_REVIEW" && child.Status != "COMPLETE" {
			r.pauseMessage, r.pauseErr, r.pauseFeedback, r.pauseRole = fmt.Sprintf("Focused analysis of BPMN change %d interrupted; resume to continue.", i+1), runErr, child.Feedback, child.Role
			return r
		}
		r.batches++
		r.processed += len(seeds)
		if child.Status == "COMPLETE" && len(child.Bundle.Changes) == 1 {
			for _, candidate := range child.Bundle.Changes[0].Candidates {
				mergeFocusedCandidate(&local, candidate)
				r.candidates = append(r.candidates, candidate)
				rememberSourceEvidence(seen, candidate, r.seeded)
			}
			for _, d := range child.Decisions {
				if !hasFocusedDecision(r.decisions, d) {
					r.decisions = append(r.decisions, d)
				}
			}
			r.prepared++
		} else {
			r.issues = append(r.issues, fmt.Sprintf("Focused analysis of %s/%s produced no candidate decisions.", change.ChangeType, change.ElementID))
			r.issues = append(r.issues, child.Feedback...)
			r.needingReview++
		}
		if position == len(batches)-1 && !supplemented && len(reserve) > 0 {
			pseudo := relevantPseudoPlans(local, r.decisions)
			if extra := lightSupplement(pc, change.Candidates, initial, reserve, pseudo); len(extra) > 0 {
				batches = append(batches, focusedSeedBatches(extra)[0])
				r.extraBatches++
			}
			supplemented = true
		}
	}
	return r
}

// RefineTargets applies the host's exact-fact rules to the Analyst's verdicts
// before file planning: join-only targets, import-graph reach per BPMN change,
// coverage promotion of a WEAK test and discovery of the test that exercises
// a planned file no offered test reaches. Discovered tests join the returned
// bundle; the input bundle and decisions are not modified.
func (e FocusedEngine) RefineTargets(ctx context.Context, b EvidenceBundle, decisions []CandidateDecision) (EvidenceBundle, []CandidateDecision) {
	b.Changes = append([]ChangeInput(nil), b.Changes...)
	for i := range b.Changes {
		b.Changes[i].Candidates = append([]Candidate(nil), b.Changes[i].Candidates...)
	}
	decisions = demoteJoinOnlyTargets(b, decisions)
	decisions = demoteUnreachedTargets(b, decisions, e.Tools)
	decisions = promoteCoverageTests(b, decisions, e.Tools)
	decisions = e.discoverCoverageTests(ctx, &b, decisions)
	return b, decisions
}

// runFilePlans is the "file" strategy: Analyst sessions per change (seeded
// with source read for earlier changes), then one Planner session per file.
// With AnalystParallel > 1, changes are analysed in waves of that size; a
// wave sees the source read by earlier waves. It returns the issues to
// report; stop means the run paused and out/err are what Run must return.
func (e FocusedEngine) runFilePlans(ctx context.Context, id string, original EvidenceBundle, s *AgentSession, budget AgentBudget, pause focusedPause) (issues []string, stop bool, out AgentSession, err error) {
	sourceSeen := map[string][]EvidenceItem{}
	wave := e.AnalystParallel
	if wave < 1 {
		wave = 1
	}
	if wave > MaxAnalystParallel {
		wave = MaxAnalystParallel
	}
	analysis := original
	analysis.ProcessContext = s.Bundle.ProcessContext
	for start := 0; start < len(original.Changes); start += wave {
		stopAt := min(start+wave, len(original.Changes))
		if cause := ctx.Err(); cause != nil {
			out, err = pause("Focused review interrupted; completed candidate batches are preserved.", cause)
			return nil, true, out, err
		}
		s.Role = Analyst
		if stopAt-start == 1 {
			s.ProgressMessage = fmt.Sprintf("Analysis of BPMN change %d/%d: inspect source and decide targets.", start+1, len(original.Changes))
		} else {
			s.ProgressMessage = fmt.Sprintf("Analysis of BPMN changes %d-%d/%d in parallel: inspect source and decide targets.", start+1, stopAt, len(original.Changes))
		}
		s.ActiveChildID = ""
		if saveErr := e.Store.Save(ctx, *s); saveErr != nil {
			return nil, true, *s, saveErr
		}
		results := make([]changeAnalysis, stopAt-start)
		if stopAt-start == 1 {
			onBatch := func(childID string) error {
				s.ActiveChildID = childID
				return e.Store.Save(ctx, *s)
			}
			results[0] = e.analyzeChange(ctx, id, start, analysis, budget, cloneSourceSeen(sourceSeen), onBatch)
		} else {
			var wg sync.WaitGroup
			for k := range results {
				wg.Add(1)
				go func(k int, seen map[string][]EvidenceItem) {
					defer wg.Done()
					results[k] = e.analyzeChange(ctx, id, start+k, analysis, budget, seen, nil)
				}(k, cloneSourceSeen(sourceSeen))
			}
			wg.Wait()
		}
		var paused *changeAnalysis
		for k, r := range results {
			i := start + k
			s.Turns += r.turns
			s.Tools += r.tools
			s.Observations = append(s.Observations, r.observations...)
			for _, candidate := range r.candidates {
				mergeFocusedCandidate(&s.Bundle.Changes[i], candidate)
				rememberSourceEvidence(sourceSeen, candidate, r.seeded)
			}
			for _, d := range r.decisions {
				if !hasFocusedDecision(s.Decisions, d) {
					s.Decisions = append(s.Decisions, d)
				}
			}
			issues = append(issues, r.issues...)
			s.FocusedReview.BatchesTotal += r.extraBatches
			s.FocusedReview.BatchesReviewed += r.batches
			s.FocusedReview.BatchesPrepared += r.prepared
			s.FocusedReview.BatchesNeedingReview += r.needingReview
			s.FocusedReview.CandidatesProcessed += r.processed
			if r.pauseErr != nil && paused == nil {
				paused = &results[k]
			}
		}
		if paused != nil {
			if paused.pauseRole != "" {
				s.Role = paused.pauseRole
			}
			out, err = pause(paused.pauseMessage, paused.pauseErr, paused.pauseFeedback...)
			return nil, true, out, err
		}
	}
	batchIndex := s.FocusedReview.BatchesReviewed

	s.Bundle, s.Decisions = e.RefineTargets(ctx, s.Bundle, s.Decisions)
	groups := fileGroups(s.Bundle, s.Decisions)
	s.FocusedReview.BatchesTotal += len(groups)
	// Later file kinds follow the plans made before them: frontend code the
	// server plans it calls (route facts), tests what the production plans
	// edit (plans and call facts). Each stage runs once, before the first
	// group of its rank, and the groups it leaves are planned next.
	stages := []struct {
		rank  int
		apply func()
	}{
		{clientGroupRank, func() { s.Decisions = e.ConnectFrontendTargets(s.Bundle, s.Decisions, s.Draft) }},
		{testGroupRank, func() { s.Decisions = e.RetargetTests(ctx, &s.Bundle, s.Decisions, s.Draft) }},
	}
	next := 0
	for gi := 0; ; gi++ {
		for next < len(stages) && (gi >= len(groups) || groups[gi].Rank >= stages[next].rank) && ctx.Err() == nil {
			stages[next].apply()
			var later []fileGroup
			for _, g := range fileGroups(s.Bundle, s.Decisions) {
				if g.Rank >= stages[next].rank {
					later = append(later, g)
				}
			}
			s.FocusedReview.BatchesTotal += len(later) - (len(groups) - min(gi, len(groups)))
			groups = append(groups[:gi:gi], later...)
			next++
		}
		if gi >= len(groups) {
			break
		}
		g := groups[gi]
		if cause := ctx.Err(); cause != nil {
			out, err = pause("Focused file planning interrupted; completed analyses and file plans are preserved.", cause)
			return nil, true, out, err
		}
		s.Role = Planner
		s.ProgressMessage = fmt.Sprintf("File plan %d/%d: %s for %d BPMN change(s).", gi+1, len(groups), g.File, len(g.Decisions))
		if saveErr := e.Store.Save(ctx, *s); saveErr != nil {
			return nil, true, *s, saveErr
		}
		var plans []FilePlan
		pending := g.Decisions
		if len(g.Decisions) > 1 {
			canonical, planErr := e.planFileTarget(ctx, id, s, g.Decisions)
			if planErr != nil {
				out, err = pause(fmt.Sprintf("Focused file plan %d interrupted; resume to continue.", gi+1), planErr)
				return nil, true, out, err
			}
			if canonical != nil {
				plans = append(plans, *canonical)
				pending = nil
				for _, d := range g.Decisions[1:] {
					if derived, ok := e.derivedFilePlan(s, *canonical, d); ok {
						plans = append(plans, derived)
					} else {
						pending = append(pending, d)
					}
				}
			}
		}
		for _, d := range pending {
			plan, planErr := e.planFileTarget(ctx, id, s, []CandidateDecision{d})
			if planErr != nil {
				out, err = pause(fmt.Sprintf("Focused file plan %d interrupted; resume to continue.", gi+1), planErr)
				return nil, true, out, err
			}
			if plan == nil {
				issues = append(issues, fmt.Sprintf("No valid file plan for %s/%s in %s; inspect its checkpoint.", d.ChangeType, d.ElementID, d.File))
				continue
			}
			plans = append(plans, *plan)
		}
		for _, p := range plans {
			if !hasFocusedPlan(s.Draft, p) {
				s.Draft = append(s.Draft, p)
			}
		}
		batchIndex++
		s.FocusedReview.BatchesReviewed = batchIndex
		if len(plans) > 0 {
			s.FocusedReview.BatchesPrepared++
		} else {
			s.FocusedReview.BatchesNeedingReview++
		}
	}
	s.ActiveChildID = ""
	return issues, false, AgentSession{}, nil
}
