package planning

import (
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func documentedRulesBundle() EvidenceBundle {
	return EvidenceBundle{
		Changes: []ChangeInput{
			{
				ChangeType:  domain.AddTask,
				ElementID:   "CheckItems",
				ElementName: "Check every line item",
				After: &ElementInput{ID: "CheckItems", Type: "serviceTask",
					Documentation: "Read the current state of each item inside the review transaction. If the read fails, reject the request without commit."},
			},
			{
				ChangeType:  domain.ModifyTaskLabel,
				ElementID:   "Notify",
				ElementName: "Notify requester",
				Before:      &ElementInput{ID: "Notify", Documentation: "Jika gagal, kirim ulang."},
				After:       &ElementInput{ID: "Notify", Documentation: "Jika gagal, kirim ulang."},
			},
			{
				ChangeType: domain.ModifySequenceFlow,
				ElementID:  "ToReject",
			},
		},
		ProcessContext: &domain.ProcessContext{
			Before: &domain.Graph{Flows: map[string]*domain.Flow{}},
			After: &domain.Graph{Flows: map[string]*domain.Flow{
				"ToReject": {ID: "ToReject", Documentation: "Satu item nonaktif cukup untuk mengalihkan approve. Audit harus mencerminkan hasil penolakan."},
			}},
		},
	}
}

func TestDocumentedRuleLinesQuoteRulesOfChangedDocumentation(t *testing.T) {
	b := documentedRulesBundle()
	decisions := []CandidateDecision{
		{ChangeType: domain.AddTask, ElementID: "CheckItems"},
		{ChangeType: domain.ModifyTaskLabel, ElementID: "Notify"},
		{ChangeType: domain.ModifySequenceFlow, ElementID: "ToReject"},
	}
	lines := documentedRuleLines(b, decisions)
	if len(lines) != 2 {
		t.Fatalf("lines = %#v, want the changed task and flow only", lines)
	}
	if !strings.Contains(lines[0], `"Read the current state of each item inside the review transaction." "If the read fails, reject the request without commit."`) {
		t.Fatalf("task line = %q, want both documented sentences", lines[0])
	}
	if !strings.Contains(lines[1], `"Satu item nonaktif cukup untuk mengalihkan approve." "Audit harus mencerminkan hasil penolakan."`) {
		t.Fatalf("flow line = %q, want the flow documentation", lines[1])
	}
	for _, line := range lines {
		if strings.Contains(line, "kirim ulang") {
			t.Fatalf("unchanged documentation was quoted: %q", line)
		}
	}
}

func TestFileGroupFeedbackCarriesDocumentedRules(t *testing.T) {
	b := documentedRulesBundle()
	decisions := []CandidateDecision{{ChangeType: domain.AddTask, ElementID: "CheckItems", File: "backend/store.go"}}
	feedback := strings.Join(fileGroupFeedback(b, decisions, Candidate{File: "backend/store.go", Layer: "persistence"}), "\n")
	if !strings.Contains(feedback, "BPMN DOCUMENTED RULES") || !strings.Contains(feedback, "reject the request without commit") {
		t.Fatalf("feedback lacks documented rules: %s", feedback)
	}
	none := fileGroupFeedback(b, []CandidateDecision{{ChangeType: domain.ModifyTaskLabel, ElementID: "Notify", File: "backend/store.go"}}, Candidate{File: "backend/store.go"})
	if strings.Contains(strings.Join(none, "\n"), "BPMN DOCUMENTED RULES") {
		t.Fatalf("unchanged documentation produced rules: %#v", none)
	}
}
