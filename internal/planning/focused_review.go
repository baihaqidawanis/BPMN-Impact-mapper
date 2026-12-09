package planning

import (
	"context"
	"fmt"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// Prefer one combined audit; partition only when the real context guard fails.
type combinedFirstModel struct{ AgentModel }

func (combinedFirstModel) PreferFileReview() bool { return false }

// Fast reviews a multi-file plan per file: a combined prompt that overflows
// the context is only detected after the model has read all of it.
type fileFirstModel struct{ AgentModel }

func (fileFirstModel) PreferFileReview() bool { return true }

// Correct source-bound failing targets once. Generic issues and missing source
// remain visible; they do not restart Analyst or trigger another revision loop.
func (e FocusedEngine) reviseFocusedPlan(ctx context.Context, id string, s *AgentSession, review AgentReview) (bool, error) {
	if len(review.Findings) == 0 {
		return false, nil
	}
	input := s.Bundle
	input.Changes = nil
	var decisions []CandidateDecision
	const ultraLightCorrectionLimit = 2
	for _, change := range s.Bundle.Changes {
		next := change
		next.Candidates = nil
		for _, candidate := range change.Candidates {
			if e.UltraLight && len(decisions) >= ultraLightCorrectionLimit {
				break
			}
			failed := false
			needsEvidence := false
			for _, f := range review.Findings {
				if f.ChangeType != string(change.ChangeType) || f.ElementID != change.ElementID || f.File != candidate.File || f.Symbol != candidate.Symbol {
					continue
				}
				for _, check := range f.Checks {
					if check.Status == "NEED_EVIDENCE" {
						needsEvidence = true
					}
					if check.Status == "REVISE" {
						failed = true
					}
				}
			}
			if !failed || needsEvidence {
				continue
			}
			for _, d := range s.Decisions {
				if d.ChangeType == change.ChangeType && d.ElementID == change.ElementID && d.File == candidate.File && d.Symbol == candidate.Symbol && d.Verdict == VerdictRelevant {
					next.Candidates = append(next.Candidates, candidate)
					decisions = append(decisions, d)
					break
				}
			}
		}
		if len(next.Candidates) > 0 {
			input.Changes = append(input.Changes, next)
		}
	}
	if len(decisions) == 0 {
		return false, nil
	}
	input.ContextID, _ = ComputeContextID(input)
	feedback := []string{"FINAL TARGETED CORRECTION: revise only the supplied targets using the review findings. Other files are outside this correction. Return NO_CHANGE with empty edits when this file can stay as-is under the coordinated plan. For any remaining required edit, give concrete changes and observable checks."}
	for _, f := range review.Findings {
		for _, d := range decisions {
			if f.ChangeType == string(d.ChangeType) && f.ElementID == d.ElementID && f.File == d.File && f.Symbol == d.Symbol {
				for _, check := range f.Checks {
					if check.Status == "REVISE" {
						feedback = append(feedback, fmt.Sprintf("%s/%s %s %s: %s: %s", f.ChangeType, f.ElementID, f.File, f.Symbol, check.Criterion, check.Finding))
					}
				}
			}
		}
	}
	var prior []FilePlan
	for _, p := range s.Draft {
		for _, d := range decisions {
			if p.ChangeType == d.ChangeType && p.ElementID == d.ElementID && p.File == d.File && p.Symbol == d.Symbol {
				prior = append(prior, p)
				break
			}
		}
	}
	engine := AgentEngine{Model: e.Model, Tools: e.Tools, Store: e.Store, InitialDecisions: decisions, InitialFeedback: feedback, InitialDraft: prior, RelatedProposals: BuildProposalContracts(s.Draft, prior), DeferReview: true, Budget: AgentBudget{MaxTurns: 4, MaxTools: 0, MaxRevisions: 0, MaxDiscoveries: 0}}
	child, err := engine.Run(ctx, "fix-"+agentDigest([]any{id, input.ContextID, feedback})[:48], input)
	s.Turns += child.Turns
	if err != nil && child.Status != "NEEDS_REVIEW" {
		return false, err
	}
	if !child.AwaitingCombinedReview {
		return false, nil
	}
	if _, err := child.ChangePlan(); err != nil {
		return false, nil
	}
	for _, p := range child.Draft {
		for i, old := range s.Draft {
			if hasFocusedPlan([]FilePlan{old}, p) {
				s.Draft[i] = p
				break
			}
		}
	}
	adoptCalledTargets(s, child)
	s.Revisions++
	s.Role = Reviewer
	s.ProgressMessage = "Checking the targeted correction; no additional revision loop is allowed."
	if err := e.Store.Save(ctx, *s); err != nil {
		return false, err
	}
	return true, nil
}

// maxPolishAttempts bounds post-batch polish to one rewrite per draft item.
// Run 38686343 showed a second attempt rarely cleared the remaining issues
// while doubling the post-batch wall-clock time.
const maxPolishAttempts = 1

// polishDeterministicPlanIssues runs at most one lightweight single-proposal
// Planner pass per draft item that still has deterministic schema/table/routing
// issues after all batches complete. Any error, invalid output, action flip, or
// non-decreasing issue count safely falls back to the existing draft item.
func (e FocusedEngine) polishDeterministicPlanIssues(ctx context.Context, id string, s *AgentSession) {
	if len(s.Draft) == 0 {
		return
	}
	var headContracts []ProposalContract
	if catalog, ok := e.Tools.(MigrationHeadCatalog); ok {
		for _, headFile := range catalog.MigrationHeads() {
			headContracts = append(headContracts, ProposalContract{
				File:           headFile,
				Action:         domain.ActionNoAction,
				TargetBehavior: "Highest existing numbered migration in this directory; any new forward migration must use a higher number.",
			})
		}
	}
	var schemaFacts []SchemaFact
	if sc, ok := e.Tools.(SchemaFactCatalog); ok {
		schemaFacts = sc.SchemaFacts()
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
	var httpErrors []HTTPErrorContract
	if catalog, ok := e.Tools.(HTTPErrorCatalog); ok {
		httpErrors = catalog.HTTPErrorContracts()
	}
	changeMap := make(map[string]ChangeInput, len(s.Bundle.Changes))
	for _, ch := range s.Bundle.Changes {
		changeMap[planKey(ch.ChangeType, ch.ElementID, "", "")] = ch
	}
	evalIssues := func(p FilePlan) []string {
		rel := append([]ProposalContract(nil), headContracts...)
		rel = append(rel, schemaFactContractsForPlan(s.Bundle.ProcessContext, p, schemaFacts)...)
		var out []string
		out = append(out, migrationPrerequisiteIssuesWithRelated(s.Bundle, []FilePlan{p}, rel)...)
		out = append(out, rollbackRowStrategyIssuesWithRelated(s.Bundle, []FilePlan{p}, rel)...)
		if err := validateRoutingPlanWithContext(s.Bundle.ProcessContext, changeMap[planKey(p.ChangeType, p.ElementID, "", "")], p); err != nil {
			out = append(out, err.Error())
		}
		out = append(out, redoPolishIssues(s.Bundle.ProcessContext, p)...)
		out = append(out, switchPolishIssues(s.Bundle.ProcessContext, p)...)
		out = append(out, crossRequestNFCPolishIssues(s.Bundle.ProcessContext, p, headContracts)...)
		out = append(out, schemaReferenceIssues(p, schemaTables, knownIdent)...)
		out = append(out, goMemberIssues(p, goMembers)...)
		out = append(out, httpErrorIssues(p, httpErrors)...)
		return cleanStrings(out)
	}
	evalFieldHits := func(p FilePlan) int {
		rel := append([]ProposalContract(nil), headContracts...)
		rel = append(rel, schemaFactContractsForPlan(s.Bundle.ProcessContext, p, schemaFacts)...)
		hits := 0
		for _, field := range []string{p.CurrentBehavior, p.DesignRationale} {
			if field == "" {
				continue
			}
			probe := FilePlan{File: p.File, Layer: p.Layer, Action: p.Action, CurrentBehavior: field}
			hits += len(migrationPrerequisiteIssuesWithRelated(s.Bundle, []FilePlan{probe}, rel))
		}
		for _, step := range p.ProposedChanges {
			probe := FilePlan{File: p.File, Layer: p.Layer, Action: p.Action, ProposedChanges: []string{step}}
			hits += len(migrationPrerequisiteIssuesWithRelated(s.Bundle, []FilePlan{probe}, rel))
		}
		for _, step := range p.Steps {
			probe := FilePlan{File: p.File, Layer: p.Layer, Action: p.Action, Steps: []string{step}}
			hits += len(migrationPrerequisiteIssuesWithRelated(s.Bundle, []FilePlan{probe}, rel))
		}
		return hits
	}
	for idx, p := range s.Draft {
		if ctx.Err() != nil {
			return
		}
		if (p.Action != domain.ActionModify && p.Action != domain.ActionAdd) || p.Layer == "documentation" || isConsolidatedPointer(p) {
			continue
		}
		oldIssues := evalIssues(p)
		if len(oldIssues) == 0 {
			continue
		}
		ch, ok := changeMap[planKey(p.ChangeType, p.ElementID, "", "")]
		if !ok {
			continue
		}
		var matchedCand *Candidate
		for ci := range ch.Candidates {
			if ch.Candidates[ci].File == p.File && (ch.Candidates[ci].Symbol == p.Symbol || ch.Candidates[ci].Symbol == "") {
				c := ch.Candidates[ci]
				c.Symbol = p.Symbol
				matchedCand = &c
				break
			}
		}
		var matchedDec *CandidateDecision
		for di := range s.Decisions {
			d := s.Decisions[di]
			if d.ChangeType == p.ChangeType && d.ElementID == p.ElementID && d.File == p.File && (d.Symbol == p.Symbol || d.Symbol == "") && d.Verdict == VerdictRelevant {
				d.Symbol = p.Symbol
				matchedDec = &d
				break
			}
		}
		if matchedCand == nil || matchedDec == nil {
			continue
		}
		singleChange := ch
		singleChange.Candidates = []Candidate{*matchedCand}
		input := s.Bundle
		input.Changes = []ChangeInput{singleChange}
		input.ContextID, _ = ComputeContextID(input)
		bestPlan := p
		bestIssues := oldIssues
		bestHits := evalFieldHits(p)
		oldHits := bestHits
		for attempt := 0; attempt < maxPolishAttempts && len(bestIssues) > 0; attempt++ {
			if ctx.Err() != nil {
				return
			}
			feedback := make([]string, 0, len(bestIssues)+1)
			if attempt == 0 {
				feedback = append(feedback, fmt.Sprintf("POST-BATCH DETERMINISTIC POLISH: keep action=%s on %s and preserve all valid branches, forward migration numbers, and acceptance checks from your draft while fixing ONLY the specific issues below across summary, current_behavior, design_rationale, proposed_changes, steps, and acceptance_checks:", bestPlan.Action, bestPlan.File))
			} else {
				feedback = append(feedback, fmt.Sprintf("POST-BATCH DETERMINISTIC POLISH RETRY (previous draft was rejected because it still violated the checks below — DO NOT copy the old wording verbatim): keep action=%s on %s, and explicitly rewrite EVERY sentence in summary, current_behavior, design_rationale, proposed_changes, steps, and acceptance_checks that violates the issues below:", bestPlan.Action, bestPlan.File))
			}
			feedback = append(feedback, bestIssues...)
			runPolish := func(polishInput EvidenceBundle, suffix string, fb []string, related []ProposalContract) (AgentSession, error) {
				childID := "polish-" + agentDigest([]any{id, idx, attempt, suffix, polishInput.ContextID, bestIssues, bestHits})[:44]
				return (AgentEngine{
					Model:            e.Model,
					Tools:            e.Tools,
					Store:            e.Store,
					InitialDecisions: []CandidateDecision{*matchedDec},
					InitialFeedback:  fb,
					InitialDraft:     []FilePlan{bestPlan},
					RelatedProposals: related,
					DeferReview:      true,
					Budget:           AgentBudget{MaxTurns: 3, MaxTools: 0, MaxRevisions: 0, MaxDiscoveries: 0},
				}).Run(ctx, childID, polishInput)
			}
			usedInput, usedRelated := input, headContracts
			child, err := runPolish(input, "full", feedback, headContracts)
			s.Turns += child.Turns
			if (err != nil || !child.AwaitingCombinedReview || len(child.Draft) != 1) && input.ProcessContext != nil {
				// On larger BPMN graphs (e.g. Switch / NFC), the full before/after
				// process context plus prior draft can exceed context budget during
				// 1-file polish. Retry once without the redundant ProcessContext
				// (the prior FilePlan, source evidence, and exact deterministic
				// feedback are already present); evalIssues still validates the
				// polished output against the full s.Bundle.ProcessContext.
				compactInput := input
				compactInput.ProcessContext = nil
				compactInput.ContextID, _ = ComputeContextID(compactInput)
				headContractsCompact := headContracts
				if !planMentionsMigration(bestPlan) && !hasCrossRequestStoredRouteNFC(s.Bundle.ProcessContext) {
					headContractsCompact = nil
				}
				usedInput, usedRelated = compactInput, headContractsCompact
				child, err = runPolish(compactInput, "compact", feedback, headContractsCompact)
				s.Turns += child.Turns
			}
			if err != nil || !child.AwaitingCombinedReview || len(child.Draft) != 1 {
				break
			}
			if _, err := child.ChangePlan(); err != nil {
				break
			}
			polished := child.Draft[0]
			if polished.File == p.File && polished.Action != p.Action {
				// The polish turned the plan into another action (typically
				// NO_ACTION with empty steps while its summary still calls for a
				// change), which escapes every MODIFY check. Give it one more
				// turn that holds the action and keeps the checks it wrote.
				retry := keepActionPolishFeedback(p, polished, feedback)
				again, againErr := runPolish(usedInput, "keep-action", retry, usedRelated)
				s.Turns += again.Turns
				if againErr != nil || !again.AwaitingCombinedReview || len(again.Draft) != 1 {
					break
				}
				if _, err := again.ChangePlan(); err != nil {
					break
				}
				polished = again.Draft[0]
			}
			if polished.File != p.File || polished.Action != p.Action {
				break
			}
			if polished.Symbol == "" && p.Symbol != "" {
				polished.Symbol = p.Symbol
			}
			if polished.Symbol != p.Symbol {
				break
			}
			newIssues := evalIssues(polished)
			newHits := evalFieldHits(polished)
			if len(newIssues) < len(bestIssues) || (len(newIssues) == len(bestIssues) && newHits < bestHits) {
				bestPlan = polished
				bestIssues = newIssues
				bestHits = newHits
			}
		}
		if len(bestIssues) < len(oldIssues) || (len(bestIssues) == len(oldIssues) && bestHits < oldHits) {
			s.Draft[idx] = bestPlan
			s.Revisions++
		}
	}
	// A schema prerequisite the polish left open is fully given by the
	// schema facts, so the host writes it instead of leaving a warning.
	s.Draft = hostSchemaPrerequisites(s.Bundle, s.Draft, func(p FilePlan) []ProposalContract {
		rel := append([]ProposalContract(nil), headContracts...)
		return append(rel, schemaFactContractsForPlan(s.Bundle.ProcessContext, p, schemaFacts)...)
	})
}

// keepActionPolishFeedback builds the feedback for the single extra polish turn
// that follows a polish which changed the plan's action. It repeats the action
// to keep, carries the acceptance checks the discarded output wrote (they are
// the model's own text, often the part that fixed the issues), and then the
// original polish issues.
func keepActionPolishFeedback(p, discarded FilePlan, feedback []string) []string {
	out := []string{fmt.Sprintf("POST-BATCH DETERMINISTIC POLISH ACTION RETRY: your previous polish returned action=%s for %s and was discarded. The draft still needs action=%s: return exactly one plan for %s with action=%s and non-empty proposed_changes, steps and acceptance_checks, fixing the issues below. Changing the action again discards the polish.", discarded.Action, p.File, p.Action, p.File, p.Action)}
	if checks := cleanStrings(discarded.AcceptanceChecks); len(checks) > 0 {
		if len(checks) > 10 {
			checks = checks[:10]
		}
		out = append(out, "Acceptance checks from your discarded output; keep the ones that fit the plan and make proposed_changes and steps implement them: "+strings.Join(checks, " | "))
	}
	if len(feedback) > 1 {
		out = append(out, feedback[1:]...)
	}
	return out
}

// replanRejectedBatch gives a batch that ended without a valid plan, because a
// host guard kept rejecting its drafts, one fresh Planner session seeded with
// the Analyst decisions and the last guard feedback. The batch keeps its
// original outcome when the replan errors or is still invalid.
func (e FocusedEngine) replanRejectedBatch(ctx context.Context, childID string, child AgentSession, related []ProposalContract) (AgentSession, bool) {
	if ctx.Err() != nil || child.Status != "NEEDS_REVIEW" || child.AwaitingCombinedReview || len(child.Decisions) == 0 || changesWithCandidates(child.Bundle) != 1 {
		return AgentSession{}, false
	}
	if _, err := child.ChangePlan(); err == nil {
		return AgentSession{}, false
	}
	guard := ""
	for i := len(child.Feedback) - 1; i >= 0; i-- {
		if strings.Contains(child.Feedback[i], ErrAgentPlanIncomplete.Error()) {
			guard = child.Feedback[i]
			break
		}
	}
	relevant := false
	for _, d := range child.Decisions {
		relevant = relevant || d.Verdict == VerdictRelevant
	}
	if guard == "" || !relevant {
		return AgentSession{}, false
	}
	feedback := []string{
		"REPLAN AFTER HOST REJECTION: earlier drafts for this change were rejected repeatedly by the check below. Write every planning target anew from the cited source and bundle.branch_outcomes; rewrite the quoted sentence and any sentence with the same meaning, do not reuse the rejected wording.",
		guard,
	}
	replan, err := (AgentEngine{
		Model:            e.Model,
		Tools:            e.Tools,
		Store:            e.Store,
		InitialDecisions: child.Decisions,
		InitialFeedback:  feedback,
		RelatedProposals: related,
		DeferReview:      true,
		Budget:           AgentBudget{MaxTurns: 4, MaxTools: 0, MaxRevisions: 0, MaxDiscoveries: 0},
	}).Run(ctx, childID+"-replan", child.Bundle)
	if err != nil || !replan.AwaitingCombinedReview || len(replan.Draft) == 0 {
		return replan, false
	}
	if _, err := replan.ChangePlan(); err != nil {
		return replan, false
	}
	return replan, true
}

// changesWithCandidates counts the bundle changes that carry planning targets;
// file-level planning adds the other changes of a file as context only.
func changesWithCandidates(b EvidenceBundle) int {
	n := 0
	for _, c := range b.Changes {
		if len(c.Candidates) > 0 {
			n++
		}
	}
	return n
}
