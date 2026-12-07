package planning

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

var skippedStatusWrite = regexp.MustCompile(`(?i)\breturn\s+(?:success|a successful response|(?:http\s+)?2\d\d)(?:\s+immediately)?\b[^.]{0,160}\bwithout\s+(?:writing|saving|persisting|updating|changing|modifying|setting)\s+(?:(?:the\s+)?new\s+status|(?:\w+\.)?(?:status|state))\b`)

var negationCue = regexp.MustCompile(`(?i)\b(?:do\s+not|don't|never|not|no|instead\s+of|rather\s+than|without|even\s+if|even\s+when|despite|avoid|must\s+not|should\s+not|prohibit|forbid|cannot|skip(?:ping)?|defer(?:ring|red)?)\b`)

var nonStatusUpperTokens = map[string]bool{
	"HTTP": true, "JSON": true, "SQL": true, "API": true, "BPMN": true,
	"UUID": true, "CRUD": true, "NULL": true, "TRUE": true, "FALSE": true,
	"XML": true, "URL": true, "URI": true, "DTO": true, "DDL": true,
	"ERR": true, "EOF": true, "NIL": true, "OK": true,
}

// This checks explicit contradictions. Prose alone cannot prove a transaction
// is correct, so the reviewer still traces the write and the effects.
func validateRoutingPlan(change ChangeInput, plan FilePlan) error {
	return validateRoutingPlanWithContext(nil, change, plan)
}

func validateRoutingPlanWithContext(pc *domain.ProcessContext, change ChangeInput, plan FilePlan) error {
	if plan.Action == domain.ActionNoAction || plan.Layer == "documentation" {
		return nil
	}
	if !patternRulesDisabled(pc) {
		for _, check := range []func(*domain.ProcessContext, FilePlan) error{
			validateClientRetryLoopRouting,
			validateServerSwitchRouting,
			validateHTTPBoundarySwitchRouting,
			validateCrossRequestNFCRouting,
		} {
			if err := check(pc, plan); err != nil {
				return err
			}
		}
	}
	if len(change.BranchChanges) == 0 || plan.Layer == "test" {
		return nil
	}
	// Generic for any changed branch: a production plan must not return success
	// while leaving out the status write the changed branch requires.
	for _, edits := range [][]string{{plan.Summary, plan.TargetBehavior}, plan.ProposedChanges, plan.Steps, plan.AcceptanceChecks} {
		for _, edit := range edits {
			if skippedStatusWrite.MatchString(edit) {
				return fmt.Errorf("%w: %q explicitly bypasses the changed status write (offending text: %q); trace it through persistence, audit where applicable, and commit before returning success", ErrAgentPlanIncomplete, plan.File, compactSnippet(edit, 160))
			}
		}
	}
	return nil
}

func matchUnnegated(re *regexp.Regexp, text string) bool {
	for _, loc := range re.FindAllStringIndex(text, -1) {
		start := loc[0]
		prefixStart := start - 36
		if prefixStart < 0 {
			prefixStart = 0
		}
		prefix := text[prefixStart:start]
		if idx := strings.LastIndexAny(prefix, ",.;:\n"); idx >= 0 {
			prefix = prefix[idx+1:]
		}
		if !negationCue.MatchString(prefix) {
			return true
		}
	}
	return false
}

// patternRulesDisabled reports an ablation run in which the Skip/Redo/Switch/
// NFC detectors and their guards are switched off; generic checks remain.
func patternRulesDisabled(pc *domain.ProcessContext) bool {
	return pc != nil && pc.DisablePatternRules
}

var planSentenceBoundary = regexp.MustCompile(`[.;!?]\s+|\n+`)

// planSentences splits one plan field into sentences for precise feedback.
func planSentences(text string) []string {
	var out []string
	for _, part := range planSentenceBoundary.Split(text, -1) {
		if strings.TrimSpace(part) != "" {
			out = append(out, part)
		}
	}
	return out
}

// offendingSentenceError re-runs a field-level guard on each sentence of the
// field and returns the first sentence-level error, so the planner is told the
// exact sentence to rewrite instead of the start of a long paragraph. When the
// violation spans sentences the field-level error is kept.
func offendingSentenceError(field string, check func(string) error, fieldErr error) error {
	sentences := planSentences(field)
	if len(sentences) < 2 {
		return fieldErr
	}
	for _, sentence := range sentences {
		if err := check(sentence); err != nil {
			return err
		}
	}
	return fieldErr
}

func compactSnippet(text string, maxRunes int) string {
	clean := strings.Join(strings.Fields(text), " ")
	runes := []rune(clean)
	if len(runes) <= maxRunes {
		return clean
	}
	return string(runes[:maxRunes-1]) + "…"
}
