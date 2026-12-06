package llm

import (
	"strings"
	"unicode/utf8"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/planning"
)

// schemaStringLimit is the maxLength the structured-output schema gives every
// free-text string. The grammar closes a string at that length even in the
// middle of a sentence.
const schemaStringLimit = 600

// closeCutText ends a string that the schema limit cut mid-sentence at its
// last complete sentence, or marks the cut with an ellipsis when no sentence
// boundary lies in its second half. Strings below the limit are untouched.
func closeCutText(s string) string {
	trimmed := strings.TrimRight(s, " \t\r\n")
	if utf8.RuneCountInString(trimmed) < schemaStringLimit-10 {
		return s
	}
	if strings.ContainsAny(trimmed[len(trimmed)-1:], ".!?)\"'`") {
		return s
	}
	cut := -1
	for _, mark := range []string{". ", "! ", "? ", ".\n", "; "} {
		if i := strings.LastIndex(trimmed, mark); i > cut {
			cut = i
		}
	}
	if cut >= len(trimmed)/2 {
		return trimmed[:cut+1]
	}
	return trimmed + "…"
}

func closeCutPlanText(p *planning.FilePlan) {
	p.CurrentBehavior = closeCutText(p.CurrentBehavior)
	p.TargetBehavior = closeCutText(p.TargetBehavior)
	p.DesignRationale = closeCutText(p.DesignRationale)
	p.Summary = closeCutText(p.Summary)
	for _, list := range [][]string{p.Steps, p.ProposedChanges, p.AcceptanceChecks, p.Assumptions} {
		for i := range list {
			list[i] = closeCutText(list[i])
		}
	}
}
