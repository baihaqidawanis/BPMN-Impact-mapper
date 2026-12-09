package planning

import (
	"context"
	"errors"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func TestLightFileRoleMultiLanguage(t *testing.T) {
	cases := []struct {
		file   string
		module string
		layer  string
		want   string
	}{
		// Go + Next.js + SQL (existing behavior preserved 100%)
		{file: "backend/internal/orders/adapter/postgres/store.go", want: "backend"},
		{file: "backend/test/integration/operations_test.go", want: "test"},
		{file: "backend/migrations/000005_operations.up.sql", want: "migration"},
		{file: "frontend/features/orders/order-panel.tsx", want: "frontend"},
		{file: "frontend/tests/order-panel.test.tsx", module: "frontend", want: "frontend_test"},
		{file: "docs/README.md", want: ""},

		// PHP native & Laravel
		{file: "controllers/approve_order.php", want: "backend"},
		{file: "app/Services/OrderApprovalService.php", want: "backend"},
		{file: "views/order_form.php", want: "frontend"},
		{file: "resources/views/orders/show.blade.php", want: "frontend"},
		{file: "database/migrations/2026_01_01_add_route.php", want: "migration"},
		{file: "tests/Feature/OrderApprovalTest.php", want: "test"},
		{file: "OrderApprovalTest.php", want: "test"},

		// Python, Java, C#, Ruby
		{file: "services/orders.py", want: "backend"},
		{file: "tests/test_orders.py", want: "test"},
		{file: "src/main/java/com/acme/OrderService.java", want: "backend"},
		{file: "src/test/java/com/acme/OrderServiceTest.java", want: "test"},
		{file: "Services/OrderService.cs", want: "backend"},
		{file: "db/migrate/20260101_add_route.rb", want: "migration"},

		// Node / Next.js: a script is placed by the index layer (path and
		// imports), never by its extension alone.
		{file: "app/api/daily-progress/route.ts", module: "app", layer: "application", want: "backend"},
		{file: "lib/prisma.ts", module: "lib", layer: "transport", want: "backend"},
		{file: "lib/format.ts", module: "lib", layer: "unknown", want: ""},
		{file: "src/hooks/useOrders.ts", module: "src", layer: "frontend", want: "frontend"},
		{file: "app/(dashboard)/projects/page.tsx", module: "app", layer: "application", want: "frontend"},
	}
	for _, tc := range cases {
		if got := lightFileRole(tc.file, tc.module, tc.layer); got != tc.want {
			t.Errorf("lightFileRole(%q, %q, %q) = %q, want %q", tc.file, tc.module, tc.layer, got, tc.want)
		}
	}
}

func TestSeedCandidatesFallsBackWhenNoNonDomainBackendExists(t *testing.T) {
	eng := FocusedEngine{UltraLight: true}
	domainOnly := []Candidate{
		{File: "backend/internal/orders/domain/order.go", Layer: "domain"},
		{File: "backend/test/integration/order_test.go", Layer: "test"},
	}
	swInitial, _ := eng.seedCandidatesWithContext(fixtureServerSwitchProcessContext(), domainOnly)
	if len(swInitial) != 2 || swInitial[0].File != "backend/internal/orders/domain/order.go" {
		t.Fatalf("expected Switch seeding to fall back to generic selector when only /domain/ backend exists, got %#v", swInitial)
	}
	nfcInitial, _ := eng.seedCandidatesWithContext(fixtureCrossRequestNFCProcessContext(), domainOnly)
	if len(nfcInitial) != 2 || nfcInitial[0].File != "backend/internal/orders/domain/order.go" {
		t.Fatalf("expected NFC seeding to fall back to generic selector when only /domain/ backend exists, got %#v", nfcInitial)
	}
}

type fakeCallerTools struct {
	called map[string]bool
}

func (f fakeCallerTools) Identity() string { return "fake-caller-tools" }
func (f fakeCallerTools) Execute(context.Context, ToolRequest) (ToolResult, error) {
	return ToolResult{}, nil
}
func (f fakeCallerTools) HasProductionCaller(file, symbol string) bool {
	return f.called[file+"#"+symbol] || f.called[file]
}

func TestCallGraphDomainSelectionSupportsRichDomainAndStoreOwned(t *testing.T) {
	nfcPC := fixtureCrossRequestNFCProcessContext()
	swPC := fixtureServerSwitchProcessContext()
	mixedCands := []Candidate{
		{File: "backend/internal/orders/adapter/postgres/store.go", Symbol: "Store.TransitionOrder", Layer: "adapter"},
		{File: "backend/internal/orders/domain/order.go", Symbol: "Order.LockRoute", Layer: "domain"},
		{File: "backend/internal/orders/domain/order_test.go", Layer: "test"},
		{File: "backend/test/integration/operations_test.go", Layer: "test"},
		{File: "backend/migrations/000005_orders.up.sql", Layer: "migration"},
	}

	// 1) Store-owned repo (0 production callers into /domain/): skips /domain/ and rejects uncalled /domain/ MODIFY.
	storeOwnedTools := fakeCallerTools{called: map[string]bool{}}
	storeEng := FocusedEngine{UltraLight: true, Tools: storeOwnedTools}
	nfcStoreSeeds, _ := storeEng.seedCandidatesWithContext(nfcPC, mixedCands)
	if len(nfcStoreSeeds) != 3 || nfcStoreSeeds[0].File != "backend/internal/orders/adapter/postgres/store.go" ||
		nfcStoreSeeds[1].File != "backend/test/integration/operations_test.go" ||
		nfcStoreSeeds[2].File != "backend/migrations/000005_orders.up.sql" {
		t.Fatalf("store-owned NFC should skip uncalled /domain/, got %#v", nfcStoreSeeds)
	}
	swStoreSeeds, _ := storeEng.seedCandidatesWithContext(swPC, mixedCands)
	if len(swStoreSeeds) != 2 || swStoreSeeds[0].File != "backend/internal/orders/adapter/postgres/store.go" ||
		swStoreSeeds[1].File != "backend/test/integration/operations_test.go" {
		t.Fatalf("store-owned Switch should skip uncalled /domain/, got %#v", swStoreSeeds)
	}
	domPlan := FilePlan{
		File:            "backend/internal/orders/domain/order.go",
		Symbol:          "Order.LockRoute",
		Layer:           "domain",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"Enforce locked route rule."},
	}
	if err := validatePlanScopeWithTools(nfcPC, mixedCands[1], domPlan, storeOwnedTools); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected uncalled /domain/ MODIFY rejection on NFC, got %v", err)
	}
	if err := validatePlanScopeWithTools(swPC, mixedCands[1], domPlan, storeOwnedTools); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("expected uncalled /domain/ MODIFY rejection on Switch, got %v", err)
	}

	// 2) Rich Domain Model / DDD repo (production caller into domain/order.go): seeds BOTH store.go and domain/order.go, and allows MODIFY.
	dddTools := fakeCallerTools{called: map[string]bool{"backend/internal/orders/domain/order.go#Order.LockRoute": true}}
	dddEng := FocusedEngine{UltraLight: true, Tools: dddTools}
	nfcDDDSeeds, _ := dddEng.seedCandidatesWithContext(nfcPC, mixedCands)
	hasStore, hasDomain, hasDomTest, hasMig := false, false, false, false
	for _, s := range nfcDDDSeeds {
		switch s.File {
		case "backend/internal/orders/adapter/postgres/store.go":
			hasStore = true
		case "backend/internal/orders/domain/order.go":
			hasDomain = true
		case "backend/internal/orders/domain/order_test.go":
			hasDomTest = true
		case "backend/migrations/000005_orders.up.sql":
			hasMig = true
		}
	}
	if !hasStore || !hasDomain || !hasDomTest || !hasMig {
		t.Fatalf("Rich Domain NFC should seed store + called domain + domain test + migration, got %#v", nfcDDDSeeds)
	}
	swDDDSeeds, _ := dddEng.seedCandidatesWithContext(swPC, mixedCands)
	swHasStore, swHasDomain := false, false
	for _, s := range swDDDSeeds {
		if s.File == "backend/internal/orders/adapter/postgres/store.go" {
			swHasStore = true
		}
		if s.File == "backend/internal/orders/domain/order.go" {
			swHasDomain = true
		}
	}
	if !swHasStore || !swHasDomain {
		t.Fatalf("Rich Domain Switch should seed both store and called domain, got %#v", swDDDSeeds)
	}
	if err := validatePlanScopeWithTools(nfcPC, mixedCands[1], domPlan, dddTools); err != nil {
		t.Fatalf("expected production-called /domain/ MODIFY to pass on Rich Domain NFC, got %v", err)
	}
	if err := validatePlanScopeWithTools(swPC, mixedCands[1], domPlan, dddTools); err != nil {
		t.Fatalf("expected production-called /domain/ MODIFY to pass on Rich Domain Switch, got %v", err)
	}
}

func TestCallGraphEvidenceStrictnessReloadParityAndReversedSwitchRanking(t *testing.T) {
	nfcPC := fixtureCrossRequestNFCProcessContext()
	swPC := fixtureServerSwitchProcessContext()

	// Priority 1: empty-location CALLED_BY and IMPLEMENTS_INTERFACE alone do NOT prove
	// a production call (rejected in scope validation), but are retained in reserve for inspection.
	weakIfaceCand := Candidate{
		File:     "backend/internal/orders/domain/order.go",
		Symbol:   "Order.LockRoute",
		Layer:    "domain",
		Evidence: []EvidenceItem{{ID: "e1", Type: "IMPLEMENTS_INTERFACE", Location: "backend/internal/orders/domain/order.go:10"}},
	}
	emptyLocCand := Candidate{
		File:     "backend/internal/orders/domain/order.go",
		Symbol:   "Order.LockRoute",
		Layer:    "domain",
		Evidence: []EvidenceItem{{ID: "e2", Type: "CALLED_BY", Location: ""}},
	}
	provenCallerCand := Candidate{
		File:     "backend/internal/orders/domain/order.go",
		Symbol:   "Order.LockRoute",
		Layer:    "domain",
		Evidence: []EvidenceItem{{ID: "e3", Type: "CALLED_BY", Location: "backend/internal/orders/application/service.go:42"}},
	}
	domPlan := FilePlan{
		File:            "backend/internal/orders/domain/order.go",
		Symbol:          "Order.LockRoute",
		Layer:           "domain",
		Action:          domain.ActionModify,
		ProposedChanges: []string{"Enforce locked route."},
	}
	if err := validatePlanScopeWithTools(nfcPC, weakIfaceCand, domPlan, nil); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("IMPLEMENTS_INTERFACE alone must NOT prove production call, got %v", err)
	}
	if err := validatePlanScopeWithTools(nfcPC, emptyLocCand, domPlan, nil); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("empty-location CALLED_BY must NOT prove production call, got %v", err)
	}
	if err := validatePlanScopeWithTools(nfcPC, provenCallerCand, domPlan, nil); err != nil {
		t.Fatalf("external non-test CALLED_BY location should pass, got %v", err)
	}
	engNoCatalog := FocusedEngine{UltraLight: true}
	_, nfcReserve := engNoCatalog.seedCandidatesWithContext(nfcPC, []Candidate{
		{File: "backend/internal/orders/adapter/postgres/store.go", Layer: "adapter"},
		weakIfaceCand,
	})
	if len(nfcReserve) != 1 || nfcReserve[0].File != weakIfaceCand.File {
		t.Fatalf("expected IMPLEMENTS_INTERFACE domain candidate in reserve for inspection, got %#v", nfcReserve)
	}

	// Priority 2: reload parity with TWO methods in the SAME file (only one called in production).
	sameFileTools := fakeCallerTools{called: map[string]bool{
		"backend/internal/orders/domain/order.go#Order.Approve": true,
	}}
	calledMethodCand := Candidate{File: "backend/internal/orders/domain/order.go", Symbol: "Order.Approve", Layer: "domain", SuggestedAction: domain.ActionModify, Evidence: []EvidenceItem{{ID: "ev1", Type: "TEXT", Location: "backend/internal/orders/domain/order.go:10", Excerpt: "Approve"}}}
	uncalledMethodCand := Candidate{File: "backend/internal/orders/domain/order.go", Symbol: "Order.UnusedHelper", Layer: "domain", SuggestedAction: domain.ActionModify, Evidence: []EvidenceItem{{ID: "ev2", Type: "TEXT", Location: "backend/internal/orders/domain/order.go:30", Excerpt: "UnusedHelper"}}}
	calledPlan := FilePlan{ChangeType: domain.AddTask, ElementID: "T1", File: calledMethodCand.File, Symbol: calledMethodCand.Symbol, Layer: "domain", Action: domain.ActionModify, Summary: "Update Order.Approve", ProposedChanges: []string{"Check locked route in Order.Approve."}, Steps: []string{"Update Order.Approve."}, AcceptanceChecks: []string{"Approved when role matches."}, EvidenceIDs: []string{"ev1"}}
	uncalledPlan := FilePlan{ChangeType: domain.AddTask, ElementID: "T1", File: uncalledMethodCand.File, Symbol: uncalledMethodCand.Symbol, Layer: "domain", Action: domain.ActionModify, Summary: "Update Order.UnusedHelper", ProposedChanges: []string{"Check locked route in Order.UnusedHelper."}, Steps: []string{"Update Order.UnusedHelper."}, AcceptanceChecks: []string{"Helper runs."}, EvidenceIDs: []string{"ev2"}}

	// Before reload (using live ProductionCallerCatalog): Approve passes, UnusedHelper rejected.
	if err := validatePlanScopeWithTools(swPC, calledMethodCand, calledPlan, sameFileTools); err != nil {
		t.Fatalf("before reload: expected called Order.Approve to pass, got %v", err)
	}
	if err := validatePlanScopeWithTools(swPC, uncalledMethodCand, uncalledPlan, sameFileTools); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("before reload: expected uncalled Order.UnusedHelper to be rejected, got %v", err)
	}

	// After reload (using persisted sessionCallerCatalog with file+symbol): exact same decision!
	reloadedCatalog := sessionCallerCatalog{
		targets: []CalledTarget{{File: "backend/internal/orders/domain/order.go", Symbol: "Order.Approve"}},
	}
	if err := validatePlanScopeWithTools(swPC, calledMethodCand, calledPlan, reloadedCatalog); err != nil {
		t.Fatalf("after reload: expected called Order.Approve to pass, got %v", err)
	}
	if err := validatePlanScopeWithTools(swPC, uncalledMethodCand, uncalledPlan, reloadedCatalog); !errors.Is(err, ErrAgentPlanIncomplete) {
		t.Fatalf("after reload: expected uncalled Order.UnusedHelper in same file to stay rejected, got %v", err)
	}

	// Priority 3: Switch seeding selects domain test regardless of ranking order (above vs below implementation).
	dddEng := FocusedEngine{UltraLight: true, Tools: sameFileTools}
	orderTestBelow := []Candidate{
		{File: "backend/internal/orders/adapter/postgres/store.go", Layer: "adapter"},
		calledMethodCand,
		{File: "backend/internal/orders/domain/order_test.go", Layer: "test"},
		{File: "backend/test/integration/operations_test.go", Layer: "test"},
	}
	orderTestAbove := []Candidate{
		{File: "backend/internal/orders/domain/order_test.go", Layer: "test"},
		{File: "backend/internal/orders/adapter/postgres/store.go", Layer: "adapter"},
		calledMethodCand,
		{File: "backend/test/integration/operations_test.go", Layer: "test"},
	}
	for name, cands := range map[string][]Candidate{"test_below": orderTestBelow, "test_above": orderTestAbove} {
		seeds, _ := dddEng.seedCandidatesWithContext(swPC, cands)
		gotDom, gotDomTest := false, false
		for _, s := range seeds {
			if s.File == "backend/internal/orders/domain/order.go" {
				gotDom = true
			}
			if s.File == "backend/internal/orders/domain/order_test.go" {
				gotDomTest = true
			}
		}
		if !gotDom || !gotDomTest {
			t.Fatalf("%s: expected both domain/order.go and domain/order_test.go in Switch seeds, got %#v", name, seeds)
		}
	}
}

// A seeded unit test of a domain package brings the top-ranked production
// file of its package. A domain file whose package test is not seeded stays
// in reserve, and a file production does not reach is never seeded.
func TestLightSeedsPairDomainTestWithItsPackage(t *testing.T) {
	backend := func(file, layer string) Candidate { return Candidate{File: file, Module: "backend", Layer: layer} }
	form := Candidate{File: "frontend/features/settings/settings-form.tsx", Module: "frontend", Layer: "frontend"}
	test := backend("backend/internal/masterdata/domain/settings_test.go", "domain")
	readme := Candidate{File: "README.md", Layer: "documentation"}
	store := backend("backend/internal/masterdata/adapter/postgres/settings.go", "adapter")
	rule := backend("backend/internal/masterdata/domain/settings.go", "domain")
	other := backend("backend/internal/finance/domain/finance.go", "domain")
	mig := backend("backend/migrations/000003_settings.up.sql", "persistence")
	files := func(cs []Candidate) map[string]bool {
		out := map[string]bool{}
		for _, c := range cs {
			out[c.File] = true
		}
		return out
	}
	reached := fakeReachTools{production: map[string]bool{store.File: true, rule.File: true, other.File: true}}
	e := FocusedEngine{UltraLight: true, Tools: reached}
	initial, reserve := e.seedCandidatesWithContext(nil, []Candidate{form, test, readme, store, other, rule, mig})
	got := files(initial)
	if !got[test.File] || !got[rule.File] || got[other.File] || !files(reserve)[other.File] {
		t.Fatalf("domain test must bring its own package file only: initial=%v reserve=%v", got, files(reserve))
	}
	initial, _ = e.seedCandidatesWithContext(nil, []Candidate{form, readme, store, mig, rule})
	if files(initial)[rule.File] {
		t.Fatalf("a domain file without a seeded package test is not seeded: %v", files(initial))
	}
	unreached := FocusedEngine{UltraLight: true, Tools: fakeReachTools{production: map[string]bool{store.File: true, rule.File: false}}}
	initial, _ = unreached.seedCandidatesWithContext(nil, []Candidate{form, test, readme, store, rule, mig})
	if files(initial)[rule.File] {
		t.Fatalf("an unreached domain file was seeded: %v", files(initial))
	}
}
