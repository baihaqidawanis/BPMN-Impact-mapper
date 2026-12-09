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

func tauProcessContext(t *testing.T, dir string) *domain.ProcessContext {
	t.Helper()
	return fixturePairContext(t, filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns-tau", dir))
}

func namedPatternContext(t *testing.T, dir string) *domain.ProcessContext {
	t.Helper()
	return fixturePairContext(t, filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns", dir))
}

func fixturePairContext(t *testing.T, root string) *domain.ProcessContext {
	t.Helper()
	read := func(name string) *domain.Graph {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Skipf("fixture unavailable: %v", err)
		}
		graph, err := bpmn.Parse(data, bpmn.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		return graph
	}
	return &domain.ProcessContext{Before: read("before.bpmn"), After: read("after.bpmn")}
}

func cloneGraph(g *domain.Graph) *domain.Graph {
	out := &domain.Graph{ProcessNames: map[string]string{}, Elements: map[string]*domain.Element{}, Flows: map[string]*domain.Flow{}}
	for k, v := range g.ProcessNames {
		out.ProcessNames[k] = v
	}
	for k, v := range g.Elements {
		copied := *v
		out.Elements[k] = &copied
	}
	for k, v := range g.Flows {
		copied := *v
		out.Flows[k] = &copied
	}
	return out
}

// withAdjacency fills Incoming/Outgoing, which the τ rule book walks.
func withAdjacency(g *domain.Graph) *domain.Graph {
	g.Incoming, g.Outgoing = map[string][]string{}, map[string][]string{}
	for id, f := range g.Flows {
		g.Outgoing[f.SourceRef] = append(g.Outgoing[f.SourceRef], id)
		g.Incoming[f.TargetRef] = append(g.Incoming[f.TargetRef], id)
	}
	return g
}

// fixtureServerSwitchProcessContext is an invisible switch: on the approve
// branch a new check decides "inactive product" and jumps straight into the
// reject branch's join (no activity on the new flow).
func fixtureServerSwitchProcessContext() *domain.ProcessContext {
	before := &domain.Graph{
		ProcessNames: map[string]string{"Process_review_order": "Review Order"},
		Elements: map[string]*domain.Element{
			"start":   {ID: "start", Type: "startEvent", Name: "Start"},
			"input":   {ID: "input", Type: "userTask", Name: "Choose approve/reject"},
			"check":   {ID: "check", Type: "serviceTask", Name: "Lock order and verify preconditions"},
			"gw":      {ID: "gw", Type: "exclusiveGateway", Name: "Review outcome?"},
			"rejJoin": {ID: "rejJoin", Type: "exclusiveGateway"},
			"pos":     {ID: "pos", Type: "serviceTask", Name: "Set APPROVED"},
			"neg":     {ID: "neg", Type: "serviceTask", Name: "Set REJECTED and save reason"},
			"audit":   {ID: "audit", Type: "serviceTask", Name: "Audit and commit"},
			"result":  {ID: "result", Type: "sendTask", Name: "Send response"},
			"end":     {ID: "end", Type: "endEvent", Name: "Done"},
		},
		Flows: map[string]*domain.Flow{
			"f0":  {ID: "f0", SourceRef: "start", TargetRef: "input"},
			"f1":  {ID: "f1", SourceRef: "input", TargetRef: "check"},
			"f2":  {ID: "f2", SourceRef: "check", TargetRef: "gw"},
			"f3":  {ID: "f3", SourceRef: "gw", TargetRef: "pos", Name: "Approve"},
			"f4":  {ID: "f4", SourceRef: "gw", TargetRef: "rejJoin", Name: "Reject"},
			"f4a": {ID: "f4a", SourceRef: "rejJoin", TargetRef: "neg"},
			"f5":  {ID: "f5", SourceRef: "pos", TargetRef: "audit"},
			"f6":  {ID: "f6", SourceRef: "neg", TargetRef: "audit"},
			"f7":  {ID: "f7", SourceRef: "audit", TargetRef: "result"},
			"f8":  {ID: "f8", SourceRef: "result", TargetRef: "end"},
		},
	}
	after := cloneGraph(before)
	after.Elements["checkProd"] = &domain.Element{ID: "checkProd", Type: "serviceTask", Name: "Check all products active"}
	after.Elements["prodGw"] = &domain.Element{ID: "prodGw", Type: "exclusiveGateway", Name: "Any inactive product?"}
	after.Flows["f3"] = &domain.Flow{ID: "f3", SourceRef: "gw", TargetRef: "checkProd", Name: "Approve"}
	after.Flows["f3a"] = &domain.Flow{ID: "f3a", SourceRef: "checkProd", TargetRef: "prodGw"}
	after.Flows["f3b"] = &domain.Flow{ID: "f3b", SourceRef: "prodGw", TargetRef: "pos", Condition: "all active"}
	after.Flows["f3c"] = &domain.Flow{ID: "f3c", SourceRef: "prodGw", TargetRef: "rejJoin", Condition: "inactive product"}
	return &domain.ProcessContext{Before: withAdjacency(before), After: withAdjacency(after)}
}

// fixtureClientRetryProcessContext is an invisible redo: the failing branch of
// the server check now returns straight to the user's submit step.
func fixtureClientRetryProcessContext() *domain.ProcessContext {
	before := &domain.Graph{
		ProcessNames: map[string]string{"P1": "Submit Document - Staff"},
		Elements: map[string]*domain.Element{
			"start":  {ID: "start", Type: "startEvent", Name: "Start"},
			"submit": {ID: "submit", Type: "userTask", Name: "Submit document for review"},
			"check":  {ID: "check", Type: "serviceTask", Name: "Lock record; DRAFT and version match"},
			"gw":     {ID: "gw", Type: "exclusiveGateway", Name: "Valid?"},
			"ok":     {ID: "ok", Type: "serviceTask", Name: "Set SUBMITTED; increment version"},
			"fail":   {ID: "fail", Type: "task", Name: "Prepare error response"},
			"end":    {ID: "end", Type: "endEvent", Name: "Done"},
		},
		Flows: map[string]*domain.Flow{
			"f0": {ID: "f0", SourceRef: "start", TargetRef: "submit"},
			"f1": {ID: "f1", SourceRef: "submit", TargetRef: "check"},
			"f2": {ID: "f2", SourceRef: "check", TargetRef: "gw"},
			"f3": {ID: "f3", SourceRef: "gw", TargetRef: "ok", Condition: "DRAFT and version match"},
			"f4": {ID: "f4", SourceRef: "gw", TargetRef: "fail", Condition: "other conflict"},
			"f5": {ID: "f5", SourceRef: "ok", TargetRef: "end"},
			"f6": {ID: "f6", SourceRef: "fail", TargetRef: "end"},
		},
	}
	after := cloneGraph(before)
	after.Flows["fretry"] = &domain.Flow{ID: "fretry", SourceRef: "gw", TargetRef: "submit", Condition: "stale version and still DRAFT"}
	return &domain.ProcessContext{Before: withAdjacency(before), After: withAdjacency(after)}
}

// relabel renames elements and flows of both versions, for label variants in
// another language: the rule book must not depend on the words.
func relabel(pc *domain.ProcessContext, names map[string]string) *domain.ProcessContext {
	out := &domain.ProcessContext{Before: cloneGraph(pc.Before), After: cloneGraph(pc.After)}
	for _, g := range []*domain.Graph{out.Before, out.After} {
		for id, name := range names {
			if el := g.Elements[id]; el != nil {
				el.Name = name
			}
			if f := g.Flows[id]; f != nil {
				f.Name, f.Condition = name, ""
			}
		}
		withAdjacency(g)
	}
	return out
}

func TestInvisibleRedoComesFromTheRuleBook(t *testing.T) {
	pc := fixtureClientRetryProcessContext()
	if !hasInvisibleRedo(pc) || !hasUserReentryRedo(pc) {
		t.Fatal("invisible redo back to a user step not detected")
	}
	c := extractRedoContract(pc)
	if c.Decision != "Valid?" || c.Target != "Submit document for review" || !c.HasVersionRetry ||
		c.VersionCheck != "Lock record; DRAFT and version match" || !containsString(c.Statuses, "DRAFT") {
		t.Fatalf("redo contract = %+v", c)
	}
	// Indonesian, unusual labels: same structure, same detection; the version
	// rule only appears when the label names a version.
	id := relabel(pc, map[string]string{"submit": "Ajukan berkas", "check": "Kunci berkas; cek status", "gw": "Lolos cek?", "fretry": "Perlu dibetulkan pengaju"})
	ci := extractRedoContract(id)
	if !hasUserReentryRedo(id) || ci.Target != "Ajukan berkas" || ci.HasVersionRetry || ci.VersionCheck != "" {
		t.Fatalf("Indonesian redo contract = %+v", ci)
	}
	// A named retry task is a route through a real activity, not a τ.
	named := &domain.ProcessContext{Before: pc.Before, After: cloneGraph(pc.After)}
	named.After.Elements["refresh"] = &domain.Element{ID: "refresh", Type: "userTask", Name: "Reload and review draft"}
	named.After.Flows["fretry"] = &domain.Flow{ID: "fretry", SourceRef: "gw", TargetRef: "refresh", Condition: "stale version"}
	named.After.Flows["fback"] = &domain.Flow{ID: "fback", SourceRef: "refresh", TargetRef: "submit"}
	withAdjacency(named.After)
	if hasInvisibleRedo(named) {
		t.Fatal("named retry task read as an invisible redo")
	}
	pc.DisablePatternRules = true
	if hasInvisibleRedo(pc) {
		t.Fatal("ablation must switch the redo detector off")
	}
}

func TestRedoPlannerLineFromTheGraph(t *testing.T) {
	line := redoPlannerLine(tauProcessContext(t, "redo-pr-submit"))
	for _, want := range []string{"REDO OUTCOME", "'Syarat terpenuhi?'", "returns to 'Kirim PR untuk review'", "nothing is repeated automatically", "version check in 'Lock PR; status DRAFT dan version cocok'", "still DRAFT", "behave as before"} {
		if !strings.Contains(line, want) {
			t.Fatalf("line lacks %q: %s", want, line)
		}
	}
	if matchUnnegated(autoResubmitCue, line) {
		t.Fatalf("line reads as automatic resubmission: %s", line)
	}
	for _, dir := range []string{"switch", "skip-l2"} {
		if got := redoPlannerLine(tauProcessContext(t, dir)); got != "" {
			t.Fatalf("%s: unexpected redo line %q", dir, got)
		}
	}
	if redoPlannerLine(nil) != "" {
		t.Fatal("nil context must give no line")
	}
}

func TestSystemReentryRedoBelongsToTheSystemStep(t *testing.T) {
	pc := fixtureClientRetryProcessContext()
	pc.After.Flows["fretry"] = &domain.Flow{ID: "fretry", SourceRef: "gw", TargetRef: "check", Name: "Lock busy, try again"}
	withAdjacency(pc.After)
	c := extractRedoContract(pc)
	if !hasInvisibleRedo(pc) || hasUserReentryRedo(pc) || c.Target != "Lock record; DRAFT and version match" {
		t.Fatalf("system redo contract = %+v", c)
	}
	if line := redoPlannerLine(pc); !strings.Contains(line, "re-enters the system step") || strings.Contains(line, "user step") {
		t.Fatalf("system redo line = %s", line)
	}
}

func TestRedoRoutingGuards(t *testing.T) {
	pc := tauProcessContext(t, "redo-pr-submit")
	plan := FilePlan{File: "frontend/features/purchasing/purchase-request-panel.tsx", Layer: "frontend", Action: domain.ActionModify,
		ProposedChanges: []string{"If the version is stale (submitted_version < current_version), return a specific error object and do not call the API."}}
	if err := validateRedoRouting(pc, plan); err == nil || !strings.Contains(err.Error(), "staleness on the client") {
		t.Fatalf("client-side staleness precheck accepted: %v", err)
	}
	plan.ProposedChanges = []string{"After the conflict, automatically resubmit the request with the new version."}
	if err := validateRedoRouting(pc, plan); err == nil {
		t.Fatal("automatic repeat of a user step accepted")
	}
	plan.ProposedChanges = []string{
		"Send the existing submit request with the loaded version; when the server reports the stale version, reload the same PR.",
		"A stale version must not automatically trigger a new POST; wait for the user to submit manually.",
	}
	if err := validateRedoRouting(pc, plan); err != nil {
		t.Fatalf("valid redo plan rejected: %v", err)
	}
	server := FilePlan{File: "backend/internal/purchasing/adapter/postgres/store.go", Layer: "adapter", Action: domain.ActionModify,
		ProposedChanges: []string{"automatically retry the lock"}}
	if err := validateRedoRouting(pc, server); err != nil {
		t.Fatalf("redo client guards must not judge server files: %v", err)
	}
	issues := redoPolishIssues(pc, plan)
	if len(issues) != 3 {
		t.Fatalf("polish issues = %v", issues)
	}
	plan.ProposedChanges = append(plan.ProposedChanges, "Enable the manual retry only when the reloaded PR has a newer version than the one sent; if the reload fails or the PR is missing, stop with an error.")
	plan.AcceptanceChecks = []string{"A first valid submit behaves as before."}
	if issues := redoPolishIssues(pc, plan); len(issues) != 0 {
		t.Fatalf("complete plan still has issues: %v", issues)
	}
}

func TestInvisibleSwitchComesFromTheRuleBook(t *testing.T) {
	pc := fixtureServerSwitchProcessContext()
	c := extractSwitchContract(pc)
	if !hasInvisibleSwitch(pc) || !hasSystemSwitch(pc) || c.Decision != "Any inactive product?" ||
		c.Target != "Set REJECTED and save reason" || c.Outcomes[0] != "REJECTED" || c.Before != "Check all products active" {
		t.Fatalf("switch contract = %+v", c)
	}
	id := relabel(pc, map[string]string{"prodGw": "Ada produk nonaktif?", "f3c": "Produk nonaktif", "neg": "Tolak otomatis, status DITOLAK", "checkProd": "Periksa produk"})
	ci := extractSwitchContract(id)
	if !hasSystemSwitch(id) || ci.Target != "Tolak otomatis, status DITOLAK" || ci.Outcomes[0] != "DITOLAK" {
		t.Fatalf("Indonesian switch contract = %+v", ci)
	}
	// An Indonesian label still guards English plan prose.
	plan := FilePlan{File: "backend/internal/orders/store.go", Layer: "adapter", Action: domain.ActionModify,
		DesignRationale: "When an inactive product is found the store returns a conflict error and rolls back."}
	if validateSwitchRouting(id, plan) == nil {
		t.Fatal("switched branch turned into an error was accepted")
	}
	// A named task on the new route is not a τ.
	named := &domain.ProcessContext{Before: pc.Before, After: cloneGraph(pc.After)}
	named.After.Elements["autoRej"] = &domain.Element{ID: "autoRej", Type: "serviceTask", Name: "Prepare automatic rejection reason"}
	named.After.Flows["f3c"] = &domain.Flow{ID: "f3c", SourceRef: "prodGw", TargetRef: "autoRej", Condition: "inactive product"}
	named.After.Flows["f3d"] = &domain.Flow{ID: "f3d", SourceRef: "autoRej", TargetRef: "rejJoin"}
	withAdjacency(named.After)
	if hasInvisibleSwitch(named) {
		t.Fatal("named switch task read as an invisible switch")
	}
}

func TestSwitchScopeReadsClientFilesFromRepositoryFacts(t *testing.T) {
	pc := fixtureServerSwitchProcessContext()
	for _, p := range []FilePlan{
		{File: "frontend/src/orders/review.ts", Module: "frontend", Layer: "frontend"},
		{File: "web/src/components/Review.tsx", Module: "web", Layer: "frontend"},
		{File: "src/views/Review.vue", Module: "src", Layer: "unknown"},
	} {
		p.Action = domain.ActionModify
		if validateSwitchScope(pc, p) == nil {
			t.Fatalf("%s: client edit accepted for a switch with no user step", p.File)
		}
	}
	// In a Node repository a .ts file in a server layer is server code.
	for _, p := range []FilePlan{
		{File: "app/api/orders/route.ts", Module: "app", Layer: "application"},
		{File: "server/orders.js", Module: "server", Layer: "transport"},
	} {
		p.Action = domain.ActionModify
		if err := validateSwitchScope(pc, p); err != nil {
			t.Fatalf("%s: server script rejected as client code: %v", p.File, err)
		}
	}
	// With a user step after the switch, client files stay in scope.
	user := &domain.ProcessContext{Before: pc.Before, After: cloneGraph(pc.After)}
	user.After.Elements["neg"].Type = "userTask"
	withAdjacency(user.After)
	if hasSystemSwitch(user) || validateSwitchScope(user, FilePlan{File: "web/src/Review.tsx", Layer: "frontend", Action: domain.ActionModify}) != nil {
		t.Fatal("a switch into a user step must allow client edits")
	}
}

func TestSwitchPlannerLineFromTheGraph(t *testing.T) {
	line := switchPlannerLine(tauProcessContext(t, "switch"))
	for _, want := range []string{"SWITCH OUTCOME", "'Ada produk nonaktif?'", "outcome REJECTED", "not with an error", "user interface needs no change", "'Periksa produk di semua baris PR'"} {
		if !strings.Contains(line, want) {
			t.Fatalf("line lacks %q: %s", want, line)
		}
	}
	if switchPlannerLine(nil) != "" || switchPlannerLine(tauProcessContext(t, "skip-l2")) != "" {
		t.Fatal("no switch must give no line")
	}
}

func TestSwitchGuardQuotesTheOffendingSentence(t *testing.T) {
	pc := fixtureServerSwitchProcessContext()
	plan := FilePlan{
		File: "backend/internal/orders/adapter/postgres/store.go", Layer: "adapter", Action: domain.ActionModify,
		Summary:         "Check product activity during approve.",
		DesignRationale: "The BPMN requirement introduces a decision that splits the approve flow on whether all order products are active, which the current transition never evaluates. When any inactive product is found the store returns a conflict error and rolls back.",
	}
	err := validateSwitchRouting(pc, plan)
	if err == nil {
		t.Fatal("expected the switched-branch abort guard to fire")
	}
	if !strings.Contains(err.Error(), "When any inactive product is found the store returns a conflict error") || strings.Contains(err.Error(), "The BPMN requirement introduces") {
		t.Fatalf("guard must quote the offending sentence, got: %v", err)
	}
	ok := plan
	ok.DesignRationale = "When any inactive product is found the store sets REJECTED, stores the reason and commits; a stale version still returns a conflict error."
	if err := validateSwitchRouting(pc, ok); err != nil {
		t.Fatalf("committed switch rejected: %v", err)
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

func TestPatternAssessmentGuidanceForEachTauPattern(t *testing.T) {
	for dir, want := range map[string]string{
		"skip-l2":        "invisible skip (decision 'Adjustment SUBMITTED?'",
		"switch":         "invisible switch (decision 'Ada produk nonaktif?'",
		"redo-pr-submit": "invisible redo (decision 'Syarat terpenuhi?'",
	} {
		if guidance := patternAssessmentGuidance(tauProcessContext(t, dir)); !strings.Contains(guidance, want) {
			t.Fatalf("%s guidance = %q", dir, guidance)
		}
	}
	pc := tauProcessContext(t, "skip-l2")
	pc.DisablePatternRules = true
	if got := patternAssessmentGuidance(pc); got != "" {
		t.Fatalf("ablation must silence pattern guidance, got %q", got)
	}
	if got := patternAssessmentGuidance(&domain.ProcessContext{}); got != "" {
		t.Fatalf("empty context guidance = %q", got)
	}
}

// TestEveryTauOfAKindIsPlanned: a change with two switch τ gets a planner
// line, guidance and reviewer check for each, and the routing check covers
// both decisions.
func TestEveryTauOfAKindIsPlanned(t *testing.T) {
	pc := namedPatternContext(t, "xor-and-stack")
	cs := switchContracts(pc)
	if len(cs) < 2 {
		t.Skipf("xor-and-stack holds %d switch τ", len(cs))
	}
	if cs[0].Decision == cs[1].Decision && cs[0].Target == cs[1].Target {
		t.Fatalf("expected two distinct switches, got %#v", cs)
	}
	line := switchPlannerLine(pc)
	if n := strings.Count(line, "SWITCH OUTCOME"); n != len(cs) {
		t.Fatalf("expected %d planner lines, got %d: %s", len(cs), n, line)
	}
	for _, c := range cs {
		for name, text := range map[string]string{"planner": line, "guidance": switchAssessmentGuidance(pc), "reviewer": switchReviewerInstruction(pc)} {
			if !strings.Contains(text, "'"+c.Decision+"'") || !strings.Contains(text, "'"+c.Target+"'") {
				t.Fatalf("%s text misses switch at %q -> %q: %s", name, c.Decision, c.Target, text)
			}
		}
	}
}

// TestSwitchGuardMatchesTheLabelInAnyLanguage: a label the dictionary does not
// know is still matched when the plan quotes it.
func TestSwitchGuardMatchesTheLabelInAnyLanguage(t *testing.T) {
	pc := fixtureServerSwitchProcessContext()
	for _, f := range pc.After.Flows {
		if strings.Contains(strings.ToLower(f.Name+" "+f.Condition), "inactive") {
			f.Name, f.Condition = "Produkto malaktiva", ""
		}
	}
	c := extractSwitchContract(pc)
	if c.Condition != "Produkto malaktiva" {
		t.Skipf("fixture switch label is %q", c.Condition)
	}
	bad := FilePlan{
		File: "backend/internal/orders/adapter/postgres/store.go", Layer: "adapter", Action: domain.ActionModify,
		ProposedChanges: []string{"When 'Produkto malaktiva' holds, the store returns a conflict error and rolls back."},
	}
	if err := validateSwitchRouting(pc, bad); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected the quoted label to trigger the abort guard, got %v", err)
	}
	good := bad
	good.ProposedChanges = []string{"When 'Produkto malaktiva' holds, the store sets REJECTED and commits."}
	if err := validateSwitchRouting(pc, good); err != nil {
		t.Fatalf("committed switch rejected: %v", err)
	}
}

// In a version redo that re-enters a user step without a new check, a server
// plan that gives the stale branch its own answer is rejected; a server plan
// that keeps the single failure answer, a plan that says not to add one, a
// client plan and a redo behind a new check are not judged by it.
func TestRedoServerKeepsItsSingleFailureAnswer(t *testing.T) {
	pc := tauProcessContext(t, "redo-pr-submit")
	server := FilePlan{File: "backend/internal/purchasing/adapter/postgres/store.go", Layer: "adapter", Action: domain.ActionModify}
	for _, step := range []string{
		"If rowsAffected == 0 and the status is DRAFT, return a specific error (ErrStaleDraft) for the stale version.",
		"Return a distinct error code 'STALE_DRAFT_CONFLICT' when the version is stale.",
		"Add logic to distinguish a stale version failure from a permission failure.",
		"Return ErrStaleVersion when the version no longer matches.",
		"Add a new conflict error for the stale version.",
	} {
		server.ProposedChanges = []string{step}
		if err := validateRedoServerAnswer(pc, server); err == nil || !strings.Contains(err.Error(), "single failure answer") {
			t.Fatalf("server stale answer accepted for %q: %v", step, err)
		}
	}
	for _, step := range []string{
		"Keep the existing version check and its 409 answer; do not add a new error code for the stale version.",
		"Expose the current version in the existing read endpoint.",
		"Set the new status to APPROVED and increment the version in the same update.",
	} {
		server.ProposedChanges = []string{step}
		if err := validateRedoServerAnswer(pc, server); err != nil {
			t.Fatalf("server plan %q rejected: %v", step, err)
		}
	}
	client := FilePlan{File: "frontend/features/purchasing/purchase-request-panel.tsx", Layer: "frontend", Action: domain.ActionModify,
		ProposedChanges: []string{"Show a specific error message when the version is stale and reload the PR."}}
	test := FilePlan{File: "backend/test/integration/operations_test.go", Layer: "test", Action: domain.ActionModify,
		ProposedChanges: []string{"Assert the distinct error code for the stale version."}}
	for _, p := range []FilePlan{client, test} {
		if err := validateRedoServerAnswer(pc, p); err != nil {
			t.Fatalf("%s must not be judged by the server guard: %v", p.File, err)
		}
	}
	server.ProposedChanges = []string{"Return a distinct error code 'STALE_DRAFT_CONFLICT' when the version is stale."}
	for _, dir := range []string{"switch", "skip-l2"} {
		if err := validateRedoServerAnswer(tauProcessContext(t, dir), server); err != nil {
			t.Fatalf("%s has no redo: %v", dir, err)
		}
	}
}
