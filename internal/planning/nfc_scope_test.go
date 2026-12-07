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

func fixtureCrossRequestNFCProcessContext() *domain.ProcessContext {
	return &domain.ProcessContext{
		Before: &domain.Graph{
			ProcessNames: map[string]string{"Process_submit_order": "Submit Order - Staff"},
			Elements: map[string]*domain.Element{
				"start":  {ID: "start", ProcessID: "Process_submit_order", Type: "startEvent", Name: "Start"},
				"input":  {ID: "input", ProcessID: "Process_submit_order", Type: "userTask", Name: "Submit order"},
				"check":  {ID: "check", ProcessID: "Process_submit_order", Type: "serviceTask", Name: "Lock order and check DRAFT/version"},
				"valid":  {ID: "valid", ProcessID: "Process_submit_order", Type: "exclusiveGateway", Name: "Valid?"},
				"eff0":   {ID: "eff0", ProcessID: "Process_submit_order", Type: "serviceTask", Name: "Set SUBMITTED and increment version"},
				"eff1":   {ID: "eff1", ProcessID: "Process_submit_order", Type: "serviceTask", Name: "Audit and commit"},
				"merge":  {ID: "merge", ProcessID: "Process_submit_order", Type: "exclusiveGateway", Name: ""},
				"result": {ID: "result", ProcessID: "Process_submit_order", Type: "sendTask", Name: "Send response"},
				"end":    {ID: "end", ProcessID: "Process_submit_order", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0": {ID: "f0", SourceRef: "start", TargetRef: "input"},
				"f1": {ID: "f1", SourceRef: "input", TargetRef: "check"},
				"f2": {ID: "f2", SourceRef: "check", TargetRef: "valid"},
				"f3": {ID: "f3", SourceRef: "valid", TargetRef: "eff0", Name: "Yes"},
				"f4": {ID: "f4", SourceRef: "eff0", TargetRef: "eff1"},
				"f5": {ID: "f5", SourceRef: "eff1", TargetRef: "merge"},
				"f6": {ID: "f6", SourceRef: "valid", TargetRef: "merge", Name: "No"},
				"f7": {ID: "f7", SourceRef: "merge", TargetRef: "result"},
				"f8": {ID: "f8", SourceRef: "result", TargetRef: "end"},
			},
		},
		After: &domain.Graph{
			ProcessNames: map[string]string{"Process_submit_order": "Submit Order - Staff"},
			Elements: map[string]*domain.Element{
				"start":        {ID: "start", ProcessID: "Process_submit_order", Type: "startEvent", Name: "Start"},
				"input":        {ID: "input", ProcessID: "Process_submit_order", Type: "userTask", Name: "Submit order"},
				"check":        {ID: "check", ProcessID: "Process_submit_order", Type: "serviceTask", Name: "Lock order and check DRAFT/version"},
				"valid":        {ID: "valid", ProcessID: "Process_submit_order", Type: "exclusiveGateway", Name: "Valid?"},
				"lockRoute":    {ID: "lockRoute", ProcessID: "Process_submit_order", Type: "serviceTask", Name: "Lock approval route", Documentation: "On submit, order total below threshold locks STANDARD; total at or above threshold locks ESCALATED alongside SUBMITTED in one transaction."},
				"eff0":         {ID: "eff0", ProcessID: "Process_submit_order", Type: "serviceTask", Name: "Set SUBMITTED and increment version"},
				"eff1":         {ID: "eff1", ProcessID: "Process_submit_order", Type: "serviceTask", Name: "Audit and commit"},
				"receipt":      {ID: "receipt", ProcessID: "Process_submit_order", Type: "sendTask", Name: "Send submit confirmation"},
				"reqReview":    {ID: "reqReview", ProcessID: "Process_submit_order", Type: "userTask", Name: "Send approve or reject decision"},
				"loadRoute":    {ID: "loadRoute", ProcessID: "Process_submit_order", Type: "serviceTask", Name: "Load locked route and check role", Documentation: "On approve or reject, STANDARD only for Supervisor and ESCALATED only for Super Admin; preserve reason on reject."},
				"routeDec":     {ID: "routeDec", ProcessID: "Process_submit_order", Type: "exclusiveGateway", Name: "Review allowed?"},
				"applyReview":  {ID: "applyReview", ProcessID: "Process_submit_order", Type: "serviceTask", Name: "Apply approve or reject"},
				"rejectReview": {ID: "rejectReview", ProcessID: "Process_submit_order", Type: "serviceTask", Name: "Reject review without mutation"},
				"merge":        {ID: "merge", ProcessID: "Process_submit_order", Type: "exclusiveGateway", Name: ""},
				"result":       {ID: "result", ProcessID: "Process_submit_order", Type: "sendTask", Name: "Send response"},
				"end":          {ID: "end", ProcessID: "Process_submit_order", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0":  {ID: "f0", SourceRef: "start", TargetRef: "input"},
				"f1":  {ID: "f1", SourceRef: "input", TargetRef: "check"},
				"f2":  {ID: "f2", SourceRef: "check", TargetRef: "valid"},
				"f3":  {ID: "f3", SourceRef: "valid", TargetRef: "lockRoute", Name: "Yes"},
				"f3a": {ID: "f3a", SourceRef: "lockRoute", TargetRef: "eff0"},
				"f4":  {ID: "f4", SourceRef: "eff0", TargetRef: "eff1"},
				"f5":  {ID: "f5", SourceRef: "eff1", TargetRef: "receipt"},
				"f5a": {ID: "f5a", SourceRef: "receipt", TargetRef: "reqReview"},
				"f5b": {ID: "f5b", SourceRef: "reqReview", TargetRef: "loadRoute"},
				"f5c": {ID: "f5c", SourceRef: "loadRoute", TargetRef: "routeDec"},
				"f5d": {ID: "f5d", SourceRef: "routeDec", TargetRef: "applyReview", Name: "Yes", Condition: "(route = STANDARD and role Supervisor) or (route = ESCALATED and role Super Admin)"},
				"f5e": {ID: "f5e", SourceRef: "routeDec", TargetRef: "rejectReview", Name: "No"},
				"f5f": {ID: "f5f", SourceRef: "applyReview", TargetRef: "merge"},
				"f5g": {ID: "f5g", SourceRef: "rejectReview", TargetRef: "merge"},
				"f6":  {ID: "f6", SourceRef: "valid", TargetRef: "merge", Name: "No"},
				"f7":  {ID: "f7", SourceRef: "merge", TargetRef: "result"},
				"f8":  {ID: "f8", SourceRef: "result", TargetRef: "end"},
			},
		},
	}
}

func TestCrossRequestNFCGuardrailsAndFourWayIsolation(t *testing.T) {
	nfcPC := fixtureCrossRequestNFCProcessContext()
	if !hasCrossRequestStoredRouteNFC(nfcPC) {
		t.Fatal("expected hasCrossRequestStoredRouteNFC=true on NFC graph")
	}
	if hasInvisibleRedo(nfcPC) {
		t.Fatal("expected hasInvisibleRedo=false on NFC graph")
	}
	if hasInvisibleSwitch(nfcPC) {
		t.Fatal("expected hasInvisibleSwitch=false on NFC graph")
	}
	// Existing Redo & Switch graphs MUST return false on NFC detector.
	if hasCrossRequestStoredRouteNFC(fixtureClientRetryProcessContext()) {
		t.Fatal("expected hasCrossRequestStoredRouteNFC=false on Redo graph")
	}
	if hasCrossRequestStoredRouteNFC(fixtureServerSwitchProcessContext()) {
		t.Fatal("expected hasCrossRequestStoredRouteNFC=false on Switch graph")
	}

	// Verify 4-way isolation on actual POC pattern BPMN files if present on disk.
	pocRoot := filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns")
	cases := []struct {
		dir       string
		wantRetry bool
		wantSw    bool
		wantNFC   bool
	}{
		{dir: "skip", wantRetry: false, wantSw: false, wantNFC: false},
		// The named redo and switch draw their route as a task, so the τ rule
		// book labels nothing there; their τ variants are in the matrix test.
		{dir: "redo-pr-submit", wantRetry: false, wantSw: false, wantNFC: false},
		{dir: "switch", wantRetry: false, wantSw: false, wantNFC: false},
		{dir: "non-free-choice", wantRetry: false, wantSw: false, wantNFC: true},
	}
	for _, tc := range cases {
		beforeBytes, errB := os.ReadFile(filepath.Join(pocRoot, tc.dir, "before.bpmn"))
		afterBytes, errA := os.ReadFile(filepath.Join(pocRoot, tc.dir, "after.bpmn"))
		if errB != nil || errA != nil {
			continue
		}
		beforeG, err := bpmn.Parse(beforeBytes, bpmn.Limits{})
		if err != nil {
			t.Fatalf("parse %s before: %v", tc.dir, err)
		}
		afterG, err := bpmn.Parse(afterBytes, bpmn.Limits{})
		if err != nil {
			t.Fatalf("parse %s after: %v", tc.dir, err)
		}
		pc := &domain.ProcessContext{Before: beforeG, After: afterG}
		if got := hasInvisibleRedo(pc); got != tc.wantRetry {
			t.Errorf("%s: hasInvisibleRedo=%v want %v", tc.dir, got, tc.wantRetry)
		}
		if got := hasInvisibleSwitch(pc); got != tc.wantSw {
			t.Errorf("%s: hasInvisibleSwitch=%v want %v", tc.dir, got, tc.wantSw)
		}
		if got := hasCrossRequestStoredRouteNFC(pc); got != tc.wantNFC {
			t.Errorf("%s: hasCrossRequestStoredRouteNFC=%v want %v", tc.dir, got, tc.wantNFC)
		}
	}

	// Scope guardrails: frontend and /domain/ edits rejected on NFC.
	uiEdit := FilePlan{File: "frontend/features/orders/order-panel.tsx", Layer: "frontend", Action: domain.ActionModify, ProposedChanges: []string{"Hide approve button in UI."}}
	if err := validatePlanScopeWithContext(nfcPC, Candidate{File: uiEdit.File}, uiEdit); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected frontend MODIFY rejection on NFC, got %v", err)
	}
	domainEdit := FilePlan{File: "backend/internal/orders/domain/order.go", Layer: "domain", Action: domain.ActionModify, ProposedChanges: []string{"Add route constant."}}
	if err := validatePlanScopeWithContext(nfcPC, Candidate{File: domainEdit.File}, domainEdit); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected /domain/ MODIFY rejection on NFC, got %v", err)
	}
	httpEdit := FilePlan{File: "backend/internal/orders/adapter/http/handler.go", Layer: "adapter", Action: domain.ActionModify, ProposedChanges: []string{"Route unknown role."}}
	if err := validatePlanScopeWithContext(nfcPC, Candidate{File: httpEdit.File}, httpEdit); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected /http/ MODIFY rejection on NFC, got %v", err)
	}
	sharedAuthEdit := FilePlan{File: "backend/internal/platform/authorization/super_admin.go", Layer: "platform", Action: domain.ActionModify, ProposedChanges: []string{"Add route parameter to CanSelfReview."}}
	if err := validatePlanScopeWithContext(nfcPC, Candidate{File: sharedAuthEdit.File}, sharedAuthEdit); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected shared /platform/authorization/ MODIFY rejection on NFC, got %v", err)
	}

	// Hard routing contradictions caught immediately.
	badBoundary := FilePlan{
		File:            "backend/internal/orders/adapter/postgres/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"If total <= threshold assign STANDARD; if total > threshold assign ESCALATED."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, badBoundary); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected boundary reversal rejection, got %v", err)
	}
	badLegacyFallback := FilePlan{
		File:            "backend/internal/orders/adapter/postgres/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"If a legacy record has a missing approval route, it defaults to STANDARD."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, badLegacyFallback); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected legacy route fallback rejection, got %v", err)
	}
	badSkipReject := FilePlan{
		File:            "backend/internal/orders/adapter/postgres/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"Check locked route only on 'approve' not 'reject'."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, badSkipReject); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected skip-reject rejection, got %v", err)
	}
	badSubmitRole := FilePlan{
		File:             "backend/internal/orders/adapter/postgres/store.go",
		Layer:            "adapter",
		Action:           domain.ActionModify,
		DesignRationale:  "Validate the stored route against the actor's role before allowing submission.",
		AcceptanceChecks: []string{"When an order with route STANDARD is submitted by a Supervisor, status becomes SUBMITTED."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, badSubmitRole); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected reviewer-role-at-submit rejection, got %v", err)
	}
	badValidNoMutate := FilePlan{
		File:             "backend/internal/orders/adapter/postgres/store.go",
		Layer:            "adapter",
		Action:           domain.ActionModify,
		AcceptanceChecks: []string{"When a Supervisor attempts to approve/reject an order with route STANDARD, the operation succeeds without changing status/version."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, badValidNoMutate); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected valid-review-without-mutation rejection, got %v", err)
	}
	badSameIDResubmit := FilePlan{
		File:            "backend/test/integration/operations_test.go",
		Layer:           "test",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"Ensure subsequent submissions of the same order ID retain the original route."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, badSameIDResubmit); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected same-ID-resubmit rejection, got %v", err)
	}
	badFalseCurrentSubmit := FilePlan{
		File:            "backend/internal/orders/adapter/postgres/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		CurrentBehavior: "TransitionOrder currently validates that the actor role matches the stored route before allowing transition to SUBMITTED.",
		ProposedChanges: []string{"Remove the conditional logic that validates the actor's role against the stored route before setting status to SUBMITTED."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, badFalseCurrentSubmit); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected false-existing-role-at-submit rejection, got %v", err)
	}
	badValidRejectNoMutate := FilePlan{
		File:             "backend/test/integration/operations_test.go",
		Layer:            "test",
		Action:           domain.ActionModify,
		AcceptanceChecks: []string{"Verify that a valid 'reject' action by the matching role preserves the reviewer's provided rejection reason without changing status or version."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, badValidRejectNoMutate); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected valid-reject-without-mutation rejection, got %v", err)
	}
	badStaffOnlySubmit := FilePlan{
		File:             "backend/internal/orders/adapter/postgres/store.go",
		Layer:            "adapter",
		Action:           domain.ActionModify,
		Summary:          "Enforce Staff-only submission and route computation before persisting SUBMITTED status.",
		ProposedChanges:  []string{"Add a guard for the 'submit' action to verify the actor has Staff privileges; return an error if not."},
		AcceptanceChecks: []string{"Submit DRAFT order by non-Staff actor: returns ErrConflict, status remains DRAFT."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, badStaffOnlySubmit); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected single-role submit restriction rejection, got %v", err)
	}
	badSubmitStoredRoute := FilePlan{
		File:           "backend/internal/orders/adapter/postgres/store.go",
		Layer:          "adapter",
		Action:         domain.ActionModify,
		TargetBehavior: "The system must validate the actor's role against the stored approval route (STANDARD or ESCALATED) before transitioning a Purchase Request to SUBMITTED.",
		AcceptanceChecks: []string{
			"Submit a PR with a valid STANDARD route and Supervisor role: status becomes SUBMITTED, version increments.",
			"Submit a PR with an invalid or missing route: transition fails, status remains DRAFT.",
		},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, badSubmitStoredRoute); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected pre-existing stored-route check at submit rejection, got %v", err)
	}
	if issues := crossRequestNFCPolishIssues(nfcPC, badSubmitStoredRoute, nil); len(issues) == 0 {
		t.Fatal("expected polish issue for pre-existing stored-route check before transitioning to SUBMITTED")
	}
	badReviewSetsSubmitted := FilePlan{
		File:           "backend/internal/orders/adapter/postgres/store.go",
		Layer:          "adapter",
		Action:         domain.ActionModify,
		TargetBehavior: "The system must validate the user's role against the locked route, update the status to SUBMITTED, and commit audit upon a valid approve/reject request.",
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, badReviewSetsSubmitted); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected approve/reject-to-SUBMITTED rejection, got %v", err)
	}
	badSubmitBranchRoleCheck := FilePlan{
		File:            "backend/internal/orders/adapter/postgres/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"Modify the 'submit' branch to calculate the route and validate that the actor's role matches the calculated route."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, badSubmitBranchRoleCheck); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected submit-branch role validation rejection, got %v", err)
	}
	if got := soleASTScopeOwner([]EvidenceItem{{Type: "AST_SOURCE_SCOPE", Excerpt: "Go AST owners of inspected source spans: Store.TransitionRequest lines 130-199. Not a dependency proof."}}); got != "Store.TransitionRequest" {
		t.Fatalf("expected sole AST owner Store.TransitionRequest, got %q", got)
	}
	if got := soleASTScopeOwner([]EvidenceItem{{Type: "AST_SOURCE_SCOPE", Excerpt: "Go AST owners of inspected source spans: Store.Apply lines 3-8; Store.Undo lines 9-9. Not a dependency proof."}}); got != "" {
		t.Fatalf("expected empty sole AST owner for multi-function scope, got %q", got)
	}
	// Regression: negative test describing approve/reject failing on missing route MUST NOT false-positive on validReviewNoMutateRe.
	validFailTest := FilePlan{
		File:            "backend/test/integration/operations_test.go",
		Layer:           "test",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"Add TestRejectMissingRoute which attempts to approve/reject a record with a NULL or missing route and asserts the operation fails without changing status or version."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, validFailTest); err != nil {
		t.Fatalf("expected missing-route failure test to pass hard routing without false positive, got %v", err)
	}
	// Verify Markdown merges VERIFY + MODIFY proposals on the same file into (MODIFY), matching JSON.
	mergedMD := string(Markdown(ChangePlan{
		Status: StatusNeedsReview,
		Plans: []FilePlan{
			{ChangeType: domain.ModifySequenceFlow, ElementID: "f1", File: "backend/store.go", Action: domain.ActionVerify, Summary: "First check."},
			{ChangeType: domain.AddTask, ElementID: "t1", File: "backend/store.go", Action: domain.ActionModify, Summary: "Update store."},
		},
	}))
	if !strings.Contains(mergedMD, "### 1. `backend/store.go` (MODIFY)") {
		t.Fatalf("expected Markdown heading to merge VERIFY+MODIFY into (MODIFY), got:\n%s", mergedMD)
	}

	// Polish checks catch missing migration, boundary, immutability, role mapping, missing route guard, and direct HTTP assertions.
	headContracts := []ProposalContract{{File: "backend/migrations/000012_sales_invoice_review.up.sql", Action: domain.ActionNoAction}}
	incompleteStore := FilePlan{
		File:            "backend/internal/orders/adapter/postgres/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"Store the route on submit and check it on approve."},
	}
	if issues := crossRequestNFCPolishIssues(nfcPC, incompleteStore, headContracts); len(issues) < 5 {
		t.Fatalf("expected >=5 polish issues on incomplete NFC store plan, got %d: %#v", len(issues), issues)
	}

	goodStore := FilePlan{
		File:   "backend/internal/orders/adapter/postgres/store.go",
		Layer:  "adapter",
		Action: domain.ActionModify,
		ProposedChanges: []string{
			"Add a new forward SQL migration 000013_order_approval_route.up.sql (and paired .down.sql rollback script dropping the column) adding a nullable approval_route column with CHECK(approval_route IN ('STANDARD','ESCALATED')) without editing historical migrations.",
			"Add a configurable threshold field on Store (loaded from app configuration / env var with a default and test override) and read it inside the 'submit' FOR UPDATE transaction to compute line-item total via SUM(quantity * estimated_price): < threshold locks STANDARD, >= threshold (including exact threshold) locks ESCALATED, persisted atomically with status='SUBMITTED' and version+1.",
			"Changing the configured threshold later applies only to new submissions and never alters already-SUBMITTED records.",
			"In BOTH 'approve' and 'reject' branches, look up the actor's role from the users table by actor ID and read the locked approval_route: allow STANDARD only for SUPERVISOR and ESCALATED only for SUPER_ADMIN; reject wrong roles or any missing/NULL/invalid legacy route without mutating status or version while preserving SUBMITTED, version, rejection reason, and maker-checker checks.",
		},
		AcceptanceChecks: []string{
			"Submit below threshold locks STANDARD; submit at or above threshold (>=) locks ESCALATED atomically with SUBMITTED and version+1.",
			"Threshold change after submit leaves existing SUBMITTED route unchanged while new records use the new threshold; BOTH approve and reject enforce SUPERVISOR on STANDARD and SUPER_ADMIN on ESCALATED, rejecting wrong roles or missing/NULL/invalid route without mutation.",
		},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, goodStore); err != nil {
		t.Fatalf("expected good NFC store plan to pass hard routing, got %v", err)
	}
	if issues := crossRequestNFCPolishIssues(nfcPC, goodStore, headContracts); len(issues) != 0 {
		t.Fatalf("expected 0 polish issues on goodStore, got %d: %#v", len(issues), issues)
	}

	// Same-ID resubmit wording must be flagged by polish.
	sameIDStore := goodStore
	sameIDStore.AcceptanceChecks = append([]string{}, goodStore.AcceptanceChecks...)
	sameIDStore.AcceptanceChecks = append(sameIDStore.AcceptanceChecks, "Verify that subsequent submissions of the same request ID use the new threshold.")
	if issues := crossRequestNFCPolishIssues(nfcPC, sameIDStore, headContracts); len(issues) == 0 {
		t.Fatal("expected polish issue for claiming subsequent submissions of the same request ID")
	}

	goodTest := FilePlan{
		File:   "backend/test/integration/operations_test.go",
		Layer:  "test",
		Action: domain.ActionModify,
		ProposedChanges: []string{
			"Add integration tests verifying submit below threshold locks STANDARD and submit at exact threshold (>=) locks ESCALATED.",
			"Verify that changing the configured threshold after submit does not change an already-SUBMITTED record's locked route while a new record uses the updated threshold.",
			"Verify on BOTH 'approve' and 'reject' that STANDARD allows only SUPERVISOR, ESCALATED allows only SUPER_ADMIN, valid manual reject preserves the reviewer's provided rejection reason, wrong roles fail with non-nil error without mutating status/version, and a legacy record with a missing/NULL/invalid route is rejected without mutation.",
		},
		AcceptanceChecks: []string{
			"Direct store Transition calls return err == nil on valid role/route and non-nil error with unchanged DB status, version, and no new audit entry on mismatched role, stale version, wrong status, or missing/invalid route.",
		},
	}
	if issues := crossRequestNFCPolishIssues(nfcPC, goodTest, headContracts); len(issues) != 0 {
		t.Fatalf("expected 0 polish issues on goodTest, got %d: %#v", len(issues), issues)
	}

	leakTest := goodTest
	leakTest.ProposedChanges = append([]string{"Implement a new function LoadRoute in the orders service layer and modify the TransitionOrder function to call it."}, goodTest.ProposedChanges...)
	if issues := crossRequestNFCPolishIssues(nfcPC, leakTest, headContracts); len(issues) == 0 {
		t.Fatal("expected polish issue for backend implementation instructions inside test file")
	}

	directHTTPTest := goodTest
	directHTTPTest.AcceptanceChecks = []string{"Calling TransitionOrder with wrong role returns HTTP 403 without mutation."}
	if issues := crossRequestNFCPolishIssues(nfcPC, directHTTPTest, headContracts); len(issues) == 0 {
		t.Fatal("expected polish issue for asserting HTTP 403 on direct store TransitionOrder call")
	}
}

func TestCrossRequestNFCDynamicCrossDomainAndRealBPMN(t *testing.T) {
	// 1) Synthetic Sales Order NFC with REGULER/VIP, Manager/Director, confirm, accept/decline, PENDING_REVIEW.
	salesPC := &domain.ProcessContext{
		Before: &domain.Graph{
			ProcessNames: map[string]string{"Process_confirm_sales": "Confirm Sales Quote"},
			Elements: map[string]*domain.Element{
				"start":  {ID: "start", ProcessID: "Process_confirm_sales", Type: "startEvent", Name: "Start"},
				"input":  {ID: "input", ProcessID: "Process_confirm_sales", Type: "userTask", Name: "Confirm sales quote"},
				"check":  {ID: "check", ProcessID: "Process_confirm_sales", Type: "serviceTask", Name: "Lock quote; status OPEN and version match"},
				"valid":  {ID: "valid", ProcessID: "Process_confirm_sales", Type: "exclusiveGateway", Name: "Valid?"},
				"eff0":   {ID: "eff0", ProcessID: "Process_confirm_sales", Type: "serviceTask", Name: "Set PENDING_REVIEW and increment version"},
				"merge":  {ID: "merge", ProcessID: "Process_confirm_sales", Type: "exclusiveGateway", Name: ""},
				"result": {ID: "result", ProcessID: "Process_confirm_sales", Type: "sendTask", Name: "Send response"},
				"end":    {ID: "end", ProcessID: "Process_confirm_sales", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0": {ID: "f0", SourceRef: "start", TargetRef: "input"},
				"f1": {ID: "f1", SourceRef: "input", TargetRef: "check"},
				"f2": {ID: "f2", SourceRef: "check", TargetRef: "valid"},
				"f3": {ID: "f3", SourceRef: "valid", TargetRef: "eff0", Name: "Yes"},
				"f4": {ID: "f4", SourceRef: "eff0", TargetRef: "merge"},
				"f5": {ID: "f5", SourceRef: "valid", TargetRef: "merge", Name: "No"},
				"f6": {ID: "f6", SourceRef: "merge", TargetRef: "result"},
				"f7": {ID: "f7", SourceRef: "result", TargetRef: "end"},
			},
		},
		After: &domain.Graph{
			ProcessNames: map[string]string{"Process_confirm_sales": "Confirm Sales Quote"},
			Elements: map[string]*domain.Element{
				"start":       {ID: "start", ProcessID: "Process_confirm_sales", Type: "startEvent", Name: "Start"},
				"input":       {ID: "input", ProcessID: "Process_confirm_sales", Type: "userTask", Name: "Confirm sales quote"},
				"check":       {ID: "check", ProcessID: "Process_confirm_sales", Type: "serviceTask", Name: "Lock quote; status OPEN and version match"},
				"valid":       {ID: "valid", ProcessID: "Process_confirm_sales", Type: "exclusiveGateway", Name: "Valid?"},
				"lockTier":    {ID: "lockTier", ProcessID: "Process_confirm_sales", Type: "serviceTask", Name: "Lock discount tier", Documentation: "On confirm, total below configured limit locks REGULER; total at or above limit locks VIP with PENDING_REVIEW in one transaction."},
				"eff0":        {ID: "eff0", ProcessID: "Process_confirm_sales", Type: "serviceTask", Name: "Set PENDING_REVIEW and increment version"},
				"receipt":     {ID: "receipt", ProcessID: "Process_confirm_sales", Type: "sendTask", Name: "Send confirmation receipt"},
				"reqDecision": {ID: "reqDecision", ProcessID: "Process_confirm_sales", Type: "userTask", Name: "Send accept or decline decision"},
				"loadTier":    {ID: "loadTier", ProcessID: "Process_confirm_sales", Type: "serviceTask", Name: "Verify locked tier", Documentation: "On accept or decline, REGULER only for Manager and VIP only for Director."},
				"tierDec":     {ID: "tierDec", ProcessID: "Process_confirm_sales", Type: "exclusiveGateway", Name: "Allowed?"},
				"applyDec":    {ID: "applyDec", ProcessID: "Process_confirm_sales", Type: "serviceTask", Name: "Apply accept or decline"},
				"rejectDec":   {ID: "rejectDec", ProcessID: "Process_confirm_sales", Type: "serviceTask", Name: "Reject request without mutation"},
				"merge":       {ID: "merge", ProcessID: "Process_confirm_sales", Type: "exclusiveGateway", Name: ""},
				"result":      {ID: "result", ProcessID: "Process_confirm_sales", Type: "sendTask", Name: "Send response"},
				"end":         {ID: "end", ProcessID: "Process_confirm_sales", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0":  {ID: "f0", SourceRef: "start", TargetRef: "input"},
				"f1":  {ID: "f1", SourceRef: "input", TargetRef: "check"},
				"f2":  {ID: "f2", SourceRef: "check", TargetRef: "valid"},
				"f3":  {ID: "f3", SourceRef: "valid", TargetRef: "lockTier", Name: "Yes"},
				"f3a": {ID: "f3a", SourceRef: "lockTier", TargetRef: "eff0"},
				"f4":  {ID: "f4", SourceRef: "eff0", TargetRef: "receipt"},
				"f4a": {ID: "f4a", SourceRef: "receipt", TargetRef: "reqDecision"},
				"f4b": {ID: "f4b", SourceRef: "reqDecision", TargetRef: "loadTier"},
				"f4c": {ID: "f4c", SourceRef: "loadTier", TargetRef: "tierDec"},
				"f4d": {ID: "f4d", SourceRef: "tierDec", TargetRef: "applyDec", Name: "Yes", Condition: "(route = REGULER and role Manager) or (route = VIP and role Director)"},
				"f4e": {ID: "f4e", SourceRef: "tierDec", TargetRef: "rejectDec", Name: "No"},
				"f4f": {ID: "f4f", SourceRef: "applyDec", TargetRef: "merge"},
				"f4g": {ID: "f4g", SourceRef: "rejectDec", TargetRef: "merge"},
				"f5":  {ID: "f5", SourceRef: "valid", TargetRef: "merge", Name: "No"},
				"f6":  {ID: "f6", SourceRef: "merge", TargetRef: "result"},
				"f7":  {ID: "f7", SourceRef: "result", TargetRef: "end"},
			},
		},
	}

	c := extractNFCContract(salesPC)
	if c.PreStatus != "OPEN" || c.LockStatus != "PENDING_REVIEW" || c.SubmitAction != "confirm" || c.LowRoute != "REGULER" || c.HighRoute != "VIP" || !c.HasThreshold || len(c.RolePairs) != 2 {
		t.Fatalf("unexpected extracted cross-domain NFC contract: %#v", c)
	}

	badSalesBoundary := FilePlan{
		File:            "backend/internal/sales/adapter/postgres/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"If total <= limit assign REGULER; if total > limit assign VIP."},
	}
	err := validateRoutingPlanWithContext(salesPC, ChangeInput{}, badSalesBoundary)
	if !errors.Is(err, ErrAgentPlanIncomplete) || !strings.Contains(err.Error(), "REGULER") || !strings.Contains(err.Error(), "VIP") || strings.Contains(err.Error(), "STANDARD") {
		t.Fatalf("expected dynamic REGULER/VIP boundary rejection without STANDARD leak, got %v", err)
	}
	badSalesSingleRole := FilePlan{
		File:            "backend/internal/sales/adapter/postgres/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		Summary:         "Enforce Clerk-only confirmation and route computation.",
		ProposedChanges: []string{"Validate that the confirming actor is a Clerk member before locking the route."},
	}
	if err := validateRoutingPlanWithContext(salesPC, ChangeInput{}, badSalesSingleRole); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected dynamic single-role confirm restriction rejection, got %v", err)
	}

	goodSalesStore := FilePlan{
		File:   "backend/internal/sales/adapter/postgres/store.go",
		Layer:  "adapter",
		Action: domain.ActionModify,
		ProposedChanges: []string{
			"Add forward migration 000014_quote_tier.up.sql and paired .down.sql rollback script adding a nullable route column with CHECK(route IN ('REGULER','VIP')).",
			"Read configurable limit from Store config field (with a clear default value and test override) during 'confirm' and compute line-item total via SUM(quantity * unit_price): < limit locks REGULER and >= limit (at or above limit) locks VIP alongside PENDING_REVIEW + version+1.",
			"Changing the configured limit later applies only to new confirmations and never alters already-PENDING_REVIEW records.",
			"On BOTH 'accept' and 'decline', look up the actor's role from the users table and enforce REGULER only for MANAGER and VIP only for DIRECTOR; reject pre-existing legacy rows with missing/NULL/invalid route without mutating status or version.",
		},
	}
	if issues := crossRequestNFCPolishIssues(salesPC, goodSalesStore, nil); len(issues) != 0 {
		t.Fatalf("expected 0 polish issues on cross-domain goodSalesStore, got %#v", issues)
	}
	revInstr := crossRequestNFCReviewerInstructionFor(salesPC)
	if !strings.Contains(revInstr, "REGULER") || !strings.Contains(revInstr, "VIP") || !strings.Contains(revInstr, "MANAGER") || strings.Contains(revInstr, "STANDARD") || strings.Contains(revInstr, "SUPERVISOR") {
		t.Fatalf("expected dynamic reviewer instruction without Simple-ERP literals, got %q", revInstr)
	}

	// 2) Verify dynamic extraction on real Simple-ERP NFC L3 BPMN XML when present on disk.
	pocDir := filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns", "non-free-choice")
	beforeBytes, errB := os.ReadFile(filepath.Join(pocDir, "before.bpmn"))
	afterBytes, errA := os.ReadFile(filepath.Join(pocDir, "after.bpmn"))
	if errB == nil && errA == nil {
		beforeG, err := bpmn.Parse(beforeBytes, bpmn.Limits{})
		if err != nil {
			t.Fatalf("parse NFC before: %v", err)
		}
		afterG, err := bpmn.Parse(afterBytes, bpmn.Limits{})
		if err != nil {
			t.Fatalf("parse NFC after: %v", err)
		}
		realC := extractNFCContract(&domain.ProcessContext{Before: beforeG, After: afterG})
		if realC.PreStatus != "DRAFT" || realC.LockStatus != "SUBMITTED" || realC.SubmitAction != "submit" || realC.LowRoute != "STANDARD" || realC.HighRoute != "ESCALATED" || !realC.HasThreshold || len(realC.ReviewActions) != 2 || len(realC.RolePairs) != 2 {
			t.Fatalf("real NFC L3 contract mismatch: %#v", realC)
		}
	}
}
