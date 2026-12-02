package agenttools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSnapshotSchemaTablesAndSourceIdentifiers(t *testing.T) {
	snapshot := &Snapshot{files: map[string]string{
		"db/migrations/000001_init.up.sql":   "CREATE TABLE products (id uuid PRIMARY KEY, active boolean NOT NULL);",
		"db/migrations/000001_init.down.sql": "DROP TABLE products;",
		"internal/store.go":                  "func load() { row.Scan(&p.IsActive); _ = \"reviewer_id\" }",
		"docs/notes.md":                      "the `review_reason` column",
	}}
	tables := snapshot.SchemaTables()
	if len(tables) != 1 || tables[0].Name != "products" || len(tables[0].Columns) != 2 {
		t.Fatalf("unexpected schema: %+v", tables)
	}
	if !snapshot.ContainsSourceIdentifier("reviewer_id") || !snapshot.ContainsSourceIdentifier("IsActive") {
		t.Fatal("identifiers in source files must be found")
	}
	if snapshot.ContainsSourceIdentifier("review_reason") {
		t.Fatal("documentation must not vouch for identifiers")
	}
	if snapshot.ContainsSourceIdentifier("reviewer") {
		t.Fatal("identifier lookup must match whole identifiers only")
	}
}

// TestSchemaTablesOnLocalCaseStudy reads the case-study migrations when they
// exist locally (read-only) and checks the facts the Switch regression missed.
func TestSchemaTablesOnLocalCaseStudy(t *testing.T) {
	dir := filepath.Join("C:\\", "Simple-ERP", "backend", "migrations")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Skip("case-study migrations not available")
	}
	files := map[string]string{}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files["backend/migrations/"+entry.Name()] = string(data)
	}
	snapshot := &Snapshot{files: files}
	columns := map[string]map[string]string{}
	for _, table := range snapshot.SchemaTables() {
		columns[table.Name] = map[string]string{}
		for _, c := range table.Columns {
			columns[table.Name][c.Name] = c.Type
		}
	}
	if columns["products"]["active"] != "boolean" {
		t.Fatalf("products.active should be boolean: %v", columns["products"])
	}
	if _, ok := columns["products"]["status"]; ok {
		t.Fatal("products has no status column")
	}
	for _, c := range []string{"creator_id", "reviewer_id", "reason", "version", "status"} {
		if _, ok := columns["purchase_requests"][c]; !ok {
			t.Fatalf("purchase_requests.%s missing: %v", c, columns["purchase_requests"])
		}
	}
	if _, ok := columns["purchase_request_lines"]["product_id"]; !ok {
		t.Fatalf("purchase_request_lines.product_id missing: %v", columns["purchase_request_lines"])
	}
}
