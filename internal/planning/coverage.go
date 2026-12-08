package planning

import "fmt"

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

func isGoTestSourcePath(file string) bool {
	return len(file) > len("_test.go") && file[len(file)-len("_test.go"):] == "_test.go"
}

func isGoSourcePath(file string) bool {
	return len(file) > len(".go") && file[len(file)-len(".go"):] == ".go" && !isGoTestSourcePath(file)
}
