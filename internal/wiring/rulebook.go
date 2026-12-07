package wiring

import (
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/diff"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/planning"
)

// InstallInvisibleTaskRuleBook gives planning the τ rule book of package diff,
// so the Skip detector reads the same R1 to R4 rules as the Canvas overlay
// and the change annotations.
func InstallInvisibleTaskRuleBook() {
	planning.InvisibleTaskRuleBook = func(before, after *domain.Graph) []domain.InvisibleTask {
		var out []domain.InvisibleTask
		for _, tau := range diff.DetectInvisibleTasks(before, after) {
			out = append(out, tau.InvisibleTask)
		}
		return out
	}
}
