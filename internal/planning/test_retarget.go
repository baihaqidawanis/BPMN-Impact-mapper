package planning

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

const (
	frontendOnlyRationale = "File plans: every production edit of this revision is in frontend code, so this Go test checks none of it. "
	editOutcomeRationale  = "File plans: this test reaches none of the Go production files edited for this BPMN change. "
	callerRationale       = "Call facts: the plan for %s edits %s; this existing test calls %s by name and no test kept for this revision calls or reaches it, so it needs a case for the changed behaviour. "
	notCallerRationale    = "Call facts: this test calls none of %s that the plan for %s edits, directly or through a production function, while %s calls %s by name. "
)

var (
	planCodeSpan   = regexp.MustCompile("`([^`\n]+)`")
	planIdentifier = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
)

func editAction(a domain.RequiredAction) bool {
	return a == domain.ActionModify || a == domain.ActionAdd || a == domain.ActionRemove
}

// plannedGoFunctions lists the functions and methods declared in a Go file
// that its edit plans name in code spans (`Store.ReverseReceipt`) or as their
// symbol. Paths are not read as names.
func plannedGoFunctions(plans []FilePlan, declared map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, p := range plans {
		if p.Symbol != "" {
			name := p.Symbol
			if i := strings.LastIndex(name, "."); i >= 0 {
				name = name[i+1:]
			}
			if declared[name] {
				out[name] = true
			}
		}
		texts := append([]string{p.Summary}, p.ProposedChanges...)
		texts = append(texts, p.Steps...)
		for _, text := range texts {
			for _, span := range planCodeSpan.FindAllStringSubmatch(text, -1) {
				if strings.ContainsAny(span[1], `/\`) {
					continue
				}
				for _, word := range planIdentifier.FindAllString(span[1], -1) {
					if declared[word] {
						out[word] = true
					}
				}
			}
		}
	}
	return out
}

// RetargetTests applies the file plans and the call facts of the snapshot to
// the Analyst's test targets once the production files are planned, before
// any test is planned. The Analyst picks tests before the production edits
// are known; these rules check its picks against what the plans edit.
//
//   - When every production edit of the revision is in frontend code, a Go
//     test checks none of it and is demoted.
//   - A Go test whose known reach holds none of the Go production files
//     edited for its BPMN change (or, in a change that edits none, for the
//     revision) is demoted.
//   - The functions a Go production file's edit plans name are its planned
//     functions. When no Go test kept anywhere in the revision calls one of
//     them, directly or through one production function, and existing tests
//     call one by name, the caller of the most planned functions (then of the
//     most functions of the file) joins the changes that edit the file, except
//     where the Analyst rejected it. A kept test that reaches planned files
//     of its change but calls none of their planned functions, while another
//     kept test calls them, is demoted; a test that also reaches an edited
//     file whose plans name no function stays.
//
// Nothing changes without the facts: other languages, reloaded sessions and
// plans that name no declared function keep the Analyst's verdicts.
func (e FocusedEngine) RetargetTests(ctx context.Context, b *EvidenceBundle, decisions []CandidateDecision, plans []FilePlan) []CandidateDecision {
	if _, ok := e.Tools.(ReachCatalog); !ok {
		return decisions
	}
	unit := func(changeType domain.ChangeType, elementID string) string {
		return string(changeType) + "\x00" + elementID
	}
	edited := map[string]map[string]bool{} // change -> edited Go production files
	revision := map[string]bool{}
	plansOf := map[string][]FilePlan{}
	productionEdits, frontendEdits := 0, 0
	for _, p := range plans {
		if !editAction(p.Action) || !productionTarget(p.File, p.Module, p.Layer) {
			continue
		}
		productionEdits++
		if lightFileRole(p.File, p.Module, p.Layer) == "frontend" {
			frontendEdits++
		}
		if !isGoSourcePath(p.File) {
			continue
		}
		u := unit(p.ChangeType, p.ElementID)
		if edited[u] == nil {
			edited[u] = map[string]bool{}
		}
		edited[u][p.File] = true
		revision[p.File] = true
		plansOf[p.File] = append(plansOf[p.File], p)
	}
	out := append([]CandidateDecision(nil), decisions...)
	demote := func(d *CandidateDecision, why string) {
		d.Verdict = VerdictWeak
		rationale := []rune(why + d.Rationale)
		d.Rationale = string(rationale[:min(len(rationale), maxRationaleRunes)])
	}
	if productionEdits > 0 && frontendEdits == productionEdits {
		for i := range out {
			if out[i].Verdict == VerdictRelevant && isGoTestSourcePath(out[i].File) {
				demote(&out[i], frontendOnlyRationale)
			}
		}
		return out
	}
	if len(revision) == 0 {
		return out
	}
	scope := func(u string) map[string]bool {
		if own := edited[u]; len(own) > 0 {
			return own
		}
		return revision
	}
	for i := range out {
		d := &out[i]
		if d.Verdict == VerdictRelevant && isGoTestSourcePath(d.File) && testReachesNone(e.Tools, d.File, scope(unit(d.ChangeType, d.ElementID))) {
			demote(d, editOutcomeRationale)
		}
	}
	catalog, ok := e.Tools.(TestDiscoveryCatalog)
	decls, ok2 := e.Tools.(GoDeclCatalog)
	if !ok || !ok2 {
		return out
	}
	files := make([]string, 0, len(revision))
	for f := range revision {
		files = append(files, f)
	}
	sort.Strings(files)
	planned := map[string]map[string]bool{}
	facts := map[string]map[string]ReachingTest{} // production file -> Go test -> facts
	for _, f := range files {
		declared := map[string]bool{}
		for _, name := range decls.GoFuncNames(f) {
			declared[name] = true
		}
		names := plannedGoFunctions(plansOf[f], declared)
		if len(names) == 0 {
			continue
		}
		planned[f] = names
		facts[f] = map[string]ReachingTest{}
		for _, t := range catalog.TestsReaching(f) {
			if isGoTestSourcePath(t.File) {
				facts[f][t.File] = t
			}
		}
	}
	if len(planned) == 0 {
		return out
	}
	count := func(list []string, names map[string]bool) int {
		n := 0
		for _, name := range list {
			if names[name] {
				n++
			}
		}
		return n
	}
	calls := func(test, f string) int { return count(facts[f][test].Calls, planned[f]) }
	exercises := func(test, f string) bool {
		t, ok := facts[f][test]
		return ok && count(t.Calls, planned[f])+count(t.Through, planned[f]) > 0
	}
	nameList := func(names map[string]bool) string {
		list := make([]string, 0, len(names))
		for name := range names {
			list = append(list, name)
		}
		sort.Strings(list)
		return strings.Join(list, ", ")
	}
	calledNames := func(test, f string) string {
		var list []string
		for _, name := range facts[f][test].Calls {
			if planned[f][name] {
				list = append(list, name)
			}
		}
		return strings.Join(list, ", ")
	}
	kept := map[string]bool{}                   // Go tests RELEVANT in some change
	verdicts := map[string]map[string]Verdict{} // change -> Go test -> verdict
	for _, d := range out {
		if !isGoTestSourcePath(d.File) {
			continue
		}
		u := unit(d.ChangeType, d.ElementID)
		if verdicts[u] == nil {
			verdicts[u] = map[string]Verdict{}
		}
		verdicts[u][d.File] = d.Verdict
		if d.Verdict == VerdictRelevant {
			kept[d.File] = true
		}
	}
	keptList := func() []string {
		list := make([]string, 0, len(kept))
		for t := range kept {
			list = append(list, t)
		}
		sort.Strings(list)
		return list
	}
	caller := map[string]string{} // planned file -> kept test that calls a planned function
	exercised := map[string]bool{}
	for _, f := range files {
		if planned[f] == nil {
			continue
		}
		for _, t := range keptList() {
			if exercises(t, f) {
				exercised[f] = true
				if calls(t, f) > 0 && caller[f] == "" {
					caller[f] = t
				}
			}
		}
	}
	added := map[string]Candidate{}
	for _, f := range files {
		if planned[f] == nil || exercised[f] || ctx.Err() != nil {
			continue
		}
		var callers []ReachingTest
		for _, t := range facts[f] {
			if calls(t.File, f) > 0 {
				callers = append(callers, t)
			}
		}
		sort.Slice(callers, func(i, j int) bool {
			a, b := callers[i], callers[j]
			if x, y := calls(a.File, f), calls(b.File, f); x != y {
				return x > y
			}
			if len(a.Calls) != len(b.Calls) {
				return len(a.Calls) > len(b.Calls)
			}
			if a.Direct != b.Direct {
				return a.Direct
			}
			if a.Reach != b.Reach {
				return a.Reach < b.Reach
			}
			return a.File < b.File
		})
		for _, pick := range callers {
			var targets []int // changes that edit f and did not reject pick
			for ci, ch := range b.Changes {
				u := unit(ch.ChangeType, ch.ElementID)
				if edited[u][f] && verdicts[u][pick.File] != VerdictReject {
					targets = append(targets, ci)
				}
			}
			if len(targets) == 0 {
				continue
			}
			rationale := fmt.Sprintf(callerRationale, f, nameList(planned[f]), calledNames(pick.File, f))
			cand, seen := added[pick.File]
			joined := false
			for _, ci := range targets {
				ch := b.Changes[ci]
				u := unit(ch.ChangeType, ch.ElementID)
				if verdicts[u][pick.File] == VerdictWeak {
					for i := range out {
						d := &out[i]
						if unit(d.ChangeType, d.ElementID) == u && d.File == pick.File && d.Verdict == VerdictWeak {
							d.Verdict = VerdictRelevant
							text := []rune(rationale + d.Rationale)
							d.Rationale = string(text[:min(len(text), maxRationaleRunes)])
						}
					}
					verdicts[u][pick.File] = VerdictRelevant
					joined = true
					continue
				}
				if !seen {
					if len(added) >= maxDiscoveredTests {
						break
					}
					var ok bool
					if cand, ok = e.discoveredTestCandidate(ctx, pick, f, strings.Split(calledNames(pick.File, f), ", ")); !ok {
						break
					}
					added[pick.File], seen = cand, true
				}
				mergeFocusedCandidate(&b.Changes[ci], cand)
				nd := CandidateDecision{ChangeType: ch.ChangeType, ElementID: ch.ElementID, File: cand.File, Verdict: VerdictRelevant, Rationale: rationale, EvidenceIDs: []string{cand.Evidence[0].ID}}
				if !hasFocusedDecision(out, nd) {
					out = append(out, nd)
				}
				if verdicts[u] == nil {
					verdicts[u] = map[string]Verdict{}
				}
				verdicts[u][pick.File] = VerdictRelevant
				joined = true
			}
			if joined {
				kept[pick.File] = true
				exercised[f] = true
				caller[f] = pick.File
			}
			break
		}
	}
	// A kept test that reaches planned files of its change but calls none of
	// their planned functions, while another kept test calls them, is demoted.
	for i := range out {
		d := &out[i]
		if d.Verdict != VerdictRelevant || !isGoTestSourcePath(d.File) {
			continue
		}
		own := scope(unit(d.ChangeType, d.ElementID))
		stays := false
		var against []string
		for _, f := range files {
			if !own[f] || testReachesNone(e.Tools, d.File, map[string]bool{f: true}) {
				continue
			}
			if planned[f] == nil || exercises(d.File, f) || caller[f] == "" || caller[f] == d.File {
				stays = true
				break
			}
			against = append(against, f)
		}
		if stays || len(against) == 0 {
			continue
		}
		f := against[0]
		demote(d, fmt.Sprintf(notCallerRationale, nameList(planned[f]), f, caller[f], calledNames(caller[f], f)))
	}
	return out
}
