package planning

import (
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// The host writes the forward migration a plan needs from the schema facts
// alone, so the plan passes every migration check, and writes it only once.
func TestHostSchemaPrerequisiteCompletesTheMigrationOnce(t *testing.T) {
	bundle := EvidenceBundle{
		ProcessContext: &domain.ProcessContext{
			Before: &domain.Graph{Elements: map[string]*domain.Element{"sub": {Name: "Submit as SUBMITTED"}}},
			After: &domain.Graph{Elements: map[string]*domain.Element{
				"sub":   {Name: "Submit as SUBMITTED"},
				"close": {Name: "Close without mutation (NO_ADJUSTMENT)"},
			}},
		},
		Changes: []ChangeInput{{
			ChangeType: domain.AddGateway,
			ElementID:  "ZeroCheck",
			Candidates: []Candidate{{
				File: "backend/migrations/000005_operations.up.sql",
				Evidence: []EvidenceItem{{
					ID:      "sql-1",
					Type:    "SOURCE_TOOL",
					Excerpt: "status TEXT NOT NULL CHECK(status IN('DRAFT','SUBMITTED','APPROVED','REJECTED'))",
				}},
			}},
		}},
	}
	storage := FilePlan{
		File:            "backend/store.go",
		Layer:           "adapter",
		Action:          domain.ActionModify,
		TargetBehavior:  "Persist status NO_ADJUSTMENT when all lines have zero delta.",
		ProposedChanges: []string{"Set adjustment status to NO_ADJUSTMENT and commit."},
	}
	none := func(FilePlan) []ProposalContract { return nil }
	if issues := migrationPrerequisiteIssues(bundle, []FilePlan{storage}); len(issues) == 0 {
		t.Fatal("fixture must start with a missing prerequisite")
	}
	out := hostSchemaPrerequisites(bundle, []FilePlan{storage}, none)
	if issues := migrationPrerequisiteIssues(bundle, out); len(issues) != 0 {
		t.Fatalf("host step must satisfy the migration checks: %v", issues)
	}
	if issues := rollbackRowStrategyIssuesWithRelated(bundle, out, nil); len(issues) != 0 {
		t.Fatalf("host step must give the rollback row strategy: %v", issues)
	}
	step := out[0].Steps[len(out[0].Steps)-1]
	if !strings.Contains(step, "backend/migrations/000006_allow_no_adjustment.up.sql") || !strings.Contains(step, "keep backend/migrations/000005_operations.up.sql unchanged") {
		t.Fatalf("step must name the next migration and keep history: %q", step)
	}
	if got := collectMarkdownPrerequisites(ChangePlan{Plans: out}); len(got) != 1 {
		t.Fatalf("the step must show as one prerequisite: %v", got)
	}
	again := hostSchemaPrerequisites(bundle, out, none)
	if len(again[0].Steps) != len(out[0].Steps) {
		t.Fatalf("a plan that has the migration gets no second step: %v", again[0].Steps)
	}
	if len(storage.Steps) != 0 {
		t.Fatal("the input draft must not be mutated")
	}
	allowed := storage
	allowed.TargetBehavior = "Persist status APPROVED."
	allowed.ProposedChanges = []string{"Set adjustment status to APPROVED and commit."}
	if out := hostSchemaPrerequisites(bundle, []FilePlan{allowed}, none); len(out[0].Steps) != 0 {
		t.Fatalf("an allowed value needs no migration: %v", out[0].Steps)
	}
}
