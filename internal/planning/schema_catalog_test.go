package planning

import (
	"errors"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

var schemaTestMigrations = map[string]string{
	"backend/migrations/000002_masterdata.up.sql": `
CREATE TABLE units (id uuid PRIMARY KEY, code text NOT NULL UNIQUE CHECK (code = upper(btrim(code))), active boolean NOT NULL DEFAULT true);
-- products are sold and purchased
CREATE TABLE products (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    sku text NOT NULL UNIQUE CHECK (sku = upper(btrim(sku))),
    unit_id uuid NOT NULL REFERENCES units(id),
    sale_price numeric(19,2) NOT NULL DEFAULT 0 CHECK (sale_price >= 0),
    active boolean NOT NULL DEFAULT true,
    legacy_code text
);
CREATE TABLE users (id uuid PRIMARY KEY, role text NOT NULL);`,
	"backend/migrations/000005_operations.up.sql": `
CREATE TABLE purchase_requests (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), document_no text NOT NULL UNIQUE,
 creator_id uuid NOT NULL REFERENCES users(id), reviewer_id uuid REFERENCES users(id),
 status text NOT NULL CHECK(status IN('DRAFT','SUBMITTED','APPROVED','REJECTED')),
 reason text, version integer NOT NULL DEFAULT 1
);
CREATE TABLE purchase_request_lines (
 id uuid PRIMARY KEY, purchase_request_id uuid NOT NULL REFERENCES purchase_requests(id) ON DELETE CASCADE,
 product_id uuid NOT NULL REFERENCES products(id), quantity numeric(19,4) NOT NULL CHECK(quantity>0), UNIQUE(purchase_request_id,product_id)
);
CREATE TABLE purchase_orders (id uuid PRIMARY KEY, purchase_request_id uuid NOT NULL REFERENCES purchase_requests(id), creator_id uuid REFERENCES users(id), status text NOT NULL);
CREATE TABLE audit_logs (id uuid PRIMARY KEY, action text NOT NULL, actor_id uuid REFERENCES users(id), entity_id uuid, CONSTRAINT audit_fk FOREIGN KEY (entity_id) REFERENCES purchase_requests(id));`,
	"backend/migrations/000006_tweaks.up.sql": `
ALTER TABLE products ADD COLUMN IF NOT EXISTS barcode text;
ALTER TABLE products DROP COLUMN legacy_code;
ALTER TABLE products ALTER COLUMN sale_price TYPE numeric(21,2);
ALTER TABLE units RENAME COLUMN code TO unit_code;
ALTER TABLE products DROP CONSTRAINT IF EXISTS products_sku_check;`,
	"backend/migrations/000006_tweaks.down.sql": `ALTER TABLE products ADD COLUMN legacy_code text;`,
	"backend/README.md":                         `CREATE TABLE ignored (id uuid);`,
}

func schemaTestTable(t *testing.T, tables []SchemaTable, name string) SchemaTable {
	t.Helper()
	for _, table := range tables {
		if table.Name == name {
			return table
		}
	}
	t.Fatalf("table %s missing from %v", name, tables)
	return SchemaTable{}
}

func TestParseSchemaTablesReplaysForwardMigrations(t *testing.T) {
	tables := ParseSchemaTables(schemaTestMigrations)
	for _, table := range tables {
		if table.Name == "ignored" {
			t.Fatal("non-migration DDL must be ignored")
		}
	}
	products := schemaTestTable(t, tables, "products")
	if _, ok := products.column("legacy_code"); ok {
		t.Fatal("DROP COLUMN must remove legacy_code (down migrations are ignored)")
	}
	if c, ok := products.column("barcode"); !ok || c.Type != "text" {
		t.Fatalf("ADD COLUMN IF NOT EXISTS barcode missing: %+v", products.Columns)
	}
	if c, _ := products.column("sale_price"); c.Type != "numeric(21,2)" {
		t.Fatalf("ALTER COLUMN TYPE not applied: %+v", c)
	}
	if c, _ := products.column("active"); c.Type != "boolean" {
		t.Fatalf("active type = %q", c.Type)
	}
	if c, _ := products.column("unit_id"); c.References != "units" {
		t.Fatalf("inline FK missing: %+v", c)
	}
	if _, ok := products.column("status"); ok {
		t.Fatal("products has no status column")
	}
	units := schemaTestTable(t, tables, "units")
	if _, ok := units.column("unit_code"); !ok {
		t.Fatalf("RENAME COLUMN not applied: %+v", units.Columns)
	}
	lines := schemaTestTable(t, tables, "purchase_request_lines")
	for _, c := range lines.Columns {
		if c.Name == "unique" || c.Name == "check" {
			t.Fatalf("table constraint parsed as column: %+v", lines.Columns)
		}
	}
	if c, _ := lines.column("purchase_request_id"); c.References != "purchase_requests" {
		t.Fatalf("FK with ON DELETE missing: %+v", c)
	}
	audit := schemaTestTable(t, tables, "audit_logs")
	if c, _ := audit.column("entity_id"); c.References != "purchase_requests" {
		t.Fatalf("table-level FOREIGN KEY missing: %+v", audit.Columns)
	}
}

func schemaTestBundle() EvidenceBundle {
	return EvidenceBundle{Changes: []ChangeInput{{
		ChangeType: domain.AddTask,
		ElementID:  "CheckProducts",
		Candidates: []Candidate{{
			File:     "backend/internal/purchasing/adapter/postgres/store.go",
			Evidence: []EvidenceItem{{Excerpt: "UPDATE purchase_requests SET status=$1, reviewer_id=$2 WHERE id=$3 AND version=$4; SELECT version FROM purchase_requests"}},
		}},
	}}}
}

func TestSchemaTablesForBundleFollowsLineTablesAndReferences(t *testing.T) {
	selected := schemaTablesForBundle(schemaTestBundle(), ParseSchemaTables(schemaTestMigrations))
	var names []string
	for _, table := range selected {
		names = append(names, table.Name)
	}
	got := "," + strings.Join(names, ",") + ","
	for _, want := range []string{"purchase_requests", "purchase_request_lines", "products"} {
		if !strings.Contains(got, ","+want+",") {
			t.Fatalf("selected %s, want %s included", got, want)
		}
	}
	for _, unwanted := range []string{"users", "purchase_orders"} {
		if strings.Contains(got, ","+unwanted+",") {
			t.Fatalf("selected %s, %s should not be included", got, unwanted)
		}
	}
	plans := SchemaContextPlans(schemaTestBundle(), ParseSchemaTables(schemaTestMigrations))
	if len(plans) == 0 || plans[0].Action != domain.ActionNoAction {
		t.Fatalf("schema context must be NO_ACTION contracts: %+v", plans)
	}
	joined := ""
	for _, p := range plans {
		joined += strings.Join(p.Assumptions, "\n")
	}
	if !strings.Contains(joined, "products(") || !strings.Contains(joined, "active boolean") {
		t.Fatalf("schema facts missing products.active: %s", joined)
	}
}

type schemaTestTools struct {
	SourceTools
	tables []SchemaTable
	idents map[string]bool
}

func (s schemaTestTools) SchemaTables() []SchemaTable { return s.tables }
func (s schemaTestTools) ContainsSourceIdentifier(name string) bool {
	return s.idents[name]
}

type schemaTestToolsWithoutCatalog struct{ SourceTools }

func schemaPlan(steps ...string) FilePlan {
	return FilePlan{File: "backend/internal/purchasing/adapter/postgres/store.go", Layer: "infrastructure", Action: domain.ActionModify, Steps: steps}
}

func TestValidatePlanSchemaRejectsInventedColumns(t *testing.T) {
	tools := schemaTestTools{tables: ParseSchemaTables(schemaTestMigrations), idents: map[string]bool{"reviewer_id": true}}
	cases := map[string]string{
		"dotted":         "Reject when any products.status equals 'INACTIVE'.",
		"entity literal": "If any product status is not 'active', reject the request.",
		"select join":    "Run `SELECT status FROM purchase_request_lines JOIN products ON products.id = product_id WHERE purchase_request_id=$1`.",
		"update set":     "UPDATE purchase_requests SET status='REJECTED', rejection_note=$2 WHERE id=$1",
		"insert cols":    "INSERT INTO audit_logs (action, entity_id, actor_name) VALUES ($1,$2,$3)",
		"backticked":     "Assert the `review_reason` contains the automatic message.",
		"named table":    "For each line, query the `products` table to check if the product is active (e.g., `status = 'ACTIVE'`).",
		"from clause":    "Read the rows FROM products where status = 'INACTIVE'.",
	}
	for name, step := range cases {
		err := validatePlanSchema(schemaPlan(step), tools, "")
		if err == nil || !errors.Is(err, ErrAgentPlanIncomplete) {
			t.Fatalf("%s: expected schema rejection, got %v", name, err)
		}
		if !strings.Contains(err.Error(), "Existing columns") && !strings.Contains(err.Error(), "Unknown identifier") {
			t.Fatalf("%s: issue must guide the rewrite: %v", name, err)
		}
	}
}

func TestValidatePlanSchemaAcceptsRealReferences(t *testing.T) {
	tools := schemaTestTools{tables: ParseSchemaTables(schemaTestMigrations), idents: map[string]bool{"reviewer_id": true, "is_inactive": true}}
	valid := []string{
		"Query `SELECT p.active FROM purchase_request_lines l JOIN products p ON p.id = l.product_id WHERE l.purchase_request_id=$1`.",
		"SELECT bool_and(products.active) FROM purchase_request_lines JOIN products ON products.id = purchase_request_lines.product_id",
		"UPDATE purchase_requests SET status=$1, reviewer_id=$2, reason=$3, version=version+1 WHERE id=$4",
		"If any product is inactive (products.active = false), set purchase_requests.reason.",
		"Edit backend/internal/masterdata/products.go and call products.List(ctx) unchanged.",
		"Keep the purchase request status = 'SUBMITTED' precondition.",
		"Add a migration: ALTER TABLE purchase_requests ADD COLUMN review_reason text; then set purchase_requests.review_reason.",
		"Use the helper `is_inactive` and the new flag `auto_rejected_flag`.",
		"Query the `products` table for active = true and keep status = 'SUBMITTED' on the request.",
		"Reject the request with inactive products and set status = 'REJECTED' in the `products` check branch.",
		"Join `products` and `purchase_requests`, then require status = 'SUBMITTED'.",
		"Check the products of every line; status = 'SUBMITTED' stays the precondition.",
	}
	for _, step := range valid {
		if err := validatePlanSchema(schemaPlan(step), tools, ""); err != nil {
			t.Fatalf("false positive for %q: %v", step, err)
		}
	}
	noAction := schemaPlan("products.status")
	noAction.Action = domain.ActionNoAction
	if err := validatePlanSchema(noAction, tools, ""); err != nil {
		t.Fatalf("NO_ACTION plans are not schema-checked: %v", err)
	}
	if err := validatePlanSchema(schemaPlan("products.status"), schemaTestToolsWithoutCatalog{}, ""); err != nil {
		t.Fatalf("tools without a catalog skip the check: %v", err)
	}
}

func TestSchemaSourceFilesCoversCommonMigrationLayouts(t *testing.T) {
	files := map[string]string{
		"db/schema.sql":                             "CREATE TABLE accounts (id bigint PRIMARY KEY, name text);",
		"db/migration/V2__add_email.sql":            "ALTER TABLE accounts ADD COLUMN email text;",
		"db/migration/V10__drop_name.sql":           "ALTER TABLE accounts DROP COLUMN name;",
		"db/migration/V1__init.sql":                 "CREATE TABLE accounts (id bigint PRIMARY KEY, name text);",
		"db/migration/U10__undo_drop_name.sql":      "ALTER TABLE accounts ADD COLUMN name text;",
		"db/migration/R__views.sql":                 "CREATE OR REPLACE VIEW v AS SELECT 1;",
		"sql/migrations/20240102_orders.sql":        "-- +goose Up\nCREATE TABLE orders (id bigint PRIMARY KEY, total numeric);\n-- +goose Down\nDROP TABLE orders;",
		"sql/migrations/20240103_orders_status.sql": "-- migrate:up\nALTER TABLE orders ADD COLUMN status text;\n-- migrate:down\nALTER TABLE orders DROP COLUMN status;",
		"internal/store/queries.sql":                "CREATE TEMP TABLE scratch (x int);",
		"db/seeds/001_demo.sql":                     "CREATE TABLE demo (id int);",
		"backend/test/fixtures/001_fixture.sql":     "CREATE TABLE fixture (id int);",
		"backend/migrations/000003_x.down.sql":      "DROP TABLE accounts;",
	}
	order := schemaSourceFiles(files)
	want := []string{"db/schema.sql", "db/migration/V1__init.sql", "db/migration/V2__add_email.sql", "db/migration/V10__drop_name.sql", "sql/migrations/20240102_orders.sql", "sql/migrations/20240103_orders_status.sql", "db/migration/R__views.sql"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("schema source order\n got %v\nwant %v", order, want)
	}
	tables := ParseSchemaTables(files)
	accounts := schemaTestTable(t, tables, "accounts")
	if _, ok := accounts.column("name"); ok {
		t.Fatalf("Flyway V10 runs after V2 and the undo script is ignored: %+v", accounts.Columns)
	}
	if _, ok := accounts.column("email"); !ok {
		t.Fatalf("V2 column missing: %+v", accounts.Columns)
	}
	orders := schemaTestTable(t, tables, "orders")
	if _, ok := orders.column("status"); !ok {
		t.Fatalf("goose/dbmate down sections must not undo the up section: %+v", orders.Columns)
	}
	for _, table := range tables {
		if table.Name == "scratch" || table.Name == "demo" || table.Name == "fixture" {
			t.Fatalf("non-schema SQL parsed: %s", table.Name)
		}
	}
}
