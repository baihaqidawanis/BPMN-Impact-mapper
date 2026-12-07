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

func fixtureSalesNFCProcessContext() *domain.ProcessContext {
	return &domain.ProcessContext{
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
}

// TestStoredChoiceNFCDetection: the detector reads the request boundary from
// the graph, and no other pattern fires on it.
func TestStoredChoiceNFCDetection(t *testing.T) {
	nfcPC := fixtureCrossRequestNFCProcessContext()
	if !hasCrossRequestStoredRouteNFC(nfcPC) {
		t.Fatal("expected a stored-choice NFC on the NFC graph")
	}
	if hasInvisibleRedo(nfcPC) || hasInvisibleSwitch(nfcPC) || hasInvisibleSkip(nfcPC) {
		t.Fatal("expected no τ on the NFC graph")
	}
	if hasCrossRequestStoredRouteNFC(fixtureClientRetryProcessContext()) {
		t.Fatal("a redo graph is not a stored-choice NFC")
	}
	if hasCrossRequestStoredRouteNFC(fixtureServerSwitchProcessContext()) {
		t.Fatal("a switch graph is not a stored-choice NFC")
	}
	off := fixtureCrossRequestNFCProcessContext()
	off.DisablePatternRules = true
	if hasCrossRequestStoredRouteNFC(off) || nfcPlannerLine(off) != "" || nfcAssessmentGuidance(off) != "" {
		t.Fatal("pattern rules off must switch the NFC detector off")
	}

	// The send and user steps may already exist: only the recording step and
	// the decision are new.
	existing := fixtureCrossRequestNFCProcessContext()
	for _, id := range []string{"receipt", "reqReview"} {
		existing.Before.Elements[id] = existing.After.Elements[id]
	}
	if !hasCrossRequestStoredRouteNFC(existing) {
		t.Fatal("expected a stored-choice NFC when the request boundary already exists")
	}

	// Without a request boundary the decision sees the choice directly: no NFC.
	direct := fixtureCrossRequestNFCProcessContext()
	direct.After.Flows["f5a"] = &domain.Flow{ID: "f5a", SourceRef: "eff1", TargetRef: "loadRoute"}
	delete(direct.After.Flows, "f5b")
	if hasCrossRequestStoredRouteNFC(direct) {
		t.Fatal("no request boundary between the steps must not be an NFC")
	}

	// Without a new recording step there is no earlier choice to follow.
	noRecord := fixtureCrossRequestNFCProcessContext()
	noRecord.Before.Elements["lockRoute"] = noRecord.After.Elements["lockRoute"]
	if hasCrossRequestStoredRouteNFC(noRecord) {
		t.Fatal("a decision without a new recording step upstream must not be an NFC")
	}

	pocRoot := filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns")
	for _, tc := range []struct {
		dir     string
		wantNFC bool
	}{
		{dir: "skip"}, {dir: "redo-pr-submit"}, {dir: "switch"},
		{dir: "non-free-choice", wantNFC: true},
	} {
		pc, ok := pocPair(t, filepath.Join(pocRoot, tc.dir))
		if !ok {
			continue
		}
		if got := hasCrossRequestStoredRouteNFC(pc); got != tc.wantNFC {
			t.Errorf("%s: stored-choice NFC=%v want %v", tc.dir, got, tc.wantNFC)
		}
	}
}

func pocPair(t *testing.T, dir string) (*domain.ProcessContext, bool) {
	t.Helper()
	beforeBytes, errB := os.ReadFile(filepath.Join(dir, "before.bpmn"))
	afterBytes, errA := os.ReadFile(filepath.Join(dir, "after.bpmn"))
	if errB != nil || errA != nil {
		return nil, false
	}
	beforeG, err := bpmn.Parse(beforeBytes, bpmn.Limits{})
	if err != nil {
		t.Fatalf("parse %s before: %v", dir, err)
	}
	afterG, err := bpmn.Parse(afterBytes, bpmn.Limits{})
	if err != nil {
		t.Fatalf("parse %s after: %v", dir, err)
	}
	return &domain.ProcessContext{Before: beforeG, After: afterG}, true
}

// TestStoredChoiceNFCContractComesFromTheGraph: names and choices come from the
// diagram of each case, so no vocabulary of one case leaks into another.
func TestStoredChoiceNFCContractComesFromTheGraph(t *testing.T) {
	c := extractNFCContract(fixtureCrossRequestNFCProcessContext())
	if c.Record != "Lock approval route" || c.Boundary != "Send submit confirmation" || c.Later != "Send approve or reject decision" ||
		c.Decision != "Review allowed?" || c.Read != "Load locked route and check role" ||
		!containsString(c.Values, "STANDARD") || !containsString(c.Values, "ESCALATED") || len(c.Branches) != 2 {
		t.Fatalf("unexpected contract: %#v", c)
	}

	sales := fixtureSalesNFCProcessContext()
	sc := extractNFCContract(sales)
	if sc.Record != "Lock discount tier" || sc.Decision != "Allowed?" || !containsString(sc.Values, "REGULER") || !containsString(sc.Values, "VIP") {
		t.Fatalf("unexpected sales contract: %#v", sc)
	}
	line := nfcPlannerLine(sales)
	for _, want := range []string{"STORED CHOICE OUTCOME", "'Lock discount tier'", "'Verify locked tier'", "never recompute", "never decided by a default"} {
		if !strings.Contains(line, want) {
			t.Fatalf("planner line misses %q: %s", want, line)
		}
	}
	for _, text := range []string{line, nfcAssessmentGuidance(sales), nfcReviewerInstruction(sales)} {
		for _, leak := range []string{"STANDARD", "ESCALATED", "Supervisor", "threshold", "users table"} {
			if strings.Contains(text, leak) {
				t.Fatalf("text for another case leaks %q: %s", leak, text)
			}
		}
	}
	if g := patternAssessmentGuidance(sales); !strings.Contains(g, "non-free choice") || strings.Contains(g, "invisible") {
		t.Fatalf("expected only the NFC guidance, got %q", g)
	}

	if pc, ok := pocPair(t, filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns", "non-free-choice")); ok {
		rc := extractNFCContract(pc)
		if rc.Record == "" || rc.Boundary == "" || rc.Later == "" || rc.Decision == "" {
			t.Fatalf("real NFC L3 contract incomplete: %#v", rc)
		}
	}
}

// TestStoredChoiceNFCValidators: the checks follow from the theory (follow the
// stored choice, no default for a missing one), not from one repository.
func TestStoredChoiceNFCValidators(t *testing.T) {
	nfcPC := fixtureCrossRequestNFCProcessContext()

	domainEdit := FilePlan{File: "backend/internal/orders/domain/order.go", Layer: "domain", Action: domain.ActionModify, ProposedChanges: []string{"Add route constant."}}
	if err := validatePlanScopeWithContext(nfcPC, Candidate{File: domainEdit.File}, domainEdit); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected uncalled /domain/ MODIFY rejection, got %v", err)
	}
	handlerEdit := FilePlan{File: "backend/internal/orders/adapter/http/handler.go", Layer: "adapter", Action: domain.ActionModify, ProposedChanges: []string{"Pass the stored route to the review call."}}
	if err := validatePlanScopeWithContext(nfcPC, Candidate{File: handlerEdit.File}, handlerEdit); err != nil {
		t.Fatalf("a handler may own the read step in another repository, got %v", err)
	}

	defaulted := FilePlan{
		File: "backend/internal/orders/adapter/postgres/store.go", Layer: "adapter", Action: domain.ActionModify,
		ProposedChanges: []string{"If a legacy record has a missing approval route, it defaults to STANDARD."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, defaulted); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected a default for a missing choice to be rejected, got %v", err)
	}
	failing := FilePlan{
		File: "backend/test/integration/operations_test.go", Layer: "test", Action: domain.ActionModify,
		ProposedChanges: []string{"Add a test that reviews a record with a missing stored route and asserts the operation fails without changing status or version."},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, failing); err != nil {
		t.Fatalf("a missing-choice failure test must pass, got %v", err)
	}

	good := FilePlan{
		File: "backend/internal/orders/adapter/postgres/store.go", Layer: "adapter", Action: domain.ActionModify,
		ProposedChanges: []string{
			"Store the route with the order when it is submitted, in the same transaction as the status change.",
			"On review, read the stored route and allow the decision only for the matching role; a record with a missing route stops without changes.",
		},
	}
	if err := validateRoutingPlanWithContext(nfcPC, ChangeInput{}, good); err != nil {
		t.Fatalf("expected the good plan to pass, got %v", err)
	}
	if issues := crossRequestNFCPolishIssues(nfcPC, good, nil); len(issues) != 0 {
		t.Fatalf("expected no polish issues, got %#v", issues)
	}
	vague := FilePlan{File: good.File, Layer: good.Layer, Action: domain.ActionModify, ProposedChanges: []string{"Update the review method."}}
	if issues := crossRequestNFCPolishIssues(nfcPC, vague, nil); len(issues) != 1 || !strings.Contains(issues[0], "'Lock approval route'") {
		t.Fatalf("expected one store/read issue, got %#v", issues)
	}
	readOnly := FilePlan{File: good.File, Layer: good.Layer, Action: domain.ActionModify, ProposedChanges: []string{"Read the stored route before the decision."}}
	if issues := crossRequestNFCPolishIssues(nfcPC, readOnly, nil); len(issues) != 1 || !strings.Contains(issues[0], "missing-value") {
		t.Fatalf("expected the missing-value issue, got %#v", issues)
	}
	ui := FilePlan{File: "frontend/features/orders/order-panel.tsx", Layer: "frontend", Action: domain.ActionModify, ProposedChanges: []string{"Show the route."}}
	if issues := crossRequestNFCPolishIssues(nfcPC, ui, nil); len(issues) != 0 {
		t.Fatalf("client plans get no backend polish, got %#v", issues)
	}
}

func TestSoleASTOwnerAndMarkdownMerge(t *testing.T) {
	if got := soleASTScopeOwner([]EvidenceItem{{Type: "AST_SOURCE_SCOPE", Excerpt: "Go AST owners of inspected source spans: Store.TransitionRequest lines 130-199. Not a dependency proof."}}); got != "Store.TransitionRequest" {
		t.Fatalf("expected sole AST owner Store.TransitionRequest, got %q", got)
	}
	if got := soleASTScopeOwner([]EvidenceItem{{Type: "AST_SOURCE_SCOPE", Excerpt: "Go AST owners of inspected source spans: Store.Apply lines 3-8; Store.Undo lines 9-9. Not a dependency proof."}}); got != "" {
		t.Fatalf("expected empty sole AST owner for multi-function scope, got %q", got)
	}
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
}
