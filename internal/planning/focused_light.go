package planning

import (
	"path"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// Inspect the highest ranked seed for each role before spending spare reads on
// uncertain targets. An early verdict based on excerpts can miss a caller.
func weakSourceRequests(bundle EvidenceBundle, decisions []CandidateDecision, limit int) []ToolRequest {
	if len(bundle.Changes) != 1 || limit <= 0 {
		return nil
	}
	change := bundle.Changes[0]
	processName := ""
	behavior := change.ElementName
	if context := bundle.ProcessContext; context != nil {
		for _, graph := range []*domain.Graph{context.After, context.Before} {
			if graph != nil {
				element := graph.Elements[change.ElementID]
				if flow := graph.Flows[change.ElementID]; flow != nil {
					element = graph.Elements[flow.SourceRef]
					var terms []string
					for _, term := range []string{flow.Condition, flow.Name} {
						if term != "" && (len(terms) == 0 || terms[0] != term) {
							terms = append(terms, term)
						}
					}
					for _, id := range []string{flow.SourceRef, flow.TargetRef} {
						if node := graph.Elements[id]; node != nil && node.Name != "" {
							terms = append(terms, node.Name)
						}
					}
					if len(terms) > 0 {
						behavior = strings.Join(terms, " ")
					}
				}
				if element != nil {
					processName = graph.ProcessNames[element.ProcessID]
					break
				}
			}
		}
	}
	weak := map[string]bool{}
	eligibleCaller := map[string]bool{}
	for _, d := range decisions {
		if d.Verdict == VerdictRelevant || d.Verdict == VerdictWeak {
			eligibleCaller[candidateKey(d.File, d.Symbol)] = true
		}
		if d.Verdict == VerdictWeak {
			weak[candidateKey(d.File, d.Symbol)] = true
		}
	}
	roles, files := map[string]bool{}, map[string]bool{}
	var requests []ToolRequest
	candidates := change.Candidates
	if migration := preferredMigration(candidates); migration >= 0 {
		// A schema lookup must survive a limited budget even when UI or
		// unrelated test candidates rank higher.
		prioritized := []Candidate{candidates[migration]}
		for _, role := range []string{"backend", "test"} {
			for _, candidate := range candidates {
				if lightFileRole(candidate.File, candidate.Module, candidate.Layer) == role {
					prioritized = append(prioritized, candidate)
					break
				}
			}
		}
		candidates = append(prioritized, candidates...)
	}
	clientRetryLoop := hasClientRouteRedo(bundle.ProcessContext)
	if clientRetryLoop {
		// An invisible redo that re-enters a user step is routed where that
		// step is presented: read the client component first, with a
		// contiguous window over its action handlers, before spending slots on
		// tests.
		for _, c := range candidates {
			if lightFileRole(c.File, c.Module, c.Layer) == "frontend" && !files[c.File] {
				requests = append(requests, ToolRequest{Name: "read_source", File: c.File, StartLine: 13})
				files[c.File] = true
				roles["frontend"] = true
				if len(requests) == limit {
					return requests
				}
				requests = append(requests, ToolRequest{Name: "read_source", File: c.File, StartLine: 40})
				if len(requests) == limit {
					return requests
				}
				break
			}
		}
	}
	for _, allowRepeatedRole := range []bool{false, true} {
		// Use a spare lookup before inspecting another file with the same role.
		// A call-graph result helps distinguish an owner from a test-only helper.
		if allowRepeatedRole {
			isBranchingGateway := change.ChangeType == domain.AddGateway && len(change.BranchChanges) >= 2
			for _, c := range change.Candidates {
				isDomainSymbol := strings.Contains("/"+strings.ToLower(c.File), "/domain/")
				if c.Symbol != "" && path.Ext(c.File) == ".go" && lightFileRole(c.File, c.Module, c.Layer) == "backend" &&
					(isBranchingGateway || isDomainSymbol) && eligibleCaller[candidateKey(c.File, c.Symbol)] {
					requests = append(requests, ToolRequest{Name: "find_callers", File: c.File, Symbol: c.Symbol})
					if len(requests) == limit {
						return requests
					}
					break
				}
			}
		}
		for _, c := range candidates {
			role := lightFileRole(c.File, c.Module, c.Layer)
			if role == "" || files[c.File] || (!allowRepeatedRole && roles[role]) ||
				(allowRepeatedRole && (role == "migration" || !weak[candidateKey(c.File, c.Symbol)])) {
				continue
			}
			file := c.File
			parts := []string{c.Symbol, behavior, processName}
			if clientRetryLoop && role == "backend" {
				// Look for the repeated system steps rather than the action
				// case, so the existing checks they run stay visible.
				rc := extractRedoContract(bundle.ProcessContext)
				parts = append([]string{c.Symbol}, rc.RepeatedSystem...)
				if rc.HasVersionRetry {
					parts = append(parts, "version")
				}
			} else if clientRetryLoop && role == "frontend" {
				rc := extractRedoContract(bundle.ProcessContext)
				parts = append(parts, rc.Target, "error")
			} else if hasInvisibleSwitch(bundle.ProcessContext) && (role == "backend" || role == "test") {
				sc := extractSwitchContract(bundle.ProcessContext)
				parts = append([]string{c.Symbol, sc.Before}, sc.ConditionQueryTerms...)
			} else if hasCrossRequestStoredRouteNFC(bundle.ProcessContext) && (role == "backend" || role == "test") {
				nc := extractNFCContract(bundle.ProcessContext)
				parts = append([]string{c.Symbol, nc.Record, nc.Read, nc.Decision}, nc.Values...)
			}
			if role == "migration" {
				parts = []string{processName, behavior, "create table alter constraint check status"}
				// Paired rollback filenames are leads to the forward
				// definition. The source tool still verifies the file.
				if strings.HasSuffix(strings.ToLower(file), ".down.sql") {
					file = file[:len(file)-len(".down.sql")] + ".up.sql"
				}
			}
			for _, branch := range change.BranchChanges {
				parts = append(parts, branch.NewCondition, branch.NewLabel)
			}
			if !(clientRetryLoop && role == "backend") {
				parts = append(parts, change.ElementID)
			}
			query := ""
			for _, word := range strings.Fields(strings.Join(parts, " ")) {
				if len(query)+len(word)+1 <= 200 {
					query = strings.TrimSpace(query + " " + word)
				}
			}
			if query == "" {
				continue
			}
			requests = append(requests, ToolRequest{Name: "inspect_source", File: file, Query: query})
			roles[role], files[c.File] = true, true
			if len(requests) == limit {
				return requests
			}
		}
	}
	return requests
}

func hasInspectedWeakTest(decisions []CandidateDecision, observations []ToolObservation) bool {
	return hasInspectedWeakTestWithRelated(decisions, observations, false)
}

func hasInspectedWeakTestWithRelated(decisions []CandidateDecision, observations []ToolObservation, relatedImpl bool) bool {
	hasImplementation := relatedImpl
	weakTests := map[string]bool{}
	for _, decision := range decisions {
		switch lightFileRole(decision.File, "", "") {
		case "test", "frontend_test":
			if decision.Verdict == VerdictWeak {
				weakTests[decision.File] = true
			}
		case "frontend", "backend":
			hasImplementation = hasImplementation || decision.Verdict == VerdictRelevant
		}
	}
	if !hasImplementation {
		return false
	}
	for _, observation := range observations {
		if observation.Request.Name == "inspect_source" && weakTests[observation.Request.File] && observation.Result.Error == "" {
			for _, candidate := range observation.Result.Candidates {
				if candidate.File == observation.Request.File && len(candidate.Evidence) > 0 {
					return true
				}
			}
		}
	}
	return false
}

func hasRelatedImplementationProposal(related []ProposalContract, changes []ChangeInput) bool {
	if len(related) == 0 || len(changes) == 0 {
		return false
	}
	active := map[string]bool{}
	for _, c := range changes {
		active[string(c.ChangeType)+"\x00"+c.ElementID] = true
	}
	for _, r := range related {
		if !active[string(r.ChangeType)+"\x00"+r.ElementID] {
			continue
		}
		if r.Action != domain.ActionAdd && r.Action != domain.ActionModify && r.Action != domain.ActionRemove {
			continue
		}
		role := lightFileRole(r.File, "", "")
		if role == "backend" || role == "frontend" {
			return true
		}
	}
	return false
}

// Light starts with three unique files and the best candidate for any missing
// implementation or test role. Other symbols and files remain available in
// rank order if the first draft leaves a gap.
func (e FocusedEngine) seedCandidates(candidates []Candidate) (initial, reserve []Candidate) {
	return e.seedCandidatesWithContext(nil, candidates)
}

func (e FocusedEngine) seedCandidatesWithContext(pc *domain.ProcessContext, candidates []Candidate) (initial, reserve []Candidate) {
	if !e.Light && !e.UltraLight {
		return candidates, nil
	}
	// Reach facts come first, so no pattern or role rule below can seed a
	// file the import graph shows production never reaches.
	candidates, _ = reachFilter(e.Tools, candidates)
	if hasSystemSwitch(pc) {
		// In an invisible switch with no user step, seed the top non-domain
		// backend owner, any production-reached domain-layer owner (Rich
		// Domain Model / DDD; reach from the import graph where it holds the
		// file), and the top test (skipping client, unreached domain and doc
		// candidates) so batches stay fast.
		// Pre-scan for any eligible called /domain/ owner so domain tests ranked
		// above their implementation file are not skipped.
		hasCalledDomain := false
		for _, c := range candidates {
			if lightFileRole(c.File, c.Module, c.Layer) == "backend" &&
				isDomainSourcePath(c.File, c.Layer) &&
				reachedByProduction(e.Tools, c) {
				hasCalledDomain = true
				break
			}
		}
		var picked []Candidate
		var domReserve []Candidate
		pickedRoles := map[string]bool{}
		pickedFiles := map[string]bool{}
		pickedDomain := false
		for _, c := range candidates {
			role := lightFileRole(c.File, c.Module, c.Layer)
			if role != "backend" && role != "test" {
				continue
			}
			isDom := isDomainSourcePath(c.File, c.Layer)
			if isDom {
				if role == "backend" && !reachedByProduction(e.Tools, c) {
					if candidateNeedsDomainCallerCheck(c) {
						domReserve = append(domReserve, c)
					}
					continue
				}
				if role == "test" && !hasCalledDomain {
					continue
				}
			}
			if pickedFiles[c.File] {
				continue
			}
			if role == "backend" && isDom {
				if pickedDomain {
					continue
				}
				picked = append(picked, c)
				pickedDomain = true
				pickedFiles[c.File] = true
				continue
			}
			if pickedRoles[role] {
				continue
			}
			picked = append(picked, c)
			pickedRoles[role] = true
			pickedFiles[c.File] = true
		}
		if pickedRoles["backend"] || pickedDomain {
			return picked, domReserve
		}
	}
	if hasCrossRequestStoredRouteNFC(pc) {
		// In a cross-request stored-route NFC flow, seed the top matching
		// backend persistence/service owner, any static call-graph-verified
		// production-called /domain/ owner (Rich Domain Model / DDD), top test,
		// and top forward SQL migration (as read-only schema evidence), skipping
		// frontend, uncalled /domain/, unrelated sibling modules, and docs.
		var picked []Candidate
		var domReserve []Candidate
		pickedRoles := map[string]bool{}
		pickedFiles := map[string]bool{}
		pickedDomain := false
		migIdx := preferredMigration(candidates)
		// First check whether any /domain/ backend candidate has a production caller
		// so domain-layer tests are permitted even when they rank ahead of the entity.
		hasCalledDomain := false
		for _, c := range candidates {
			if lightFileRole(c.File, c.Module, c.Layer) == "backend" &&
				isDomainSourcePath(c.File, c.Layer) &&
				isPreferredNFCBackendWithTools(pc, e.Tools, c) {
				hasCalledDomain = true
				break
			}
		}
		for i, c := range candidates {
			role := lightFileRole(c.File, c.Module, c.Layer)
			if role != "backend" && role != "test" && role != "migration" {
				continue
			}
			if role == "migration" && i != migIdx {
				continue
			}
			if role == "backend" && !isPreferredNFCBackendWithTools(pc, e.Tools, c) {
				if isDomainSourcePath(c.File, c.Layer) && candidateNeedsDomainCallerCheck(c) {
					domReserve = append(domReserve, c)
				}
				continue
			}
			lower := strings.ToLower(strings.ReplaceAll(c.File, "\\", "/"))
			if role == "test" && strings.Contains("/"+lower, "/domain/") && !hasCalledDomain {
				continue
			}
			if pickedFiles[c.File] {
				continue
			}
			if role == "backend" && isDomainSourcePath(c.File, c.Layer) {
				if pickedDomain {
					continue
				}
				picked = append(picked, c)
				pickedDomain = true
				pickedFiles[c.File] = true
				continue
			}
			if pickedRoles[role] {
				continue
			}
			picked = append(picked, c)
			pickedRoles[role] = true
			pickedFiles[c.File] = true
		}
		if pickedRoles["backend"] || pickedDomain {
			return picked, domReserve
		}
	}
	files := map[string]bool{}
	roles := map[string]bool{}
	selected := make([]bool, len(candidates))
	migration := preferredMigration(candidates)
	for i, c := range candidates {
		role := lightFileRole(c.File, c.Module, c.Layer)
		if role == "migration" && i != migration {
			continue
		}
		if !files[c.File] && (len(files) < 3 || role != "" && !roles[role]) {
			selected[i] = true
			files[c.File] = true
			roles[role] = true
		}
	}
	pairDomainTests(e.Tools, candidates, selected, files)
	for i, c := range candidates {
		if selected[i] {
			initial = append(initial, c)
		} else {
			reserve = append(reserve, c)
		}
	}
	return initial, reserve
}

// pairDomainTests seeds, for each seeded unit test of a domain package, the
// top-ranked production file of that package directory the candidates hold
// when none is seeded yet. The test checks a domain rule, and the Analyst
// cannot judge the rule from its test alone. Production must reach the file.
func pairDomainTests(tools SourceTools, candidates []Candidate, selected []bool, files map[string]bool) {
	for i, c := range candidates {
		if !selected[i] || lightFileRole(c.File, c.Module, c.Layer) != "test" || !isDomainSourcePath(c.File, c.Layer) {
			continue
		}
		dir := path.Dir(filepathSlash(c.File))
		paired := false
		for j, d := range candidates {
			paired = paired || (selected[j] && !isTestSourcePath(d.File) && path.Dir(filepathSlash(d.File)) == dir)
		}
		if paired {
			continue
		}
		for j, d := range candidates {
			if files[d.File] || lightFileRole(d.File, d.Module, d.Layer) != "backend" || !isDomainSourcePath(d.File, d.Layer) ||
				path.Dir(filepathSlash(d.File)) != dir || !reachedByProduction(tools, d) {
				continue
			}
			selected[j] = true
			files[d.File] = true
			break
		}
	}
}

func lightEditRoles(plans []FilePlan) (roles map[string]bool, proposed bool) {
	roles = map[string]bool{}
	for _, p := range plans {
		switch p.Action {
		case domain.ActionAdd, domain.ActionModify, domain.ActionRemove:
			proposed = true
			roles[lightFileRole(p.File, p.Module, p.Layer)] = true
		}
	}
	return roles, proposed
}

// Make one supplemental batch from uncovered roles, with one new file per
// role. For unclassified repositories allow one ranked fallback if nothing
// actionable has been proposed.
func ultraLightReserve(initial, reserve []Candidate, plans []FilePlan) []Candidate {
	const maxCandidates = 3
	roles, proposed := lightEditRoles(plans)
	seen := make(map[string]bool, len(initial))
	for _, candidate := range initial {
		seen[candidate.File] = true
	}
	var selected []Candidate
	var fallback *Candidate
	for _, candidate := range reserve {
		role := lightFileRole(candidate.File, candidate.Module, candidate.Layer)
		if seen[candidate.File] || roles[role] || role == "migration" {
			continue
		}
		if role == "" {
			if !proposed && fallback == nil {
				fallback = &candidate
			}
			continue
		}
		selected = append(selected, candidate)
		roles[role], seen[candidate.File] = true, true
		if len(selected) == maxCandidates {
			break
		}
	}
	if len(selected) < maxCandidates && fallback != nil {
		selected = append(selected, *fallback)
	}
	return selected
}

func lightNeedsMoreSource(candidates []Candidate, plans []FilePlan) bool {
	return lightNeedsMoreSourceWithContext(nil, candidates, plans)
}

func lightNeedsMoreSourceWithContext(pc *domain.ProcessContext, candidates []Candidate, plans []FilePlan) bool {
	roles, proposed := lightEditRoles(plans)
	if !proposed {
		return true
	}
	if hasClientRouteRedo(pc) && roles["frontend"] {
		return false
	}
	if (hasSystemSwitch(pc) || hasNewCheckRedo(pc)) && roles["backend"] && roles["test"] {
		return false
	}
	if hasCrossRequestStoredRouteNFC(pc) && roles["backend"] && roles["test"] {
		return false
	}
	for _, c := range candidates {
		role := lightFileRole(c.File, c.Module, c.Layer)
		if role != "" && role != "migration" && !roles[role] {
			return true
		}
	}
	return false
}

func preferredMigration(candidates []Candidate) int {
	rollback := -1
	for i, candidate := range candidates {
		if lightFileRole(candidate.File, candidate.Module, candidate.Layer) != "migration" {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(candidate.File), ".down.sql") {
			return i
		}
		if rollback < 0 {
			rollback = i
		}
	}
	return rollback
}

func lightTestRole(role string) bool {
	return role == "test" || role == "frontend_test"
}

func hasUnclassifiedCodeCandidate(candidates []Candidate) bool {
	for _, c := range candidates {
		if lightFileRole(c.File, c.Module, c.Layer) != "" {
			continue
		}
		ext := strings.ToLower(path.Ext(c.File))
		if c.Layer == "documentation" || ext == ".md" || ext == ".txt" || ext == ".json" || ext == ".yaml" || ext == ".yml" || ext == ".sql" {
			continue
		}
		return true
	}
	return false
}

func lightFileRole(file, module, layer string) string {
	file = strings.ToLower(strings.ReplaceAll(file, "\\", "/"))
	name := path.Base(file)
	ext := path.Ext(file)
	switch {
	case ext == ".sql" && (strings.Contains("/"+file, "/migrations/") ||
		strings.Contains("/"+file, "/migrate/") ||
		strings.HasSuffix(name, ".up.sql") || strings.HasSuffix(name, ".down.sql")):
		return "migration"
	case ext != ".md" && (strings.Contains("/"+file, "/migrations/") || strings.Contains("/"+file, "/migrate/")):
		return "migration"
	case strings.HasSuffix(name, "_test.go"):
		return "test"
	case (module == "frontend" || strings.HasPrefix(file, "frontend/")) &&
		(layer == "test" || strings.Contains(name, ".test.") || strings.Contains(name, ".spec.") ||
			strings.Contains("/"+file, "/tests/")):
		return "frontend_test"
	case layer == "test" ||
		strings.Contains(name, ".test.") || strings.Contains(name, ".spec.") ||
		strings.Contains("/"+file, "/test/") || strings.Contains("/"+file, "/tests/") ||
		strings.HasSuffix(name, "test.php") ||
		(ext == ".py" && (strings.HasPrefix(name, "test_") || strings.HasSuffix(name, "_test.py"))) ||
		strings.HasSuffix(name, "test.java") || strings.HasSuffix(name, "tests.cs"):
		return "test"
	case layer == "documentation" || ext == ".md" || ext == ".sql" ||
		strings.HasPrefix(file, "scripts/") || strings.Contains("/"+file, "/scripts/"):
		return ""
	case module == "frontend" || layer == "frontend" || strings.HasPrefix(file, "frontend/") ||
		strings.HasSuffix(name, ".blade.php") || strings.Contains("/"+file, "/views/") ||
		ext == ".tsx" || ext == ".jsx" || ext == ".vue" || ext == ".svelte" || ext == ".twig" || ext == ".ejs" || ext == ".hbs" || ext == ".html":
		return "frontend"
	case module == "backend" || strings.HasPrefix(file, "backend/") ||
		ext == ".go" || ext == ".php" || ext == ".py" || ext == ".java" || ext == ".kt" || ext == ".cs" || ext == ".rb" || ext == ".rs":
		return "backend"
	case (ext == ".ts" || ext == ".js" || ext == ".mjs" || ext == ".cjs" || ext == ".mts" || ext == ".cts") &&
		(layer == "transport" || layer == "application" || layer == "persistence" || layer == "adapter" || layer == "domain"):
		// A script in a server layer of the index (route handlers, services,
		// stores) is backend code in a Node repository.
		return "backend"
	default:
		return ""
	}
}

// LightSeedPreview splits each change of an ultra-light bundle into the
// candidates the Analyst reads first and the reserve, as analyzeChange does
// before any model turn. Which reserve candidates are read later depends on
// the Analyst's verdicts, so the reserve is an upper bound. Offline
// evaluation uses it to see where reference files drop out without a model.
func LightSeedPreview(bundle EvidenceBundle, tools SourceTools) (initial, reserve [][]Candidate) {
	e := FocusedEngine{UltraLight: true, Tools: tools}
	for _, change := range bundle.Changes {
		in, re := e.seedCandidatesWithContext(bundle.ProcessContext, change.Candidates)
		initial = append(initial, in)
		reserve = append(reserve, re)
	}
	return initial, reserve
}

// maxPairSeeds bounds the paired files one reserve supplement reads.
const maxPairSeeds = 2

// pairedReserve picks the reserve candidates that pair with a file the plans
// change: the test of edited code or the code of an edited test (relation
// "paired-file"), at most maxPairSeeds. A change to code is then checked
// against its test, and the reverse, without seeding every pair up front.
func pairedReserve(candidates, initial, reserve []Candidate, plans []FilePlan) []Candidate {
	edited := map[string]bool{}
	for _, p := range plans {
		switch p.Action {
		case domain.ActionAdd, domain.ActionModify, domain.ActionRemove:
			edited[p.File] = true
		}
	}
	partner := map[string]bool{}
	for _, c := range candidates {
		if c.PairedWith == "" {
			continue
		}
		if edited[c.PairedWith] {
			partner[c.File] = true
		}
		if edited[c.File] {
			partner[c.PairedWith] = true
		}
	}
	read := map[string]bool{}
	for _, c := range initial {
		read[c.File] = true
	}
	var out []Candidate
	for _, c := range reserve {
		if len(out) == maxPairSeeds {
			break
		}
		if !partner[c.File] || read[c.File] || edited[c.File] {
			continue
		}
		read[c.File] = true
		out = append(out, c)
	}
	return out
}

// lightSupplement is the one reserve batch of an ultra-light change: the
// pairs of edited files first, then one file per uncovered role.
func lightSupplement(pc *domain.ProcessContext, candidates, initial, reserve []Candidate, plans []FilePlan) []Candidate {
	extra := pairedReserve(candidates, initial, reserve, plans)
	if !lightNeedsMoreSourceWithContext(pc, candidates, plans) {
		return extra
	}
	seen := append(append([]Candidate(nil), initial...), extra...)
	return append(extra, ultraLightReserve(seen, reserve, plans)...)
}
