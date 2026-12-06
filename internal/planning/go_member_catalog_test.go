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
