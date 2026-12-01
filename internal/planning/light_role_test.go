package planning

import "testing"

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
