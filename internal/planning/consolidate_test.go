package planning

import (
	"context"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func consolidationFixture() (EvidenceBundle, []CandidateDecision, []FilePlan) {
	store := "backend/internal/purchasing/adapter/postgres/store.go"
	cand := func(id string) Candidate {
		return Candidate{File: store, Module: "backend", Layer: "adapter", SuggestedAction: domain.ActionVerify, Evidence: []EvidenceItem{{
			ID: "ev-" + id, Type: "SOURCE_TOOL", Location: store + ":130",
			Excerpt: "func (s *Store) TransitionRequest(ctx context.Context, id string, action string) error",
		}}}
	}
	bundle := EvidenceBundle{
		Version: BundleVersion, AnalysisID: "analysis-1", InputFingerprint: "fp-1",
		Changes: []ChangeInput{
			{ChangeType: domain.AddTask, ElementID: "CheckProducts", ElementName: "Periksa produk", After: &ElementInput{ID: "CheckProducts", Type: "serviceTask", Name: "Periksa produk"}, Candidates: []Candidate{cand("a")}},
			{ChangeType: domain.AddGateway, ElementID: "ProductsActive", ElementName: "Semua produk aktif?", After: &ElementInput{ID: "ProductsActive", Type: "exclusiveGateway", Name: "Semua produk aktif?"}, Candidates: []Candidate{cand("b")}},
		},
	}
	bundle.ContextID, _ = ComputeContextID(bundle)
	decisions := []CandidateDecision{
		{ChangeType: domain.AddTask, ElementID: "CheckProducts", File: store, Verdict: VerdictRelevant, Rationale: "Owns approval.", EvidenceIDs: []string{"ev-a"}},
		{ChangeType: domain.AddGateway, ElementID: "ProductsActive", File: store, Verdict: VerdictRelevant, Rationale: "Owns approval.", EvidenceIDs: []string{"ev-b"}},
	}
	base := FilePlan{File: store, Module: "backend", Layer: "adapter", Action: domain.ActionModify,
		CurrentBehavior: "TransitionRequest approves SUBMITTED requests directly.", DesignRationale: "Approval lacks the product check."}
	a := base
	a.ChangeType, a.ElementID, a.EvidenceIDs = domain.AddTask, "CheckProducts", []string{"ev-a"}
	a.Summary = "Check product activity on approve."
	a.TargetBehavior = "Approve checks every line product."
	a.ProposedChanges = []string{"Query products.active for the request lines inside the approve transaction."}
	a.Steps = []string{"Add the query in case approve."}
	a.AcceptanceChecks = []string{"All active -> APPROVED.", "Any inactive -> REJECTED with reason."}
	b := base
	b.ChangeType, b.ElementID, b.EvidenceIDs = domain.AddGateway, "ProductsActive", []string{"ev-b"}
	b.Summary = "Route approve by product activity."
	b.TargetBehavior = "Inactive products route approval to rejection."
	b.ProposedChanges = []string{"Set status REJECTED and audit action reject_auto when a product is inactive."}
	b.AcceptanceChecks = []string{"Manual reject keeps its reason."}
	test := FilePlan{File: "backend/test/integration/operations_test.go", Module: "backend", Layer: "test", Action: domain.ActionModify, ChangeType: domain.AddTask, ElementID: "CheckProducts", Summary: "Test.", ProposedChanges: []string{"Add a subtest."}, AcceptanceChecks: []string{"Passes."}}
	return bundle, decisions, []FilePlan{a, b, test}
}

func TestConsolidationGroupsOnlySameFileAcrossChanges(t *testing.T) {
	_, _, draft := consolidationFixture()
	files, groups := consolidationGroups(draft)
	if len(files) != 1 || files[0] != draft[0].File || len(groups[draft[0].File]) != 2 {
		t.Fatalf("expected one store.go group with two drafts, got %v %v", files, groups)
	}
	mixed := append([]FilePlan(nil), draft...)
	mixed[1].Action = domain.ActionNoAction
	if files, _ := consolidationGroups(mixed); len(files) != 0 {
		t.Fatalf("NO_ACTION drafts are not consolidated: %v", files)
	}
	pointer := append([]FilePlan(nil), draft...)
	pointer[1] = consolidatedPointer(pointer[1], pointer[0], "x")
	if files, _ := consolidationGroups(pointer); len(files) != 0 {
		t.Fatalf("pointers are not regrouped: %v", files)
	}
	if got := canonicalDraftIndex(draft, []int{1, 0}); got != 0 {
		t.Fatalf("canonical should be the draft with most acceptance checks, got %d", got)
	}
}

func TestConsolidateSameFilePlansMergesAndKeepsCoverage(t *testing.T) {
	bundle, decisions, draft := consolidationFixture()
	calls := 0
	model := scriptedAgent{func(turn AgentTurn) (AgentReply, error) {
		calls++
		fb := strings.Join(turn.Feedback, "\n")
		if turn.Role != Planner || !strings.Contains(fb, "SAME-FILE CONSOLIDATION") || !strings.Contains(fb, "reject_auto") {
			t.Fatalf("merge turn must carry the other draft, role=%s fb=%s", turn.Role, fb)
		}
		merged := draft[0]
		merged.ProposedChanges = []string{
			"Query products.active for the request lines inside the approve transaction.",
			"When any product is inactive set status REJECTED, reason 'Product(s) inactive' and audit action reject_auto; otherwise APPROVED.",
		}
		merged.AcceptanceChecks = []string{"All active -> APPROVED.", "Any inactive -> REJECTED with reason.", "Manual reject keeps its reason."}
		return AgentReply{Plan: &LayerPlanningResponse{Plans: []FilePlan{merged}}}, nil
	}}
	s := AgentSession{Bundle: bundle, Decisions: decisions, Draft: append([]FilePlan(nil), draft...)}
	before := summarizeChangeCoverage(bundle, decisions, s.Draft)
	e := FocusedEngine{UltraLight: true, Model: model, Tools: fixtureTools{"merge"}, Store: memorySessions{}}
	e.consolidateSameFilePlans(context.Background(), "merge-ok", &s)
	if calls != 1 {
		t.Fatalf("expected one merge call, got %d", calls)
	}
	if len(s.Draft[0].AcceptanceChecks) != 3 || isConsolidatedPointer(s.Draft[0]) {
		t.Fatalf("canonical draft not merged: %+v", s.Draft[0])
	}
	if !isConsolidatedPointer(s.Draft[1]) || s.Draft[1].Action != domain.ActionModify || s.Draft[1].ElementID != "ProductsActive" || len(s.Draft[1].Steps) != 1 || len(s.Draft[1].EvidenceIDs) == 0 || s.Draft[1].CurrentBehavior == "" {
		t.Fatalf("second draft should become a pointer that keeps change and action: %+v", s.Draft[1])
	}
	if s.Draft[2].Summary != draft[2].Summary {
		t.Fatal("other files are untouched")
	}
	after := summarizeChangeCoverage(bundle, decisions, s.Draft)
	for i := range before {
		if before[i].Plans != after[i].Plans || before[i].Status != after[i].Status {
			t.Fatalf("coverage changed: before=%+v after=%+v", before[i], after[i])
		}
	}
	// The consolidated draft, pointers included, must still pass the host
	// validators used for the combined review and for partial exports; a
	// pointer to a VERIFY candidate keeps MODIFY only via SupportsVerifiedEdit.
	if err := validatePlansWithTools(bundle, decisions, "", s.Draft[:2], nil); err != nil {
		t.Fatalf("consolidated draft rejected by host validation: %v", err)
	}
	for _, p := range s.Draft[:2] {
		one := []FilePlan{p}
		if err := validatePlansWithTools(bundle, consistencyDecisions(decisions, one), "", one, nil); err != nil {
			t.Fatalf("partial export would withhold %s: %v", p.ElementID, err)
		}
	}
}

func TestConsolidateSameFilePlansKeepsDraftsOnLossyMerge(t *testing.T) {
	bundle, decisions, draft := consolidationFixture()
	model := scriptedAgent{func(turn AgentTurn) (AgentReply, error) {
		lossy := draft[0]
		lossy.AcceptanceChecks = []string{"All active -> APPROVED."}
		return AgentReply{Plan: &LayerPlanningResponse{Plans: []FilePlan{lossy}}}, nil
	}}
	s := AgentSession{Bundle: bundle, Decisions: decisions, Draft: append([]FilePlan(nil), draft...)}
	e := FocusedEngine{UltraLight: true, Model: model, Tools: fixtureTools{"merge-lossy"}, Store: memorySessions{}}
	e.consolidateSameFilePlans(context.Background(), "merge-lossy", &s)
	for i := range draft {
		if s.Draft[i].Summary != draft[i].Summary || len(s.Draft[i].AcceptanceChecks) != len(draft[i].AcceptanceChecks) {
			t.Fatalf("lossy merge must keep original drafts, item %d: %+v", i, s.Draft[i])
		}
	}
}

func TestReplanRejectedBatchRecoversOnceWithGuardFeedback(t *testing.T) {
	bundle, decisions, draft := consolidationFixture()
	bundle.Changes = bundle.Changes[:1]
	bundle.ContextID, _ = ComputeContextID(bundle)
	guard := ErrAgentPlanIncomplete.Error() + `: "store.go" treats the switched branch as an HTTP 409 abort without commit (offending text: "returns a conflict error")`
	child := AgentSession{Status: "NEEDS_REVIEW", Bundle: bundle, Decisions: decisions[:1], Feedback: []string{"older note", guard}}
	calls := 0
	model := scriptedAgent{func(turn AgentTurn) (AgentReply, error) {
		calls++
		fb := strings.Join(turn.Feedback, "\n")
		if turn.Role != Planner || !strings.Contains(fb, "REPLAN AFTER HOST REJECTION") || !strings.Contains(fb, "returns a conflict error") {
			t.Fatalf("replan must start at the Planner with the guard feedback, role=%s fb=%s", turn.Role, fb)
		}
		return AgentReply{Plan: &LayerPlanningResponse{Plans: []FilePlan{draft[0]}}}, nil
	}}
	e := FocusedEngine{UltraLight: true, Model: model, Tools: fixtureTools{"replan"}, Store: memorySessions{}}
	replan, ok := e.replanRejectedBatch(context.Background(), "batch-1", child, nil)
	if !ok || calls != 1 || len(replan.Draft) != 1 || !replan.AwaitingCombinedReview {
		t.Fatalf("expected one successful replan, ok=%v calls=%d replan=%+v", ok, calls, replan)
	}
	noGuard := child
	noGuard.Feedback = []string{"Reviewer approval incomplete."}
	if _, ok := e.replanRejectedBatch(context.Background(), "batch-2", noGuard, nil); ok || calls != 1 {
		t.Fatal("batches without a host guard rejection are not replanned")
	}
	planned := child
	planned.AwaitingCombinedReview = true
	planned.Draft = []FilePlan{draft[0]}
	if _, ok := e.replanRejectedBatch(context.Background(), "batch-3", planned, nil); ok || calls != 1 {
		t.Fatal("batches with a valid draft are not replanned")
	}
}
