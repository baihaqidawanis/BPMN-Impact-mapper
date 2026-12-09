package agenttools

import "testing"

// Production code names a function by a call, a method value or an
// interface method; a method only tests call is named by none. A production
// file that does not parse leaves the fact unknown.
func TestSnapshotGoProductionNameUse(t *testing.T) {
	s := &Snapshot{files: map[string]string{
		"svc/internal/ledger/domain/ledger.go": `package domain

type Invoice struct{ Outstanding int64 }

func (i Invoice) ApplyPayment(amount int64) Invoice { i.Outstanding -= amount; return i }

func (i Invoice) ReversePayment(amount int64) Invoice { i.Outstanding += amount; return i }

func ExactMatch(a, b int64) bool { return a == b }

type Payer interface{ Settle(int64) }

func (i Invoice) Settle(int64) {}
`,
		"svc/internal/ledger/store/store.go": `package store

import "example.com/svc/internal/ledger/domain"

func Post(inv domain.Invoice, a, b int64) func(int64) domain.Invoice {
	_ = domain.ExactMatch(a, b)
	return inv.ReversePayment
}
`,
		"svc/internal/ledger/domain/ledger_test.go": `package domain

import "testing"

func TestApply(t *testing.T) { _ = Invoice{}.ApplyPayment(1) }
`,
	}}
	for name, want := range map[string]bool{"ExactMatch": true, "ReversePayment": true, "Settle": true, "Invoice": true, "ApplyPayment": false} {
		used, known := s.GoProductionNameUse(name)
		if !known || used != want {
			t.Fatalf("%s: used=%v known=%v, want used=%v", name, used, known, want)
		}
	}
	broken := &Snapshot{files: map[string]string{
		"svc/internal/ledger/domain/ledger.go": "package domain\n\nfunc ApplyPayment() {}\n",
		"svc/internal/ledger/store/store.go":   "package store\n\nfunc Post( {\n",
	}}
	if _, known := broken.GoProductionNameUse("ApplyPayment"); known {
		t.Fatal("a production file that does not parse cannot rule a use out")
	}
}

func TestSnapshotSQLTableUse(t *testing.T) {
	s := &Snapshot{files: map[string]string{
		"migrations/0001_init.up.sql": "CREATE TABLE goods_receipts (id text);\nCREATE TABLE stock_movements (id text);",
		"store/inventory.go":          "package store\nconst q = `INSERT INTO stock_movements (id) VALUES ($1)` // goods_receipts_view is not a table\n",
		"store/purchasing.go":         "package store\nconst q = `UPDATE Goods_Receipts SET id = $1`\n",
	}}
	inventory, known := s.SQLTableUse("store/inventory.go")
	if !known || !inventory["stock_movements"] || inventory["goods_receipts"] {
		t.Fatalf("inventory tables = %v (known %t)", inventory, known)
	}
	purchasing, _ := s.SQLTableUse("store/purchasing.go")
	if !purchasing["goods_receipts"] {
		t.Fatalf("a table spelled in another case is a use: %v", purchasing)
	}
	if _, known := s.SQLTableUse("store/missing.go"); known {
		t.Fatal("a file the snapshot does not hold is known")
	}
}
