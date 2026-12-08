package querybridge

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

type fakeGenerator struct {
	answer string
	err    error
	calls  int
	user   string
}

func (f *fakeGenerator) Generate(_ context.Context, _, user string, _ map[string]any) (string, error) {
	f.calls++
	f.user = user
	return f.answer, f.err
}

func (f *fakeGenerator) Identity() string { return "fake-model" }

func leaveArtifacts() []domain.Artifact {
	return []domain.Artifact{
		{ID: "1", File: "backend/internal/leave/application/service.go", Symbol: domain.Symbol{Name: "Review", Receiver: "Service"}},
		{ID: "2", File: "backend/internal/leave/application/service.go", Symbol: domain.Symbol{Name: "Submit", Receiver: "Service"}},
		{ID: "3", File: "backend/internal/leave/domain/leave_request.go", Symbol: domain.Symbol{Name: "LeaveRequest"}},
		{ID: "4", File: "frontend/features/leave/leave-review-panel.tsx", Symbol: domain.Symbol{Name: "LeaveReviewPanel"}},
	}
}

func TestVocabularyComesFromIdentifiersWithoutKeywords(t *testing.T) {
	got := Vocabulary(leaveArtifacts(), 0.4, 600)
	want := []string{"application", "domain", "leave", "panel", "request", "review", "service", "submit"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("vocabulary = %v, want %v", got, want)
	}
}

func TestAnnotateKeepsOnlyVocabularyWords(t *testing.T) {
	change := domain.Change{
		ChangeType: domain.ModifySequenceFlow,
		NewElement: &domain.Element{ID: "Flow_1", Name: "Setujui permintaan cuti"},
	}
	// The model invents "approve" and "holiday", which the code does not use.
	gen := &fakeGenerator{answer: `{"labels":[{"index":1,"words":["Review","approve","leave","request","holiday","leave"]}]}`}
	bridge := &Bridge{Generator: gen}
	changes := []domain.Change{change}
	warnings, metadata := bridge.Annotate(context.Background(), changes, leaveArtifacts())
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
	if want := []string{"review", "leave", "request"}; !reflect.DeepEqual(changes[0].BridgeTerms, want) {
		t.Fatalf("terms = %v, want %v", changes[0].BridgeTerms, want)
	}
	if !strings.HasPrefix(metadata["query_bridge_policy"], Version+";model=fake-model;") || metadata["query_bridge_changes"] != "1/1" {
		t.Fatalf("metadata = %v", metadata)
	}
	if !strings.Contains(gen.user, "1. Setujui permintaan cuti") || !strings.Contains(gen.user, "review") {
		t.Fatalf("prompt lacks label or vocabulary: %s", gen.user)
	}
	// The same labels are answered from the cache.
	again := []domain.Change{change}
	bridge.Annotate(context.Background(), again, leaveArtifacts())
	if gen.calls != 1 || !reflect.DeepEqual(again[0].BridgeTerms, changes[0].BridgeTerms) {
		t.Fatalf("calls = %d, terms = %v", gen.calls, again[0].BridgeTerms)
	}
}

func TestAnnotateSkipsWordsTheLabelAlreadyHas(t *testing.T) {
	changes := []domain.Change{{NewElement: &domain.Element{Name: "Review leave"}}}
	gen := &fakeGenerator{answer: `{"labels":[{"index":1,"words":["review","leave","service"]}]}`}
	(&Bridge{Generator: gen}).Annotate(context.Background(), changes, leaveArtifacts())
	if want := []string{"service"}; !reflect.DeepEqual(changes[0].BridgeTerms, want) {
		t.Fatalf("terms = %v, want %v", changes[0].BridgeTerms, want)
	}
}

func TestAnnotateWarnsAndLeavesChangesWhenModelFails(t *testing.T) {
	changes := []domain.Change{{NewElement: &domain.Element{Name: "Setujui permintaan cuti"}}}
	gen := &fakeGenerator{err: errors.New("connection refused")}
	warnings, _ := (&Bridge{Generator: gen}).Annotate(context.Background(), changes, leaveArtifacts())
	if len(warnings) != 1 || warnings[0].Code != "QUERY_BRIDGE_UNAVAILABLE" || changes[0].BridgeTerms != nil {
		t.Fatalf("warnings = %v, terms = %v", warnings, changes[0].BridgeTerms)
	}
}

func TestLabelsIncludeInvisibleTaskActivities(t *testing.T) {
	change := domain.Change{
		ChangeType: domain.ModifySequenceFlow,
		NewElement: &domain.Element{ID: "Flow_skip"},
		Context: &domain.ChangeContext{
			ProcessName: "Pengajuan cuti",
			InvisibleTask: &domain.InvisibleTask{Kind: domain.InvisibleSkip, Activities: []domain.InvisibleActivity{
				{ElementContext: domain.ElementContext{ID: "Task_check", Name: "Periksa peninjau dan status"}, Role: "skipped"},
			}},
		},
	}
	labels := Labels(change)
	joined := strings.Join(labels, "|")
	if !strings.Contains(joined, "Pengajuan cuti") || !strings.Contains(joined, "Periksa peninjau dan status") {
		t.Fatalf("labels = %v", labels)
	}
}
