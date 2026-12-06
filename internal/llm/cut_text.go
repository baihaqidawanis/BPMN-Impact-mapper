package llm

import (
	"regexp"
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

// internalIndexRef matches a parenthesised prompt index such as
// "(target_index 1)": the slot number means nothing to a developer reading
// the plan, so it is dropped from plan text.
var internalIndexRef = regexp.MustCompile(`\s*\((?:candidate_)?(?:target|evidence)_ind(?:ex|ices)\s*[:=]?\s*\d+(?:\s*,\s*\d+)*\)`)

func tidyPlanText(s string) string {
	return internalIndexRef.ReplaceAllString(closeCutText(s), "")
}

// closeCutPlanText tidies every free-text field of a decoded plan.
func closeCutPlanText(p *planning.FilePlan) {
	p.CurrentBehavior = tidyPlanText(p.CurrentBehavior)
	p.TargetBehavior = tidyPlanText(p.TargetBehavior)
	p.DesignRationale = tidyPlanText(p.DesignRationale)
	p.Summary = tidyPlanText(p.Summary)
	for _, list := range [][]string{p.Steps, p.ProposedChanges, p.AcceptanceChecks, p.Assumptions} {
		for i := range list {
			list[i] = tidyPlanText(list[i])
		}
	}
}
