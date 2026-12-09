package agenttools_test

import (
	"testing"
)

// A script file's path literals select the routes the Go code registers
// (method prefixes, parameters, a mounted router and an inline group); the
// handlers' calls are followed by name to the store, and a constant the
// script holds that names no route adds nothing. A file without a route
// match, a test and a Go file have no client reach.
func TestSnapshotClientReachFollowsRoutes(t *testing.T) {
	s := writeSnapshot(t, map[string]string{
		"svc/go.mod":                      "module example.com/svc\n\ngo 1.22\n",
		"svc/cmd/api/main.go":             "package main\n\nimport (\n\t\"example.com/svc/internal/orders\"\n\t\"example.com/svc/internal/masters\"\n)\n\ntype router interface{ Mount(string, any); Route(string, func(router)); Post(string, any) }\n\nfunc main() {\n\tvar r router\n\th := orders.Handler{}\n\tm := masters.Handler{}\n\tr.Mount(\"/master-data\", auth(m.Routes()))\n\tr.Route(\"/orders\", func(r router) { r.Post(\"/{id}/cancel\", h.Cancel) })\n\tr.Post(\"POST /orders/{id}/issue\", h.Issue)\n}\n\nfunc auth(x any) any { return x }\n",
		"svc/internal/orders/handler.go":  "package orders\n\ntype Handler struct{ s Service }\n\nfunc (h Handler) Cancel() { h.s.CancelOrder() }\n\nfunc (h Handler) Issue() { h.s.IssueOrder() }\n",
		"svc/internal/orders/service.go":  "package orders\n\ntype Port interface{ CancelOrder(); IssueOrder() }\n\ntype Service struct{ store Port }\n\nfunc (s Service) CancelOrder() { s.store.CancelOrder() }\n\nfunc (s Service) IssueOrder() { s.store.IssueOrder() }\n",
		"svc/internal/orders/store.go":    "package orders\n\ntype Store struct{}\n\nfunc (Store) CancelOrder() { lock() }\n\nfunc (Store) IssueOrder() {}\n\nfunc lock() {}\n",
		"svc/internal/masters/handler.go": "package masters\n\ntype Handler struct{}\n\ntype mux interface{ Post(string, any) }\n\nfunc (h Handler) Routes() any {\n\tvar r mux\n\tr.Post(\"/{kind}\", h.create)\n\treturn r\n}\n\nfunc (h Handler) create() { NewRecord() }\n\nfunc NewRecord() {}\n",
		"web/features/orders/panel.tsx":   "import { api } from \"@/lib/api\";\nconst base = \"/orders\";\nexport function Panel({ id }: { id: string }) { return <button onClick={() => api(`${base}/${id}/cancel`, { method: \"POST\" })} className={`px-2 ${id}`}>x</button>; }\n",
		"web/features/masters/panel.tsx":  "export const load = (kind: string) => api(`/master-data/${kind}`);\n",
		"web/features/home/page.tsx":      "export const go = () => location.assign(\"/home\");\n",
		"web/tests/panel.test.tsx":        "import { Panel } from \"../features/orders/panel\";\nit(\"x\", () => api(\"/orders/1/cancel\"));\n",
	})
	reach, known := s.ClientReach("web/features/orders/panel.tsx")
	if !known {
		t.Fatal("the orders panel calls a registered route")
	}
	store := reach["svc/internal/orders/store.go"]
	if !store["CancelOrder"] || !store["lock"] || store["IssueOrder"] {
		t.Fatalf("cancel reaches the store's CancelOrder and its helper, not IssueOrder: %v", reach)
	}
	if !reach["svc/internal/orders/handler.go"]["Cancel"] {
		t.Fatalf("the handler itself is reached: %v", reach)
	}
	masters, known := s.ClientReach("web/features/masters/panel.tsx")
	if !known || !masters["svc/internal/masters/handler.go"]["NewRecord"] {
		t.Fatalf("the mounted router's route carries the mount path: %v %v", known, masters)
	}
	for _, file := range []string{"web/features/home/page.tsx", "web/tests/panel.test.tsx", "svc/internal/orders/store.go"} {
		if got, known := s.ClientReach(file); known || got != nil {
			t.Fatalf("%s has no client reach: %v", file, got)
		}
	}
	if got := s.ClientFilesReaching("svc/internal/orders/store.go", "CancelOrder"); len(got) != 1 || got[0] != "web/features/orders/panel.tsx" {
		t.Fatalf("only the orders panel (not its test) reaches CancelOrder: %v", got)
	}
	if got := s.ClientFilesReaching("svc/internal/orders/store.go", "IssueOrder"); len(got) != 0 {
		t.Fatalf("no script file reaches IssueOrder: %v", got)
	}
}
