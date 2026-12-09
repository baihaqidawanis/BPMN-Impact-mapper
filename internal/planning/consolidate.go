package planning

import (
	"context"
	"fmt"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// consolidatedPointerPrefix marks a draft item whose implementation lives in
// the consolidated plan of the same file. Pointer items keep their BPMN change
// and action so per-change coverage is unchanged, but carry no separate edit.
const consolidatedPointerPrefix = "Covered by the consolidated plan for this file"

func isConsolidatedPointer(p FilePlan) bool {
	return strings.HasPrefix(p.Summary, consolidatedPointerPrefix)
}

// withoutCoveredPointers drops pointer items whose file still has a
// consolidated proposal in the list. A pointer repeats that proposal, so
// reviewing it separately only costs output tokens; its BPMN change stays in
// the review through pointerCoverageNote.
func withoutCoveredPointers(draft []FilePlan) []FilePlan {
	owners := map[string]bool{}
	for _, p := range draft {
		if !isConsolidatedPointer(p) {
			owners[p.File] = true
		}
	}
	out := make([]FilePlan, 0, len(draft))
	for _, p := range draft {
		if isConsolidatedPointer(p) && owners[p.File] {
			continue
		}
		out = append(out, p)
	}
	return out
}

// pointerCoverageNote tells the reviewer which BPMN changes have no proposal
// of their own because the consolidated proposal of the same file covers them.
func pointerCoverageNote(draft []FilePlan) string {
	owners := map[string]bool{}
	for _, p := range draft {
		if !isConsolidatedPointer(p) {
			owners[p.File] = true
		}
	}
	var lines []string
	for _, p := range draft {
		if isConsolidatedPointer(p) && owners[p.File] {
			lines = append(lines, fmt.Sprintf("%s %s in %s", p.ChangeType, p.ElementID, p.File))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "CONSOLIDATED COVERAGE: these BPMN changes are implemented by the single consolidated proposal of the named file and are not listed separately; count them as covered by it and judge them through its edits and acceptance checks: " + strings.Join(lines, "; ") + ". "
}

// consolidationGroups returns, per file in first-draft order, the draft
// indices of MODIFY/ADD implementation plans from at least two different BPMN
// changes. Documentation, historical migrations and existing pointers are
// excluded; a file mixing actions is left alone.
func consolidationGroups(draft []FilePlan) ([]string, map[string][]int) {
	groups := map[string][]int{}
	var files []string
	for i, p := range draft {
		if (p.Action != domain.ActionModify && p.Action != domain.ActionAdd) || p.Layer == "documentation" || IsHistoricalMigration(p.File) || isConsolidatedPointer(p) {
			continue
		}
		if _, ok := groups[p.File]; !ok {
			files = append(files, p.File)
		}
		groups[p.File] = append(groups[p.File], i)
	}
	var out []string
	for _, file := range files {
		idx := groups[file]
		changes := map[string]bool{}
		sameAction := true
		for _, i := range idx {
			changes[string(draft[i].ChangeType)+"\x00"+draft[i].ElementID] = true
			sameAction = sameAction && draft[i].Action == draft[idx[0]].Action
		}
		if len(changes) >= 2 && sameAction {
			out = append(out, file)
		} else {
			delete(groups, file)
		}
	}
	return out, groups
}

// canonicalDraftIndex picks the most complete plan of a group (acceptance
// checks, then proposed edits, then steps); ties keep draft order.
func canonicalDraftIndex(draft []FilePlan, idx []int) int {
	best, bestScore := idx[0], -1
	for _, i := range idx {
		p := draft[i]
		score := 1000*len(cleanStrings(p.AcceptanceChecks)) + 30*len(cleanStrings(p.ProposedChanges)) + len(cleanStrings(p.Steps))
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

func consolidationExcerpt(p FilePlan, title string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s %s] target: %s", p.ChangeType, title, singleLine(p.TargetBehavior))
	for i, c := range cleanStrings(p.ProposedChanges) {
		fmt.Fprintf(&b, " | edit %d: %s", i+1, singleLine(c))
	}
	for i, c := range cleanStrings(p.AcceptanceChecks) {
		fmt.Fprintf(&b, " | check %d: %s", i+1, singleLine(c))
	}
	text := b.String()
	if r := []rune(text); len(r) > 1800 {
		text = string(r[:1800]) + " ..."
	}
	return text
}

// consolidatedPointer keeps the draft's own current/target behaviour,
// rationale and evidence, so the item still passes the host validators that
// allow a VERIFY candidate to become MODIFY (SupportsVerifiedEdit), and only
// replaces the edit itself with a reference to the consolidated plan.
func consolidatedPointer(p FilePlan, canonical FilePlan, canonicalTitle string) FilePlan {
	q := p
	q.Summary = fmt.Sprintf("%s (`%s`, listed under %s %s); no separate edit.", consolidatedPointerPrefix, canonical.File, canonical.ChangeType, canonicalTitle)
	q.Steps = []string{fmt.Sprintf("No separate edit: apply the consolidated plan for `%s`.", canonical.File)}
	q.ProposedChanges = []string{fmt.Sprintf("Implemented by the consolidated %s plan for `%s` (%s %s).", canonical.Action, canonical.File, canonical.ChangeType, canonicalTitle)}
	q.AcceptanceChecks = []string{fmt.Sprintf("Covered by the acceptance checks of the consolidated plan for `%s` (%s %s).", canonical.File, canonical.ChangeType, canonicalTitle)}
	return q
}

// consolidateSameFilePlans merges the drafts that different BPMN changes made
// for the same file into one plan, so a developer reads one consistent edit
// (names, status values, audit codes) and review runs once per file. One
// bounded Planner pass per file; any error, invalid output, action change,
// lost acceptance check or new schema issue keeps the original drafts.
func (e FocusedEngine) consolidateSameFilePlans(ctx context.Context, id string, s *AgentSession) {
	files, groups := consolidationGroups(s.Draft)
	if len(files) == 0 {
		return
	}
	var headContracts []ProposalContract
	if catalog, ok := e.Tools.(MigrationHeadCatalog); ok {
		for _, headFile := range catalog.MigrationHeads() {
			headContracts = append(headContracts, ProposalContract{File: headFile, Action: domain.ActionNoAction, TargetBehavior: "Highest existing numbered migration in this directory; any new forward migration must use a higher number."})
		}
	}
	var schemaTables []SchemaTable
	if catalog, ok := e.Tools.(SchemaTableCatalog); ok {
		schemaTables = catalog.SchemaTables()
	}
	var knownIdent func(string) bool
	if ids, ok := e.Tools.(SourceIdentifierCatalog); ok {
		knownIdent = ids.ContainsSourceIdentifier
	}
	var goMembers *GoMemberIndex
	if catalog, ok := e.Tools.(GoMemberCatalog); ok {
		goMembers = catalog.GoMemberIndex()
	}
	changeMap := make(map[string]ChangeInput, len(s.Bundle.Changes))
	for _, ch := range s.Bundle.Changes {
		changeMap[planKey(ch.ChangeType, ch.ElementID, "", "")] = ch
	}
	title := func(p FilePlan) string {
		if ch, ok := changeMap[planKey(p.ChangeType, p.ElementID, "", "")]; ok && ch.ElementName != "" {
			return fmt.Sprintf("%q (%s)", ch.ElementName, p.ElementID)
		}
		return p.ElementID
	}
	for gi, file := range files {
		if ctx.Err() != nil {
			return
		}
		idx := groups[file]
		canon := canonicalDraftIndex(s.Draft, idx)
		p := s.Draft[canon]
		ch, ok := changeMap[planKey(p.ChangeType, p.ElementID, "", "")]
		if !ok {
			continue
		}
		var cand *Candidate
		for ci := range ch.Candidates {
			if ch.Candidates[ci].File == p.File && (ch.Candidates[ci].Symbol == p.Symbol || ch.Candidates[ci].Symbol == "") {
				c := ch.Candidates[ci]
				c.Symbol = p.Symbol
				cand = &c
				break
			}
		}
		var dec *CandidateDecision
		for _, d := range s.Decisions {
			if d.ChangeType == p.ChangeType && d.ElementID == p.ElementID && d.File == p.File && (d.Symbol == p.Symbol || d.Symbol == "") && d.Verdict == VerdictRelevant {
				d.Symbol = p.Symbol
				dec = &d
				break
			}
		}
		if cand == nil || dec == nil {
			continue
		}
		feedback := []string{fmt.Sprintf("SAME-FILE CONSOLIDATION: your draft and the drafts below all edit %s for different BPMN changes of ONE process revision. Return ONE plan for %s with action=%s that implements every listed change together: %s and your own (%s). Use one consistent set of names, error values, status values and audit codes across all edits; where drafts disagree, follow the cited source and the schema facts in related_proposals. Keep every distinct edit and acceptance check that only one draft has, keep unchanged sibling branches unchanged, and stay within 8 proposed_changes, 8 acceptance_checks and 20 steps.", file, file, p.Action, func() string {
			var names []string
			for _, i := range idx {
				if i != canon {
					names = append(names, title(s.Draft[i]))
				}
			}
			return strings.Join(names, ", ")
		}(), title(p))}
		for _, i := range idx {
			if i != canon {
				feedback = append(feedback, "OTHER DRAFT "+consolidationExcerpt(s.Draft[i], title(s.Draft[i])))
			}
		}
		related := append([]ProposalContract(nil), headContracts...)
		related = append(related, BuildProposalContracts(SchemaContextPlans(s.Bundle, schemaTables), nil)...)
		single := ch
		single.Candidates = []Candidate{*cand}
		input := s.Bundle
		input.Changes = []ChangeInput{single}
		input.ContextID, _ = ComputeContextID(input)
		run := func(in EvidenceBundle, suffix string) (AgentSession, error) {
			childID := "merge-" + agentDigest([]any{id, gi, file, idx, suffix, in.ContextID, feedback})[:44]
			return (AgentEngine{
				Model:            e.Model,
				Tools:            e.Tools,
				Store:            e.Store,
				InitialDecisions: []CandidateDecision{*dec},
				InitialFeedback:  feedback,
				InitialDraft:     []FilePlan{p},
				RelatedProposals: related,
				DeferReview:      true,
				Budget:           AgentBudget{MaxTurns: 3, MaxTools: 0, MaxRevisions: 0, MaxDiscoveries: 0},
			}).Run(ctx, childID, in)
		}
		child, err := run(input, "full")
		s.Turns += child.Turns
		if (err != nil || !child.AwaitingCombinedReview || len(child.Draft) != 1) && input.ProcessContext != nil && ctx.Err() == nil {
			compact := input
			compact.ProcessContext = nil
			compact.ContextID, _ = ComputeContextID(compact)
			child, err = run(compact, "compact")
			s.Turns += child.Turns
		}
		if err != nil || !child.AwaitingCombinedReview || len(child.Draft) != 1 {
			continue
		}
		merged := child.Draft[0]
		if merged.File != p.File || merged.Action != p.Action || merged.ChangeType != p.ChangeType || merged.ElementID != p.ElementID ||
			len(cleanStrings(merged.ProposedChanges)) == 0 || len(cleanStrings(merged.AcceptanceChecks)) < len(cleanStrings(p.AcceptanceChecks)) ||
			len(schemaReferenceIssues(merged, schemaTables, knownIdent))+len(goMemberIssues(merged, goMembers)) >
				len(schemaReferenceIssues(p, schemaTables, knownIdent))+len(goMemberIssues(p, goMembers)) {
			continue
		}
		s.Draft[canon] = merged
		adoptCalledTargets(s, child)
		for _, i := range idx {
			if i != canon {
				s.Draft[i] = consolidatedPointer(s.Draft[i], merged, title(merged))
			}
		}
		s.Revisions++
	}
}
