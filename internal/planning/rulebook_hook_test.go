package planning

import (
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/diff"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// Tests run with the same τ rule book the binaries install.
func init() {
	InvisibleTaskRuleBook = func(before, after *domain.Graph) []domain.InvisibleTask {
		var out []domain.InvisibleTask
		for _, tau := range diff.DetectInvisibleTasks(before, after) {
			out = append(out, tau.InvisibleTask)
		}
		return out
	}
}
