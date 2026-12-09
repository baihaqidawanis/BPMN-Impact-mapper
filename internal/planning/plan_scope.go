package planning

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

var diagramTaskEdit = regexp.MustCompile(`(?i)\b(add|insert|create)\s+(a\s+)?(new\s+)?(user|service|manual|send|receive|script|business rule)\s+task\b`)
var diagramModelEdit = regexp.MustCompile(`(?i)\b(edit|modify|update)\s+(the\s+)?(bpmn|workflow xml)\b`)

// Match an instruction to author diagram nodes, not a description of what a
// developer should document or implement in service code.
var diagramNodeEdit = regexp.MustCompile(`(?i)^(add|insert|create)\s+(a\s+|an\s+|the\s+)?(new\s+)?(BPMN\s+(element|gateway|sequence flow)|gateway element)\b`)

// Model-element recipes copied from the BPMN diff instead of code edits:
// "Add a new gateway 'X' that ...", "Add X gateway to route ...", "Update the
// sequence flow for 'Approve' ...", "Modify the 'Y' task label to ...". They
// name diagram elements, not functions, so a developer cannot apply them.
var diagramRecipeEdit = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^(add|insert|create)\s+(a\s+|an\s+|the\s+)?(new\s+)?(gateway|task|sequence\s+flow)\s+['"` + "`" + `(]`),
	regexp.MustCompile(`(?i)^(add|insert|create)\s+['"` + "`" + `]?[A-Za-z][A-Za-z0-9_]*['"` + "`" + `]?\s+(gateway|task)\b`),
	regexp.MustCompile(`(?i)^(update|modify|change|rewire)\s+(the\s+)?sequence\s+flows?\b`),
	regexp.MustCompile(`(?i)^(update|modify|change|rename)\b.{0,80}\btask\s+label\b`),
}

func isDiagramRecipe(step string) bool {
	step = strings.TrimLeft(strings.TrimSpace(step), "0123456789.)-* ")
	for _, re := range diagramRecipeEdit {
		if re.MatchString(step) {
			return true
		}
	}
	return false
}

// A diagram-edit recipe assigned to an implementation/doc file cannot implement
// a blueprint change. This guard only catches explicit, high-confidence cases;
// semantic source correctness still requires review.
func validatePlanScope(p FilePlan) error {
	return validatePlanScopeWithContext(nil, Candidate{}, p)
}

func validatePlanScopeWithContext(pc *domain.ProcessContext, candidate Candidate, p FilePlan) error {
	return validatePlanScopeWithTools(pc, candidate, p, nil)
}

func validatePlanScopeWithTools(pc *domain.ProcessContext, candidate Candidate, p FilePlan, tools SourceTools) error {
	ext := strings.ToLower(path.Ext(p.File))
	if ext == ".bpmn" || ext == ".xml" {
		return nil
	}
	steps := append(append([]string{}, p.Steps...), p.ProposedChanges...)
	authoring := false
	for _, step := range steps {
		if diagramNodeEdit.MatchString(strings.TrimSpace(step)) || isDiagramRecipe(step) {
			authoring = true
			break
		}
	}
	text := strings.Join(steps, " ")
	lower := strings.ToLower(text)
	if authoring || diagramModelEdit.MatchString(text) || (diagramTaskEdit.MatchString(text) && (strings.Contains(lower, "bpmn") || strings.Contains(lower, "flow connections"))) {
		return fmt.Errorf("%w: diagram-edit steps are assigned to non-diagram file %q; plan its software or documentation changes instead of modifying the supplied BPMN", ErrAgentPlanIncomplete, p.File)
	}
	if err := validateFrontendBackendMismatch(p); err != nil {
		return err
	}
	if err := validateTestCrossFileEdit(p); err != nil {
		return err
	}
	if err := validateCrossSubmoduleEntityMismatch(pc, candidate, p); err != nil {
		return err
	}
	reachCandidate := candidate
	if reachCandidate.File == "" {
		reachCandidate.File, reachCandidate.Layer = p.File, p.Layer
	}
	domainCalled := isDomainSourcePath(p.File, p.Layer) && reachedByProduction(tools, reachCandidate)
	if err := validateSwitchScopeWithCaller(pc, p, domainCalled); err != nil {
		return err
	}
	if err := validateCrossRequestNFCScopeWithCaller(pc, p, domainCalled); err != nil {
		return err
	}
	if err := validateForeignTableEdit(tools, p); err != nil {
		return err
	}
	if err := validateForeignFunctionEdit(tools, p); err != nil {
		return err
	}
	return validateTestOnlyDomainMethodEdit(tools, p)
}

// GoFuncFileCatalog is optionally implemented by SourceTools. It lists the Go
// production files that declare a function or method of a name.
type GoFuncFileCatalog interface {
	GoFuncFiles(name string) []string
}

// validateForeignFunctionEdit rejects an edit of a Go production file whose
// plan names, in code spans or as its symbol, functions that only other files
// declare and none this file declares: the plan describes a change of those
// files. A plan that names one function of its own file gets no verdict.
func validateForeignFunctionEdit(tools SourceTools, p FilePlan) error {
	if (p.Action != domain.ActionModify && p.Action != domain.ActionAdd) || isTestSourcePath(p.File) ||
		!strings.HasSuffix(strings.ToLower(p.File), ".go") {
		return nil
	}
	decls, ok := tools.(GoDeclCatalog)
	index, ok2 := tools.(GoFuncFileCatalog)
	if !ok || !ok2 {
		return nil
	}
	own := map[string]bool{}
	for _, name := range decls.GoFuncNames(p.File) {
		own[name] = true
	}
	if len(own) == 0 {
		return nil
	}
	words := []string{}
	if symbol := strings.TrimSpace(p.Symbol); symbol != "" {
		words = append(words, planIdentifier.FindAllString(symbol, -1)...)
	}
	for _, text := range append(append([]string{p.Summary}, p.ProposedChanges...), p.Steps...) {
		for _, span := range planCodeSpan.FindAllStringSubmatch(text, -1) {
			if !strings.ContainsAny(span[1], `/\`) {
				words = append(words, planIdentifier.FindAllString(span[1], -1)...)
			}
		}
	}
	foreign := map[string]bool{}
	for _, word := range words {
		if own[word] {
			return nil
		}
		if len(index.GoFuncFiles(word)) > 0 {
			foreign[word] = true
		}
	}
	if len(foreign) == 0 {
		return nil
	}
	list := make([]string, 0, len(foreign))
	for name := range foreign {
		list = append(list, name)
	}
	sort.Strings(list)
	return fmt.Errorf("%w: the plan for %q changes %s, which other files declare, and names no function of this file, so the change does not go here; return NO_CHANGE (NO_ACTION) with empty edits for this file and keep the change in the file that declares it", ErrAgentPlanIncomplete, p.File, strings.Join(list, ", "))
}

// SQLTableUseCatalog is optionally implemented by SourceTools. It lists the
// tables of the migration schema a source file names; known is false for a
// file the snapshot does not hold.
type SQLTableUseCatalog interface {
	SQLTableUse(file string) (named map[string]bool, known bool)
}

// validateForeignTableEdit rejects an edit of Go production code that
// queries the database when its plan works on a schema table this file's
// code never names: the queries of that table live in another file, which is
// where the change goes. Tables count only in code spans of the plan; a new
// table is not in the schema, and a file that names no table gets no verdict.
func validateForeignTableEdit(tools SourceTools, p FilePlan) error {
	if (p.Action != domain.ActionModify && p.Action != domain.ActionAdd) || isTestSourcePath(p.File) ||
		!strings.HasSuffix(strings.ToLower(p.File), ".go") {
		return nil
	}
	uses, ok := tools.(SQLTableUseCatalog)
	schema, ok2 := tools.(SchemaTableCatalog)
	if !ok || !ok2 {
		return nil
	}
	named, known := uses.SQLTableUse(p.File)
	if !known || len(named) == 0 {
		return nil
	}
	tables := map[string]bool{}
	for _, t := range schema.SchemaTables() {
		tables[t.Name] = true
	}
	foreign := map[string]bool{}
	texts := append([]string{p.Summary, p.CurrentBehavior, p.TargetBehavior}, p.ProposedChanges...)
	for _, text := range append(texts, p.Steps...) {
		for _, span := range planCodeSpan.FindAllStringSubmatch(text, -1) {
			if strings.ContainsAny(span[1], `/\`) {
				continue
			}
			for _, word := range planIdentifier.FindAllString(span[1], -1) {
				if w := strings.ToLower(word); tables[w] && !named[w] {
					foreign[w] = true
				}
			}
		}
	}
	if len(foreign) == 0 {
		return nil
	}
	list := make([]string, 0, len(foreign))
	for t := range foreign {
		list = append(list, t)
	}
	sort.Strings(list)
	return fmt.Errorf("%w: the plan for %q works on table %s, which no query of this file names (another file queries it), so the change does not go here; return NO_CHANGE (NO_ACTION) with empty edits for this file and keep the change in the code that queries that table", ErrAgentPlanIncomplete, p.File, strings.Join(list, ", "))
}

// validateTestOnlyDomainMethodEdit rejects a runtime edit of a Go function or
// method declared in a domain file when no production code names it. The
// import graph decides reach per package; a package production imports can
// still hold a method only tests call, and editing it changes no process
// behaviour. A symbol the file does not declare, or a snapshot that cannot
// rule a use out, gets no verdict.
func validateTestOnlyDomainMethodEdit(tools SourceTools, p FilePlan) error {
	if (p.Action != domain.ActionModify && p.Action != domain.ActionAdd) || !isDomainSourcePath(p.File, p.Layer) ||
		isTestSourcePath(p.File) || !strings.HasSuffix(strings.ToLower(p.File), ".go") {
		return nil
	}
	decls, ok := tools.(GoDeclCatalog)
	uses, ok2 := tools.(GoNameUseCatalog)
	name := strings.TrimSpace(p.Symbol)
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	if !ok || !ok2 || name == "" {
		return nil
	}
	declared := false
	for _, n := range decls.GoFuncNames(p.File) {
		declared = declared || n == name
	}
	if !declared {
		return nil
	}
	if used, known := uses.GoProductionNameUse(name); used || !known {
		return nil
	}
	return fmt.Errorf("%w: %q declares %s, which no production code names (only tests call it), so editing it changes no process behaviour; return NO_CHANGE (NO_ACTION) with empty edits for it and keep the change in the production code that runs the step", ErrAgentPlanIncomplete, p.File, p.Symbol)
}

func isTestSourcePath(file string) bool {
	lf := strings.ToLower(strings.ReplaceAll(file, "\\", "/"))
	return strings.HasSuffix(lf, "_test.go") ||
		strings.Contains("/"+lf, "/test/") ||
		strings.Contains("/"+lf, "/tests/") ||
		strings.Contains(lf, ".test.") ||
		strings.Contains(lf, ".spec.")
}

func isDomainSourcePath(file, layer string) bool {
	lf := strings.ToLower(strings.ReplaceAll(file, "\\", "/"))
	return layer == "domain" || strings.Contains("/"+lf, "/domain/")
}

// CalledTarget records a verified (file, symbol) pair proven by the static
// in-memory call-graph to have at least one external non-test production caller.
type CalledTarget struct {
	File   string `json:"file"`
	Symbol string `json:"symbol,omitempty"`
}

func appendCalledTarget(list []CalledTarget, target CalledTarget) []CalledTarget {
	for _, existing := range list {
		if existing.File == target.File && existing.Symbol == target.Symbol {
			return list
		}
	}
	return append(list, target)
}

// adoptCalledTargets keeps the production-reach facts a child session recorded
// when its plans were validated. The run that takes those plans over exports
// them later without an import graph, so without the facts the export rejects
// a plan the child accepted.
func adoptCalledTargets(s *AgentSession, child AgentSession) {
	for _, target := range child.ProductionCalledTargets {
		s.ProductionCalledTargets = appendCalledTarget(s.ProductionCalledTargets, target)
	}
}

func normalizeScopePath(p string) string {
	return strings.ToLower(strings.TrimPrefix(path.Clean(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")), "./"))
}

// candidateHasProductionCaller checks the static in-memory call-graph
// (ProductionCallerCatalog) when available, falling back strictly to CALLED_BY*
// evidence carrying an explicit, non-empty, external non-test caller location.
// Empty caller locations and IMPLEMENTS_INTERFACE alone are NOT treated as
// proven production calls.
func candidateHasProductionCaller(tools SourceTools, c Candidate) bool {
	if tools != nil {
		if catalog, ok := tools.(ProductionCallerCatalog); ok {
			if catalog.HasProductionCaller(c.File, c.Symbol) {
				return true
			}
		}
	}
	targetNorm := normalizeScopePath(c.File)
	for _, ev := range c.Evidence {
		if !strings.HasPrefix(ev.Type, "CALLED_BY") {
			continue
		}
		loc := strings.TrimSpace(ev.Location)
		if idx := strings.LastIndex(loc, ":"); idx > 0 {
			loc = loc[:idx]
		}
		if loc == "" || isTestSourcePath(loc) {
			continue
		}
		if targetNorm != "" && normalizeScopePath(loc) == targetNorm {
			continue
		}
		return true
	}
	return false
}

// candidateNeedsDomainCallerCheck identifies /domain/ candidates carrying weak
// interface/caller hints (IMPLEMENTS_INTERFACE or locationless CALLED_BY) that
// are worth retaining as reserve candidates for inspection without treating
// them as already proven production-called.
func candidateNeedsDomainCallerCheck(c Candidate) bool {
	if !isDomainSourcePath(c.File, c.Layer) {
		return false
	}
	for _, ev := range c.Evidence {
		if ev.Type == "IMPLEMENTS_INTERFACE" || strings.HasPrefix(ev.Type, "CALLED_BY") {
			return true
		}
	}
	return false
}

// sessionCallerCatalog implements SourceTools + ProductionCallerCatalog from
// persisted AgentSession facts (ProductionCalledTargets + find_callers
// observations) matched strictly by (file, symbol) so reloaded ChangePlan()
// enforces the exact same rule as initial apply().
type sessionCallerCatalog struct {
	targets      []CalledTarget
	observations []ToolObservation
}

func (sessionCallerCatalog) Identity() string { return "session-caller-catalog" }
func (sessionCallerCatalog) Execute(context.Context, ToolRequest) (ToolResult, error) {
	return ToolResult{}, nil
}
func (s sessionCallerCatalog) HasProductionCaller(file, symbol string) bool {
	for _, t := range s.targets {
		if t.File == file && t.Symbol == symbol {
			return true
		}
	}
	for _, obs := range s.observations {
		if obs.Request.Name != "find_callers" || obs.Result.Error != "" || obs.Request.File != file {
			continue
		}
		if obs.Request.Symbol != symbol {
			continue
		}
		for _, c := range obs.Result.Candidates {
			if c.File != file && !isTestSourcePath(c.File) {
				return true
			}
		}
	}
	return false
}

// File names may be wrapped in backticks or single/double quotes, and the verb
// may precede a quoted symbol: "Modify the 'TransitionRequest' function in
// 'backend/.../store.go' to ...".
const quoteOpt = `['"` + "`" + `]?`

var testCrossProdGoEditRe = regexp.MustCompile(`(?i)\b(?:in\s+` + quoteOpt + `([a-z0-9_./-]+\.go)` + quoteOpt + `\s*,\s*(?:modify|edit|update|add|insert|implement|change)\b|(?:modify|edit|update)\s+` + quoteOpt + `([a-z0-9_./-]+\.go)` + quoteOpt + `|(?:implement|modify|edit|update|change)\b[^.;\n]{0,60}?\bin\s+` + quoteOpt + `([a-z0-9_./-]+\.go)` + quoteOpt + `)`)

func validateTestCrossFileEdit(p FilePlan) error {
	if p.Action == domain.ActionNoAction {
		return nil
	}
	normTarget := strings.ToLower(strings.ReplaceAll(p.File, "\\", "/"))
	if p.Layer != "test" && !strings.HasSuffix(normTarget, "_test.go") {
		return nil
	}
	for _, step := range append(append([]string{}, p.ProposedChanges...), p.Steps...) {
		m := testCrossProdGoEditRe.FindStringSubmatch(step)
		if len(m) == 0 {
			continue
		}
		rawRef := ""
		for _, g := range m[1:] {
			if g != "" {
				rawRef = g
				break
			}
		}
		if rawRef == "" {
			continue
		}
		ref := strings.ToLower(strings.ReplaceAll(rawRef, "\\", "/"))
		if ref != normTarget && !strings.HasSuffix(ref, "_test.go") {
			return fmt.Errorf("%w: test plan %q instructs editing production file %q (offending text: %q); keep all proposed changes and steps scoped strictly to test cases inside %q", ErrAgentPlanIncomplete, p.File, rawRef, compactSnippet(step, 150), p.File)
		}
	}
	return nil
}

var nonFrontendStepPrefix = regexp.MustCompile(`(?i)^(?:backend(?:\s+service)?|server(?:\s+handler)?|database|sql|migration|test|unit\s+test|integration\s+test)\s*:`)

func validateFrontendBackendMismatch(p FilePlan) error {
	if p.Action == "NO_ACTION" {
		return nil
	}
	ext := strings.ToLower(path.Ext(p.File))
	isFrontend := p.Layer == "frontend" || ext == ".tsx" || ext == ".jsx" || ext == ".vue" || ext == ".svelte"
	if !isFrontend || strings.Contains(strings.ToLower(p.File), ".test.") || strings.Contains(strings.ToLower(p.File), ".spec.") {
		return nil
	}
	items := cleanStrings(p.ProposedChanges)
	if len(items) == 0 {
		items = cleanStrings(p.Steps)
	}
	if len(items) == 0 {
		return nil
	}
	backendPrefixed := 0
	for _, item := range items {
		if nonFrontendStepPrefix.MatchString(strings.TrimSpace(item)) {
			backendPrefixed++
		}
	}
	if backendPrefixed == len(items) {
		return fmt.Errorf("%w: frontend target %q contains only backend/test steps; return NO_CHANGE with empty edits if this UI file needs no code change", ErrAgentPlanIncomplete, p.File)
	}
	return nil
}

func hasChangedUserTask(pc *domain.ProcessContext) bool {
	for id, afterEl := range pc.After.Elements {
		if afterEl == nil || afterEl.Type != "userTask" {
			continue
		}
		beforeEl := pc.Before.Elements[id]
		if beforeEl == nil || beforeEl.Name != afterEl.Name || beforeEl.Documentation != afterEl.Documentation {
			return true
		}
	}
	for id, beforeEl := range pc.Before.Elements {
		if beforeEl != nil && beforeEl.Type == "userTask" && pc.After.Elements[id] == nil {
			return true
		}
	}
	return false
}

var internalSubmodulePath = regexp.MustCompile(`(?:^|/)internal/([a-z][a-z0-9_-]+)/`)
var editedGoFuncMention = regexp.MustCompile(`\b(?:Transition|Create|Update|Submit|Approve|Reject|Post|Cancel|Reverse)([A-Z][a-z]{3,})\b`)
var sharedInfraSubmodules = map[string]bool{
	"platform": true, "common": true, "shared": true, "pkg": true,
	"auth": true, "middleware": true, "config": true, "audit": true,
	"database": true, "db": true, "http": true, "transport": true, "events": true,
}

func validateCrossSubmoduleEntityMismatch(pc *domain.ProcessContext, candidate Candidate, p FilePlan) error {
	if p.Action == domain.ActionNoAction || pc == nil || pc.After == nil || p.Layer == "test" || p.Layer == "documentation" {
		return nil
	}
	norm := strings.ToLower(strings.ReplaceAll(p.File, "\\", "/"))
	m := internalSubmodulePath.FindStringSubmatch(norm)
	if len(m) < 2 || sharedInfraSubmodules[m[1]] {
		return nil
	}
	submod := m[1]
	for _, ev := range candidate.Evidence {
		if strings.HasPrefix(ev.Type, "CALLS") || strings.HasPrefix(ev.Type, "CALLED_BY") || ev.Type == "INTERFACE_DISPATCH" || ev.Type == "IMPLEMENTS_INTERFACE" || ev.Type == "TRACE_ID" {
			return nil
		}
	}
	processWords := collectProcessWordPrefixes(pc)
	if matchesProcessPrefix(submod, processWords) {
		return nil
	}
	joined := p.Symbol + " " + strings.Join(append(append([]string{}, p.ProposedChanges...), p.Steps...), " ")
	funcMatches := editedGoFuncMention.FindAllStringSubmatch(joined, -1)
	if len(funcMatches) == 0 {
		return nil
	}
	for _, fm := range funcMatches {
		entity := strings.ToLower(fm[1])
		if matchesProcessPrefix(entity, processWords) {
			return nil
		}
	}
	return fmt.Errorf("%w: %q modifies %s in unrelated submodule %q with no process or call-graph connection to this BPMN workflow; return NO_CHANGE unless cited call evidence proves cross-module invocation", ErrAgentPlanIncomplete, p.File, funcMatches[0][0], submod)
}

// validateUncalledDomainMethodEdit blocks modifying a /domain/ method when
// find_callers has already been executed on that target and proved zero
// non-test production callers exist.
func validateUncalledDomainMethodEdit(observations []ToolObservation, p FilePlan) error {
	if p.Action != domain.ActionModify && p.Action != domain.ActionAdd {
		return nil
	}
	lowerFile := strings.ToLower(strings.ReplaceAll(p.File, "\\", "/"))
	if p.Layer != "domain" && !strings.Contains("/"+lowerFile, "/domain/") {
		return nil
	}
	for _, obs := range observations {
		if obs.Request.Name != "find_callers" || obs.Result.Error != "" || obs.Request.File != p.File {
			continue
		}
		if p.Symbol != "" && obs.Request.Symbol != "" && obs.Request.Symbol != p.Symbol {
			continue
		}
		hasProdCaller := false
		for _, c := range obs.Result.Candidates {
			lf := strings.ToLower(c.File)
			if !strings.HasSuffix(lf, "_test.go") && !strings.Contains("/"+lf, "/test/") && !strings.Contains("/"+lf, "/tests/") {
				hasProdCaller = true
				break
			}
		}
		if !hasProdCaller {
			sym := p.Symbol
			if sym == "" {
				sym = obs.Request.Symbol
			}
			return fmt.Errorf("%w: %q (%s) has no production callers according to find_callers; return NO_CHANGE rather than placing runtime workflow logic in an uncalled or test-only domain method", ErrAgentPlanIncomplete, p.File, sym)
		}
	}
	return nil
}

func collectProcessWordPrefixes(pc *domain.ProcessContext) map[string]bool {
	prefixes := map[string]bool{}
	if pc == nil {
		return prefixes
	}
	add := func(s string) {
		for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			if len(w) >= 4 {
				prefixes[w[:4]] = true
				prefixes[w] = true
			}
		}
	}
	for _, g := range []*domain.Graph{pc.Before, pc.After} {
		if g == nil {
			continue
		}
		for id, name := range g.ProcessNames {
			add(id)
			add(name)
		}
		for _, el := range g.Elements {
			if el != nil {
				add(el.ID)
				add(el.Name)
				add(el.Documentation)
			}
		}
		for _, f := range g.Flows {
			if f != nil {
				add(f.Name)
				add(f.Condition)
			}
		}
	}
	return prefixes
}

func matchesProcessPrefix(word string, prefixes map[string]bool) bool {
	word = strings.ToLower(word)
	if prefixes[word] {
		return true
	}
	if len(word) >= 4 && prefixes[word[:4]] {
		return true
	}
	return false
}

// Documentation may be useful, but it does not resolve uncertain implementation
// impacts of an added task/gateway. Flag the gap rather than invent code edits.
func implementationCoverageIssues(bundle EvidenceBundle, plans []FilePlan) []string {
	var issues []string
	for _, change := range bundle.Changes {
		if change.ChangeType != "ADD_TASK" && change.ChangeType != "ADD_GATEWAY" {
			continue
		}
		hasCode, hasDocs, hasImplementation := false, false, false
		for _, c := range change.Candidates {
			if c.Layer != "documentation" && !strings.HasSuffix(strings.ToLower(c.File), ".md") {
				hasCode = true
			}
		}
		for _, p := range plans {
			if p.ChangeType != change.ChangeType || p.ElementID != change.ElementID {
				continue
			}
			if p.Action == "NO_ACTION" {
				continue
			}
			if p.Layer == "documentation" || strings.HasSuffix(strings.ToLower(p.File), ".md") {
				hasDocs = true
			} else {
				hasImplementation = true
			}
		}
		if hasCode && hasDocs && !hasImplementation {
			issues = append(issues, fmt.Sprintf("%s/%s has only documentation proposals; implementation candidates remain unresolved. Documentation alone does not establish software coverage.", change.ChangeType, change.ElementID))
		}
	}
	return issues
}
