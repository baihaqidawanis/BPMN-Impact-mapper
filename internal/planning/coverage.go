package planning

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

const coverageRationale = "Test coverage: %s is planned for this change and no RELEVANT test reaches it; this test reaches it through the static import graph and was judged with it, so it needs a case for the changed behaviour. "

// promoteCoverageTests gives a planned production file a test when the
// Analyst kept every test that exercises it WEAK. Changing behaviour without
// a test that checks it is a gap of the change itself, and a WEAK verdict
// often reads "this test does not cover the new rule yet", which is that gap.
//
// For each RELEVANT Go production file that no RELEVANT test reaches (static
// import graph), the first test in bundle order that reaches it and that the
// Analyst judged WEAK in a change where the file is RELEVANT becomes RELEVANT
// in those changes. The Planner then decides the test edit; nothing is
// promoted without reach facts (other languages, reloaded sessions).
func promoteCoverageTests(b EvidenceBundle, decisions []CandidateDecision, tools SourceTools) []CandidateDecision {
	rc, ok := tools.(ReachCatalog)
	if !ok {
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
	unit := func(d CandidateDecision) string { return string(d.ChangeType) + "\x00" + d.ElementID }
	out := append([]CandidateDecision(nil), decisions...)
	var production []string
	changesOf := map[string]map[string]bool{} // production file -> units where it is RELEVANT
	var tests []string
	isRelevantTest := map[string]bool{}
	for _, d := range out {
		if d.Verdict != VerdictRelevant {
			continue
		}
		ml := layers[d.File]
		switch {
		case isGoTestSourcePath(d.File):
			if !isRelevantTest[d.File] {
				isRelevantTest[d.File] = true
				tests = append(tests, d.File)
			}
		case isGoSourcePath(d.File) && productionTarget(d.File, ml[0], ml[1]):
			if changesOf[d.File] == nil {
				changesOf[d.File] = map[string]bool{}
				production = append(production, d.File)
			}
			changesOf[d.File][unit(d)] = true
		}
	}
	reaches := func(test, file string) bool {
		reached, known := rc.TestReach(test)
		return known && reached[file]
	}
	covered := func(file string) bool {
		for _, t := range tests {
			if reaches(t, file) {
				return true
			}
		}
		return false
	}
	for _, file := range production {
		if covered(file) {
			continue
		}
		pick := ""
		for _, ch := range b.Changes {
			for _, c := range ch.Candidates {
				if pick != "" || !isGoTestSourcePath(c.File) || isRelevantTest[c.File] || !reaches(c.File, file) {
					continue
				}
				for _, d := range out {
					if d.File == c.File && d.Verdict == VerdictWeak && changesOf[file][unit(d)] {
						pick = c.File
						break
					}
				}
			}
		}
		if pick == "" {
			continue
		}
		promoted := map[string]bool{}
		for i := range out {
			d := &out[i]
			if d.File != pick || d.Verdict != VerdictWeak || !changesOf[file][unit(*d)] || promoted[unit(*d)] {
				continue
			}
			promoted[unit(*d)] = true
			d.Verdict = VerdictRelevant
			rationale := []rune(fmt.Sprintf(coverageRationale, file) + d.Rationale)
			d.Rationale = string(rationale[:min(len(rationale), maxRationaleRunes)])
		}
		isRelevantTest[pick] = true
		tests = append(tests, pick)
	}
	return out
}

const (
	discoveryRationale = "Test coverage: %s is planned for this change and no test offered to the Analyst reaches it; the static import graph shows that this existing test reaches it%s, so it needs a case for the changed behaviour. "
	// maxDiscoveredTests bounds the extra file plans one revision can get.
	maxDiscoveredTests = 2
	// DiscoveredTestOrigin marks a test candidate the host added from the
	// import graph after analysis.
	DiscoveredTestOrigin = "reach-discovered-test"
)

// discoverCoverageTests gives a planned Go production file the existing test
// that exercises it when retrieval offered the Analyst no test that reaches
// it at all (promoteCoverageTests covers a reaching test the Analyst kept
// WEAK). Only a test whose static import reach holds the file and that calls
// a function or method of the file (beyond the wiring an entry point also
// calls) qualifies: one that calls the planned symbol first, then one that
// belongs to the file's package or imports it directly, then the narrowest
// reach. It joins the bundle with the source the host reads for it and is
// RELEVANT in the changes that plan the file; the Planner decides the edit.
// A test the Analyst judged in any change is never overridden, and script
// tests are not discovered.
func (e FocusedEngine) discoverCoverageTests(ctx context.Context, b *EvidenceBundle, decisions []CandidateDecision) []CandidateDecision {
	rc, ok := e.Tools.(ReachCatalog)
	catalog, ok2 := e.Tools.(TestDiscoveryCatalog)
	if !ok || !ok2 {
		return decisions
	}
	layers := map[string][2]string{}
	offered := map[string]bool{} // test files that are candidates of any change
	for _, ch := range b.Changes {
		for _, c := range ch.Candidates {
			if _, seen := layers[c.File]; !seen {
				layers[c.File] = [2]string{c.Module, c.Layer}
			}
			if isTestSourcePath(c.File) || testPlanTarget(c) {
				offered[c.File] = true
			}
		}
	}
	unit := func(d CandidateDecision) string { return string(d.ChangeType) + "\x00" + d.ElementID }
	var production []string
	units := map[string][]CandidateDecision{} // production file -> its RELEVANT decisions
	for _, d := range decisions {
		ml := layers[d.File]
		if d.Verdict != VerdictRelevant || !isGoSourcePath(d.File) || !productionTarget(d.File, ml[0], ml[1]) {
			continue
		}
		if units[d.File] == nil {
			production = append(production, d.File)
		}
		units[d.File] = append(units[d.File], d)
	}
	out := append([]CandidateDecision(nil), decisions...)
	discovered := map[string]Candidate{}
	for _, file := range production {
		if ctx.Err() != nil || len(discovered) >= maxDiscoveredTests {
			break
		}
		covered := false
		for t := range offered {
			if reached, known := rc.TestReach(t); known && reached[file] {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		symbols := map[string]bool{}
		for _, d := range units[file] {
			if d.Symbol != "" {
				name := d.Symbol
				if i := strings.LastIndex(name, "."); i >= 0 {
					name = name[i+1:]
				}
				symbols[name] = true
			}
		}
		var facts []ReachingTest
		for _, f := range catalog.TestsReaching(file) {
			if isGoTestSourcePath(f.File) && len(f.Calls) > 0 {
				facts = append(facts, f)
			}
		}
		if len(facts) == 0 {
			continue
		}
		callsSymbol := func(f ReachingTest) bool {
			for _, name := range f.Calls {
				if symbols[name] {
					return true
				}
			}
			return false
		}
		sort.SliceStable(facts, func(i, j int) bool {
			a, b := facts[i], facts[j]
			if x, y := callsSymbol(a), callsSymbol(b); x != y {
				return x
			}
			if a.Direct != b.Direct {
				return a.Direct
			}
			if a.Reach != b.Reach {
				return a.Reach < b.Reach
			}
			return a.File < b.File
		})
		pick := facts[0]
		cand, seen := discovered[pick.File]
		if !seen {
			var ok bool
			if cand, ok = e.discoveredTestCandidate(ctx, pick, file, pick.Calls); !ok {
				continue
			}
			discovered[pick.File] = cand
		}
		how := " and calls " + strings.Join(pick.Calls, ", ")
		done := map[string]bool{}
		for _, d := range units[file] {
			if done[unit(d)] {
				continue
			}
			done[unit(d)] = true
			for i := range b.Changes {
				if b.Changes[i].ChangeType == d.ChangeType && b.Changes[i].ElementID == d.ElementID {
					mergeFocusedCandidate(&b.Changes[i], cand)
				}
			}
			nd := CandidateDecision{ChangeType: d.ChangeType, ElementID: d.ElementID, File: cand.File, Verdict: VerdictRelevant,
				Rationale: fmt.Sprintf(discoveryRationale, file, how), EvidenceIDs: []string{cand.Evidence[0].ID}}
			if !hasFocusedDecision(out, nd) {
				out = append(out, nd)
			}
		}
	}
	return out
}

// discoveredTestCandidate reads an existing test the host adds from the
// reach facts, with terms (names the test calls) as the inspection query, and
// returns it as a VERIFY candidate paired with the planned file. A test whose
// source cannot be read is not added.
func (e FocusedEngine) discoveredTestCandidate(ctx context.Context, pick ReachingTest, file string, terms []string) (Candidate, bool) {
	query := ""
	for _, word := range terms {
		if len(query)+len(word)+1 <= 200 {
			query = strings.TrimSpace(query + " " + word)
		}
	}
	result, err := e.Tools.Execute(ctx, ToolRequest{Name: "inspect_source", File: pick.File, Query: query})
	if err != nil || result.Error != "" {
		return Candidate{}, false
	}
	var evidence []EvidenceItem
	for _, found := range result.Candidates {
		if found.File == pick.File {
			evidence = MergeAgentEvidence(evidence, found.Evidence, true)
		}
	}
	if len(evidence) == 0 {
		return Candidate{}, false
	}
	layer := pick.Layer
	if layer == "" {
		layer = "test"
	}
	return Candidate{File: pick.File, Module: pick.Module, Layer: layer, SuggestedAction: domain.ActionVerify, Origin: DiscoveredTestOrigin, PairedWith: file, Evidence: evidence}, true
}

func isGoTestSourcePath(file string) bool {
	return len(file) > len("_test.go") && file[len(file)-len("_test.go"):] == "_test.go"
}

func isGoSourcePath(file string) bool {
	return len(file) > len(".go") && file[len(file)-len(".go"):] == ".go" && !isGoTestSourcePath(file)
}
