package planning

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func TestNumberedMigrationIsEvidenceWithoutEditingHistory(t *testing.T) {
	file := "backend/migrations/000005_operations.up.sql"
	for _, action := range []domain.RequiredAction{domain.ActionModify, domain.ActionRemove} {
		err := validateMigrationEdit(FilePlan{File: file, Action: action})
		if !errors.Is(err, ErrAgentPlanIncomplete) || !strings.Contains(err.Error(), "new forward migration") {
			t.Fatalf("expected actionable repair for %s: %v", action, err)
		}
	}
	for _, plan := range []FilePlan{
		{File: file, Action: domain.ActionNoAction},
		{File: "backend/migrations/000006_next.up.sql", Action: domain.ActionAdd},
		{File: "backend/schema.sql", Action: domain.ActionModify},
	} {
		if err := validateMigrationEdit(plan); err != nil {
			t.Fatalf("rejected %s for %s: %v", plan.Action, plan.File, err)
		}
	}
}

// The routing guard keeps one generic check for any changed branch: a
// production plan may not return success while leaving out the status write.
// It holds no domain rules, so domain wording alone never rejects a plan.
func TestRoutingGuardRejectsSkippedStatusWriteOnly(t *testing.T) {
	change := ChangeInput{BranchChanges: []domain.BranchChange{{NewCondition: "amount above limit"}}}
	bad := FilePlan{File: "store.go", Steps: []string{"Return success without writing the new status."}}
	if err := validateRoutingPlan(change, bad); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("accepted a success return that skips the status write: %v", err)
	}
	for _, step := range []string{
		"Return HTTP 409 without writing the new status when the version is stale.",
		"Set the status, persist it, and return immediately after commit.",
		"Calculate the sum of deltas for all lines before choosing the zero path.",
		"If any line item has a non-zero delta, reject with a validation error.",
	} {
		plan := FilePlan{File: "store.go", ProposedChanges: []string{step}}
		if err := validateRoutingPlan(change, plan); err != nil {
			t.Errorf("rejected step %q: %v", step, err)
		}
	}
	test := FilePlan{File: "store_test.go", Layer: "test", Steps: []string{"Return success without writing the new status."}}
	if err := validateRoutingPlan(change, test); err != nil {
		t.Fatalf("test plans describe assertions, not writes: %v", err)
	}
	if err := validateRoutingPlan(ChangeInput{}, bad); err != nil {
		t.Fatalf("no changed branch, no routing check: %v", err)
	}
}

func TestMigrationPrerequisiteFlagsMissingForwardMigrationForNewStatus(t *testing.T) {
	bundle := EvidenceBundle{
		ProcessContext: &domain.ProcessContext{
			Before: &domain.Graph{Elements: map[string]*domain.Element{"sub": {Name: "Submit as SUBMITTED"}}},
			After: &domain.Graph{Elements: map[string]*domain.Element{
				"sub":   {Name: "Submit as SUBMITTED"},
				"close": {Name: "Close without mutation (NO_ADJUSTMENT)"},
			}},
		},
		Changes: []ChangeInput{{
			ChangeType: domain.AddGateway,
			ElementID:  "ZeroCheck",
			Candidates: []Candidate{{
				File: "backend/migrations/000005_operations.up.sql",
				Evidence: []EvidenceItem{{
					ID:      "sql-1",
					Type:    "SOURCE_TOOL",
					Excerpt: "status TEXT NOT NULL CHECK(status IN('DRAFT','SUBMITTED','APPROVED','REJECTED'))",
				}, {
					ID:      "sql-2",
					Type:    "SOURCE_TOOL",
					Excerpt: "movement_type TEXT NOT NULL CHECK(movement_type IN('STOCK_ADJUSTMENT','SALES_DELIVERY'))",
				}},
			}},
		}},
	}
	historicalNoAction := FilePlan{
		File:            "backend/migrations/000005_operations.up.sql",
		Action:          domain.ActionNoAction,
		Summary:         "Historical migration cannot be edited; a new forward migration is required.",
		TargetBehavior:  "Preserve historical migration.",
		DesignRationale: "Do not mutate applied DDL.",
	}
	storageWithoutMigration := FilePlan{
		File:            "backend/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		TargetBehavior:  "Persist status NO_ADJUSTMENT when all lines have zero delta.",
		ProposedChanges: []string{"Set adjustment status to NO_ADJUSTMENT and commit."},
	}
	if err := validateMigrationPrerequisites(bundle, []FilePlan{historicalNoAction, storageWithoutMigration}); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected missing forward migration error, got %v", err)
	}
	wrongMigration := storageWithoutMigration
	wrongMigration.Steps = []string{"Add a new forward migration to allow NO_ADJUSTMENT in the movement_type CHECK constraint."}
	issues := migrationPrerequisiteIssues(bundle, []FilePlan{historicalNoAction, wrongMigration})
	if len(issues) != 1 || !strings.Contains(issues[0], "restricts status") {
		t.Fatalf("expected only a warning for status despite unrelated migration, got %v", issues)
	}
	movementOnly := bundle
	movementOnly.Changes = append([]ChangeInput(nil), bundle.Changes...)
	movementOnly.Changes[0].Candidates = append([]Candidate(nil), bundle.Changes[0].Candidates...)
	movementOnly.Changes[0].Candidates[0].Evidence = bundle.Changes[0].Candidates[0].Evidence[1:]
	if issues := migrationPrerequisiteIssues(movementOnly, []FilePlan{storageWithoutMigration}); len(issues) != 0 {
		t.Fatalf("movement evidence alone cannot establish a status constraint, got %v", issues)
	}
	storageWithMigration := storageWithoutMigration
	storageWithMigration.Steps = append(storageWithMigration.Steps, "Add a new forward migration to update the status CHECK constraint to allow NO_ADJUSTMENT, with a matching .down.sql rollback strategy handling existing NO_ADJUSTMENT rows.")
	if err := validateMigrationPrerequisites(bundle, []FilePlan{historicalNoAction, storageWithMigration}); err != nil {
		t.Fatalf("rejected storage proposal with explicit forward migration: %v", err)
	}
	missingRollback := storageWithoutMigration
	missingRollback.Steps = append(missingRollback.Steps, "Add a new forward migration to update the status CHECK constraint to allow NO_ADJUSTMENT.")
	if issues := migrationPrerequisiteIssues(bundle, []FilePlan{historicalNoAction, missingRollback}); len(issues) == 0 || !strings.Contains(strings.Join(issues, "\n"), "rollback (.down.sql) strategy") {
		t.Fatalf("expected missing rollback strategy warning, got: %v", issues)
	}
	dbMigrationPhrasing := storageWithoutMigration
	dbMigrationPhrasing.Steps = append(dbMigrationPhrasing.Steps, "Apply database migration updating the status CHECK constraint defined in backend/migrations/000005_operations.up.sql to allow 'NO_ADJUSTMENT', and document the rollback strategy for existing rows.")
	if err := validateMigrationPrerequisites(bundle, []FilePlan{historicalNoAction, dbMigrationPhrasing}); err != nil {
		t.Fatalf("rejected valid database migration phrasing referencing baseline file: %v", err)
	}
	proseMutatesHistorical := storageWithoutMigration
	proseMutatesHistorical.ProposedChanges = append([]string{"Update `backend/migrations/000005_operations.up.sql` to add 'NO_ADJUSTMENT' to the status CHECK constraint."}, storageWithoutMigration.ProposedChanges...)
	if err := validateMigrationPrerequisites(bundle, []FilePlan{historicalNoAction, proseMutatesHistorical}); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected error when prose mutates historical migration file directly, got %v", err)
	}

	// Unrelated domain migrations (.down.sql or finance/sales tables) and pure /domain/ files must not block inventory storage.
	crossDomainBundle := bundle
	crossDomainBundle.ProcessContext = &domain.ProcessContext{
		Before: &domain.Graph{ProcessNames: map[string]string{"p1": "Submit stock adjustment"}, Elements: map[string]*domain.Element{"sub": {Name: "Submit as SUBMITTED"}}},
		After: &domain.Graph{ProcessNames: map[string]string{"p1": "Submit stock adjustment"}, Elements: map[string]*domain.Element{
			"sub":   {Name: "Submit as SUBMITTED"},
			"close": {Name: "Close without mutation (NO_ADJUSTMENT)"},
		}},
	}
	crossDomainBundle.Changes = []ChangeInput{{
		ChangeType: domain.AddGateway,
		ElementID:  "ZeroCheck",
		Candidates: []Candidate{
			{
				File:     "backend/migrations/000006_finance.down.sql",
				Evidence: []EvidenceItem{{ID: "down-1", Type: "SOURCE_TOOL", Excerpt: "status TEXT NOT NULL CHECK(status IN('DRAFT','POSTED','VOID'))"}},
			},
			{
				File:     "backend/migrations/000006_finance.up.sql",
				Evidence: []EvidenceItem{{ID: "fin-1", Type: "SOURCE_TOOL", Excerpt: "ALTER TABLE sales_orders ADD CONSTRAINT sales_orders_status_check CHECK(status IN('DRAFT','SUBMITTED','APPROVED')); CREATE TABLE supplier_invoices (status TEXT NOT NULL CHECK(status IN('POSTED','PAID','VOID')));"}},
			},
		},
	}}
	invStore := FilePlan{
		File:            "backend/internal/inventory/adapter/postgres/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		TargetBehavior:  "Persist status NO_ADJUSTMENT when all lines have zero delta.",
		ProposedChanges: []string{"Set adjustment status to NO_ADJUSTMENT and commit."},
	}
	invDomain := FilePlan{
		File:            "backend/internal/inventory/domain/adjustment.go",
		Layer:           "domain",
		Action:          domain.ActionModify,
		TargetBehavior:  "Set status to NO_ADJUSTMENT when all lines have zero delta.",
		ProposedChanges: []string{"Set status to NO_ADJUSTMENT."},
	}
	if issues := migrationPrerequisiteIssues(crossDomainBundle, []FilePlan{invStore, invDomain}); len(issues) != 0 {
		t.Fatalf("unrelated finance/rollback constraints or domain struct triggered migration prerequisite error: %v", issues)
	}
	if issues := migrationPrerequisiteIssues(bundle, []FilePlan{invDomain}); len(issues) != 0 {
		t.Fatalf("pure domain struct should not own SQL DDL prerequisite: %v", issues)
	}

	// Migration number collision and exact table name from split SQL lines.
	splitSQLBundle := crossDomainBundle
	splitSQLBundle.ProcessContext.After.Elements["zero"] = &domain.Element{ID: "zero", Type: "serviceTask", Name: "Periksa apakah semua selisih stok nol"}
	splitSQLBundle.Changes = []ChangeInput{{
		ChangeType: domain.AddGateway,
		ElementID:  "ZeroDeltaDecision",
		Candidates: []Candidate{{
			File: "backend/migrations/000005_operations.up.sql",
			Evidence: []EvidenceItem{
				{ID: "s1", Type: "SOURCE_TOOL", Location: "backend/migrations/000005_operations.up.sql:36:1", Excerpt: "CREATE TABLE inventory_adjustments (id uuid PRIMARY KEY, document_no text"},
				{ID: "s2", Type: "SOURCE_TOOL", Location: "backend/migrations/000005_operations.up.sql:36:201", Excerpt: "status text NOT NULL CHECK(status IN('DRAFT','SUBMITTED','APPROVED','REJECTED'))"},
				{ID: "s3", Type: "SOURCE_TOOL", Location: "backend/migrations/000005_operations.up.sql:37:1", Excerpt: "CREATE TABLE inventory_adjustment_lines (id uuid PRIMARY KEY, snapshot_quantity numeric, counted_quantity numeric)"},
				{ID: "s3b", Type: "SOURCE_TOOL", Location: "backend/migrations/000005_operations.up.sql:39:1", Excerpt: "CREATE TABLE stock_movements (id uuid PRIMARY KEY"},
				{ID: "s4", Type: "SOURCE_TOOL", Location: "backend/migrations/000005_operations.up.sql:41:1", Excerpt: "quantity numeric(19,4) NOT NULL CHECK(quantity<>0), movement_type text NOT NULL CHECK(movement_type IN('STOCK_ADJUSTMENT','SALES_DELIVERY'))"},
			},
		}},
	}}
	relatedFinance := []ProposalContract{{File: "backend/migrations/000006_finance.up.sql", Action: domain.ActionNoAction}}
	badNumAndTable := FilePlan{
		File:            "backend/internal/inventory/adapter/postgres/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		TargetBehavior:  "Set status to NO_ADJUSTMENT when all lines have zero delta.",
		ProposedChanges: []string{"Query stock_movements to compute line deltas and set status to NO_ADJUSTMENT."},
		Steps:           []string{"Add a new forward migration 000006_add_no_adjustment.up.sql altering the adjustments table status CHECK constraint to allow NO_ADJUSTMENT."},
	}
	round5Issues := migrationPrerequisiteIssuesWithRelated(splitSQLBundle, []FilePlan{badNumAndTable}, relatedFinance)
	joinedIssues := strings.Join(round5Issues, "\n")
	for _, want := range []string{"collides with existing migrations", "exact SQL table \"inventory_adjustments\""} {
		if !strings.Contains(joinedIssues, want) {
			t.Fatalf("expected issue containing %q, got:\n%s", want, joinedIssues)
		}
	}
	cleanStore := FilePlan{
		File:            "backend/internal/inventory/adapter/postgres/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		TargetBehavior:  "Set status to NO_ADJUSTMENT when all lines have zero delta.",
		ProposedChanges: []string{"Query inventory_adjustment_lines to compare counted_quantity and snapshot_quantity per line, then set status to NO_ADJUSTMENT when all deltas are zero."},
		Steps:           []string{"Add a new forward migration 000007_add_no_adjustment_status.up.sql altering inventory_adjustments status CHECK constraint to allow NO_ADJUSTMENT, plus a matching .down.sql rollback plan for existing NO_ADJUSTMENT rows."},
	}
	if issues := migrationPrerequisiteIssuesWithRelated(splitSQLBundle, []FilePlan{cleanStore}, relatedFinance); len(issues) != 0 {
		t.Fatalf("rejected clean storage proposal: %v", issues)
	}

	// Uncalled /domain/ method proved empty by find_callers must not be modified.
	uncalledObs := []ToolObservation{{
		Request: ToolRequest{Name: "find_callers", File: "backend/internal/inventory/domain/adjustment.go", Symbol: "Adjustment.Complete"},
		Result:  ToolResult{Candidates: []Candidate{}},
	}}
	if err := validateUncalledDomainMethodEdit(uncalledObs, FilePlan{
		File: "backend/internal/inventory/domain/adjustment.go", Symbol: "Adjustment.Complete", Layer: "domain", Action: domain.ActionModify,
	}); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected uncalled domain method edit to be rejected, got %v", err)
	}

}

func TestMisplacedDiagramRecipeIsRejectedWithoutBanningDocumentation(t *testing.T) {
	bad := FilePlan{File: "docs/API-CONTRACT.md", Steps: []string{"Identify the current BPMN process.", "Add a new user task ReasonReview.", "Update the flow connections."}, ProposedChanges: []string{"Insert a new user task in the BPMN process."}}
	if err := validatePlanScope(bad); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatal("uploaded failed plan was accepted", err)
	}
	gateway := FilePlan{File: "docs/api.md", ElementID: "Join", Steps: []string{"Insert the new gateway element into the process definition."}, ProposedChanges: []string{"Add a new BPMN element of type exclusiveGateway."}}
	if !errors.Is(validatePlanScope(gateway), ErrAgentPlanIncomplete) {
		t.Fatal("XML gateway edits accepted for docs")
	}
	md := string(Markdown(ChangePlan{Status: StatusNeedsReview, Plans: []FilePlan{gateway}}))
	if !strings.Contains(md, "still needs supporting evidence") || strings.Contains(md, "Add a new BPMN element") || strings.Contains(md, "NEEDS_REVIEW") {
		t.Fatal(md)
	}
	for _, p := range []FilePlan{
		{File: "service.go", Steps: []string{"Add validation in Submit before state mutation to implement the new BPMN task."}},
		{File: "docs/API-CONTRACT.md", Steps: []string{"Document the reason request field and invalid-input response for submit."}},
		{File: "diagram.bpmn", Steps: bad.Steps},
		{File: "frontend/panel.tsx", Layer: "frontend", Action: domain.ActionModify, ProposedChanges: []string{"Forward the reason input value in the submit request payload."}},
	} {
		if err := validatePlanScope(p); err != nil {
			t.Fatal("valid proposal rejected", err)
		}
	}
	misplacedUI := FilePlan{
		File:   "frontend/features/inventory/inventory-adjustment-panel.tsx",
		Layer:  "frontend",
		Action: domain.ActionModify,
		ProposedChanges: []string{
			"Backend Service: Implement delta calculation logic in the submit handler.",
			"Backend Service: If all deltas are zero, set status to NO_ADJUSTMENT.",
			"Test: Add a unit test for zero delta.",
		},
	}
	if err := validatePlanScope(misplacedUI); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("accepted frontend MODIFY containing only Backend Service/Test steps: %v", err)
	}
}

func TestPlanScopeBlocksUnrelatedSubmoduleEntity(t *testing.T) {
	pc := &domain.ProcessContext{
		Before: &domain.Graph{
			ProcessNames: map[string]string{"P": "Submit stock adjustment - Staff"},
			Elements: map[string]*domain.Element{
				"u1": {ID: "u1", Type: "userTask", Name: "Kirim adjustment untuk review"},
			},
		},
		After: &domain.Graph{
			ProcessNames: map[string]string{"P": "Submit stock adjustment - Staff"},
			Elements: map[string]*domain.Element{
				"u1":        {ID: "u1", Type: "userTask", Name: "Kirim adjustment untuk review"},
				"CheckZero": {ID: "CheckZero", Type: "serviceTask", Name: "Periksa apakah semua selisih stok nol"},
			},
		},
	}
	// Forwarding reason on Gateway scenario must still pass!
	gatewayReasonUI := FilePlan{
		File:            "frontend/features/inventory/inventory-adjustment-panel.tsx",
		Layer:           "frontend",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"Update action('submit') to forward the reason state value in the request payload."},
	}
	if err := validatePlanScopeWithContext(pc, Candidate{File: gatewayReasonUI.File}, gatewayReasonUI); err != nil {
		t.Fatalf("rejected valid payload-forwarding UI edit: %v", err)
	}
	// Sibling sales submodule editing TransitionOrder on a stock adjustment process must be rejected.
	wrongSubmodule := FilePlan{
		File:            "backend/internal/sales/adapter/postgres/store.go",
		Layer:           "persistence",
		Action:          domain.ActionModify,
		Symbol:          "Store.TransitionOrder",
		ProposedChanges: []string{"Inside TransitionOrder, set status to NO_ADJUSTMENT when deltas are zero."},
	}
	if err := validatePlanScopeWithContext(pc, Candidate{File: wrongSubmodule.File}, wrongSubmodule); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("accepted unrelated sales/store.go TransitionOrder edit: %v", err)
	}
	// Matching inventory submodule editing TransitionAdjustment must pass!
	rightSubmodule := FilePlan{
		File:            "backend/internal/inventory/adapter/postgres/store.go",
		Layer:           "persistence",
		Action:          domain.ActionModify,
		Symbol:          "Store.TransitionAdjustment",
		ProposedChanges: []string{"Inside TransitionAdjustment, set status to NO_ADJUSTMENT when all line deltas are zero."},
	}
	if err := validatePlanScopeWithContext(pc, Candidate{File: rightSubmodule.File}, rightSubmodule); err != nil {
		t.Fatalf("rejected valid inventory/store.go TransitionAdjustment edit: %v", err)
	}
}

func TestDocumentationDoesNotHideUnresolvedImplementationCoverage(t *testing.T) {
	b := agentBundle()
	p := FilePlan{ChangeType: b.Changes[0].ChangeType, ElementID: b.Changes[0].ElementID, File: "docs/api.md", Layer: "documentation"}
	issues := implementationCoverageIssues(b, []FilePlan{p})
	if len(issues) != 1 || !strings.Contains(issues[0], "implementation candidates remain unresolved") {
		t.Fatal(issues)
	}
	code := p
	code.File = "service.go"
	code.Layer = "application"
	if issues := implementationCoverageIssues(b, []FilePlan{p, code}); len(issues) != 0 {
		t.Fatal(issues)
	}
	if issues := implementationCoverageIssues(b, nil); len(issues) != 0 {
		t.Fatal("invented a documentation proposal", issues)
	}
}

func TestInvalidOutputFeedbackIsRoleSpecific(t *testing.T) {
	analyst := modelOutputFeedback(Analyst, errors.New("unknown target index"))
	if !strings.Contains(analyst, "unknown target index") || !strings.Contains(analyst, "verification.decisions") || strings.Contains(analyst, "current_behavior") {
		t.Fatal(analyst)
	}
	if !strings.Contains(modelOutputFeedback(Planner, errors.New("invalid structured action")), "plan.plans") {
		t.Fatal("planner format absent")
	}
	if !strings.Contains(modelOutputFeedback(Reviewer, errors.New("empty response")), "review action") {
		t.Fatal("review format absent")
	}
}

func TestAgentDoesNotExportPlanForWeakTarget(t *testing.T) {
	b := agentBundle()
	decision := CandidateDecision{ChangeType: b.Changes[0].ChangeType, ElementID: b.Changes[0].ElementID, File: "store.go", Symbol: "Submit", Verdict: VerdictWeak, EvidenceIDs: []string{"proof"}}
	turn := AgentTurn{Role: Planner, Bundle: b}
	reply, _ := goodReply(turn)
	s := AgentSession{Role: Planner, Bundle: b, Decisions: []CandidateDecision{decision}}
	if err := (AgentEngine{}).apply(context.Background(), &s, reply, b); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatal("uncertain plan exported", err)
	}
}

// Lines copied from live Switch plans cb9ef7b5 (Standard) and 18a5670c (Fast).
func TestPlanScopeRejectsDiagramRecipesAndQuotedCrossFileTestEdits(t *testing.T) {
	store := "backend/internal/purchasing/adapter/postgres/store.go"
	test := "backend/test/integration/operations_test.go"
	reject := []struct {
		file, layer, step string
	}{
		{store, "adapter", "Add a new gateway 'ApprovalProductDecision' that evaluates whether all products in the PR are active."},
		{store, "adapter", "Add a new task 'PrepareInactiveReason' that prepares an automatic rejection reason when inactive products are detected."},
		{store, "adapter", "Update the sequence flow for 'Approve' to include the product check before setting the PR status to APPROVED."},
		{store, "adapter", "Modify the 'role_supervisor_l3_pr_review_negative' task label to 'Set PR REJECTED dan simpan alasan' to match the BPMN requirement."},
		{test, "test", "Add ApprovalProductDecision gateway to route based on product status"},
		{test, "test", "Update sequence flows to include new validation step"},
		{test, "test", "In 'backend/internal/purchasing/adapter/postgres/store.go', modify the 'TransitionRequest' function to add a new step."},
		{test, "test", "Modify the 'TransitionRequest' function in 'backend/internal/purchasing/adapter/postgres/store.go' to include a new step."},
	}
	for _, tc := range reject {
		p := FilePlan{File: tc.file, Layer: tc.layer, Action: domain.ActionModify, Steps: []string{tc.step}}
		if err := validatePlanScope(p); err == nil {
			t.Errorf("expected rejection for %q in %s", tc.step, tc.file)
		}
	}
	accept := []struct {
		file, layer, step string
	}{
		{store, "adapter", "Inside the approve case of Store.TransitionRequest, after the maker-checker guard, query products joined through purchase_request_lines and set d.Status to REJECTED when any product is inactive."},
		{store, "adapter", "Implement the 'Ada produk nonaktif?' decision inside TransitionRequest before the UPDATE statement."},
		{test, "test", "Add TestApproveRejectsInactiveProduct that creates a PR with two products, deactivates one, approves it and asserts REJECTED with an automatic reason."},
		{test, "test", "Call purchasing.TransitionRequest from store.go through the service and assert the audit row."},
	}
	for _, tc := range accept {
		p := FilePlan{File: tc.file, Layer: tc.layer, Action: domain.ActionModify, Steps: []string{tc.step}}
		if err := validatePlanScope(p); err != nil {
			t.Errorf("legitimate step rejected %q: %v", tc.step, err)
		}
	}
}

// nameUseTools answers the Go declaration and name-use facts of a snapshot.
type nameUseTools struct {
	decls map[string][]string
	used  map[string]bool
	known bool
}

func (nameUseTools) Identity() string { return "name-use" }
func (nameUseTools) Execute(context.Context, ToolRequest) (ToolResult, error) {
	return ToolResult{}, nil
}
func (t nameUseTools) GoFuncNames(file string) []string { return t.decls[file] }
func (t nameUseTools) GoProductionNameUse(name string) (bool, bool) {
	return t.used[name], t.known
}

// A domain package production imports can still hold a method only tests
// call. A runtime edit of that method is rejected; a method production names,
// a function the plan adds, other layers, tests and a snapshot that cannot rule
// a use out get no verdict.
func TestTestOnlyDomainMethodEditIsRejected(t *testing.T) {
	domainFile := "backend/internal/finance/domain/finance.go"
	store := "backend/internal/finance/adapter/postgres/store.go"
	tools := nameUseTools{known: true,
		decls: map[string][]string{domainFile: {"ApplyPayment", "ExactMatch"}, store: {"PostPayment"}},
		used:  map[string]bool{"ExactMatch": true}}
	plan := FilePlan{File: domainFile, Layer: "domain", Symbol: "Invoice.ApplyPayment", Action: domain.ActionModify,
		ProposedChanges: []string{"Store the void route when the payment is applied."}}
	err := validatePlanScopeWithTools(nil, Candidate{}, plan, tools)
	if !errors.Is(err, ErrAgentPlanIncomplete) || !strings.Contains(err.Error(), "no production code names") {
		t.Fatalf("edit of a test-only domain method accepted: %v", err)
	}
	for name, p := range map[string]FilePlan{
		"production names it": {File: domainFile, Layer: "domain", Symbol: "ExactMatch", Action: domain.ActionModify},
		"new function":        {File: domainFile, Layer: "domain", Symbol: "Invoice.VoidRoute", Action: domain.ActionModify},
		"no edit":             {File: domainFile, Layer: "domain", Symbol: "Invoice.ApplyPayment", Action: domain.ActionNoAction},
		"verify only":         {File: domainFile, Layer: "domain", Symbol: "Invoice.ApplyPayment", Action: domain.ActionVerify},
		"adapter file":        {File: store, Layer: "adapter", Symbol: "Store.PostPayment", Action: domain.ActionModify},
		"domain test":         {File: "backend/internal/finance/domain/finance_test.go", Layer: "domain", Symbol: "TestApplyPayment", Action: domain.ActionModify},
		"no symbol":           {File: domainFile, Layer: "domain", Action: domain.ActionModify},
	} {
		if err := validateTestOnlyDomainMethodEdit(tools, p); err != nil {
			t.Errorf("%s: rejected: %v", name, err)
		}
	}
	unknown := tools
	unknown.known = false
	if err := validateTestOnlyDomainMethodEdit(unknown, plan); err != nil {
		t.Fatalf("a snapshot that cannot rule a use out gave a verdict: %v", err)
	}
	// A reloaded session holds no source facts, so the export keeps what the
	// live validation accepted.
	if err := validateTestOnlyDomainMethodEdit(sessionCallerCatalog{}, plan); err != nil {
		t.Fatalf("session catalog gave a verdict: %v", err)
	}
}

// tableUseTools reports the schema and the tables each file names.
type tableUseTools struct {
	tables []string
	named  map[string]map[string]bool
}

func (tableUseTools) Identity() string { return "table-use" }
func (tableUseTools) Execute(context.Context, ToolRequest) (ToolResult, error) {
	return ToolResult{}, nil
}
func (t tableUseTools) SchemaTables() []SchemaTable {
	var out []SchemaTable
	for _, name := range t.tables {
		out = append(out, SchemaTable{Name: name})
	}
	return out
}
func (t tableUseTools) SQLTableUse(file string) (map[string]bool, bool) {
	named, ok := t.named[file]
	return named, ok
}

func TestForeignTableEditIsRejected(t *testing.T) {
	inventory := "backend/internal/inventory/adapter/postgres/store.go"
	purchasing := "backend/internal/purchasing/adapter/postgres/store.go"
	service := "backend/internal/purchasing/application/service.go"
	tools := tableUseTools{tables: []string{"goods_receipts", "stock_movements", "inventory_adjustments"},
		named: map[string]map[string]bool{
			inventory:  {"stock_movements": true, "inventory_adjustments": true},
			purchasing: {"goods_receipts": true, "stock_movements": true},
			service:    {},
		}}
	plan := FilePlan{File: inventory, Layer: "adapter", Action: domain.ActionModify,
		Summary:         "Store the reversal route of a goods receipt.",
		ProposedChanges: []string{"Add a `reversal_route` column to `goods_receipts` and check it in `Store.ReverseAdjustment` before inserting `stock_movements`."}}
	err := validatePlanScopeWithTools(nil, Candidate{}, plan, tools)
	if !errors.Is(err, ErrAgentPlanIncomplete) || !strings.Contains(err.Error(), "goods_receipts") || strings.Contains(err.Error(), "stock_movements") {
		t.Fatalf("an edit of a store that never queries goods_receipts was accepted: %v", err)
	}
	for name, p := range map[string]FilePlan{
		"own table":       {File: purchasing, Action: domain.ActionModify, ProposedChanges: []string{"Add `reversal_route` to `goods_receipts`."}},
		"new table":       {File: inventory, Action: domain.ActionModify, ProposedChanges: []string{"Create `adjustment_routes` and read it."}},
		"prose only":      {File: inventory, Action: domain.ActionModify, ProposedChanges: []string{"Unlike goods_receipts, adjustments keep their route."}},
		"no table at all": {File: service, Action: domain.ActionModify, ProposedChanges: []string{"Pass `goods_receipts` route to the store."}},
		"no edit":         {File: inventory, Action: domain.ActionNoAction, ProposedChanges: []string{"`goods_receipts` is not queried here."}},
		"test file":       {File: "backend/test/integration/operations_test.go", Action: domain.ActionModify, ProposedChanges: []string{"Seed `goods_receipts`."}},
		"unknown file":    {File: "backend/internal/new/store.go", Action: domain.ActionAdd, ProposedChanges: []string{"Query `goods_receipts`."}},
	} {
		if err := validateForeignTableEdit(tools, p); err != nil {
			t.Errorf("%s: rejected: %v", name, err)
		}
	}
}

// funcFileTools reports the functions each Go file declares.
type funcFileTools struct{ decls map[string][]string }

func (funcFileTools) Identity() string { return "func-files" }
func (funcFileTools) Execute(context.Context, ToolRequest) (ToolResult, error) {
	return ToolResult{}, nil
}
func (t funcFileTools) GoFuncNames(file string) []string { return t.decls[file] }
func (t funcFileTools) GoFuncFiles(name string) []string {
	var out []string
	for file, names := range t.decls {
		for _, n := range names {
			if n == name {
				out = append(out, file)
			}
		}
	}
	return out
}

func TestForeignFunctionEditIsRejected(t *testing.T) {
	handler := "backend/internal/purchasing/adapter/http/handler.go"
	service := "backend/internal/purchasing/application/service.go"
	tools := funcFileTools{decls: map[string][]string{
		handler: {"prAction", "decode"},
		service: {"IssueOrder", "ConvertToOrder"},
		"backend/internal/purchasing/adapter/postgres/store.go": {"GetOrder", "IssueOrder"},
	}}
	plan := FilePlan{File: handler, Action: domain.ActionModify,
		ProposedChanges: []string{"Modify `Service.IssueOrder` to read the stored route with `Store.GetOrder` before issuing."}}
	err := validatePlanScopeWithTools(nil, Candidate{}, plan, tools)
	if !errors.Is(err, ErrAgentPlanIncomplete) || !strings.Contains(err.Error(), "GetOrder, IssueOrder") {
		t.Fatalf("a handler plan that changes service and store functions was accepted: %v", err)
	}
	for name, p := range map[string]FilePlan{
		"names its own":   {File: handler, Action: domain.ActionModify, ProposedChanges: []string{"In `Handler.prAction`, map the error of `Service.IssueOrder` to 403."}},
		"own symbol":      {File: handler, Symbol: "Handler.prAction", Action: domain.ActionModify, ProposedChanges: []string{"Pass the role to `IssueOrder`."}},
		"names nothing":   {File: handler, Action: domain.ActionModify, ProposedChanges: []string{"Return 403 when the route forbids the role."}},
		"new function":    {File: handler, Action: domain.ActionModify, ProposedChanges: []string{"Add `issueRoute` and call it."}},
		"no edit":         {File: handler, Action: domain.ActionNoAction, ProposedChanges: []string{"`Service.IssueOrder` holds the check."}},
		"test file":       {File: "backend/internal/purchasing/adapter/http/handler_test.go", Action: domain.ActionModify, ProposedChanges: []string{"Call `IssueOrder`."}},
		"file of no func": {File: "backend/internal/purchasing/domain/types.go", Action: domain.ActionModify, ProposedChanges: []string{"Add a field used by `IssueOrder`."}},
	} {
		if err := validateForeignFunctionEdit(tools, p); err != nil {
			t.Errorf("%s: rejected: %v", name, err)
		}
	}
}
