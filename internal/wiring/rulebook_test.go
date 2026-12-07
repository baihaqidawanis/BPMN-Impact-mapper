package wiring

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/planning"
)

// The binaries call InstallInvisibleTaskRuleBook; without it planning would
// report no skip τ at all.
func TestInstallInvisibleTaskRuleBookEnablesSkipDetection(t *testing.T) {
	planning.InvisibleTaskRuleBook = nil
	InstallInvisibleTaskRuleBook()
	if planning.InvisibleTaskRuleBook == nil {
		t.Fatal("rule book not installed")
	}
	root := filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns-tau", "skip-l2")
	read := func(name string) *domain.Graph {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Skipf("fixture unavailable: %v", err)
		}
		graph, err := bpmn.Parse(data, bpmn.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		return graph
	}
	got := planning.ActivePatternDetectors(&domain.ProcessContext{Before: read("before.bpmn"), After: read("after.bpmn")})
	if len(got) != 1 || got[0] != "skip_invisible_bypass" {
		t.Fatalf("detectors = %v", got)
	}
}
