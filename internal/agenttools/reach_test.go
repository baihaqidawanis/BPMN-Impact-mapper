package agenttools_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/agenttools"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/ingest"
)

// Reach comes from Go imports, which hold even where call relations miss
// wiring through function values: main reaches the middleware it registers,
// a package only its tests import is test-only, a handler test with a zero
// handler does not reach the store, and an integration test that imports the
// store does.
func TestSnapshotReachFollowsGoImports(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"svc/go.mod": "module example.com/svc\n\ngo 1.22\n",
		"svc/cmd/api/main.go": `package main

import (
	"example.com/svc/internal/orders/adapter/http"
	"example.com/svc/internal/orders/adapter/store"
	"example.com/svc/internal/platform/mw"
)

func main() { _ = mw.Wrap; _ = http.Handler{}; _ = store.Store{} }
`,
		"svc/internal/platform/mw/mw.go":             "package mw\n\nfunc Wrap() {}\n",
		"svc/internal/platform/mw/mw_test.go":        "package mw\n\nimport \"testing\"\n\nfunc TestWrap(t *testing.T) { Wrap() }\n",
		"svc/internal/orders/domain/order.go":        "package domain\n\ntype Order struct{}\n",
		"svc/internal/orders/domain/order_test.go":   "package domain\n\nimport \"testing\"\n\nfunc TestOrder(t *testing.T) { _ = Order{} }\n",
		"svc/internal/orders/app/service.go":         "package app\n\ntype Store interface{ Save() }\n\ntype Service struct{ S Store }\n",
		"svc/internal/orders/adapter/store/store.go": "package store\n\ntype Store struct{}\n\nfunc (Store) Save() {}\n",
		"svc/internal/orders/adapter/http/handler.go": `package http

import "example.com/svc/internal/orders/app"

type Handler struct{ Svc app.Service }
`,
		"svc/internal/orders/adapter/http/handler_test.go": "package http\n\nimport \"testing\"\n\nfunc TestRole(t *testing.T) { _ = Handler{} }\n",
		"svc/test/flow_test.go": `package test

import (
	"testing"

	"example.com/svc/internal/orders/adapter/store"
)

func TestFlow(t *testing.T) { store.Store{}.Save() }
`,
		"svc/test/files_test.go": "package test\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestFiles(t *testing.T) { _, _ = os.ReadFile(\"x\") }\n",
		"web/panel.tsx":          "export function Panel() { return null }\n",
	}
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := agenttools.New(context.Background(), root, ingest.Options{})
	if err != nil {
		t.Fatal(err)
	}
	testOnly := func(file string) bool {
		production, test, known := s.FileCallers(file)
		return known && production == 0 && test > 0
	}
	if testOnly("svc/internal/platform/mw/mw.go") {
		t.Fatal("main imports mw, so production reaches it")
	}
	if !testOnly("svc/internal/orders/domain/order.go") {
		t.Fatal("only its own test reaches the domain package")
	}
	if testOnly("svc/cmd/api/main.go") || testOnly("svc/internal/orders/adapter/store/store.go") {
		t.Fatal("entry points and wired adapters are production code")
	}
	if _, _, known := s.FileCallers("web/panel.tsx"); known {
		t.Fatal("the Go import graph holds no facts on other languages")
	}
	reach := func(file string) (map[string]bool, bool) { return s.TestReach(file) }
	if got, known := reach("svc/internal/orders/adapter/http/handler_test.go"); !known || got["svc/internal/orders/adapter/store/store.go"] || !got["svc/internal/orders/app/service.go"] {
		t.Fatalf("handler test reaches its package and imports, not the store: %v %v", got, known)
	}
	if got, known := reach("svc/test/flow_test.go"); !known || !got["svc/internal/orders/adapter/store/store.go"] {
		t.Fatalf("integration test imports the store: %v %v", got, known)
	}
	if _, known := reach("svc/test/files_test.go"); known {
		t.Fatal("a test that imports no module package is checked from outside: unknown")
	}
}
