package planning

// ReachCatalog exposes file-level reach facts from the static import graph of
// the approved source snapshot. Known is false when the graph does not hold
// the file (another language, no module), so no rule may be drawn from it.
type ReachCatalog interface {
	// FileCallers counts the production files outside the file's package
	// that import it (an entry-point package counts as one) and the test
	// files that sit in or import the package.
	FileCallers(file string) (production, test int, known bool)
	// TestReach lists the production files a test file can reach: its own
	// package and every package it imports, directly or through the imports
	// of production packages.
	TestReach(file string) (reached map[string]bool, known bool)
}

const (
	testOnlyRationale  = "Static import graph: only tests import this package and no production code reaches it, so editing it changes no process behaviour. "
	unreachedRationale = "Static import graph: this test reaches none of the production files planned in this revision. "
)

// testOnlyCode reports production code that only tests reach: the graph
// holds the file, tests reach its package and no production file does.
func testOnlyCode(tools SourceTools, file string) bool {
	rc, ok := tools.(ReachCatalog)
	if !ok || file == "" || isTestSourcePath(file) {
		return false
	}
	production, test, known := rc.FileCallers(file)
	return known && production == 0 && test > 0
}

// testReachesNone reports a test file whose reach is known and holds none of
// the given production files. With no production file there is nothing to
// compare, so the test is kept.
func testReachesNone(tools SourceTools, file string, production map[string]bool) bool {
	rc, ok := tools.(ReachCatalog)
	if !ok || len(production) == 0 || !isTestSourcePath(file) {
		return false
	}
	reached, known := rc.TestReach(file)
	if !known {
		return false
	}
	for f := range production {
		if reached[f] {
			return false
		}
	}
	return true
}

// productionTarget reports an implementation file: not a test, migration or
// documentation.
func productionTarget(file, module, layer string) bool {
	if isTestSourcePath(file) || layer == "documentation" || IsHistoricalMigration(file) {
		return false
	}
	role := lightFileRole(file, module, layer)
	return role != "test" && role != "frontend_test" && role != "migration" && role != "documentation"
}

// demoteUnreachedTargets applies the import-graph reach facts to the Analyst's
// RELEVANT targets before file planning. Production code that only tests
// reach is demoted to WEAK. A test is demoted when its reach is known and
// holds none of the production files that stay RELEVANT. Files the graph
// does not hold are left as they are.
func demoteUnreachedTargets(b EvidenceBundle, decisions []CandidateDecision, tools SourceTools) []CandidateDecision {
	if _, ok := tools.(ReachCatalog); !ok {
		return decisions
	}
	layers := map[string][2]string{}
	for _, ch := range b.Changes {
		for _, c := range ch.Candidates {
			if _, seen := layers[c.File]; !seen {
				layers[c.File] = [2]string{c.Module, c.Layer}
			}
		}
	}
	demote := func(d *CandidateDecision, why string) {
		d.Verdict = VerdictWeak
		rationale := []rune(why + d.Rationale)
		d.Rationale = string(rationale[:min(len(rationale), maxRationaleRunes)])
	}
	out := append([]CandidateDecision(nil), decisions...)
	production := map[string]bool{}
	for i := range out {
		d := &out[i]
		if d.Verdict != VerdictRelevant {
			continue
		}
		ml := layers[d.File]
		if !productionTarget(d.File, ml[0], ml[1]) {
			continue
		}
		if testOnlyCode(tools, d.File) {
			demote(d, testOnlyRationale)
			continue
		}
		production[d.File] = true
	}
	for i := range out {
		d := &out[i]
		if d.Verdict == VerdictRelevant && testReachesNone(tools, d.File, production) {
			demote(d, unreachedRationale)
		}
	}
	return out
}

// reachFilter drops seed candidates the reach facts rule out before the
// Analyst reads them: production code that only tests reach, and tests whose
// reach is known and holds none of the remaining production candidates.
func reachFilter(tools SourceTools, candidates []Candidate) (kept, dropped []Candidate) {
	if _, ok := tools.(ReachCatalog); !ok {
		return candidates, nil
	}
	production := map[string]bool{}
	for _, c := range candidates {
		if productionTarget(c.File, c.Module, c.Layer) && !testOnlyCode(tools, c.File) {
			production[c.File] = true
		}
	}
	for _, c := range candidates {
		switch {
		case productionTarget(c.File, c.Module, c.Layer) && testOnlyCode(tools, c.File):
			dropped = append(dropped, c)
		case testReachesNone(tools, c.File, production):
			dropped = append(dropped, c)
		default:
			kept = append(kept, c)
		}
	}
	return kept, dropped
}
