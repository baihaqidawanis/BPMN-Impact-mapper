package planning

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// readingSourceTools answers every inspection with one source window of the
// requested file.
type readingSourceTools struct{ id string }

func (t readingSourceTools) Identity() string { return t.id }
func (t readingSourceTools) Execute(_ context.Context, q ToolRequest) (ToolResult, error) {
	excerpt := "func body of " + q.File
	if strings.HasSuffix(q.File, "store.go") {
		excerpt = "case \"approve\": UPDATE purchase_requests SET status = 'APPROVED', reviewed_by = $2 WHERE id = $1"
	}
	return ToolResult{Candidates: []Candidate{{File: q.File, Module: "backend", Layer: "adapter", SuggestedAction: domain.ActionVerify, Origin: "agent-source-tool",
		Evidence: []EvidenceItem{{ID: "read-" + agentDigest(q.File)[:8], Type: "SOURCE_TOOL", Location: q.File + ":140", Excerpt: excerpt}}}}}, nil
}

// fileGroupedFixture: two BPMN changes target store.go; the first also
// targets an integration test file.
func fileGroupedFixture() EvidenceBundle {
	bundle, _, _ := consolidationFixture()
	bundle.Changes[0].Candidates[0].Evidence[0].Excerpt = "UPDATE purchase_requests SET status = $2,\n131:  reviewed_by = $3 WHERE id = $1"
	bundle.Changes[0].Candidates = append(bundle.Changes[0].Candidates, Candidate{
		File: "backend/test/integration/operations_test.go", Module: "backend", Layer: "test", SuggestedAction: domain.ActionVerify,
		Evidence: []EvidenceItem{{ID: "ev-t", Type: "SOURCE_TOOL", Location: "backend/test/integration/operations_test.go:40", Excerpt: "func TestPurchaseApproval(t *testing.T) {"}},
	})
	bundle.ContextID, _ = ComputeContextID(bundle)
	return bundle
}

func fullPlanFor(change ChangeInput, c Candidate) FilePlan {
	evidence := c.Evidence[0].ID
	for _, e := range c.Evidence {
		if sourceEvidenceType(e.Type) {
			evidence = e.ID
			break
		}
	}
	return FilePlan{ChangeType: change.ChangeType, ElementID: change.ElementID, File: c.File, Symbol: c.Symbol, Module: c.Module, Layer: c.Layer, Action: domain.ActionModify,
		Summary: "Check product activity on approve and reject when inactive.", CurrentBehavior: "Approve sets APPROVED directly.", TargetBehavior: "Approve checks every product; inactive products reject the request.",
		DesignRationale: "The approval transaction owns the status change.", Steps: []string{"Read product activity inside the approve case."},
		ProposedChanges: []string{"Query products.active for the request lines inside the approve transaction."}, AcceptanceChecks: []string{"All active -> APPROVED.", "Any inactive -> REJECTED."},
		EvidenceIDs: []string{evidence}}
}

func fileGroupedModel(plannerFeedback *[]string, analystSeeds map[string][][]Candidate, failGroup bool) scriptedAgent {
	return scriptedAgent{func(turn AgentTurn) (AgentReply, error) {
		switch turn.Role {
		case Analyst:
			out := VerificationResponse{}
			for _, change := range turn.Bundle.Changes {
				analystSeeds[change.ElementID] = append(analystSeeds[change.ElementID], change.Candidates)
				for _, c := range change.Candidates {
					out.Decisions = append(out.Decisions, CandidateDecision{ChangeType: change.ChangeType, ElementID: change.ElementID, File: c.File, Symbol: c.Symbol, Verdict: VerdictRelevant, Rationale: "Owns the approval path.", EvidenceIDs: []string{c.Evidence[0].ID}})
				}
			}
			return AgentReply{Verification: &out}, nil
		case Planner:
			fb := strings.Join(turn.Feedback, "\n")
			*plannerFeedback = append(*plannerFeedback, fb)
			out := LayerPlanningResponse{Plans: []FilePlan{}}
			if failGroup && strings.Contains(fb, "FILE-LEVEL PLAN") {
				return AgentReply{Plan: &out}, nil
			}
			for _, change := range turn.Bundle.Changes {
				for _, c := range change.Candidates {
					out.Plans = append(out.Plans, fullPlanFor(change, c))
				}
			}
			return AgentReply{Plan: &out}, nil
		default:
			return AgentReply{Review: &AgentReview{Approved: true}}, nil
		}
	}}
}

func TestFileGroupedPlanningPlansEachFileOnce(t *testing.T) {
	var feedback []string
	seeds := map[string][][]Candidate{}
	e := FocusedEngine{UltraLight: true, Strategy: StrategyStandard, Model: fileGroupedModel(&feedback, seeds, false), Tools: readingSourceTools{"file-plans"}, Store: memorySessions{}}
	s, err := e.Run(context.Background(), "file-grouped", fileGroupedFixture())
	if err != nil {
		t.Fatalf("run failed: %v (%v)", err, s.Feedback)
	}
	if len(feedback) != 2 {
		t.Fatalf("expected one Planner call per file (store, test), got %d", len(feedback))
	}
	store := feedback[0]
	for _, want := range []string{"FILE-LEVEL PLAN", "name every listed change", "CHECKLIST ADD_GATEWAY", "CHECKLIST ADD_TASK", "SOURCE WRITE FACTS", "purchase_requests: status, reviewed_by"} {
		if !strings.Contains(store, want) {
			t.Fatalf("store.go planner feedback lacks %q:\n%s", want, store)
		}
	}
	if strings.Contains(feedback[1], "FILE-LEVEL PLAN") {
		t.Fatal("a file served by one change needs no file-level instruction")
	}
	if len(s.Draft) != 3 {
		t.Fatalf("expected store plan, store pointer and test plan, got %+v", s.Draft)
	}
	pointers := 0
	for _, p := range s.Draft {
		if isConsolidatedPointer(p) {
			pointers++
			if p.ElementID != "ProductsActive" || p.Action != domain.ActionModify || p.CurrentBehavior == "" || len(p.EvidenceIDs) == 0 {
				t.Fatalf("pointer must keep its change, action and evidence: %+v", p)
			}
		}
	}
	if pointers != 1 {
		t.Fatalf("expected one pointer, got %d", pointers)
	}
	for _, c := range summarizeChangeCoverage(s.Bundle, s.Decisions, s.Draft) {
		if c.Plans == 0 {
			t.Fatalf("change %s/%s lost coverage", c.ChangeType, c.ElementID)
		}
	}
	if err := validatePlansWithTools(s.Bundle, s.Decisions, "", s.Draft, nil); err != nil {
		t.Fatalf("assembled draft rejected by host validation: %v", err)
	}
	// The second change's analysis starts with the source read for the
	// first, and the host still inspects it with its own query.
	readID := "read-" + agentDigest("backend/internal/purchasing/adapter/postgres/store.go")[:8]
	second := seeds["ProductsActive"]
	prepacked := false
	if len(second) > 0 {
		for _, ev := range second[0][0].Evidence {
			prepacked = prepacked || ev.ID == readID
		}
	}
	if len(seeds["CheckProducts"]) != 2 || len(second) != 2 || !prepacked {
		t.Fatalf("each change is inspected and reassessed; the second starts with the earlier source: first=%d second=%d prepacked=%v", len(seeds["CheckProducts"]), len(second), prepacked)
	}
	again, err := e.Run(context.Background(), "file-grouped", fileGroupedFixture())
	if err != nil || len(again.Draft) != len(s.Draft) || len(feedback) != 2 {
		t.Fatalf("completed session must resume without model calls: err=%v calls=%d", err, len(feedback))
	}
}

func TestFileGroupedPlanningFallsBackToOnePlanPerChange(t *testing.T) {
	var feedback []string
	seeds := map[string][][]Candidate{}
	e := FocusedEngine{UltraLight: true, Strategy: StrategyStandard, Model: fileGroupedModel(&feedback, seeds, true), Tools: readingSourceTools{"file-plans-fallback"}, Store: memorySessions{}}
	s, err := e.Run(context.Background(), "file-fallback", fileGroupedFixture())
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if len(s.Draft) != 3 {
		t.Fatalf("fallback must still plan every change and file, got %+v", s.Draft)
	}
	merged := false
	for _, fb := range feedback {
		merged = merged || strings.Contains(fb, "SAME-FILE CONSOLIDATION")
	}
	if !merged {
		t.Fatal("per-change fallback drafts of one file must still go through same-file consolidation")
	}
	for _, c := range summarizeChangeCoverage(s.Bundle, s.Decisions, s.Draft) {
		if c.Plans == 0 {
			t.Fatalf("change %s/%s lost coverage", c.ChangeType, c.ElementID)
		}
	}
}

func TestUltraLightProtocolNamesStrategy(t *testing.T) {
	if UltraLightProtocol(StrategyStandard) == UltraLightProtocol(StrategyDetailed) || UltraLightProtocol(StrategyFast) == UltraLightProtocol(StrategyStandard) || UltraLightProtocol("") != UltraLightChangeProtocol {
		t.Fatal("each planning strategy needs its own protocol; empty keeps per-change")
	}
}

func TestSourceWriteFactsReadsUpdateAndInsertColumns(t *testing.T) {
	facts := sourceWriteFacts([]EvidenceItem{
		{Excerpt: "120: _, err = tx.Exec(ctx, `UPDATE purchase_requests SET status = $2,\n121:   reviewed_by = CASE WHEN $3 IN ('approve','reject') THEN $4 ELSE reviewed_by END, reviewed_at = now() WHERE id = $1`"},
		{Excerpt: "INSERT INTO audit_log (entity, action, actor_id) VALUES ($1, $2, $3)"},
		{Excerpt: "return nil"},
	})
	got := strings.Join(facts, " | ")
	if got != "purchase_requests: status, reviewed_by, reviewed_at | audit_log: entity, action, actor_id" {
		t.Fatalf("unexpected write facts: %q", got)
	}
}

func TestFileGroupedChildIDsFitLongestSessionID(t *testing.T) {
	var feedback []string
	seeds := map[string][][]Candidate{}
	store := memorySessions{}
	e := FocusedEngine{UltraLight: true, Strategy: StrategyStandard, Model: fileGroupedModel(&feedback, seeds, false), Tools: readingSourceTools{"file-plans-ids"}, Store: store}
	id := strings.Repeat("a", 40)
	if _, err := e.Run(context.Background(), id, fileGroupedFixture()); err != nil {
		t.Fatal(err)
	}
	planned := 0
	for key := range store {
		if !validAgentID(key) {
			t.Fatalf("child session ID %q breaks the ID rules", key)
		}
		if strings.Contains(key, "-fp-") {
			planned++
			if longest := strings.TrimSuffix(key, "c") + "c-replan"; !validAgentID(longest) {
				t.Fatalf("compact replan of %q would exceed the ID limit", key)
			}
		}
	}
	if planned == 0 {
		t.Fatal("expected file-plan child sessions")
	}
}

// lockedSessions is a goroutine-safe memorySessions for parallel analysis.
type lockedSessions struct {
	mu sync.Mutex
	m  memorySessions
}

func (l *lockedSessions) Load(ctx context.Context, id string) (AgentSession, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.m.Load(ctx, id)
}
func (l *lockedSessions) Save(ctx context.Context, s AgentSession) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.m.Save(ctx, s)
}

type lockedAgent struct {
	mu    sync.Mutex
	inner scriptedAgent
	busy  int
	peak  int
}

func (a *lockedAgent) Identity() ProviderIdentity { return a.inner.Identity() }
func (a *lockedAgent) Turn(ctx context.Context, t AgentTurn) (AgentReply, error) {
	a.mu.Lock()
	a.busy++
	a.peak = max(a.peak, a.busy)
	a.mu.Unlock()
	time.Sleep(20 * time.Millisecond) // let parallel Analyst calls overlap
	a.mu.Lock()
	defer func() { a.busy--; a.mu.Unlock() }()
	return a.inner.Turn(ctx, t)
}

func planKeys(draft []FilePlan) []string {
	var keys []string
	for _, p := range draft {
		keys = append(keys, fmt.Sprintf("%s|%s|%s|%s|pointer=%v", p.ChangeType, p.ElementID, p.File, p.Action, isConsolidatedPointer(p)))
	}
	sort.Strings(keys)
	return keys
}

func TestFileGroupedParallelAnalysisMatchesSequential(t *testing.T) {
	run := func(parallel int, tools string) (AgentSession, int) {
		var feedback []string
		seeds := map[string][][]Candidate{}
		model := &lockedAgent{inner: fileGroupedModel(&feedback, seeds, false)}
		e := FocusedEngine{UltraLight: true, Strategy: StrategyStandard, AnalystParallel: parallel, Model: model, Tools: readingSourceTools{tools}, Store: &lockedSessions{m: memorySessions{}}}
		s, err := e.Run(context.Background(), "parallel-"+tools, fileGroupedFixture())
		if err != nil {
			t.Fatalf("parallel=%d: %v", parallel, err)
		}
		return s, model.peak
	}
	seq, seqPeak := run(1, "seq")
	par, parPeak := run(3, "par")
	if seqPeak != 1 || parPeak < 2 {
		t.Fatalf("expected sequential calls for 1 and overlapping Analyst calls for 3, peaks %d/%d", seqPeak, parPeak)
	}
	if got, want := strings.Join(planKeys(par.Draft), "\n"), strings.Join(planKeys(seq.Draft), "\n"); got != want {
		t.Fatalf("parallel analysis changed the plan:\n%s\nwant\n%s", got, want)
	}
	if len(par.Decisions) != len(seq.Decisions) || par.FocusedReview.BatchesReviewed != seq.FocusedReview.BatchesReviewed {
		t.Fatalf("parallel analysis changed decisions or progress: %d/%d decisions, %d/%d batches", len(par.Decisions), len(seq.Decisions), par.FocusedReview.BatchesReviewed, seq.FocusedReview.BatchesReviewed)
	}
}

func TestFastStrategyReadsSourceFirstAndSkipsCorrection(t *testing.T) {
	run := func(strategy string) (AgentSession, map[string][][]Candidate, int, int) {
		var feedback []string
		seeds := map[string][][]Candidate{}
		base := fileGroupedModel(&feedback, seeds, false)
		reviews := 0
		model := scriptedAgent{func(turn AgentTurn) (AgentReply, error) {
			if turn.Role == Reviewer {
				reviews++
				return AgentReply{Review: &AgentReview{Issues: []string{"Name the failure check for the inactive branch."}, RevisionTarget: Planner, Findings: []FileReviewFinding{{
					ChangeType: string(domain.AddTask), ElementID: "CheckProducts", File: "backend/internal/purchasing/adapter/postgres/store.go",
					Checks: []ReviewCriterion{{Criterion: "failure_tests", Status: "REVISE", Finding: "Name the failure check for the inactive branch."}},
				}}}}, nil
			}
			return base.Turn(context.Background(), turn)
		}}
		e := FocusedEngine{UltraLight: true, Strategy: strategy, Model: model, Tools: readingSourceTools{"strategy-" + strategy}, Store: memorySessions{}}
		s, err := e.Run(context.Background(), "strategy-"+strategy, fileGroupedFixture())
		if err != nil {
			t.Fatalf("%s: %v", strategy, err)
		}
		return s, seeds, len(feedback), reviews
	}
	fast, fastSeeds, fastPlanner, fastReviews := run(StrategyFast)
	_, stdSeeds, stdPlanner, _ := run(StrategyStandard)
	readID := "read-" + agentDigest("backend/internal/purchasing/adapter/postgres/store.go")[:8]
	first := fastSeeds["CheckProducts"]
	if len(first) != 1 || len(fastSeeds["ProductsActive"]) != 1 {
		t.Fatalf("fast: one Analyst turn per change, got %d and %d", len(first), len(fastSeeds["ProductsActive"]))
	}
	if len(stdSeeds["CheckProducts"]) != 2 {
		t.Fatalf("standard keeps inspect-then-reassess, got %d", len(stdSeeds["CheckProducts"]))
	}
	read := false
	for _, c := range first[0] {
		for _, ev := range c.Evidence {
			read = read || ev.ID == readID
		}
	}
	if !read || fast.Tools == 0 {
		t.Fatalf("fast: the first Analyst turn must already carry host-read source (tools=%d)", fast.Tools)
	}
	if fastPlanner != 2 || stdPlanner <= 2 {
		t.Fatalf("fast must not run a correction round after review: fast planner calls=%d, standard=%d", fastPlanner, stdPlanner)
	}
	if fastReviews == 0 || fast.Status != "NEEDS_REVIEW" || fast.FocusedReview.Strategy != StrategyFast {
		t.Fatalf("fast reports review issues instead of revising: reviews=%d status=%s strategy=%q", fastReviews, fast.Status, fast.FocusedReview.Strategy)
	}
	if len(fast.Draft) != 3 {
		t.Fatalf("fast still plans every file and change: %+v", fast.Draft)
	}
}

// windowSourceTools returns nine source lines per read, more than one
// candidate keeps after a file-level merge.
type windowSourceTools struct{}

func (windowSourceTools) Identity() string { return "window-source" }
func (windowSourceTools) Execute(_ context.Context, q ToolRequest) (ToolResult, error) {
	var ev []EvidenceItem
	for i := 0; i < 9; i++ {
		ev = append(ev, EvidenceItem{ID: fmt.Sprintf("src-%s-%d", agentDigest(q.File)[:4], i), Type: "SOURCE_TOOL", Location: fmt.Sprintf("%s:%d", q.File, 100+i), Excerpt: fmt.Sprintf("line %d of %s", i, q.File)})
	}
	return ToolResult{Candidates: []Candidate{{File: q.File, Module: "backend", Layer: "adapter", SuggestedAction: domain.ActionVerify, Origin: "agent-source-tool", Evidence: ev}}}, nil
}

// A file-level plan merges the evidence of every change on the file. The
// merge must keep the items the Analyst cited, or the primary decision no
// longer validates and the file's plan is silently lost.
func TestFileGroupKeepsEvidenceTheAnalystCited(t *testing.T) {
	var feedback []string
	base := fileGroupedModel(&feedback, map[string][][]Candidate{}, false)
	model := scriptedAgent{func(turn AgentTurn) (AgentReply, error) {
		if turn.Role != Analyst {
			return base.Turn(context.Background(), turn)
		}
		out := VerificationResponse{}
		for _, change := range turn.Bundle.Changes {
			for _, c := range change.Candidates {
				last := c.Evidence[len(c.Evidence)-1].ID
				out.Decisions = append(out.Decisions, CandidateDecision{ChangeType: change.ChangeType, ElementID: change.ElementID, File: c.File, Symbol: c.Symbol, Verdict: VerdictRelevant, Rationale: "Owns the approval path.", EvidenceIDs: []string{last}})
			}
		}
		return AgentReply{Verification: &out}, nil
	}}
	e := FocusedEngine{UltraLight: true, Strategy: StrategyFast, Model: model, Tools: windowSourceTools{}, Store: memorySessions{}}
	s, err := e.Run(context.Background(), "group-cited", fileGroupedFixture())
	if err != nil {
		t.Fatalf("run failed: %v (%v)", err, s.Feedback)
	}
	for _, issue := range s.Feedback {
		if strings.Contains(issue, "No valid file plan") {
			t.Fatalf("file-level merge dropped cited evidence: %v", s.Feedback)
		}
	}
	if len(s.Draft) != 3 {
		t.Fatalf("expected store plan, store pointer and test plan, got %v", planKeys(s.Draft))
	}
}

// reachingTools adds import-graph facts to readingSourceTools: an entry point
// reaches every production file.
type reachingTools struct{ readingSourceTools }

func (reachingTools) ProductionReach(file string) (bool, bool) { return !isTestSourcePath(file), true }
func (reachingTools) TestReach(string) (map[string]bool, bool) { return nil, false }

// A Planner child validates a domain plan of an invisible switch with the
// import graph. The run keeps that reach fact, so the session it stores, which
// holds no import graph, still exports the plan.
func TestFileGroupedPlanKeepsChildReachFactsForExport(t *testing.T) {
	file := "backend/internal/orders/domain/order.go"
	cand := Candidate{File: file, Symbol: "Order.Review", Module: "backend", Layer: "domain", SuggestedAction: domain.ActionVerify,
		Evidence: []EvidenceItem{{ID: "ev-d", Type: "SOURCE_TOOL", Location: file + ":40", Excerpt: "func (o *Order) Review(approve bool) error {"}}}
	bundle := EvidenceBundle{Version: BundleVersion, AnalysisID: "analysis-reach", InputFingerprint: "fp-reach", ProcessContext: fixtureServerSwitchProcessContext(),
		Changes: []ChangeInput{{ChangeType: domain.AddGateway, ElementID: "prodGw", ElementName: "Any inactive product?",
			After: &ElementInput{ID: "prodGw", Type: "exclusiveGateway", Name: "Any inactive product?"}, Candidates: []Candidate{cand}}}}
	bundle.ContextID, _ = ComputeContextID(bundle)
	if !hasInvisibleSwitch(bundle.ProcessContext) {
		t.Fatal("fixture must hold an invisible switch")
	}
	var feedback []string
	e := FocusedEngine{UltraLight: true, Strategy: StrategyStandard, Model: fileGroupedModel(&feedback, map[string][][]Candidate{}, false),
		Tools: reachingTools{readingSourceTools{"reach-facts"}}, Store: memorySessions{}}
	s, err := e.Run(context.Background(), "reach-facts", bundle)
	if err != nil {
		t.Fatalf("run failed: %v (%v)", err, s.Feedback)
	}
	planned := false
	for _, p := range s.Draft {
		planned = planned || (p.File == file && p.Action == domain.ActionModify)
	}
	if !planned {
		t.Fatalf("the Planner child's domain plan must enter the run: %v", planKeys(s.Draft))
	}
	if !(sessionCallerCatalog{targets: s.ProductionCalledTargets}).HasProductionCaller(file, "Order.Review") {
		t.Fatalf("run lost the reach fact its Planner child recorded: %+v", s.ProductionCalledTargets)
	}
	partial, err := s.PartialPlan()
	if err != nil {
		t.Fatalf("partial export failed: %v", err)
	}
	exported := false
	for _, p := range partial.Plans {
		exported = exported || p.File == file
	}
	if !exported {
		t.Fatalf("export withheld the domain plan the run accepted: %v", partial.ReviewIssues)
	}
}

// A domain rule seeded with its unit test is inspected beyond the per-role
// reads; a domain file without a seeded package test, and one already read,
// get no extra read.
func TestPairedDomainRuleIsReadBeyondTheRoleReads(t *testing.T) {
	backend := func(file, symbol, layer string) Candidate {
		return Candidate{File: file, Symbol: symbol, Module: "backend", Layer: layer}
	}
	change := ChangeInput{ChangeType: domain.ModifySequenceFlow, ElementID: "RetryUnknownTimezone", ElementName: "Timezone tidak dikenal",
		Candidates: []Candidate{
			{File: "frontend/features/settings/settings-form.tsx", Module: "frontend", Layer: "frontend"},
			backend("backend/internal/masterdata/domain/settings_test.go", "TestOrganizationSettingsDefaultsAndValidation", "domain"),
			backend("backend/internal/masterdata/adapter/postgres/settings.go", "SettingsStore.Update", "adapter"),
			backend("backend/internal/masterdata/domain/settings.go", "OrganizationSettings.Validate", "domain"),
			backend("backend/internal/finance/domain/finance.go", "ExactMatch", "domain"),
		}}
	role := []ToolRequest{{Name: "inspect_source", File: "backend/internal/masterdata/adapter/postgres/settings.go"}}
	got := pairedDomainReads(change, role)
	if len(got) != 2 || got[0].File != "backend/internal/masterdata/domain/settings_test.go" || got[0].Name != "inspect_source" ||
		!strings.Contains(got[0].Query, "TestOrganizationSettingsDefaultsAndValidation") ||
		got[1].File != "backend/internal/masterdata/domain/settings.go" || !strings.Contains(got[1].Query, "OrganizationSettings.Validate") {
		t.Fatalf("the paired domain rule and its test must get one read each: %+v", got)
	}
	if again := pairedDomainReads(change, append(role, got...)); len(again) != 0 {
		t.Fatalf("a file already read is read again: %+v", again)
	}
	change.Candidates = append(change.Candidates[:1], change.Candidates[2:]...)
	if none := pairedDomainReads(change, role); len(none) != 0 {
		t.Fatalf("a domain file without a seeded package test got a read: %+v", none)
	}
}

// spanningSourceTools answers an inspection with a file window whose lines
// two functions own, and a function read with that function.
type spanningSourceTools struct{ calls *[]string }

func (spanningSourceTools) Identity() string { return "spanning-source" }
func (t spanningSourceTools) Execute(_ context.Context, q ToolRequest) (ToolResult, error) {
	*t.calls = append(*t.calls, q.Name+" "+q.File+" "+q.Symbol)
	switch q.Name {
	case "inspect_source":
		return ToolResult{Candidates: []Candidate{{File: q.File, Module: "backend", Layer: "adapter", Evidence: []EvidenceItem{
			{ID: "win-1", Type: "SOURCE_TOOL", Location: q.File + ":29", Excerpt: "func (s Store) ListRequests() {"},
			{ID: "win-2", Type: "AST_SOURCE_SCOPE", Location: q.File, Excerpt: "Go AST owners of inspected source spans: Store.ListRequests lines 29-40; Store.CreateRequest lines 104-150. Not a dependency proof."},
		}}}}, nil
	case "read_function":
		return ToolResult{Candidates: []Candidate{{File: q.File, Symbol: q.Symbol, Module: "backend", Layer: "adapter", Evidence: []EvidenceItem{
			{ID: "fn-1", Type: "SOURCE_TOOL", Location: q.File + ":104", Excerpt: "func (s Store) CreateRequest(ctx context.Context, in RequestInput) error {"},
		}}}}, nil
	}
	return ToolResult{}, nil
}

func TestRedoPrecollectReadsTheSeededFunctionWhenAWindowSpansSeveral(t *testing.T) {
	store := "backend/internal/purchasing/adapter/postgres/store.go"
	bundle := EvidenceBundle{Changes: []ChangeInput{{ChangeType: domain.ModifySequenceFlow, ElementID: "RetryDuplicateProduct", ElementName: "Produk muncul di dua line",
		Candidates: []Candidate{{File: store, Symbol: "Store.CreateRequest", Module: "backend", Layer: "adapter", SuggestedAction: domain.ActionVerify,
			Evidence: []EvidenceItem{{ID: "bm25", Type: "BM25", Location: store + ":104", Excerpt: "CreateRequest"}}}}}}}
	// A redo whose failed check sends the user back (no stale version).
	bundle.ProcessContext = experimentPair(t, "simple-erp", "poc-patterns-v10", "redo-settings-timezone-holdout")
	if !hasClientRouteRedo(bundle.ProcessContext) {
		t.Fatal("fixture must be a client-route redo")
	}
	var calls []string
	got, read := FocusedEngine{Tools: spanningSourceTools{&calls}}.precollectSource(context.Background(), bundle, 4)
	ids := map[string]bool{}
	for _, ev := range got.Changes[0].Candidates[0].Evidence {
		ids[ev.ID] = true
	}
	if !ids["fn-1"] || ids["win-1"] || len(read) != 2 || len(calls) != 2 || calls[1] != "read_function "+store+" Store.CreateRequest" {
		t.Fatalf("a window that attaches to no seed must be followed by a read of the seeded function: calls=%v evidence=%v", calls, ids)
	}
	plan := FilePlan{CurrentBehavior: "accepts duplicate lines", TargetBehavior: "rejects them", DesignRationale: "redo", ProposedChanges: []string{"check"},
		AcceptanceChecks: []string{"rejected"}, EvidenceIDs: []string{"fn-1"}}
	if !SupportsVerifiedEdit(got.Changes[0].Candidates[0], plan) {
		t.Fatal("the function read must give the seed source evidence for an edit")
	}

	// A stale-version redo is answered by the existing version check.
	version := bundle
	version.ProcessContext = experimentPair(t, "simple-erp", "poc-patterns-v6", "redo-po-issue-holdout")
	calls = nil
	FocusedEngine{Tools: spanningSourceTools{&calls}}.precollectSource(context.Background(), version, 4)
	if len(calls) != 1 {
		t.Fatalf("a version-retry redo must not get a function read: %v", calls)
	}

	// A file seeded at file level takes the window; no function read follows.
	bundle.Changes[0].Candidates[0].Symbol = ""
	calls = nil
	FocusedEngine{Tools: spanningSourceTools{&calls}}.precollectSource(context.Background(), bundle, 4)
	if len(calls) != 1 {
		t.Fatalf("a file-level seed must not get a function read: %v", calls)
	}
}
