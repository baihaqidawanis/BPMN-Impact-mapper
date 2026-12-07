package planning

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func fixtureServerSwitchProcessContext() *domain.ProcessContext {
	return &domain.ProcessContext{
		Before: &domain.Graph{
			ProcessNames: map[string]string{"Process_review_order": "Review Order"},
			Elements: map[string]*domain.Element{
				"start":  {ID: "start", ProcessID: "Process_review_order", Type: "startEvent", Name: "Start"},
				"input":  {ID: "input", ProcessID: "Process_review_order", Type: "userTask", Name: "Choose approve/reject"},
				"check":  {ID: "check", ProcessID: "Process_review_order", Type: "serviceTask", Name: "Lock order and verify preconditions"},
				"gw":     {ID: "gw", ProcessID: "Process_review_order", Type: "exclusiveGateway", Name: "Review outcome?"},
				"pos":    {ID: "pos", ProcessID: "Process_review_order", Type: "serviceTask", Name: "Set APPROVED"},
				"neg":    {ID: "neg", ProcessID: "Process_review_order", Type: "serviceTask", Name: "Set REJECTED and save reason"},
				"audit":  {ID: "audit", ProcessID: "Process_review_order", Type: "serviceTask", Name: "Audit and commit"},
				"result": {ID: "result", ProcessID: "Process_review_order", Type: "sendTask", Name: "Send response"},
				"end":    {ID: "end", ProcessID: "Process_review_order", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0": {ID: "f0", SourceRef: "start", TargetRef: "input"},
				"f1": {ID: "f1", SourceRef: "input", TargetRef: "check"},
				"f2": {ID: "f2", SourceRef: "check", TargetRef: "gw"},
				"f3": {ID: "f3", SourceRef: "gw", TargetRef: "pos", Name: "Approve"},
				"f4": {ID: "f4", SourceRef: "gw", TargetRef: "neg", Name: "Reject"},
				"f5": {ID: "f5", SourceRef: "pos", TargetRef: "audit"},
				"f6": {ID: "f6", SourceRef: "neg", TargetRef: "audit"},
				"f7": {ID: "f7", SourceRef: "audit", TargetRef: "result"},
				"f8": {ID: "f8", SourceRef: "result", TargetRef: "end"},
			},
		},
		After: &domain.Graph{
			ProcessNames: map[string]string{"Process_review_order": "Review Order"},
			Elements: map[string]*domain.Element{
				"start":     {ID: "start", ProcessID: "Process_review_order", Type: "startEvent", Name: "Start"},
				"input":     {ID: "input", ProcessID: "Process_review_order", Type: "userTask", Name: "Choose approve/reject"},
				"check":     {ID: "check", ProcessID: "Process_review_order", Type: "serviceTask", Name: "Lock order and verify preconditions"},
				"gw":        {ID: "gw", ProcessID: "Process_review_order", Type: "exclusiveGateway", Name: "Review outcome?"},
				"checkProd": {ID: "checkProd", ProcessID: "Process_review_order", Type: "serviceTask", Name: "Check all products active"},
				"prodGw":    {ID: "prodGw", ProcessID: "Process_review_order", Type: "exclusiveGateway", Name: "Any inactive product?"},
				"autoRej":   {ID: "autoRej", ProcessID: "Process_review_order", Type: "serviceTask", Name: "Prepare automatic rejection reason"},
				"rejJoin":   {ID: "rejJoin", ProcessID: "Process_review_order", Type: "exclusiveGateway", Name: ""},
				"pos":       {ID: "pos", ProcessID: "Process_review_order", Type: "serviceTask", Name: "Set APPROVED"},
				"neg":       {ID: "neg", ProcessID: "Process_review_order", Type: "serviceTask", Name: "Set REJECTED and save reason"},
				"audit":     {ID: "audit", ProcessID: "Process_review_order", Type: "serviceTask", Name: "Audit and commit"},
				"result":    {ID: "result", ProcessID: "Process_review_order", Type: "sendTask", Name: "Send response"},
				"end":       {ID: "end", ProcessID: "Process_review_order", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0":  {ID: "f0", SourceRef: "start", TargetRef: "input"},
				"f1":  {ID: "f1", SourceRef: "input", TargetRef: "check"},
				"f2":  {ID: "f2", SourceRef: "check", TargetRef: "gw"},
				"f3":  {ID: "f3", SourceRef: "gw", TargetRef: "checkProd", Name: "Approve"},
				"f3a": {ID: "f3a", SourceRef: "checkProd", TargetRef: "prodGw"},
				"f3b": {ID: "f3b", SourceRef: "prodGw", TargetRef: "pos", Condition: "all active"},
				"f3c": {ID: "f3c", SourceRef: "prodGw", TargetRef: "autoRej", Condition: "inactive product"},
				"f3d": {ID: "f3d", SourceRef: "autoRej", TargetRef: "rejJoin"},
				"f4":  {ID: "f4", SourceRef: "gw", TargetRef: "rejJoin", Name: "Reject"},
				"f4a": {ID: "f4a", SourceRef: "rejJoin", TargetRef: "neg"},
				"f5":  {ID: "f5", SourceRef: "pos", TargetRef: "audit"},
				"f6":  {ID: "f6", SourceRef: "neg", TargetRef: "audit"},
				"f7":  {ID: "f7", SourceRef: "audit", TargetRef: "result"},
				"f8":  {ID: "f8", SourceRef: "result", TargetRef: "end"},
			},
		},
	}
}

func TestServerSwitchGuardrailsIsolateSkipAndRedo(t *testing.T) {
	switchPC := fixtureServerSwitchProcessContext()
	if !hasServerOnlyCrossBranchSwitch(switchPC) {
		t.Fatal("expected hasServerOnlyCrossBranchSwitch=true on server-lane switch graph")
	}
	if hasClientOnlyRetryLoop(switchPC) {
		t.Fatal("expected hasClientOnlyRetryLoop=false on switch graph")
	}
	// Also verify Switch variant where BOTH incoming branches to RejectionJoin pass
	// through added preparation tasks (e.g., auto reason + manual reviewer reason).
	switchDualAddedPC := fixtureServerSwitchProcessContext()
	switchDualAddedPC.After.Elements["manualReason"] = &domain.Element{ID: "manualReason", ProcessID: "Process_review_order", Type: "serviceTask", Name: "Read manual rejection reason"}
	switchDualAddedPC.After.Flows["f4"] = &domain.Flow{ID: "f4", SourceRef: "gw", TargetRef: "manualReason", Name: "Reject"}
	switchDualAddedPC.After.Flows["f4m"] = &domain.Flow{ID: "f4m", SourceRef: "manualReason", TargetRef: "rejJoin"}
	if !hasServerOnlyCrossBranchSwitch(switchDualAddedPC) {
		t.Fatal("expected hasServerOnlyCrossBranchSwitch=true when both incoming branches to converging join pass through added tasks")
	}
	if hasClientOnlyRetryLoop(switchDualAddedPC) {
		t.Fatal("expected hasClientOnlyRetryLoop=false on dual-added switch graph")
	}

	// Redo graph MUST return false for switch detector.
	if hasServerOnlyCrossBranchSwitch(fixtureClientRetryProcessContext()) {
		t.Fatal("expected hasServerOnlyCrossBranchSwitch=false on redo graph")
	}

	// Frontend & domain edits are rejected on server-only switch.
	uiEdit := FilePlan{File: "frontend/features/orders/order-panel.tsx", Layer: "frontend", Action: domain.ActionModify, ProposedChanges: []string{"Validate active products in UI."}}
	if err := validatePlanScopeWithContext(switchPC, Candidate{File: uiEdit.File}, uiEdit); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected frontend MODIFY rejection on server switch, got %v", err)
	}
	domainTest := FilePlan{File: "backend/internal/orders/domain/order_test.go", Layer: "domain", Action: domain.ActionVerify, ProposedChanges: []string{"Check product."}}
	if err := validatePlanScopeWithContext(switchPC, Candidate{File: domainTest.File}, domainTest); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected /domain/ VERIFY rejection on server switch, got %v", err)
	}
	httpHandler := FilePlan{File: "backend/internal/orders/adapter/http/handler.go", Layer: "adapter", Action: domain.ActionModify, ProposedChanges: []string{"Validate reason in handler."}}
	if err := validatePlanScopeWithContext(switchPC, Candidate{File: httpHandler.File}, httpHandler); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected /http/ handler MODIFY rejection on server switch, got %v", err)
	}
	crossFileTest := FilePlan{
		File:            "backend/test/integration/operations_test.go",
		Layer:           "test",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"In `backend/internal/orders/transition_handler.go`, modify TransitionRequest before applying the 'submit' action."},
	}
	if err := validateRoutingPlanWithContext(switchPC, ChangeInput{}, crossFileTest); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected cross-file/submit rejection on integration test, got %v", err)
	}

	// Critical error: 409 abort without commit on inactive product is rejected.
	badAbortTest := FilePlan{
		File:             "backend/test/integration/operations_test.go",
		Layer:            "test",
		Action:           domain.ActionModify,
		ProposedChanges:  []string{"When an inactive product is found, return 409 Conflict without committing the review."},
		AcceptanceChecks: []string{"Calling with 'submit' and an inactive product returns 409."},
	}
	if err := validateRoutingPlanWithContext(switchPC, ChangeInput{}, badAbortTest); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected 409-without-commit rejection on inactive product, got %v", err)
	}

	// Complete store + test plan passes both hard guard and polish checks.
	goodStore := FilePlan{
		File:    "backend/internal/orders/adapter/postgres/store.go",
		Layer:   "adapter",
		Action:  domain.ActionModify,
		Summary: "Add product status validation within the 'approve' branch of TransitionOrder to automatically reject orders containing inactive products, switch audit action to reject, and return an error without commit on precondition or DB read failures.",
		ProposedChanges: []string{
			"In the 'approve' branch inside the same transaction after lock, version, SUBMITTED, and maker-checker / Super Admin self-review checks, query all line items joined to products to verify active status.",
			"If any product is inactive, switch to REJECTED with an automatic rejection reason, save reviewer, increment version once, and update the effective audit action name to record a rejection audit action (not 'approve') without setting APPROVED.",
			"If reading products fails with a database error, return error without commit; keep manual 'reject' using the reviewer's provided reason.",
		},
		AcceptanceChecks: []string{
			"Approve with all active products commits APPROVED; approve with one inactive product commits REJECTED with automatic reason and a rejection audit action (not 'approve') rather than returning a 409 conflict; manual reject preserves reviewer's provided reason.",
			"Stale version, non-SUBMITTED, unauthorized self-review, or DB product-read failure aborts without commit (409); valid Super Admin self-review remains allowed.",
		},
	}
	if err := validateRoutingPlanWithContext(switchPC, ChangeInput{}, goodStore); err != nil {
		t.Fatalf("expected valid switch store plan to pass, got %v", err)
	}
	if issues := serverSwitchPolishIssues(switchPC, goodStore); len(issues) != 0 {
		t.Fatalf("expected 0 switch polish issues, got %d: %#v", len(issues), issues)
	}

	// Ambiguous rollback-or-update rationale and missing audit action name are caught by polish checks.
	ambiguousStore := goodStore
	ambiguousStore.DesignRationale = "Check product activity before final commit, ensuring the transaction rolls back or updates to REJECTED if inactivity is detected."
	ambiguousStore.ProposedChanges = []string{
		"In the 'approve' branch after lock, version, SUBMITTED, and maker-checker / Super Admin self-review checks, query all line items joined to products.",
		"If any product is inactive, switch to REJECTED with an automatic rejection reason, save reviewer, increment version once, and commit.",
		"If reading products fails with a database error, return error without commit; keep manual 'reject' using the reviewer's provided reason.",
	}
	ambiguousStore.AcceptanceChecks = []string{
		"Approve with one inactive product commits REJECTED with automatic reason; manual reject preserves reviewer's provided reason.",
		"Stale version, unauthorized self-review, or DB product-read failure aborts without commit (409); Super Admin self-review remains allowed.",
	}
	if issues := serverSwitchPolishIssues(switchPC, ambiguousStore); len(issues) != 2 {
		t.Fatalf("expected 2 polish issues (ambiguous rollback rationale + missing audit action name), got %d: %#v", len(issues), issues)
	}

	// Integration test polish checks: flag error/409 expectation on inactive product and creating PR with already-inactive product.
	defectiveTest := FilePlan{
		File:   "backend/test/integration/operations_test.go",
		Layer:  "test",
		Action: domain.ActionModify,
		ProposedChanges: []string{
			"Add TestSupervisorRejectsOrderWithInactiveProduct that creates an order with one inactive product line.",
			"Call Transition with 'approve' and assert that the operation fails (returns an error or 409 status).",
		},
		AcceptanceChecks: []string{
			"Assert the subtest receives a 409 Conflict response and status remains SUBMITTED or transitions to REJECTED.",
		},
	}
	testIssues := serverSwitchPolishIssues(switchPC, defectiveTest)
	if len(testIssues) < 3 {
		t.Fatalf("expected polish issues for 409/error contradiction, create-with-inactive setup, and missing audit action assertion, got %#v", testIssues)
	}

	goodTest := FilePlan{
		File:   "backend/test/integration/operations_test.go",
		Layer:  "test",
		Action: domain.ActionModify,
		ProposedChanges: []string{
			"Create and submit an order while all products are active, then deactivate one product while keeping another active, and call 'approve' asserting `err == nil` with committed `REJECTED` status, automatic rejection reason, reviewer ID, version+1, and a rejection audit action (not 'approve').",
			"Verify manual 'reject' preserves the reviewer's provided reason even when a product is inactive, and test stale version / maker-checker / Super Admin self-review and DB read failure without commit.",
		},
		AcceptanceChecks: []string{
			"Approve with all active products commits APPROVED (`err == nil`); approve after deactivating one product succeeds (`err == nil`) rather than returning a 409 conflict and commits REJECTED with automatic reason and rejection audit action.",
			"Manual reject preserves provided reason; stale version, unauthorized self-review, or database error returns an error without commit while Super Admin self-review remains allowed.",
		},
	}
	if err := validateRoutingPlanWithContext(switchPC, ChangeInput{}, goodTest); err != nil {
		t.Fatalf("expected negated 'rather than returning a 409 conflict' phrasing to pass hard guard, got %v", err)
	}
	if issues := serverSwitchPolishIssues(switchPC, goodTest); len(issues) != 0 {
		t.Fatalf("expected 0 switch polish issues on goodTest, got %d: %#v", len(issues), issues)
	}

	directHTTPTest := goodTest
	directHTTPTest.AcceptanceChecks = []string{
		"When TransitionOrder is called with action 'approve' on an order with one inactive product, the system returns HTTP 200 OK and transitions state to REJECTED.",
		"When TransitionOrder is called with DB read failure, it returns HTTP 409 Conflict without commit.",
	}
	if issues := serverSwitchPolishIssues(switchPC, directHTTPTest); len(issues) == 0 {
		t.Fatalf("expected polish issue for claiming direct TransitionOrder call returns HTTP 200/409")
	}
}

func TestServerSwitchDynamicCrossDomainAndRealBPMN(t *testing.T) {
	// 1) Synthetic Sales Order Switch: confirm/hold, CONFIRMED/ON_HOLD, PENDING, condition "credit limit exceeded" (no inactive/deactivate check).
	creditPC := &domain.ProcessContext{
		Before: &domain.Graph{
			ProcessNames: map[string]string{"Process_review_sales": "Review Sales Order"},
			Elements: map[string]*domain.Element{
				"start":  {ID: "start", ProcessID: "Process_review_sales", Type: "startEvent", Name: "Start"},
				"input":  {ID: "input", ProcessID: "Process_review_sales", Type: "userTask", Name: "Choose confirm/hold"},
				"check":  {ID: "check", ProcessID: "Process_review_sales", Type: "serviceTask", Name: "Lock order; status PENDING and version match"},
				"gw":     {ID: "gw", ProcessID: "Process_review_sales", Type: "exclusiveGateway", Name: "Decision?"},
				"pos":    {ID: "pos", ProcessID: "Process_review_sales", Type: "serviceTask", Name: "Set CONFIRMED"},
				"neg":    {ID: "neg", ProcessID: "Process_review_sales", Type: "serviceTask", Name: "Set ON_HOLD and save reason"},
				"audit":  {ID: "audit", ProcessID: "Process_review_sales", Type: "serviceTask", Name: "Audit and commit"},
				"result": {ID: "result", ProcessID: "Process_review_sales", Type: "sendTask", Name: "Send response"},
				"end":    {ID: "end", ProcessID: "Process_review_sales", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0": {ID: "f0", SourceRef: "start", TargetRef: "input"},
				"f1": {ID: "f1", SourceRef: "input", TargetRef: "check"},
				"f2": {ID: "f2", SourceRef: "check", TargetRef: "gw"},
				"f3": {ID: "f3", SourceRef: "gw", TargetRef: "pos", Name: "Confirm"},
				"f4": {ID: "f4", SourceRef: "gw", TargetRef: "neg", Name: "Hold"},
				"f5": {ID: "f5", SourceRef: "pos", TargetRef: "audit"},
				"f6": {ID: "f6", SourceRef: "neg", TargetRef: "audit"},
				"f7": {ID: "f7", SourceRef: "audit", TargetRef: "result"},
				"f8": {ID: "f8", SourceRef: "result", TargetRef: "end"},
			},
		},
		After: &domain.Graph{
			ProcessNames: map[string]string{"Process_review_sales": "Review Sales Order"},
			Elements: map[string]*domain.Element{
				"start":       {ID: "start", ProcessID: "Process_review_sales", Type: "startEvent", Name: "Start"},
				"input":       {ID: "input", ProcessID: "Process_review_sales", Type: "userTask", Name: "Choose confirm/hold"},
				"check":       {ID: "check", ProcessID: "Process_review_sales", Type: "serviceTask", Name: "Lock order; status PENDING and version match"},
				"gw":          {ID: "gw", ProcessID: "Process_review_sales", Type: "exclusiveGateway", Name: "Decision?"},
				"checkCredit": {ID: "checkCredit", ProcessID: "Process_review_sales", Type: "serviceTask", Name: "Check customer credit limit"},
				"creditGw":    {ID: "creditGw", ProcessID: "Process_review_sales", Type: "exclusiveGateway", Name: "Credit limit exceeded?"},
				"autoHold":    {ID: "autoHold", ProcessID: "Process_review_sales", Type: "serviceTask", Name: "Prepare automatic hold reason"},
				"holdJoin":    {ID: "holdJoin", ProcessID: "Process_review_sales", Type: "exclusiveGateway", Name: ""},
				"pos":         {ID: "pos", ProcessID: "Process_review_sales", Type: "serviceTask", Name: "Set CONFIRMED"},
				"neg":         {ID: "neg", ProcessID: "Process_review_sales", Type: "serviceTask", Name: "Set ON_HOLD and save reason"},
				"audit":       {ID: "audit", ProcessID: "Process_review_sales", Type: "serviceTask", Name: "Audit and commit"},
				"result":      {ID: "result", ProcessID: "Process_review_sales", Type: "sendTask", Name: "Send response"},
				"end":         {ID: "end", ProcessID: "Process_review_sales", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0":  {ID: "f0", SourceRef: "start", TargetRef: "input"},
				"f1":  {ID: "f1", SourceRef: "input", TargetRef: "check"},
				"f2":  {ID: "f2", SourceRef: "check", TargetRef: "gw"},
				"f3":  {ID: "f3", SourceRef: "gw", TargetRef: "checkCredit", Name: "Confirm"},
				"f3a": {ID: "f3a", SourceRef: "checkCredit", TargetRef: "creditGw"},
				"f3b": {ID: "f3b", SourceRef: "creditGw", TargetRef: "pos", Condition: "within credit limit"},
				"f3c": {ID: "f3c", SourceRef: "creditGw", TargetRef: "autoHold", Condition: "credit limit exceeded"},
				"f3d": {ID: "f3d", SourceRef: "autoHold", TargetRef: "holdJoin"},
				"f4":  {ID: "f4", SourceRef: "gw", TargetRef: "holdJoin", Name: "Hold"},
				"f4a": {ID: "f4a", SourceRef: "holdJoin", TargetRef: "neg"},
				"f5":  {ID: "f5", SourceRef: "pos", TargetRef: "audit"},
				"f6":  {ID: "f6", SourceRef: "neg", TargetRef: "audit"},
				"f7":  {ID: "f7", SourceRef: "audit", TargetRef: "result"},
				"f8":  {ID: "f8", SourceRef: "result", TargetRef: "end"},
			},
		},
	}

	c := extractSwitchContract(creditPC)
	if c.PrimaryAction != "confirm" || c.AltAction != "hold" || c.PreStatus != "PENDING" || c.PrimaryStatus != "CONFIRMED" || c.AltStatus != "ON_HOLD" || !c.HasAutoReason || c.HasDeactivateCheck {
		t.Fatalf("unexpected cross-domain switch contract: %#v", c)
	}

	badCreditAbort := FilePlan{
		File:            "backend/internal/sales/adapter/postgres/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"When credit limit is exceeded, immediately return 409 Conflict without commit."},
	}
	err := validateRoutingPlanWithContext(creditPC, ChangeInput{}, badCreditAbort)
	if !errors.Is(err, ErrAgentPlanIncomplete) || !strings.Contains(err.Error(), "ON_HOLD") || strings.Contains(err.Error(), "inactive product") || strings.Contains(err.Error(), "REJECTED") {
		t.Fatalf("expected dynamic ON_HOLD switch error without Simple-ERP literals, got %v", err)
	}

	goodCreditTest := FilePlan{
		File:   "backend/test/integration/sales_test.go",
		Layer:  "test",
		Action: domain.ActionModify,
		ProposedChanges: []string{
			"Call 'confirm' on a PENDING order where customer credit limit is exceeded and assert err == nil with committed ON_HOLD status, automatic hold reason, version+1, and effective audit action name switched to 'hold' (not 'confirm').",
			"Verify manual 'hold' keeps the reviewer's provided reason, and stale version / DB read failure returns error without commit (409 conflict).",
		},
	}
	if issues := serverSwitchPolishIssues(creditPC, goodCreditTest); len(issues) != 0 {
		t.Fatalf("expected 0 polish issues on cross-domain credit switch test (must not require deactivate sequence), got %#v", issues)
	}

	// 2) Verify dynamic extraction on real Simple-ERP Switch BPMN XML when present on disk.
	pocDir := filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns", "switch")
	beforeBytes, errB := os.ReadFile(filepath.Join(pocDir, "before.bpmn"))
	afterBytes, errA := os.ReadFile(filepath.Join(pocDir, "after.bpmn"))
	if errB == nil && errA == nil {
		beforeG, err := bpmn.Parse(beforeBytes, bpmn.Limits{})
		if err != nil {
			t.Fatalf("parse Switch before: %v", err)
		}
		afterG, err := bpmn.Parse(afterBytes, bpmn.Limits{})
		if err != nil {
			t.Fatalf("parse Switch after: %v", err)
		}
		realC := extractSwitchContract(&domain.ProcessContext{Before: beforeG, After: afterG})
		if realC.PrimaryAction != "approve" || realC.AltAction != "reject" || realC.PreStatus != "SUBMITTED" || realC.PrimaryStatus != "APPROVED" || realC.AltStatus != "REJECTED" || !realC.HasAutoReason || !realC.HasDeactivateCheck || !realC.HasAudit {
			t.Fatalf("real Switch contract mismatch: %#v", realC)
		}
	}
}

func TestHTTPBoundaryRejectionSwitchGenericAndIsolation(t *testing.T) {
	// 1) Synthetic cross-domain Sales Order HTTP-400 boundary rejection switch
	// (memo max 50 Unicode characters after trimming; empty optional).
	httpPC := &domain.ProcessContext{
		Before: &domain.Graph{
			ProcessNames: map[string]string{"Process_create_sales_order": "Create Sales Order"},
			Elements: map[string]*domain.Element{
				"start": {ID: "start", ProcessID: "Process_create_sales_order", Type: "startEvent", Name: "Start"},
				"input": {ID: "input", ProcessID: "Process_create_sales_order", Type: "userTask", Name: "Fill sales order form"},
				"check": {ID: "check", ProcessID: "Process_create_sales_order", Type: "serviceTask", Name: "Verify customer and lines"},
				"valid": {ID: "valid", ProcessID: "Process_create_sales_order", Type: "exclusiveGateway", Name: "Valid?"},
				"save":  {ID: "save", ProcessID: "Process_create_sales_order", Type: "serviceTask", Name: "Save sales order DRAFT"},
				"audit": {ID: "audit", ProcessID: "Process_create_sales_order", Type: "serviceTask", Name: "Audit and commit"},
				"prep":  {ID: "prep", ProcessID: "Process_create_sales_order", Type: "task", Name: "Prepare error response"},
				"merge": {ID: "merge", ProcessID: "Process_create_sales_order", Type: "exclusiveGateway"},
				"send":  {ID: "send", ProcessID: "Process_create_sales_order", Type: "sendTask", Name: "Send HTTP response"},
				"end":   {ID: "end", ProcessID: "Process_create_sales_order", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0": {ID: "f0", SourceRef: "start", TargetRef: "input"},
				"f1": {ID: "f1", SourceRef: "input", TargetRef: "check"},
				"f2": {ID: "f2", SourceRef: "check", TargetRef: "valid"},
				"f3": {ID: "f3", SourceRef: "valid", TargetRef: "save", Name: "Yes"},
				"f4": {ID: "f4", SourceRef: "save", TargetRef: "audit"},
				"f5": {ID: "f5", SourceRef: "audit", TargetRef: "merge"},
				"f6": {ID: "f6", SourceRef: "valid", TargetRef: "prep", Name: "No"},
				"f7": {ID: "f7", SourceRef: "prep", TargetRef: "merge"},
				"f8": {ID: "f8", SourceRef: "merge", TargetRef: "send"},
				"f9": {ID: "f9", SourceRef: "send", TargetRef: "end"},
			},
		},
		After: &domain.Graph{
			ProcessNames: map[string]string{"Process_create_sales_order": "Create Sales Order"},
			Elements: map[string]*domain.Element{
				"start":        {ID: "start", ProcessID: "Process_create_sales_order", Type: "startEvent", Name: "Start"},
				"input":        {ID: "input", ProcessID: "Process_create_sales_order", Type: "userTask", Name: "Fill sales order form"},
				"check":        {ID: "check", ProcessID: "Process_create_sales_order", Type: "serviceTask", Name: "Verify customer and lines"},
				"valid":        {ID: "valid", ProcessID: "Process_create_sales_order", Type: "exclusiveGateway", Name: "Valid?"},
				"checkMemo":    {ID: "checkMemo", ProcessID: "Process_create_sales_order", Type: "serviceTask", Name: "Check order memo length", Documentation: "Limit non-empty memo to 50 Unicode characters after trimming whitespace. Empty is optional."},
				"memoGw":       {ID: "memoGw", ProcessID: "Process_create_sales_order", Type: "exclusiveGateway", Name: "Memo too long?"},
				"prepMemoErr":  {ID: "prepMemoErr", ProcessID: "Process_create_sales_order", Type: "serviceTask", Name: "Prepare memo length validation error"},
				"preserveFail": {ID: "preserveFail", ProcessID: "Process_create_sales_order", Type: "serviceTask", Name: "Preserve existing validation failure"},
				"joinRej":      {ID: "joinRej", ProcessID: "Process_create_sales_order", Type: "exclusiveGateway", Name: "Join rejection paths"},
				"save":         {ID: "save", ProcessID: "Process_create_sales_order", Type: "serviceTask", Name: "Save sales order DRAFT"},
				"audit":        {ID: "audit", ProcessID: "Process_create_sales_order", Type: "serviceTask", Name: "Audit and commit"},
				"prep":         {ID: "prep", ProcessID: "Process_create_sales_order", Type: "task", Name: "Prepare rejection response", Documentation: "Return HTTP 400 validation error when memo exceeds limit; no persistence occurs."},
				"merge":        {ID: "merge", ProcessID: "Process_create_sales_order", Type: "exclusiveGateway"},
				"send":         {ID: "send", ProcessID: "Process_create_sales_order", Type: "sendTask", Name: "Send HTTP response"},
				"end":          {ID: "end", ProcessID: "Process_create_sales_order", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0":  {ID: "f0", SourceRef: "start", TargetRef: "input"},
				"f1":  {ID: "f1", SourceRef: "input", TargetRef: "check"},
				"f2":  {ID: "f2", SourceRef: "check", TargetRef: "valid"},
				"f3":  {ID: "f3", SourceRef: "valid", TargetRef: "checkMemo", Name: "Yes"},
				"f3a": {ID: "f3a", SourceRef: "checkMemo", TargetRef: "memoGw"},
				"f3b": {ID: "f3b", SourceRef: "memoGw", TargetRef: "save", Condition: "empty or <= 50 characters"},
				"f3c": {ID: "f3c", SourceRef: "memoGw", TargetRef: "prepMemoErr", Condition: "trimmed memo exceeds 50 characters"},
				"f3d": {ID: "f3d", SourceRef: "prepMemoErr", TargetRef: "joinRej"},
				"f6":  {ID: "f6", SourceRef: "valid", TargetRef: "preserveFail", Name: "No"},
				"f6a": {ID: "f6a", SourceRef: "preserveFail", TargetRef: "joinRej"},
				"f6b": {ID: "f6b", SourceRef: "joinRej", TargetRef: "prep"},
				"f4":  {ID: "f4", SourceRef: "save", TargetRef: "audit"},
				"f5":  {ID: "f5", SourceRef: "audit", TargetRef: "merge"},
				"f7":  {ID: "f7", SourceRef: "prep", TargetRef: "merge"},
				"f8":  {ID: "f8", SourceRef: "merge", TargetRef: "send"},
				"f9":  {ID: "f9", SourceRef: "send", TargetRef: "end"},
			},
		},
	}

	if !hasHTTPBoundaryRejectionSwitch(httpPC) {
		t.Fatal("expected hasHTTPBoundaryRejectionSwitch=true on synthetic HTTP 400 boundary switch")
	}
	if hasServerOnlyCrossBranchSwitch(httpPC) {
		t.Fatal("expected hasServerOnlyCrossBranchSwitch=false on HTTP 400 boundary switch")
	}
	if hasHTTPBoundaryRejectionSwitch(fixtureServerSwitchProcessContext()) {
		t.Fatal("expected hasHTTPBoundaryRejectionSwitch=false on store state-commit switch")
	}

	c := extractHTTPBoundarySwitchContract(httpPC)
	if c.HTTPStatus != "400" || c.NumericLimit != "50" || !c.HasUnicodeCharCount || !c.HasTrim || !c.AllowsEmpty {
		t.Fatalf("unexpected HTTP boundary switch contract: %#v", c)
	}

	// Non-HTTP layers are rejected in scope guard; HTTP handler & handler_test pass.
	for _, bad := range []FilePlan{
		{File: "backend/internal/sales/adapter/postgres/store.go", Layer: "adapter", Action: domain.ActionModify, ProposedChanges: []string{"Validate memo length."}},
		{File: "backend/internal/sales/application/service.go", Layer: "application", Action: domain.ActionModify, ProposedChanges: []string{"Validate memo length."}},
		{File: "backend/test/integration/operations_test.go", Layer: "test", Action: domain.ActionModify, ProposedChanges: []string{"Test memo length."}},
		{File: "frontend/features/sales/order-panel.tsx", Layer: "frontend", Action: domain.ActionModify, ProposedChanges: []string{"Validate memo in UI."}},
	} {
		if err := validatePlanScopeWithContext(httpPC, Candidate{File: bad.File}, bad); !errors.Is(err, ErrAgentPlanIncomplete) {
			t.Fatalf("expected non-HTTP layer %q rejection on HTTP boundary switch, got %v", bad.File, err)
		}
	}

	// Universal test cross-file edit guard works even with pc == nil.
	badTestCrossEdit := FilePlan{
		File:            "backend/internal/sales/adapter/http/handler_test.go",
		Layer:           "test",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"In `backend/internal/sales/adapter/postgres/store.go`, modify `CreateSalesOrder` to trim memo."},
	}
	if err := validatePlanScopeWithContext(nil, Candidate{File: badTestCrossEdit.File}, badTestCrossEdit); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected universal test cross-file edit rejection, got %v", err)
	}

	// Go byte len() bug is caught by polish check; utf8.RuneCountInString passes.
	byteLenHandler := FilePlan{
		File:   "backend/internal/sales/adapter/http/handler.go",
		Layer:  "adapter",
		Action: domain.ActionModify,
		Steps:  []string{"Trim input.Memo; if len(strings.TrimSpace(input.Memo)) > 50, return HTTP 400 before calling service; empty memo remains optional."},
	}
	issues := httpBoundarySwitchPolishIssues(httpPC, byteLenHandler)
	if len(issues) == 0 || !strings.Contains(strings.Join(issues, " "), "utf8.RuneCountInString") {
		t.Fatalf("expected Go Unicode byte-len polish issue, got %#v", issues)
	}
	runeHandler := FilePlan{
		File:   "backend/internal/sales/adapter/http/handler.go",
		Layer:  "adapter",
		Action: domain.ActionModify,
		Steps:  []string{"Trim whitespace on input.Memo; allow empty values as optional; if utf8.RuneCountInString(strings.TrimSpace(input.Memo)) > 50, return HTTP 400 (http.StatusBadRequest) before calling the service so no record is persisted."},
	}
	if issues := httpBoundarySwitchPolishIssues(httpPC, runeHandler); len(issues) != 0 {
		t.Fatalf("expected 0 polish issues on utf8.RuneCountInString handler plan, got %#v", issues)
	}

	// Ultra Light seeding prioritizes HTTP handler & handler_test over store/service/integration test.
	e := FocusedEngine{UltraLight: true}
	cands := []Candidate{
		{File: "backend/internal/sales/adapter/postgres/store.go", Layer: "adapter"},
		{File: "backend/internal/sales/application/service.go", Layer: "application"},
		{File: "backend/test/integration/operations_test.go", Layer: "test"},
		{File: "backend/internal/sales/adapter/http/handler.go", Layer: "adapter"},
		{File: "backend/internal/sales/adapter/http/handler_test.go", Layer: "test"},
	}
	initSeeds, reserve := e.seedCandidatesWithContext(httpPC, cands)
	if len(initSeeds) != 2 || initSeeds[0].File != "backend/internal/sales/adapter/http/handler.go" || initSeeds[1].File != "backend/internal/sales/adapter/http/handler_test.go" || len(reserve) != 0 {
		t.Fatalf("expected HTTP handler + handler_test seeds, got init=%#v reserve=%#v", initSeeds, reserve)
	}

	// 2) Verify 7-way real BPMN isolation on disk when poc-patterns are present.
	pocRoot := filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns")
	cases := []struct {
		dir          string
		wantHTTP     bool
		wantServerSw bool
	}{
		{"skip", false, false},
		{"redo-pr-submit", false, false},
		{"redo-gr-create-holdout", false, false},
		{"redo-adjustment-submit", false, false},
		{"switch", false, true},
		{"non-free-choice", false, false},
		{"switch-ap-payment-holdout", true, false},
	}
	for _, tc := range cases {
		bBytes, errB := os.ReadFile(filepath.Join(pocRoot, tc.dir, "before.bpmn"))
		aBytes, errA := os.ReadFile(filepath.Join(pocRoot, tc.dir, "after.bpmn"))
		if errB != nil || errA != nil {
			continue
		}
		bg, err := bpmn.Parse(bBytes, bpmn.Limits{})
		if err != nil {
			t.Fatalf("parse %s before: %v", tc.dir, err)
		}
		ag, err := bpmn.Parse(aBytes, bpmn.Limits{})
		if err != nil {
			t.Fatalf("parse %s after: %v", tc.dir, err)
		}
		pc := &domain.ProcessContext{Before: bg, After: ag}
		if got := hasHTTPBoundaryRejectionSwitch(pc); got != tc.wantHTTP {
			t.Errorf("%s: hasHTTPBoundaryRejectionSwitch=%v, want %v", tc.dir, got, tc.wantHTTP)
		}
		if got := hasServerOnlyCrossBranchSwitch(pc); got != tc.wantServerSw {
			t.Errorf("%s: hasServerOnlyCrossBranchSwitch=%v, want %v", tc.dir, got, tc.wantServerSw)
		}
	}
}

func TestServerSwitchGuardQuotesTheOffendingSentence(t *testing.T) {
	pc := fixtureServerSwitchProcessContext()
	plan := FilePlan{
		File: "backend/internal/orders/adapter/postgres/store.go", Layer: "adapter", Action: domain.ActionModify,
		Summary:         "Check product activity during approve.",
		DesignRationale: "The BPMN requirement introduces a decision that splits the approve flow on whether all order products are active, which the current transition never evaluates. When any inactive product is found the store returns a conflict error and rolls back.",
	}
	err := validateServerSwitchRouting(pc, plan)
	if err == nil {
		t.Fatal("expected the switched-branch abort guard to fire")
	}
	if !strings.Contains(err.Error(), "When any inactive product is found the store returns a conflict error") || strings.Contains(err.Error(), "The BPMN requirement introduces") {
		t.Fatalf("guard must quote the offending sentence, got: %v", err)
	}
}

func TestOffendingSentenceErrorKeepsFieldErrorAcrossSentences(t *testing.T) {
	fieldErr := errors.New("field")
	check := func(s string) error {
		if strings.Contains(s, "alpha") && strings.Contains(s, "beta") {
			return errors.New("sentence: " + s)
		}
		return nil
	}
	if got := offendingSentenceError("alpha here. beta there.", check, fieldErr); got != fieldErr {
		t.Fatalf("cross-sentence violations keep the field error, got %v", got)
	}
	if got := offendingSentenceError("intro. alpha and beta.", check, fieldErr); got == nil || !strings.HasPrefix(got.Error(), "sentence: alpha and beta") {
		t.Fatalf("expected the sentence error, got %v", got)
	}
}

func TestPatternRulesOffDisablesDetectorsAndGuards(t *testing.T) {
	on := fixtureServerSwitchProcessContext()
	if len(ActivePatternDetectors(on)) == 0 {
		t.Fatal("fixture must activate a pattern detector")
	}
	off := *on
	off.DisablePatternRules = true
	if got := ActivePatternDetectors(&off); len(got) != 0 {
		t.Fatalf("detectors must be off, got %v", got)
	}
	plan := FilePlan{File: "backend/internal/orders/adapter/postgres/store.go", Layer: "adapter", Action: domain.ActionModify,
		DesignRationale: "When any inactive product is found the store returns a conflict error and rolls back."}
	if validateRoutingPlanWithContext(on, ChangeInput{}, plan) == nil {
		t.Fatal("guard must fire with pattern rules on")
	}
	if err := validateRoutingPlanWithContext(&off, ChangeInput{}, plan); err != nil {
		t.Fatalf("guard must be off for ablation: %v", err)
	}
	report := domain.Report{AnalysisID: "a", InputFingerprint: "f", ProcessContext: on}
	b := BuildEvidenceBundle(report, Limits{DisablePatternRules: true})
	if !b.ProcessContext.DisablePatternRules || on.DisablePatternRules {
		t.Fatal("ablation marks the bundle copy, never the stored report")
	}
	if BuildEvidenceBundle(report, Limits{}).ContextID == b.ContextID {
		t.Fatal("ablation runs must not share a context binding with normal runs")
	}
	if patternRulesLabel(b.ProcessContext) != "off" {
		t.Fatal("provenance must record pattern_rules=off")
	}
}

func TestServerSwitchPlannerLineStatesTheCommittedBranch(t *testing.T) {
	pocDir := filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns", "switch")
	beforeBytes, errB := os.ReadFile(filepath.Join(pocDir, "before.bpmn"))
	afterBytes, errA := os.ReadFile(filepath.Join(pocDir, "after.bpmn"))
	if errB != nil || errA != nil {
		t.Skip("switch fixture not present")
	}
	beforeG, err := bpmn.Parse(beforeBytes, bpmn.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	afterG, err := bpmn.Parse(afterBytes, bpmn.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	line := serverSwitchPlannerLine(&domain.ProcessContext{Before: beforeG, After: afterG})
	for _, want := range []string{"SWITCH OUTCOME", "'approve'", "status REJECTED", "returns success", "HTTP 409"} {
		if !strings.Contains(line, want) {
			t.Fatalf("line lacks %q: %s", want, line)
		}
	}
	if serverSwitchPlannerLine(nil) != "" || serverSwitchPlannerLine(&domain.ProcessContext{Before: beforeG, After: beforeG}) != "" {
		t.Fatal("no switch must give no line")
	}
}
