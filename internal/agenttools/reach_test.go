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
// wiring through function values: main reaches the middleware it registers
// and, transitively, the service its handler imports; a package only its
// tests import is unreached, and so is a package only unreached code imports;
// a fake that a test of another package imports, and what the fake imports,
// are test infrastructure and unknown; a package of another module in the
// snapshot is reached through main, while a library module without an entry
// point is unknown. A handler test with a
// zero handler does not reach the store, and an integration test that
// imports the store does.
func TestSnapshotReachFollowsGoImports(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"svc/go.mod": "module example.com/svc\n\ngo 1.22\n",
		"svc/cmd/api/main.go": `package main

import (
	"example.com/lib/wire"
	"example.com/svc/internal/orders/adapter/http"
	"example.com/svc/internal/orders/adapter/store"
	"example.com/svc/internal/platform/mw"
)

func main() { _ = mw.Wrap; _ = http.Handler{}; _ = store.Store{}; wire.Up() }
`,
		"svc/internal/orders/orderstest/fake.go": `package orderstest

import (
	"example.com/svc/internal/fixtures"
	"example.com/svc/internal/orders/app"
)

type Fake struct{ app.Store }

func Seed() { fixtures.Load() }
`,
		"svc/internal/fixtures/fixtures.go": "package fixtures\n\nfunc Load() {}\n",
		"svc/internal/orders/app/service_test.go": `package app_test

import (
	"testing"

	"example.com/svc/internal/orders/orderstest"
)

func TestService(t *testing.T) { orderstest.Seed() }
`,
		"svc/internal/legacy/legacy.go":              "package legacy\n\nimport \"example.com/svc/internal/helper\"\n\nfunc Old() { helper.Help() }\n",
		"svc/internal/helper/helper.go":              "package helper\n\nfunc Help() {}\n",
		"lib/go.mod":                                 "module example.com/lib\n\ngo 1.22\n",
		"lib/wire/wire.go":                           "package wire\n\nfunc Up() {}\n",
		"lib/codec/codec.go":                         "package codec\n\nfunc Encode() {}\n",
		"lib/codec/codec_test.go":                    "package codec\n\nimport \"testing\"\n\nfunc TestEncode(t *testing.T) { Encode() }\n",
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
	reachedBy := func(file string) bool {
		reached, known := s.ProductionReach(file)
		return known && reached
	}
	unreached := func(file string) bool {
		reached, known := s.ProductionReach(file)
		return known && !reached
	}
	for _, file := range []string{
		"svc/cmd/api/main.go",
		"svc/internal/platform/mw/mw.go",
		"svc/internal/orders/adapter/store/store.go",
		"svc/internal/orders/adapter/http/handler.go",
		"svc/internal/orders/app/service.go",
		"lib/wire/wire.go",
	} {
		if !reachedBy(file) {
			t.Fatalf("an entry point reaches %s through production imports", file)
		}
	}
	for _, file := range []string{
		"svc/internal/orders/domain/order.go",
		"svc/internal/legacy/legacy.go",
		"svc/internal/helper/helper.go",
	} {
		if !unreached(file) {
			t.Fatalf("no entry point reaches %s", file)
		}
	}
	for _, file := range []string{
		"svc/internal/orders/orderstest/fake.go",
		"svc/internal/fixtures/fixtures.go",
		"lib/codec/codec.go",
		"svc/internal/orders/domain/order_test.go",
		"web/panel.tsx",
		"missing.go",
	} {
		if _, known := s.ProductionReach(file); known {
			t.Fatalf("%s: test infrastructure, a library without an entry point, a test file and a file outside the Go import graph are unknown", file)
		}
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
	if got, known := reach("lib/codec/codec_test.go"); !known || !got["lib/codec/codec.go"] || len(got) != 1 {
		t.Fatalf("a library test reaches its own package: %v %v", got, known)
	}
}
