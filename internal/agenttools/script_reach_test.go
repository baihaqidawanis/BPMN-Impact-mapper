package agenttools_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/agenttools"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/ingest"
)

func writeSnapshot(t *testing.T, files map[string]string) *agenttools.Snapshot {
	t.Helper()
	root := t.TempDir()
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
	return s
}

// A script test reaches what it imports, through relative specifiers and the
// path aliases of the nearest tsconfig.json (JSONC, "@/*" kept intact), and
// transitively through production scripts. Bare packages are outside the
// snapshot, a test helper is followed but not listed, and an end-to-end test
// that imports no script of the snapshot is unknown.
func TestSnapshotScriptReachFollowsImports(t *testing.T) {
	s := writeSnapshot(t, map[string]string{
		"web/tsconfig.json": `{
  // comments and trailing commas are allowed
  "compilerOptions": {
    "paths": { "@/*": ["./*"], },
  },
}`,
		"web/lib/api.ts": "export async function api(path: string) { return fetch(path) }\n",
		"web/features/orders/panel.tsx": `import { useState } from "react";
import { api } from "@/lib/api";
import type { Order } from "./types";
import {
  format,
} from "../shared/format";
export function Panel() { return null }
`,
		"web/features/orders/types.ts":      "export type Order = { id: string }\n",
		"web/features/shared/format.ts":     "export function format() { return \"\" }\n",
		"web/features/orders/workspace.tsx": "import { Panel } from \"./panel\";\nexport const W = () => Panel();\n",
		"web/features/billing/panel.tsx":    "import { api } from \"@/lib/api\";\nexport function Billing() { return api(\"/b\") }\n",
		"web/tests/render.tsx":              "import { render } from \"@testing-library/react\";\nimport { W } from \"@/features/orders/workspace\";\nexport const show = () => render(W());\n",
		"web/tests/orders.test.tsx":         "import { show } from \"./render\";\nimport { it } from \"vitest\";\nit(\"shows\", () => show());\n",
		"web/tests/billing.test.tsx":        "import { Billing } from \"@/features/billing/panel\";\nimport { it } from \"vitest\";\nit(\"bills\", () => Billing());\n",
		"web/e2e/app.spec.ts":               "import { test } from \"@playwright/test\";\ntest(\"app\", async () => {});\n",
	})
	got, known := s.TestReach("web/tests/orders.test.tsx")
	want := map[string]bool{
		"web/features/orders/workspace.tsx": true, "web/features/orders/panel.tsx": true, "web/features/orders/types.ts": true,
		"web/features/shared/format.ts": true, "web/lib/api.ts": true,
	}
	if !known || !reflect.DeepEqual(got, want) {
		t.Fatalf("orders test reach = %v (known %v), want %v", got, known, want)
	}
	if got, known := s.TestReach("web/tests/billing.test.tsx"); !known || got["web/features/orders/panel.tsx"] || !got["web/features/billing/panel.tsx"] {
		t.Fatalf("billing test reaches billing only: %v %v", got, known)
	}
	if _, known := s.TestReach("web/e2e/app.spec.ts"); known {
		t.Fatal("an end-to-end test that imports no script of the snapshot is unknown")
	}
	if _, known := s.TestReach("web/features/orders/panel.tsx"); known {
		t.Fatal("a production script has no test reach")
	}
	tests := s.TestsReaching("web/features/orders/panel.tsx")
	if len(tests) != 1 || tests[0].File != "web/tests/orders.test.tsx" || tests[0].Direct {
		t.Fatalf("one test reaches the panel, through a helper and a workspace (not directly): %+v", tests)
	}
	if tests := s.TestsReaching("web/features/billing/panel.tsx"); len(tests) != 1 || !tests[0].Direct {
		t.Fatalf("the billing test imports its panel directly: %+v", tests)
	}
}

// Go tests that reach a production file are listed with whether they import
// its package directly and which of its functions they call by name. A
// constructor that main also calls is wiring and is not listed.
func TestSnapshotTestsReachingGoFile(t *testing.T) {
	s := writeSnapshot(t, map[string]string{
		"svc/go.mod":                          "module example.com/svc\n\ngo 1.22\n",
		"svc/cmd/api/main.go":                 "package main\n\nimport \"example.com/svc/internal/masters/store\"\n\nfunc main() { _ = store.New() }\n",
		"svc/internal/masters/store/store.go": "package store\n\ntype Store struct{}\n\nfunc New() Store { return Store{} }\n\nfunc (Store) Create() {}\n\nfunc (Store) SetActive() {}\n",
		"svc/internal/masters/app/app.go":     "package app\n\nimport \"example.com/svc/internal/masters/store\"\n\nfunc Use() { store.Store{}.Create() }\n",
		"svc/test/readiness_test.go":          "package test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/svc/internal/masters/store\"\n)\n\nfunc TestReady(t *testing.T) { store.New().Create() }\n",
		"svc/test/app_test.go":                "package test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/svc/internal/masters/app\"\n)\n\nfunc TestApp(t *testing.T) { app.Use() }\n",
	})
	tests := s.TestsReaching("svc/internal/masters/store/store.go")
	if len(tests) != 2 || tests[0].File != "svc/test/app_test.go" || tests[1].File != "svc/test/readiness_test.go" {
		t.Fatalf("both tests reach the store, in path order: %+v", tests)
	}
	if tests[0].Direct || len(tests[0].Calls) != 0 {
		t.Fatalf("the app test reaches the store through app only: %+v", tests[0])
	}
	if !reflect.DeepEqual(tests[0].Through, []string{"Create"}) {
		t.Fatalf("the app test calls app.Use, which calls the store's Create: %+v", tests[0])
	}
	if !tests[1].Direct || !reflect.DeepEqual(tests[1].Calls, []string{"Create"}) || len(tests[1].Through) != 0 {
		t.Fatalf("the readiness test imports the store and calls Create, which is not repeated as reached through: %+v", tests[1])
	}
	if got := s.TestsReaching("svc/test/readiness_test.go"); got != nil {
		t.Fatalf("a test file has no reaching tests: %+v", got)
	}
	if got := s.GoFuncNames("svc/internal/masters/store/store.go"); !reflect.DeepEqual(got, []string{"Create", "New", "SetActive"}) {
		t.Fatalf("declared functions and methods of the store: %v", got)
	}
	if got := s.GoFuncNames("svc/test/readiness_test.go"); got != nil {
		t.Fatalf("a test file is not a production file: %v", got)
	}
}

// A test reaches a store method through a service method of another name
// only when the service's file is inside the test's import reach; wiring
// that main also calls is left out on both steps.
func TestSnapshotTestsReachingThroughService(t *testing.T) {
	s := writeSnapshot(t, map[string]string{
		"svc/go.mod":                        "module example.com/svc\n\ngo 1.22\n",
		"svc/cmd/api/main.go":               "package main\n\nimport (\n\t\"example.com/svc/internal/stock/app\"\n\t\"example.com/svc/internal/stock/store\"\n)\n\nfunc main() { _ = app.New(store.New()) }\n",
		"svc/internal/stock/store/store.go": "package store\n\ntype Store struct{}\n\nfunc New() Store { return Store{} }\n\nfunc (Store) TransitionAdjustment() {}\n\nfunc (Store) PostAdjustment() {}\n",
		"svc/internal/stock/app/service.go": "package app\n\ntype Port interface{ TransitionAdjustment() }\n\ntype Service struct{ store Port }\n\nfunc New(p Port) Service { return Service{store: p} }\n\nfunc (s Service) Transition() { s.store.TransitionAdjustment() }\n",
		"svc/internal/other/other.go":       "package other\n\nfunc Transition() { PostAdjustment() }\n\nfunc PostAdjustment() {}\n",
		"svc/test/operations_test.go":       "package test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/svc/internal/stock/app\"\n\t\"example.com/svc/internal/stock/store\"\n)\n\nfunc TestAdjust(t *testing.T) { app.New(store.New()).Transition() }\n",
	})
	tests := s.TestsReaching("svc/internal/stock/store/store.go")
	if len(tests) != 1 || tests[0].File != "svc/test/operations_test.go" {
		t.Fatalf("the operations test reaches the store: %+v", tests)
	}
	if len(tests[0].Calls) != 0 || !reflect.DeepEqual(tests[0].Through, []string{"TransitionAdjustment"}) {
		t.Fatalf("Transition is reached through the service only, and the unreached package's Transition does not count: %+v", tests[0])
	}
}
