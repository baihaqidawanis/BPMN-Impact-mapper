package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

const FocusedProtocolVersion = "focused-batches-v12-output-capacity"

// MigrationHeadCatalog is optionally implemented by SourceTools to expose the
// highest-numbered existing migration per directory in the approved snapshot.
type MigrationHeadCatalog interface {
	MigrationHeads() []string
}

// SchemaFact describes one DDL statement from an approved .up.sql migration.
type SchemaFact struct {
	File    string
	Excerpt string
}

// SchemaFactCatalog is optionally implemented by SourceTools to expose table
// and CHECK constraint facts for host-side post-batch polish checks.
type SchemaFactCatalog interface {
	SchemaFacts() []SchemaFact
}

// ProductionCallerCatalog is optionally implemented by SourceTools to answer
// static in-memory call-graph queries: whether a file (or specific symbol) has
// at least one non-test production caller in the approved snapshot.
type ProductionCallerCatalog interface {
	HasProductionCaller(file, symbol string) bool
}

// FocusedEngine reviews every change with bounded seed input per model session,
// then assembles one evidence-bound plan. It never scans the full source corpus.
type FocusedEngine struct {
	Model      AgentModel
	Tools      SourceTools
	Store      AgentSessionStore
	Light      bool
	UltraLight bool
	// Strategy selects the Ultra Light strategy (StrategyDetailed,
	// StrategyStandard or StrategyFast); empty is the per-change engine.
	Strategy string
	// AnalystParallel analyses up to this many BPMN changes at once in the
	// "file" strategy (1 = sequential). Only useful when the model server
	// runs requests in parallel (Ollama OLLAMA_NUM_PARALLEL > 1).
	AnalystParallel int
}

// MaxAnalystParallel bounds concurrent Analyst sessions.
const MaxAnalystParallel = 4

// Group by payload size as well as count; never discard a seed. The model's
// actual context guard still applies to graphs, observations and output reserve.
func focusedSeedBatches(candidates []Candidate) [][]Candidate {
	batches := [][]Candidate{}
	for start := 0; start < len(candidates); {
		stop := start + 1
		for stop < len(candidates) && stop-start < 10 {
			data, _ := json.Marshal(candidates[start : stop+1])
			if len(data) > 12000 {
				break
			}
			stop++
		}
		batches = append(batches, candidates[start:stop])
		start = stop
	}
	if len(batches) == 0 {
		return [][]Candidate{nil}
	}
	return batches
}

func focusedChildID(id string, change int, seeds []Candidate) string {
	return fmt.Sprintf("%s-fc-%d-%s", id, change, agentDigest(seeds)[:8])
}

func capacityLimitedChild(child AgentSession, err error) bool {
	if errors.Is(err, ErrAgentContextLimit) || errors.Is(err, ErrAgentOutputLimit) || errors.Is(err, errBatchReviewBudget) {
		return true
	}
	if len(child.Events) == 0 {
		return false
	}
	switch child.Events[len(child.Events)-1].Kind {
	case "CONTEXT_LIMIT", "BATCH_BUDGET_EXHAUSTED", "BUDGET_EXHAUSTED":
		return true
	default:
		return false
	}
}

func (e FocusedEngine) Run(ctx context.Context, id string, original EvidenceBundle) (AgentSession, error) {
	var s AgentSession
	if e.Model == nil || e.Tools == nil || e.Store == nil || !validAgentID(id) || len(id) > 40 {
		return s, errors.New("focused dependencies required")
	}
	if err := validateBundle(original); err != nil {
		return s, err
	}
	protocol := FocusedProtocolVersion
	if e.Light {
		protocol = "focused-light-v2-source-roles"
	}
	budget := DefaultAgentBudget()
	if e.UltraLight {
		protocol = UltraLightProtocol(e.Strategy)
		budget.MaxTools = 4
		budget.MaxDiscoveries = 2
		budget.MaxRevisions = 0
	}
	binding := agentDigest([]any{protocol, original.ContextID, e.Tools.Identity(), e.Model.Identity()})
	saved, err := e.Store.Load(ctx, id)
	if err == nil {
		if saved.Binding != binding {
			return s, errors.New("focused source/model/context changed; start a new session")
		}
		if saved.Status == "COMPLETE" || saved.Status == "NEEDS_REVIEW" {
			return saved, nil
		}
	} else if !errors.Is(err, ErrAgentSessionMissing) {
		return s, err
	}
	bundle := original
	bundle.Changes = append([]ChangeInput(nil), original.Changes...)
	s = AgentSession{Version: "1", ID: id, Binding: binding, Identity: e.Model.Identity(), Bundle: bundle, Role: Analyst, Status: "RUNNING"}
	pause := func(message string, cause error, details ...string) (AgentSession, error) {
		s.Status = "PAUSED"
		s.Feedback = append([]string{message}, details...)
		checkpoint, cancel := context.WithCancel(context.WithoutCancel(ctx))
		defer cancel()
		if err := e.Store.Save(checkpoint, s); err != nil {
			return s, err
		}
		return s, cause
	}
	var issues []string
	overlappingFiles := make(map[string]bool)
	s.FocusedReview = &FocusedReviewProgress{Light: e.Light, UltraLight: e.UltraLight, OutcomeCountsAvailable: true, CombinedReviewOnly: true}
	if e.UltraLight {
		s.FocusedReview.Strategy = e.Strategy
	}
	for _, c := range original.Changes {
		s.FocusedReview.CandidatesTotal += len(c.Candidates)
		seeds, _ := e.seedCandidatesWithContext(s.Bundle.ProcessContext, c.Candidates)
		s.FocusedReview.BatchesTotal += len(focusedSeedBatches(seeds))
	}
	if e.fileGrouped() {
		fileIssues, stop, out, err := e.runFilePlans(ctx, id, original, &s, budget, pause)
		if stop {
			return out, err
		}
		issues = append(issues, fileIssues...)
	}
	batchIndex := 0
	for i, change := range original.Changes {
		if e.fileGrouped() {
			break
		}
		initial, reserve := e.seedCandidatesWithContext(s.Bundle.ProcessContext, change.Candidates)
		batches := focusedSeedBatches(initial)
		draftStart := len(s.Draft)
		ultraSupplement := false
		for position := 0; position < len(batches); position++ {
			seeds := batches[position]
			if err := ctx.Err(); err != nil {
				return pause("Focused review interrupted; completed candidate batches are preserved.", err)
			}
			s.Role = Analyst
			s.ProgressMessage = fmt.Sprintf("Focused batch %d/%d, BPMN change %d/%d: inspect source, plan, review.", batchIndex+1, s.FocusedReview.BatchesTotal, i+1, len(original.Changes))
			s.ActiveChildID = focusedChildID(id, i, seeds)
			if err := e.Store.Save(ctx, s); err != nil {
				return s, err
			}
			input := original
			input.Changes = []ChangeInput{change}
			input.Changes[0].Candidates = append([]Candidate(nil), seeds...)
			input.ContextID, _ = ComputeContextID(input)
			// Earlier proposals for these files are coordination context only.
			// Reconstructing them from completed children keeps resume stable.
			// Also carry forward historical-migration constraint notes so storage
			// batches know about blocking schema constraints discovered earlier.
			var companion []FilePlan
			hasImplSeed := false
			for _, seed := range seeds {
				if !IsHistoricalMigration(seed.File) && seed.Layer != "documentation" {
					hasImplSeed = true
					break
				}
			}
			companionSeen := map[string]bool{}
			crossLayerFiles := map[string]bool{}
			addCompanion := func(p FilePlan) {
				k := planKey(p.ChangeType, p.ElementID, p.File, p.Symbol)
				if companionSeen[k] {
					return
				}
				companionSeen[k] = true
				companion = append(companion, p)
			}
			for draftIndex, p := range s.Draft {
				if (ultraSupplement || len(batches) > 1) && draftIndex >= draftStart {
					addCompanion(p)
					continue
				}
				if hasImplSeed && IsHistoricalMigration(p.File) {
					addCompanion(p)
					continue
				}
				matchedSeed := false
				for _, seed := range seeds {
					if p.File == seed.File {
						addCompanion(p)
						matchedSeed = true
						break
					}
				}
				// Carry forward up to 3 already-planned implementation owners from
				// earlier BPMN changes so subsequent batches know which layer already
				// owns the rule and do not duplicate edits across handler/service/store.
				if !matchedSeed && hasImplSeed && draftIndex < draftStart && len(crossLayerFiles) < 3 &&
					(p.Action == domain.ActionModify || p.Action == domain.ActionAdd || p.Action == domain.ActionRemove) {
					role := lightFileRole(p.File, p.Module, p.Layer)
					if (role == "backend" || role == "frontend") && !crossLayerFiles[p.File] {
						crossLayerFiles[p.File] = true
						compactPlan := p
						if len(compactPlan.ProposedChanges) > 1 {
							compactPlan.ProposedChanges = compactPlan.ProposedChanges[:1]
						}
						compactPlan.Assumptions = nil
						addCompanion(compactPlan)
					}
				}
			}
			if hasImplSeed {
				if catalog, ok := e.Tools.(MigrationHeadCatalog); ok {
					for _, headFile := range catalog.MigrationHeads() {
						already := false
						for _, p := range companion {
							if p.File == headFile {
								already = true
								break
							}
						}
						if !already {
							companion = append(companion, FilePlan{
								File:           headFile,
								Action:         domain.ActionNoAction,
								TargetBehavior: "Highest existing numbered migration in this directory; any new forward migration must use a higher number.",
							})
						}
					}
				}
				// Exact column names for the tables this batch touches. Without
				// them the planner guesses (e.g. a status string for a boolean
				// flag) and a later polish turn cannot repair the guess.
				if catalog, ok := e.Tools.(SchemaTableCatalog); ok {
					companion = append(companion, SchemaContextPlans(input, catalog.SchemaTables())...)
				}
				if catalog, ok := e.Tools.(HTTPErrorCatalog); ok {
					companion = append(companion, HTTPErrorContextPlans(input, catalog.HTTPErrorContracts())...)
				}
			}
			var child AgentSession
			var err error
			prevLastFeedback := ""
			sameFeedbackStreak := 0
			for autoResume := 0; ; autoResume++ {
				child, err = (AgentEngine{Model: e.Model, Tools: e.Tools, Store: e.Store, Budget: budget, DeferReview: true, InspectWeak: e.UltraLight && len(seeds) > 0, RelatedProposals: BuildProposalContracts(companion, nil)}).Run(ctx, s.ActiveChildID, input)
				if !errors.Is(err, ErrAgentModelOutput) || child.Status != "PAUSED" || len(child.Feedback) == 0 {
					break
				}
				lastFB := child.Feedback[len(child.Feedback)-1]
				if !strings.Contains(lastFB, ErrAgentPlanIncomplete.Error()) {
					break
				}
				if lastFB == prevLastFeedback || (len(child.Feedback) >= 2 && lastFB == child.Feedback[len(child.Feedback)-2]) {
					sameFeedbackStreak++
				} else {
					sameFeedbackStreak = 0
				}
				prevLastFeedback = lastFB
				if autoResume >= 5 || child.Turns >= budget.MaxTurns || sameFeedbackStreak >= 2 {
					// Never stall an end-user run on a semantic validator mismatch;
					// mark this batch for review and continue remaining batches.
					child.Status = "NEEDS_REVIEW"
					break
				}
			}
			if replanned, ok := e.replanRejectedBatch(ctx, s.ActiveChildID, child, BuildProposalContracts(companion, nil)); ok {
				s.Turns += replanned.Turns
				child.Draft = replanned.Draft
				child.Decisions = replanned.Decisions
				child.Feedback = replanned.Feedback
				child.Status = replanned.Status
				child.AwaitingCombinedReview = replanned.AwaitingCombinedReview
				err = nil
			} else {
				s.Turns += replanned.Turns
			}
			s.Turns += child.Turns
			s.Tools += child.Tools
			s.Revisions += child.Revisions
			for _, target := range child.ProductionCalledTargets {
				s.ProductionCalledTargets = appendCalledTarget(s.ProductionCalledTargets, target)
			}
			for _, o := range child.Observations {
				o.Request.ChangeIndex = i
				s.Observations = append(s.Observations, o)
			}
			if capacityLimitedChild(child, err) && len(seeds) > 1 {
				middle := len(seeds) / 2
				next := [][]Candidate{seeds[:middle], seeds[middle:]}
				batches = append(append(batches[:position:position], next...), batches[position+1:]...)
				s.FocusedReview.BatchesTotal++
				position--
				continue
			}
			if err != nil && child.Status != "NEEDS_REVIEW" {
				s.Role = child.Role
				return pause(fmt.Sprintf("Focused candidate batch %d interrupted; resume to continue.", batchIndex+1), err, child.Feedback...)
			}
			if len(child.Bundle.Changes) == 1 {
				for _, candidate := range child.Bundle.Changes[0].Candidates {
					mergeFocusedCandidate(&s.Bundle.Changes[i], candidate)
				}
			}
			if _, err := child.ChangePlan(); err != nil {
				issues = append(issues, fmt.Sprintf("Focused batch %d has no valid plan: %s", batchIndex+1, err))
				issues = append(issues, child.Feedback...)
			} else {
				for _, d := range child.Decisions {
					if !hasFocusedDecision(s.Decisions, d) {
						s.Decisions = append(s.Decisions, d)
					}
				}
				if !child.AwaitingCombinedReview && child.Status != "COMPLETE" && len(child.Draft) > 0 {
					issues = append(issues, fmt.Sprintf("Focused batch %d draft withheld because reviewer approval is incomplete; inspect its checkpoint.", batchIndex+1))
				}
				allowed := allowedPlanningTargets(s.Bundle, s.Decisions)
				for _, p := range child.Draft {
					if !child.AwaitingCombinedReview && child.Status != "COMPLETE" {
						continue
					}
					if _, ok := allowed[planKey(p.ChangeType, p.ElementID, p.File, p.Symbol)]; !ok {
						issues = append(issues, fmt.Sprintf("Withheld proposal for %s/%s: %s (%s) conflicts with the stored target decision.", p.ChangeType, p.ElementID, p.File, p.Symbol))
						continue
					}
					if !hasFocusedPlan(s.Draft, p) {
						s.Draft = append(s.Draft, p)
					} else if !overlappingFiles[p.File] {
						overlappingFiles[p.File] = true
						issues = append(issues, fmt.Sprintf("Overlapping focused batches proposed changes to %s. Check for conflicting recommendations.", p.File))
					}
				}
				if !child.AwaitingCombinedReview && child.Status != "COMPLETE" {
					issues = append(issues, child.Feedback...)
					if len(child.Feedback) == 0 {
						issues = append(issues, "A focused candidate batch still needs review.")
					}
				}
			}
			batchIndex++
			s.FocusedReview.BatchesReviewed = batchIndex
			if child.AwaitingCombinedReview {
				s.FocusedReview.BatchesPrepared++
			} else {
				s.FocusedReview.BatchesNeedingReview++
			}
			s.FocusedReview.CandidatesProcessed += len(seeds)
			if position == len(batches)-1 && len(reserve) > 0 {
				drafts := s.Draft[draftStart:]
				switch {
				case e.UltraLight:
					reserve = lightSupplement(s.Bundle.ProcessContext, change.Candidates, initial, reserve, drafts)
				case !lightNeedsMoreSourceWithContext(s.Bundle.ProcessContext, change.Candidates, drafts):
					reserve = nil
				}
				if len(reserve) == 0 {
					continue
				}
				extra := focusedSeedBatches(reserve)
				if e.UltraLight {
					extra = extra[:1]
					ultraSupplement = true
				}
				batches = append(batches, extra...)
				s.FocusedReview.BatchesTotal += len(extra)
				reserve = nil
			}
		}
	}

	s.Bundle.ContextID, _ = ComputeContextID(s.Bundle)
	s.Role = Planner
	s.ActiveChildID = ""
	s.ProgressMessage = "Consolidating plans that edit the same file."
	if err := e.Store.Save(ctx, s); err != nil {
		return s, err
	}
	e.consolidateSameFilePlans(ctx, id, &s)
	s.ProgressMessage = "Polishing schema and table references on assembled draft."
	if err := e.Store.Save(ctx, s); err != nil {
		return s, err
	}
	e.polishDeterministicPlanIssues(ctx, id, &s)
	s.Role = Reviewer
	s.ProgressMessage = "Checking the combined focused plan."
	if err := e.Store.Save(ctx, s); err != nil {
		return s, err
	}
	auditor := FullRepositoryEngine{Model: combinedFirstModel{e.Model}, Store: e.Store}
	if e.fast() {
		auditor.Model = fileFirstModel{e.Model}
	}
	if catalog, ok := e.Tools.(SchemaTableCatalog); ok {
		auditor.Schema = catalog.SchemaTables()
	}
	if catalog, ok := e.Tools.(HTTPErrorCatalog); ok {
		auditor.HTTPErrors = catalog.HTTPErrorContracts()
	}
	if catalog, ok := e.Tools.(GoMemberCatalog); ok {
		auditor.GoMembers = catalog.GoMemberIndex()
	}
	review, turns, err := auditor.reviewCombinedPlan(ctx, id, s)
	s.Turns += turns
	// Fast runs the combined review once; its issues are reported, not revised.
	if err == nil && !review.Approved && !e.fast() {
		revised, revisionErr := e.reviseFocusedPlan(ctx, id, &s, review)
		if revisionErr != nil {
			return pause("Focused plan correction interrupted; prepared drafts are preserved.", revisionErr)
		}
		if revised {
			e.polishDeterministicPlanIssues(ctx, id+"-postrev", &s)
			review, turns, err = auditor.reviewCombinedPlan(ctx, id+"-revised", s)
			s.Turns += turns
		}
	}
	if e.UltraLight {
		for _, change := range original.Changes {
			_, reserve := e.seedCandidatesWithContext(s.Bundle.ProcessContext, change.Candidates)
			if len(reserve) == 0 {
				continue
			}
			var plans []FilePlan
			for _, plan := range s.Draft {
				if plan.ChangeType == change.ChangeType && plan.ElementID == change.ElementID {
					plans = append(plans, plan)
				}
			}
			if lightNeedsMoreSourceWithContext(s.Bundle.ProcessContext, change.Candidates, plans) {
				issues = append(issues, fmt.Sprintf("Ultra Light left source coverage unresolved for %s/%s. Consider reviewing the remaining mapped candidates.", change.ChangeType, change.ElementID))
			}
		}
	}
	if err != nil {
		if errors.Is(err, ErrAgentContextLimit) || errors.Is(err, errConsistencyAttempts) {
			issues = append(issues, "Combined focused-plan review exceeded its context or retry budget; inspect all file recommendations.")
			if errors.Is(err, ErrAgentModelOutput) {
				issues = append(issues, modelOutputFeedback(Reviewer, err))
			}
		} else {
			return pause("Final focused review interrupted; completed change batches are preserved.", err)
		}
	} else {
		s.ConsistencyReview = &review
		if !review.Approved {
			issues = append(issues, review.Issues...)
		}
	}
	for _, c := range summarizeChangeCoverage(s.Bundle, s.Decisions, s.Draft) {
		if c.Plans == 0 {
			issues = append(issues, fmt.Sprintf("%s/%s has no evidence-backed file plan.", c.ChangeType, c.ElementID))
		}
	}
	issues = append(issues, implementationCoverageIssues(s.Bundle, s.Draft)...)
	issues = append(issues, combinedPlanConflictIssues(s.Bundle, s.Draft)...)
	issues = append(issues, warningReviewNotes(s.Bundle)...)
	s.Status = "COMPLETE"
	s.ProgressMessage = "Focused review finished."
	s.Feedback = cleanStrings(issues)
	if len(issues) > 0 || agentIncomplete(s.Bundle) {
		s.Status = "NEEDS_REVIEW"
	}
	if err := e.Store.Save(ctx, s); err != nil {
		return s, err
	}
	return s, nil
}

func mergeFocusedCandidate(change *ChangeInput, c Candidate) {
	for i, v := range change.Candidates {
		if v.File == c.File && v.Symbol == c.Symbol {
			for _, item := range c.Evidence {
				seen := false
				for _, old := range change.Candidates[i].Evidence {
					if old.ID == item.ID {
						seen = true
						break
					}
				}
				if !seen {
					change.Candidates[i].Evidence = append(change.Candidates[i].Evidence, item)
				}
			}
			return
		}
	}
	change.Candidates = append(change.Candidates, c)
}
func hasFocusedDecision(items []CandidateDecision, v CandidateDecision) bool {
	for _, x := range items {
		if x.ChangeType == v.ChangeType && x.ElementID == v.ElementID && x.File == v.File && x.Symbol == v.Symbol {
			return true
		}
	}
	return false
}
func hasFocusedPlan(items []FilePlan, v FilePlan) bool {
	for _, x := range items {
		if x.ChangeType == v.ChangeType && x.ElementID == v.ElementID && x.File == v.File && x.Symbol == v.Symbol {
			return true
		}
	}
	return false
}
