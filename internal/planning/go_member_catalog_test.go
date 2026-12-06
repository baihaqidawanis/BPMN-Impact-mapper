package planning

import (
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func goMemberFixture() map[string]string {
	return map[string]string{
		"backend/go.mod": "module example.com/shop\n\ngo 1.22\n",
		"backend/internal/orders/app/service.go": `package app

type Document struct {
	ID     string
	Status string
}

type Audited struct {
	Document
	By string
}
`,
		"backend/internal/orders/app/methods.go": `package app

func (d *Document) Approve() {}
`,
		"backend/internal/orders/store/store.go": `package store

import (
	"context"

	"example.com/shop/internal/orders/app"
)

func Load(ctx context.Context) error {
	var d app.Document
	a := &app.Audited{}
	_ = a
	_ = d
	return nil
}

func Other(items []app.Document) {
	for _, x := range items {
		_ = x
	}
	var r app.Document
	_ = r
}

func Shadow() {
	r := make(map[string]int)
	_ = r
}
`,
	}
}

func goMemberPlan(text string) FilePlan {
	return FilePlan{
		File:            "backend/internal/orders/store/store.go",
		Action:          domain.ActionModify,
		Summary:         "Update the reject query.",
		Steps:           []string{text},
		ProposedChanges: []string{"Keep the transaction."},
	}
}

func TestGoMemberIssuesRejectsMissingField(t *testing.T) {
	idx := ParseGoMembers(goMemberFixture())
	issues := goMemberIssues(goMemberPlan("Write d.Reason into the reject statement after checking d.Status."), idx)
	if len(issues) != 1 {
		t.Fatalf("issues = %#v, want one", issues)
	}
	if got := goMemberIssues(goMemberPlan("Add d.Reason to the UPDATE statement."), idx); len(got) != 1 {
		t.Fatalf("using a member with an add verb is not adding it: %#v", got)
	}
	for _, want := range []string{"d is app.Document", "no field or method Reason", "Approve, ID, Status"} {
		if !strings.Contains(issues[0], want) {
			t.Fatalf("issue %q lacks %q", issues[0], want)
		}
	}
}

func TestGoMemberIssuesAcceptsKnownOrUncheckableMembers(t *testing.T) {
	idx := ParseGoMembers(goMemberFixture())
	for name, text := range map[string]string{
		"field and method":     "Read d.Status and call d.Approve before saving.",
		"embedded struct open": "Copy a.Reason into the audit row.",
		"external type":        "Pass ctx.Value to the query.",
		"range variable":       "Skip x.Reason when it is empty.",
		"conflicting decls":    "Store r.Reason in the map.",
		"proposes the field":   "Add a Reason field to Document, then write d.Reason into the reject statement.",
		"chained selector":     "Read req.d.Reason from the payload.",
	} {
		if issues := goMemberIssues(goMemberPlan(text), idx); len(issues) != 0 {
			t.Errorf("%s: unexpected issues %#v", name, issues)
		}
	}
}

func TestGoMemberIssuesSkipsTheTypesOwnPackageAndNonEdits(t *testing.T) {
	idx := ParseGoMembers(goMemberFixture())
	own := goMemberPlan("Write d.Reason.")
	own.File = "backend/internal/orders/app/methods.go"
	if issues := goMemberIssues(own, idx); len(issues) != 0 {
		t.Fatalf("own package: %#v", issues)
	}
	none := goMemberPlan("Write d.Reason.")
	none.Action = domain.ActionNoAction
	if issues := goMemberIssues(none, idx); len(issues) != 0 {
		t.Fatalf("no action: %#v", issues)
	}
}

func TestDirectCallTestNeedsAPackageWithoutHTTP(t *testing.T) {
	files := goMemberFixture()
	files["backend/test/integration/orders_test.go"] = "package integration\n\nimport (\n\t\"testing\"\n\n\t\"example.com/shop/internal/orders/store\"\n)\n\nfunc TestLoad(t *testing.T) { _ = store.Load(nil) }\n"
	files["backend/internal/orders/http/handler.go"] = "package http\n\nimport \"net/http\"\n\nfunc Serve(w http.ResponseWriter, r *http.Request) {}\n"
	files["backend/internal/orders/http/handler_test.go"] = "package http\n\nimport \"testing\"\n\nfunc TestServe(t *testing.T) {}\n"
	files["backend/internal/orders/api/gin_test.go"] = "package api\n\nimport (\n\t\"testing\"\n\n\t\"github.com/gin-gonic/gin\"\n)\n\nfunc TestGin(t *testing.T) { _ = gin.New() }\n"
	files["backend/internal/orders/broken/broken_test.go"] = "package broken\n\nfunc {"
	idx := ParseGoMembers(files)
	cases := map[string]bool{
		"backend/test/integration/orders_test.go":       true,
		"backend/internal/orders/http/handler_test.go":  false, // a sibling file imports net/http
		"backend/internal/orders/api/gin_test.go":       false,
		"backend/internal/orders/store/store.go":        false, // not a test
		"backend/internal/orders/broken/broken_test.go": false, // unparsed
		"backend/test/integration/missing_test.go":      false,
	}
	for file, want := range cases {
		if got := idx.DirectCallTest(file); got != want {
			t.Errorf("DirectCallTest(%s) = %v, want %v", file, got, want)
		}
	}
	var none *GoMemberIndex
	if none.DirectCallTest("backend/test/integration/orders_test.go") {
		t.Fatal("nil index must not classify files")
	}
}

func TestReviewersSeeDirectCallTests(t *testing.T) {
	files := goMemberFixture()
	files["backend/test/integration/orders_test.go"] = "package integration\n\nimport \"testing\"\n\nfunc TestLoad(t *testing.T) {}\n"
	e := FullRepositoryEngine{GoMembers: ParseGoMembers(files)}
	plans := []FilePlan{
		{File: "backend/internal/orders/store/store.go", Action: domain.ActionModify},
		{File: "backend/test/integration/orders_test.go", Action: domain.ActionModify},
		{File: "backend/test/integration/orders_test.go", Action: domain.ActionModify},
	}
	got := e.directCallTests(plans)
	if len(got) != 1 || got[0] != "backend/test/integration/orders_test.go" {
		t.Fatalf("direct-call tests = %v", got)
	}
	note := directCallTestNote(got)
	if !strings.Contains(note, "`backend/test/integration/orders_test.go`") || !strings.Contains(note, "Do not ask these tests to assert HTTP status codes") {
		t.Fatalf("note = %q", note)
	}
	if directCallTestNote(nil) != "" || len((FullRepositoryEngine{}).directCallTests(plans)) != 0 {
		t.Fatal("no index or no files must add nothing")
	}
	line := directCallTestLine("backend/test/integration/orders_test.go")
	if !strings.Contains(line, "no HTTP response or status code exists in this file") {
		t.Fatalf("line = %q", line)
	}
}
