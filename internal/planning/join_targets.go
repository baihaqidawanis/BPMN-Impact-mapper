package planning

import (
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// An added exclusive join only merges paths that already continued to the
// same next step (BPMN's implicit merge), so it changes no behaviour. It can
// share the files that the run's other changes edit, but it never brings in a
// file of its own: such targets are kept as WEAK, not planned.
const joinOnlyRationale = "Exclusive join only merges existing paths; no other change in this revision edits this file. "

func isExclusiveJoin(pc *domain.ProcessContext, ch ChangeInput) bool {
	if ch.ChangeType != domain.AddGateway || ch.After == nil || ch.After.Type != "exclusiveGateway" {
		return false
	}
	if strings.EqualFold(ch.After.GatewayDirection, "Converging") {
		return true
	}
	if strings.TrimSpace(ch.After.GatewayDirection) != "" || pc == nil || pc.After == nil {
		return false
	}
	return len(pc.After.Incoming[ch.ElementID]) > 1 && len(pc.After.Outgoing[ch.ElementID]) == 1
}

// demoteJoinOnlyTargets keeps a join's RELEVANT targets that another change
// also edits and demotes the rest to WEAK. A join whose targets no other
// change edits keeps them all, so it is never left without a plan.
func demoteJoinOnlyTargets(b EvidenceBundle, decisions []CandidateDecision) []CandidateDecision {
	key := func(t domain.ChangeType, id string) string { return string(t) + "\x00" + id }
	joins := map[string]bool{}
	for _, ch := range b.Changes {
		if isExclusiveJoin(b.ProcessContext, ch) {
			joins[key(ch.ChangeType, ch.ElementID)] = true
		}
	}
	if len(joins) == 0 {
		return decisions
	}
	edited := map[string]bool{}
	for _, d := range decisions {
		if d.Verdict == VerdictRelevant && !joins[key(d.ChangeType, d.ElementID)] {
			edited[d.File] = true
		}
	}
	out := append([]CandidateDecision(nil), decisions...)
	for join := range joins {
		shared := false
		for _, d := range out {
			shared = shared || (key(d.ChangeType, d.ElementID) == join && d.Verdict == VerdictRelevant && edited[d.File])
		}
		if !shared {
			continue
		}
		for i, d := range out {
			if key(d.ChangeType, d.ElementID) != join || d.Verdict != VerdictRelevant || edited[d.File] {
				continue
			}
			out[i].Verdict = VerdictWeak
			rationale := []rune(joinOnlyRationale + d.Rationale)
			out[i].Rationale = string(rationale[:min(len(rationale), maxRationaleRunes)])
		}
	}
	return out
}
