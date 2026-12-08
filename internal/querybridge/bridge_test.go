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

func TestDeclaredNamesAcrossLanguagesSkipsVariables(t *testing.T) {
	cases := map[string]struct {
		content string
		want    []string
	}{
		"typescript": {`export function LeaveReviewPanel({ id }: Props) {
  const status = props.status;
  let count = 0;
}
export const ApproveButton = ({ onClick }: ButtonProps) => null;
const submitLeave = async (id: string) => api.post(id);
const handleDecision = function () {};
export interface LeaveRequestDto { id: string }
export type DecisionState = "approved" | "rejected";
enum LeaveStatus { Draft }
class LeaveStore {}`,
			[]string{"LeaveReviewPanel", "LeaveRequestDto", "DecisionState", "LeaveStatus", "LeaveStore", "ApproveButton", "submitLeave", "handleDecision"}},
		"python": {"class LeaveService:\n    def approve_request(self, request_id):\n        total_days = 3\n", []string{"LeaveService", "approve_request"}},
		"java": {"public class LeaveController {\n  private final int maxDays = 3;\n  public ResponseEntity<Leave> approveLeave(Long id) {}\n}", []string{"LeaveController", "approveLeave"}},
		"sql": {"CREATE TABLE IF NOT EXISTS public.leave_requests (\n  status text\n);\ncreate or replace view pending_reviews as select 1;", []string{"leave_requests", "pending_reviews"}},
	}
	for name, c := range cases {
		if got := DeclaredNames(c.content); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: names = %v, want %v", name, got, c.want)
		}
	}
}

func TestVocabularyReadsDeclaredNamesOfTextFiles(t *testing.T) {
	artifacts := append(leaveArtifacts(), domain.Artifact{
		ID: "5", File: "frontend/features/leave/leave-form.tsx",
		Symbol:  domain.Symbol{},
		Content: "export function AnnualQuotaBadge() {\n  const remaining = 3;\n}",
	})
	got := Vocabulary(artifacts, 0.4, 600)
	for _, word := range []string{"annual", "quota", "badge", "form"} {
		if !contains(got, word) {
			t.Errorf("vocabulary %v lacks %q", got, word)
		}
	}
	if contains(got, "remaining") {
		t.Errorf("vocabulary %v includes the variable name remaining", got)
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
