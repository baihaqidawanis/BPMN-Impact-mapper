package planning

import (
	"strings"
	"testing"
)

func TestParseHTTPErrorContractsFindsThrownStatusErrors(t *testing.T) {
	files := map[string]string{
		"web/lib/http.ts": `export class RequestFailure extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}
export async function call<T>(path: string): Promise<T> {
  const r = await fetch(path);
  if (!r.ok) throw new RequestFailure(r.status, "failed");
  return r.json();
}`,
		"web/lib/other.ts": `export class ParseError extends Error {
  constructor(message: string) { super(message); }
}
export function parse(s: string) { throw new ParseError(s); }`,
		"web/lib/unused.ts": `export class UnusedError extends Error {
  status = 0;
}
export function noop() {}`,
		"web/features/orders/panel.tsx":    `import { call, RequestFailure } from "@/lib/http";`,
		"web/features/orders/helper.ts":    `import { call } from "../../lib/http";`,
		"web/features/orders/unrelated.ts": `import { parse } from "@/lib/other";`,
		"node_modules/x/index.ts": `export class VendorError extends Error { status = 1 }
export function v() { throw new VendorError(); }`,
	}
	got := ParseHTTPErrorContracts(files)
	if len(got) != 1 {
		t.Fatalf("want one contract, got %+v", got)
	}
	c := got[0]
	if c.File != "web/lib/http.ts" || c.Class != "RequestFailure" || c.StatusField != "status" || strings.Join(c.Throwers, ",") != "call" {
		t.Fatalf("unexpected contract %+v", c)
	}
	if strings.Join(c.Importers, ",") != "web/features/orders/helper.ts,web/features/orders/panel.tsx" {
		t.Fatalf("importers %v", c.Importers)
	}
}

func TestHTTPErrorContextPlansOnlyForImportingCandidates(t *testing.T) {
	contracts := []HTTPErrorContract{{File: "web/lib/http.ts", Class: "RequestFailure", StatusField: "status", Throwers: []string{"call"}, Importers: []string{"web/features/orders/panel.tsx"}}}
	with := EvidenceBundle{Changes: []ChangeInput{{Candidates: []Candidate{{File: "web/features/orders/panel.tsx"}}}}}
	without := EvidenceBundle{Changes: []ChangeInput{{Candidates: []Candidate{{File: "backend/store.go"}}}}}
	if plans := HTTPErrorContextPlans(without, contracts); len(plans) != 0 {
		t.Fatalf("contract shown without an importing candidate: %+v", plans)
	}
	plans := HTTPErrorContextPlans(with, contracts)
	if len(plans) != 1 || plans[0].File != "web/lib/http.ts" || !strings.Contains(plans[0].Assumptions[0], "`RequestFailure`") || !strings.Contains(plans[0].Assumptions[0], "`status` member") || !strings.Contains(plans[0].TargetBehavior, "read-only") {
		t.Fatalf("unexpected context %+v", plans)
	}
}
