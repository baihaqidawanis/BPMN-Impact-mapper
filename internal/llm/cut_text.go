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

// pipelineMeta matches wording about the planning run itself (feedback from
// validators or reviewers, an earlier draft, prompt field names) rather than
// about the software. The patterns are narrow so that UI feedback or a draft
// record in the domain is never matched.
var pipelineMeta = regexp.MustCompile(`(?i)\bbased on (?:the )?(?:reviewer |host |validator )?feedback\b|\b(?:aligns?|complies|comply|consistent) with the (?:reviewer |host |validator )?feedback\b|\bper (?:the )?(?:reviewer |host |validator )?feedback\b|\b(?:previous|prior|earlier) (?:draft|plan|proposal) (?:incorrectly|wrongly|suggested|proposed|said|stated|claimed)\b|\b(?:candidate_)?(?:target|evidence)_ind(?:ex|ices)\b`)

var parenthetical = regexp.MustCompile(`\s*\([^()]*\)`)

// promptFieldName is a prompt field quoted in plan text; it is rewritten as
// plain words because the sentence around it usually still carries content.
var promptFieldName = regexp.MustCompile("`?related_proposals`?")

// dropPipelineMeta removes parentheticals and sentences that match
// pipelineMeta. Text that would become empty is kept as it was.
func dropPipelineMeta(s string) string {
	s = promptFieldName.ReplaceAllString(s, "related proposals")
	if !pipelineMeta.MatchString(s) {
		return s
	}
	out := parenthetical.ReplaceAllStringFunc(s, func(p string) string {
		if pipelineMeta.MatchString(p) {
			return ""
		}
		return p
	})
	var b strings.Builder
	start := 0
	flush := func(end int) {
		if sentence := out[start:end]; !pipelineMeta.MatchString(sentence) {
			b.WriteString(sentence)
		}
		start = end
	}
	for i := 0; i < len(out); i++ {
		if strings.IndexByte(".!?", out[i]) < 0 || (i+1 < len(out) && out[i+1] != ' ' && out[i+1] != '\n') {
			continue
		}
		end := i + 1
		for end < len(out) && (out[end] == ' ' || out[end] == '\n') {
			end++
		}
		flush(end)
		i = end - 1
	}
	flush(len(out))
	if cleaned := strings.TrimSpace(b.String()); cleaned != "" {
		return cleaned
	}
	return s
}

func tidyPlanText(s string) string {
	return dropPipelineMeta(internalIndexRef.ReplaceAllString(closeCutText(s), ""))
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
