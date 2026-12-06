package planning

import (
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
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

func TestHTTPErrorIssuesRejectTransportStatusInThrowingClientCallers(t *testing.T) {
	contracts := []HTTPErrorContract{{File: "web/lib/http.ts", Class: "RequestFailure", StatusField: "status", Throwers: []string{"call"},
		Importers: []string{"web/features/orders/panel.tsx", "web/features/orders/raw.tsx"}, DirectTransport: []string{"web/features/orders/raw.tsx"}}}
	plan := FilePlan{File: "web/features/orders/panel.tsx", Action: domain.ActionModify, Summary: "Handle the conflict.",
		Steps: []string{"In the submit handler, add a check for `response.status === 409` and reload the order."}}
	issues := httpErrorIssues(plan, contracts)
	if len(issues) != 1 || !strings.Contains(issues[0], "`RequestFailure`") || !strings.Contains(issues[0], "`response.status`") {
		t.Fatalf("issues = %#v", issues)
	}
	for name, mutate := range map[string]func(*FilePlan){
		"direct transport file": func(p *FilePlan) { p.File = "web/features/orders/raw.tsx" },
		"not an importer":       func(p *FilePlan) { p.File = "web/features/billing/panel.tsx" },
		"describes the client":  func(p *FilePlan) { p.Steps = []string{"`call()` throws when response.ok is false, so catch it."} },
		"names the error class": func(p *FilePlan) { p.Steps = []string{"Catch RequestFailure instead of reading response.status."} },
		"no action":             func(p *FilePlan) { p.Action = domain.ActionNoAction },
		"uses the error member": func(p *FilePlan) { p.Steps = []string{"Catch the error and check err.status === 409."} },
	} {
		p := plan
		p.Steps = append([]string(nil), plan.Steps...)
		mutate(&p)
		if got := httpErrorIssues(p, contracts); len(got) != 0 {
			t.Errorf("%s: unexpected issues %#v", name, got)
		}
	}
	files := map[string]string{
		"web/lib/http.ts": "export class RequestFailure extends Error {\n  constructor(public readonly status: number) { super(); }\n}\nexport async function call(p: string) { const r = await fetch(p); if (!r.ok) throw new RequestFailure(r.status); }\n",
		"web/a/panel.tsx": `import { call } from "@/lib/http";`,
		"web/a/raw.tsx":   "import { call } from \"@/lib/http\";\nconst r = await fetch(\"/x\");",
	}
	got := ParseHTTPErrorContracts(files)
	if len(got) != 1 || strings.Join(got[0].DirectTransport, ",") != "web/a/raw.tsx" {
		t.Fatalf("direct transport = %+v", got)
	}
}
