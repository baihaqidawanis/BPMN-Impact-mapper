package planning

// ReachCatalog exposes file-level reach facts from the static import graph of
// the approved source snapshot. Known is false when the graph does not hold
// the file (another language, no module) or cannot decide it (a library with
// no entry point), so no rule may be drawn from it.
type ReachCatalog interface {
	// ProductionReach reports whether an entry point of the program reaches
	// the file's package through production imports.
	ProductionReach(file string) (reached, known bool)
	// TestReach lists the production files a test file can reach: its own
	// package and every package it imports, directly or through the imports
	// of production packages.
	TestReach(file string) (reached map[string]bool, known bool)
}

// ReachingTest is a test whose static import reach holds a production file.
type ReachingTest struct {
	File   string
	Module string
	Layer  string
	// Direct: the test belongs to the file's package or imports it (a
	// script test imports the file itself).
	Direct bool
	// Reach is the number of production files the test reaches.
	Reach int
	// Calls names the functions and methods declared in the file that the
	// test calls by name, without the wiring an entry point also calls (Go
	// only; names are not resolved to types).
	Calls []string
	// Through names the functions and methods declared in the file that the
	// test reaches through one production function it calls by name, such
	// as a store method behind a service method of another name; names in
	// Calls are not repeated (Go only).
	Through []string
}

// TestDiscoveryCatalog lists the tests of the snapshot whose static import
// reach holds a production file, in path order.
type TestDiscoveryCatalog interface {
	TestsReaching(file string) []ReachingTest
}

// GoDeclCatalog lists the functions and methods declared in a Go production
// file of the snapshot.
type GoDeclCatalog interface {
	GoFuncNames(file string) []string
}

// GoNameUseCatalog reports whether Go production code of the snapshot names
// an identifier outside the declarations of functions and methods. Known is
// false when the snapshot cannot rule a use out.
type GoNameUseCatalog interface {
	GoProductionNameUse(name string) (used, known bool)
}

const (
	unreachedCodeRationale = "Static import graph: no entry point of the program reaches this package, so editing it changes no process behaviour. "
	unreachedRationale     = "Static import graph: this test reaches none of the production files planned for this BPMN change. "
	unreachedRevRationale  = "Static import graph: this test reaches none of the production files planned in this revision. "
)

// productionUnreached reports production code that no entry point of the
// program reaches: the import graph holds the file and decides it.
func productionUnreached(tools SourceTools, file string) bool {
	rc, ok := tools.(ReachCatalog)
	if !ok || file == "" || isTestSourcePath(file) {
		return false
	}
	reached, known := rc.ProductionReach(file)
	return known && !reached
}

// reachedByProduction reports whether production code can reach a candidate.
// The import graph decides wherever it holds the file; a file it does not
// hold counts as reached, since no fact says otherwise. Tools without reach
// facts (reloaded sessions, test doubles) keep the call-graph evidence rule.
func reachedByProduction(tools SourceTools, c Candidate) bool {
	if rc, ok := tools.(ReachCatalog); ok {
		if reached, known := rc.ProductionReach(c.File); known {
			return reached
		}
		return true
	}
	return candidateHasProductionCaller(tools, c)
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
// RELEVANT targets before file planning. Production code that no entry
// point reaches is demoted to WEAK. A test is demoted in a BPMN change when
// its reach is known and holds none of the production files that stay
// RELEVANT in that change; in a change with no such file, none of those of the
// whole revision. A test another change keeps is planned for that change only.
// Files the graph does not hold are left as they are.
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
	unit := func(d CandidateDecision) string { return string(d.ChangeType) + "\x00" + d.ElementID }
	out := append([]CandidateDecision(nil), decisions...)
	production := map[string]bool{}
	byUnit := map[string]map[string]bool{}
	for i := range out {
		d := &out[i]
		if d.Verdict != VerdictRelevant {
			continue
		}
		ml := layers[d.File]
		if !productionTarget(d.File, ml[0], ml[1]) {
			continue
		}
		if productionUnreached(tools, d.File) {
			demote(d, unreachedCodeRationale)
			continue
		}
		production[d.File] = true
		if byUnit[unit(*d)] == nil {
			byUnit[unit(*d)] = map[string]bool{}
		}
		byUnit[unit(*d)][d.File] = true
	}
	for i := range out {
		d := &out[i]
		if d.Verdict != VerdictRelevant {
			continue
		}
		if own := byUnit[unit(*d)]; len(own) > 0 {
			if testReachesNone(tools, d.File, own) {
				demote(d, unreachedRationale)
			}
		} else if testReachesNone(tools, d.File, production) {
			demote(d, unreachedRevRationale)
		}
	}
	return out
}

// reachFilter drops seed candidates the reach facts rule out before the
// Analyst reads them: production code no entry point reaches, and tests whose
// reach is known and holds none of the remaining production candidates.
func reachFilter(tools SourceTools, candidates []Candidate) (kept, dropped []Candidate) {
	if _, ok := tools.(ReachCatalog); !ok {
		return candidates, nil
	}
	production := map[string]bool{}
	for _, c := range candidates {
		if productionTarget(c.File, c.Module, c.Layer) && !productionUnreached(tools, c.File) {
			production[c.File] = true
		}
	}
	for _, c := range candidates {
		switch {
		case productionTarget(c.File, c.Module, c.Layer) && productionUnreached(tools, c.File):
			dropped = append(dropped, c)
		case testReachesNone(tools, c.File, production):
			dropped = append(dropped, c)
		default:
			kept = append(kept, c)
		}
	}
	return kept, dropped
}
