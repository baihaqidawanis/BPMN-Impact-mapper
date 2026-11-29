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

func fixtureClientRetryProcessContext() *domain.ProcessContext {
	return &domain.ProcessContext{
		Before: &domain.Graph{
			ProcessNames: map[string]string{"P1": "Submit Document - Staff"},
			Elements: map[string]*domain.Element{
				"start":  {ID: "start", ProcessID: "P1", Type: "startEvent", Name: "Start"},
				"submit": {ID: "submit", ProcessID: "P1", Type: "userTask", Name: "Submit document for review"},
				"check":  {ID: "check", ProcessID: "P1", Type: "serviceTask", Name: "Lock record; DRAFT and version match"},
				"gw":     {ID: "gw", ProcessID: "P1", Type: "exclusiveGateway", Name: "Valid?"},
				"ok":     {ID: "ok", ProcessID: "P1", Type: "serviceTask", Name: "Set SUBMITTED; increment version"},
				"fail":   {ID: "fail", ProcessID: "P1", Type: "task", Name: "Prepare error response"},
				"end":    {ID: "end", ProcessID: "P1", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0": {ID: "f0", SourceRef: "start", TargetRef: "submit"},
				"f1": {ID: "f1", SourceRef: "submit", TargetRef: "check"},
				"f2": {ID: "f2", SourceRef: "check", TargetRef: "gw"},
				"f3": {ID: "f3", SourceRef: "gw", TargetRef: "ok", Condition: "DRAFT and version match"},
				"f4": {ID: "f4", SourceRef: "gw", TargetRef: "fail", Condition: "conflict"},
				"f5": {ID: "f5", SourceRef: "ok", TargetRef: "end"},
				"f6": {ID: "f6", SourceRef: "fail", TargetRef: "end"},
			},
		},
		After: &domain.Graph{
			ProcessNames: map[string]string{"P1": "Submit Document - Staff"},
			Elements: map[string]*domain.Element{
				"start":   {ID: "start", ProcessID: "P1", Type: "startEvent", Name: "Start"},
				"submit":  {ID: "submit", ProcessID: "P1", Type: "userTask", Name: "Submit document for review"},
				"check":   {ID: "check", ProcessID: "P1", Type: "serviceTask", Name: "Lock record; DRAFT and version match"},
				"gw":      {ID: "gw", ProcessID: "P1", Type: "exclusiveGateway", Name: "Valid?"},
				"ok":      {ID: "ok", ProcessID: "P1", Type: "serviceTask", Name: "Set SUBMITTED; increment version"},
				"fail":    {ID: "fail", ProcessID: "P1", Type: "task", Name: "Prepare error response"},
				"refresh": {ID: "refresh", ProcessID: "P1", Type: "userTask", Name: "Reload and review draft", Documentation: "On stale version conflict while DRAFT, reload record without state change and manually confirm resubmit in a separate request."},
				"end":     {ID: "end", ProcessID: "P1", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0":     {ID: "f0", SourceRef: "start", TargetRef: "submit"},
				"f1":     {ID: "f1", SourceRef: "submit", TargetRef: "check"},
				"f2":     {ID: "f2", SourceRef: "check", TargetRef: "gw"},
				"f3":     {ID: "f3", SourceRef: "gw", TargetRef: "ok", Condition: "DRAFT and version match"},
				"f4":     {ID: "f4", SourceRef: "gw", TargetRef: "fail", Condition: "non-DRAFT"},
				"f5":     {ID: "f5", SourceRef: "ok", TargetRef: "end"},
				"f6":     {ID: "f6", SourceRef: "fail", TargetRef: "end"},
				"fretry": {ID: "fretry", SourceRef: "gw", TargetRef: "refresh", Condition: "stale version and still DRAFT"},
				"fback":  {ID: "fback", SourceRef: "refresh", TargetRef: "submit", Name: "Draft ready to resubmit"},
			},
		},
	}
}

func TestClientRetryLoopGuardrailsIsolateSkipAndEnforceClientRecovery(t *testing.T) {
	redoPC := fixtureClientRetryProcessContext()
	if !hasClientOnlyRetryLoop(redoPC) {
		t.Fatal("expected hasClientOnlyRetryLoop=true on added userTask retry cycle")
	}

	// Acyclic Skip-style graph adding a serviceTask MUST return false (0% impact on Skip).
	skipLikePC := fixtureClientRetryProcessContext()
	delete(skipLikePC.After.Elements, "refresh")
	delete(skipLikePC.After.Flows, "fretry")
	delete(skipLikePC.After.Flows, "fback")
	skipLikePC.After.Elements["bypass"] = &domain.Element{ID: "bypass", ProcessID: "P1", Type: "serviceTask", Name: "Close without posting"}
	if hasClientOnlyRetryLoop(skipLikePC) {
		t.Fatal("expected hasClientOnlyRetryLoop=false on acyclic serviceTask graph")
	}

	// Backend .go MODIFY is rejected in client-only retry loop, while NO_ACTION passes.
	backendEdit := FilePlan{File: "backend/store/repo.go", Layer: "adapter", Action: domain.ActionModify, ProposedChanges: []string{"Add stale version error."}}
	if err := validatePlanScopeWithContext(redoPC, Candidate{File: backendEdit.File}, backendEdit); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected backend MODIFY rejection, got %v", err)
	}
	backendNoop := FilePlan{File: "backend/store/repo.go", Layer: "adapter", Action: domain.ActionNoAction}
	if err := validatePlanScopeWithContext(redoPC, Candidate{File: backendNoop.File}, backendNoop); err != nil {
		t.Fatalf("expected backend NO_ACTION to pass, got %v", err)
	}

	// Unrelated creation-only smoke spec is rejected.
	smokeSpec := FilePlan{File: "frontend/e2e/dashboard.spec.ts", Layer: "frontend", Action: domain.ActionModify, ProposedChanges: []string{"Add test."}}
	smokeCand := Candidate{File: smokeSpec.File, Evidence: []EvidenceItem{{Excerpt: "Document draft berhasil dibuat."}}}
	if err := validatePlanScopeWithContext(redoPC, smokeCand, smokeSpec); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected creation-only dashboard smoke spec rejection, got %v", err)
	}

	// Frontend component checks: reject auto-resubmit, false no-version-check claim, and missing newer-version/403 rules.
	autoRetry := FilePlan{
		File:             "frontend/features/docs/document-panel.tsx",
		Layer:            "frontend",
		Action:           domain.ActionModify,
		ProposedChanges:  []string{"On HTTP 409, reload the same document.id and automatically resubmit with newer version > submitted version; ignore 403."},
		AcceptanceChecks: []string{"409 reloads same id; 403 never retries."},
	}
	if err := validateRoutingPlanWithContext(redoPC, ChangeInput{}, autoRetry); !errors.Is(err, ErrAgentPlanIncomplete) || !strings.Contains(err.Error(), "automatic") {
		t.Fatalf("expected auto-resubmit rejection, got %v", err)
	}

	missingNewerAnd403 := FilePlan{
		File:             "frontend/features/docs/document-panel.tsx",
		Layer:            "frontend",
		Action:           domain.ActionModify,
		ProposedChanges:  []string{"On HTTP 409, reload the list and show Submit if status is DRAFT."},
		AcceptanceChecks: []string{"Manual submit required; do not automatically retry."},
	}
	// Batch planning must NOT drop the owning UI file on completeness items; polish flags them instead.
	if err := validateRoutingPlanWithContext(redoPC, ChangeInput{}, missingNewerAnd403); err != nil {
		t.Fatalf("expected batch routing check to keep UI plan alive for polish, got %v", err)
	}
	if issues := clientRetryLoopPolishIssues(redoPC, missingNewerAnd403); len(issues) != 5 {
		t.Fatalf("expected 5 polish completeness issues, got %d: %#v", len(issues), issues)
	}

	completeUI := FilePlan{
		File:            "frontend/features/docs/document-panel.tsx",
		Layer:           "frontend",
		Action:          domain.ActionModify,
		Summary:         "Handle HTTP 409 submit conflicts by reloading the same document and enabling manual resubmit only when still DRAFT with a newer version.",
		CurrentBehavior: "Panel submits document.id and version, showing a generic error notice on failure while backend returns HTTP 409 on stale version or non-DRAFT status.",
		ProposedChanges: []string{
			"In `frontend/features/docs/document-panel.tsx`, scope the HTTP 409 conflict handler strictly to `name === \"submit\"` (leaving non-submit actions unchanged) and reload via GET `/documents` to locate the same `document.id`.",
			"Enable manual resubmit with the refreshed version only when the reloaded record exists, remains in DRAFT status, and has a newer version (`refreshed.version > document.version`); stop recovery and report the conflict if the reload fails, the record is missing, status left DRAFT, or version is unchanged.",
			"Never reload for retry or offer retry on HTTP 403 Forbidden.",
		},
		AcceptanceChecks: []string{
			"Normal first valid submit transitions directly to SUBMITTED unchanged.",
			"On HTTP 409 where reloaded `document.id` is still DRAFT with a newer version, display refreshed data and verify clicking manual Submit sends a second POST with the same record ID and the refreshed version (no automatic retry on first or second conflict).",
			"If reload fails, record is missing, left DRAFT, or still has the submitted version, stop recovery and show conflict notice; HTTP 403 never offers retry.",
		},
	}
	if err := validateRoutingPlanWithContext(redoPC, ChangeInput{}, completeUI); err != nil {
		t.Fatalf("expected complete client retry UI plan to pass, got %v", err)
	}
	if issues := clientRetryLoopPolishIssues(redoPC, completeUI); len(issues) != 0 {
		t.Fatalf("expected 0 polish issues on complete client retry UI plan, got %d: %#v", len(issues), issues)
	}
	inventedGetUI := completeUI
	inventedGetUI.ProposedChanges = append([]string(nil), completeUI.ProposedChanges...)
	inventedGetUI.ProposedChanges[0] = "In `frontend/features/docs/document-panel.tsx`, scope HTTP 409 strictly to `name === \"submit\"` and fetch `GET /documents/{document.id}`."
	if issues := clientRetryLoopPolishIssues(redoPC, inventedGetUI); len(issues) == 0 || !strings.Contains(issues[0], "do NOT invent") {
		t.Fatalf("expected invented GET-by-ID path to be flagged by polish, got %#v", issues)
	}
}

func TestClientRetryDynamicCrossDomainAndRealBPMN(t *testing.T) {
	// 1) Synthetic Document Publish Redo: OPEN -> PUBLISHED, action "publish".
	publishPC := &domain.ProcessContext{
		Before: &domain.Graph{
			ProcessNames: map[string]string{"P_pub": "Publish Article - Editor"},
			Elements: map[string]*domain.Element{
				"start":   {ID: "start", ProcessID: "P_pub", Type: "startEvent", Name: "Start"},
				"publish": {ID: "publish", ProcessID: "P_pub", Type: "userTask", Name: "Publish article"},
				"check":   {ID: "check", ProcessID: "P_pub", Type: "serviceTask", Name: "Lock article; OPEN and version match"},
				"gw":      {ID: "gw", ProcessID: "P_pub", Type: "exclusiveGateway", Name: "Valid?"},
				"ok":      {ID: "ok", ProcessID: "P_pub", Type: "serviceTask", Name: "Set PUBLISHED; increment version"},
				"fail":    {ID: "fail", ProcessID: "P_pub", Type: "task", Name: "Return conflict"},
				"end":     {ID: "end", ProcessID: "P_pub", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0": {ID: "f0", SourceRef: "start", TargetRef: "publish"},
				"f1": {ID: "f1", SourceRef: "publish", TargetRef: "check"},
				"f2": {ID: "f2", SourceRef: "check", TargetRef: "gw"},
				"f3": {ID: "f3", SourceRef: "gw", TargetRef: "ok"},
				"f4": {ID: "f4", SourceRef: "gw", TargetRef: "fail"},
				"f5": {ID: "f5", SourceRef: "ok", TargetRef: "end"},
				"f6": {ID: "f6", SourceRef: "fail", TargetRef: "end"},
			},
		},
		After: &domain.Graph{
			ProcessNames: map[string]string{"P_pub": "Publish Article - Editor"},
			Elements: map[string]*domain.Element{
				"start":   {ID: "start", ProcessID: "P_pub", Type: "startEvent", Name: "Start"},
				"publish": {ID: "publish", ProcessID: "P_pub", Type: "userTask", Name: "Publish article"},
				"check":   {ID: "check", ProcessID: "P_pub", Type: "serviceTask", Name: "Lock article; OPEN and version match"},
				"gw":      {ID: "gw", ProcessID: "P_pub", Type: "exclusiveGateway", Name: "Valid?"},
				"ok":      {ID: "ok", ProcessID: "P_pub", Type: "serviceTask", Name: "Set PUBLISHED; increment version"},
				"fail":    {ID: "fail", ProcessID: "P_pub", Type: "task", Name: "Return conflict"},
				"refresh": {ID: "refresh", ProcessID: "P_pub", Type: "userTask", Name: "Reload and review article", Documentation: "On stale version conflict while OPEN, reload article without state change and manually confirm publish."},
				"end":     {ID: "end", ProcessID: "P_pub", Type: "endEvent", Name: "Done"},
			},
			Flows: map[string]*domain.Flow{
				"f0":     {ID: "f0", SourceRef: "start", TargetRef: "publish"},
				"f1":     {ID: "f1", SourceRef: "publish", TargetRef: "check"},
				"f2":     {ID: "f2", SourceRef: "check", TargetRef: "gw"},
				"f3":     {ID: "f3", SourceRef: "gw", TargetRef: "ok"},
				"f4":     {ID: "f4", SourceRef: "gw", TargetRef: "fail"},
				"f5":     {ID: "f5", SourceRef: "ok", TargetRef: "end"},
				"f6":     {ID: "f6", SourceRef: "fail", TargetRef: "end"},
				"fretry": {ID: "fretry", SourceRef: "gw", TargetRef: "refresh", Condition: "stale version and still OPEN"},
				"fback":  {ID: "fback", SourceRef: "refresh", TargetRef: "publish"},
			},
		},
	}

	c := extractRedoContract(publishPC)
	if c.RetryAction != "publish" || c.PreStatus != "OPEN" || c.PostStatus != "PUBLISHED" {
		t.Fatalf("unexpected cross-domain redo contract: %#v", c)
	}

	incompletePublishUI := FilePlan{
		File:            "frontend/features/articles/article-panel.tsx",
		Layer:           "frontend",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"Reload list on conflict."},
	}
	issues := clientRetryLoopPolishIssues(publishPC, incompletePublishUI)
	joinedIssues := strings.Join(issues, "\n")
	if len(issues) != 5 || !strings.Contains(joinedIssues, "OPEN") || !strings.Contains(joinedIssues, "PUBLISHED") || !strings.Contains(joinedIssues, "publish") || strings.Contains(joinedIssues, "DRAFT") || strings.Contains(joinedIssues, "SUBMITTED") {
		t.Fatalf("expected dynamic OPEN/PUBLISHED/publish polish issues without DRAFT/SUBMITTED leak, got %#v", issues)
	}

	completePublishUI := FilePlan{
		File:   "frontend/features/articles/article-panel.tsx",
		Layer:  "frontend",
		Action: domain.ActionModify,
		ProposedChanges: []string{
			"Scope HTTP 409 conflict recovery strictly to `name === \"publish\"` and reload via GET `/articles` to locate the same `article.id`.",
			"Enable manual publish only when the reloaded article exists, remains OPEN, and has a newer version (`refreshed.version > article.version`); stop recovery if reload fails, article is missing, status left OPEN, or version is unchanged; never retry on HTTP 403.",
		},
		AcceptanceChecks: []string{
			"Normal first valid publish transitions directly to PUBLISHED unchanged.",
			"After 409 reload with OPEN and newer version, manual publish sends a second POST using the same article ID and refreshed version; reload failure, missing article, or HTTP 403 stops recovery.",
		},
	}
	if issues := clientRetryLoopPolishIssues(publishPC, completePublishUI); len(issues) != 0 {
		t.Fatalf("expected 0 polish issues on complete cross-domain publish UI plan, got %#v", issues)
	}

	// 2) Verify dynamic extraction on real Simple-ERP Redo BPMN XML when present on disk.
	pocDir := filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns", "redo-pr-submit")
	beforeBytes, errB := os.ReadFile(filepath.Join(pocDir, "before.bpmn"))
	afterBytes, errA := os.ReadFile(filepath.Join(pocDir, "after.bpmn"))
	if errB == nil && errA == nil {
		beforeG, err := bpmn.Parse(beforeBytes, bpmn.Limits{})
		if err != nil {
			t.Fatalf("parse Redo before: %v", err)
		}
		afterG, err := bpmn.Parse(afterBytes, bpmn.Limits{})
		if err != nil {
			t.Fatalf("parse Redo after: %v", err)
		}
		realC := extractRedoContract(&domain.ProcessContext{Before: beforeG, After: afterG})
		if realC.RetryAction != "submit" || realC.PreStatus != "DRAFT" || realC.PostStatus != "SUBMITTED" {
			t.Fatalf("real Redo contract mismatch: %#v", realC)
		}
	}
}
