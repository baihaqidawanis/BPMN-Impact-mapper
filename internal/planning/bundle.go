package planning

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func BuildEvidenceBundle(report domain.Report, limits Limits) EvidenceBundle {
	return buildEvidenceBundle(report, limits, false)
}

func buildEvidenceBundle(report domain.Report, limits Limits, agent bool) EvidenceBundle {
	defaults := DefaultLimits()
	if limits.CandidatesPerChange <= 0 {
		limits.CandidatesPerChange = defaults.CandidatesPerChange
	}
	if limits.EvidencePerCandidate <= 0 {
		limits.EvidencePerCandidate = defaults.EvidencePerCandidate
	}
	if limits.ExcerptRunes <= 0 {
		limits.ExcerptRunes = defaults.ExcerptRunes
	}
	if limits.RelatedPerChange == 0 {
		limits.RelatedPerChange = defaults.RelatedPerChange
	}
	if limits.RelatedPerChange < 0 {
		limits.RelatedPerChange = 0
	}
	if limits.RelatedPerChange > 3 {
		limits.RelatedPerChange = 3
	}
	bundle := EvidenceBundle{
		Version: BundleVersion, AnalysisID: report.AnalysisID, ProcessContext: report.ProcessContext,
		InputFingerprint: report.InputFingerprint, Method: report.Method,
		Repository: report.Repository, Changes: make([]ChangeInput, 0, len(report.Changes)),
	}
	for _, w := range report.Warnings {
		if len(bundle.Warnings) >= 16 {
			bundle.WarningsTruncated = true
			break
		}
		w.Code = boundedContext(w.Code, 64, &bundle.WarningsTruncated)
		w.Message = boundedContext(w.Message, 512, &bundle.WarningsTruncated)
		bundle.Warnings = append(bundle.Warnings, w)
	}
	for changeIndex, change := range report.Changes {
		element := change.NewElement
		if element == nil {
			element = change.OldElement
		}
		input := ChangeInput{ChangeType: change.ChangeType, Reason: change.Reason, Candidates: []Candidate{}}
		input.Before = elementInput(change.OldElement, &input.ContextTruncated)
		input.After = elementInput(change.NewElement, &input.ContextTruncated)
		input.Reason = boundedContext(input.Reason, 512, &input.ContextTruncated)
		if change.Context != nil {
			for _, v := range change.Context.BranchChanges {
				if len(input.BranchChanges) >= 8 {
					input.ContextTruncated = true
					break
				}
				v.FlowID = boundedContext(v.FlowID, 256, &input.ContextTruncated)
				v.OldCondition = boundedContext(v.OldCondition, 512, &input.ContextTruncated)
				v.NewCondition = boundedContext(v.NewCondition, 512, &input.ContextTruncated)
				v.OldLabel = boundedContext(v.OldLabel, 240, &input.ContextTruncated)
				v.NewLabel = boundedContext(v.NewLabel, 240, &input.ContextTruncated)
				v.OldTarget = boundedContext(v.OldTarget, 256, &input.ContextTruncated)
				v.NewTarget = boundedContext(v.NewTarget, 256, &input.ContextTruncated)
				input.BranchChanges = append(input.BranchChanges, v)
			}
		}
		if change.Context != nil && change.Context.CalledProcess != nil {
			called := *change.Context.CalledProcess
			called.Name = boundedContext(called.Name, 240, &input.ContextTruncated)
			called.Tasks = nil
			for _, task := range change.Context.CalledProcess.Tasks {
				if len(called.Tasks) >= 16 {
					input.ContextTruncated = true
					break
				}
				called.Tasks = append(called.Tasks, boundedContext(task, 160, &input.ContextTruncated))
			}
			input.CalledProcess = &called
		}
		if change.Context != nil && change.Context.InvisibleTask != nil {
			tau := *change.Context.InvisibleTask
			tau.Description = boundedContext(tau.Description, 512, &input.ContextTruncated)
			tau.Activities = nil
			for _, activity := range change.Context.InvisibleTask.Activities {
				activity.Name = boundedContext(activity.Name, 160, &input.ContextTruncated)
				if len(activity.CalledTasks) > 8 {
					activity.CalledTasks = activity.CalledTasks[:8]
					input.ContextTruncated = true
				}
				tau.Activities = append(tau.Activities, activity)
			}
			input.InvisibleTask = &tau
		}
		if change.ChangeType == domain.ModifyGatewayCondition && len(input.BranchChanges) == 0 {
			input.ContextIncomplete = true
		}
		if element != nil {
			input.ElementID, input.ElementName = element.ID, boundedContext(element.Name, 240, &input.ContextTruncated)
		}
		impacts := append([]domain.Impact(nil), change.Impacts...)
		sort.SliceStable(impacts, func(i, j int) bool {
			if impacts[i].Confidence != impacts[j].Confidence {
				return impacts[i].Confidence > impacts[j].Confidence
			}
			if impacts[i].File != impacts[j].File {
				return impacts[i].File < impacts[j].File
			}
			return impacts[i].Symbol < impacts[j].Symbol
		})
		if len(impacts) > limits.CandidatesPerChange {
			impacts = impacts[:limits.CandidatesPerChange]
		}
		for candidateIndex, impact := range impacts {
			score := impact.Confidence
			candidate := Candidate{
				File: impact.File, Symbol: impact.Symbol, Module: impact.Module, Layer: impact.Layer,
				SuggestedAction: impact.RequiredAction, RetrievalScore: &score, Evidence: []EvidenceItem{},
			}
			seenExcerpt := map[[2]string]bool{}
			// A metadata-only candidate remains available as a search lead.
			hasExcerpt := false
			if agent {
				for _, item := range impact.Evidence {
					if item.Type != "PATH" && item.Type != "RRF_FUSION" && item.Excerpt != "" {
						hasExcerpt = true
						break
					}
				}
			}
			for evidenceIndex, item := range impact.Evidence {
				if len(candidate.Evidence) == limits.EvidencePerCandidate {
					break
				}
				if agent {
					key := [2]string{item.Location, item.Excerpt}
					if seenExcerpt[key] || (hasExcerpt && (item.Type == "PATH" || item.Type == "RRF_FUSION" || item.Excerpt == "")) {
						continue
					}
					seenExcerpt[key] = true
				}
				candidate.Evidence = append(candidate.Evidence, EvidenceItem{
					ID:   fmt.Sprintf("CH%02d-C%02d-E%02d", changeIndex+1, candidateIndex+1, evidenceIndex+1),
					Type: item.Type, Location: item.Location, Excerpt: boundedRunes(item.Excerpt, limits.ExcerptRunes),
				})
			}
			input.Candidates = append(input.Candidates, candidate)
		}
		seen := map[string]bool{}
		for _, c := range input.Candidates {
			seen[c.File] = true
		}
		added := 0
		for _, related := range change.RelatedFiles {
			if added >= limits.RelatedPerChange {
				break
			}
			if seen[related.File] || len(related.Evidence) == 0 {
				continue
			}
			seen[related.File] = true
			added++
			origin := related.Origin
			if origin == "" {
				origin = "source-caller"
			}
			candidate := Candidate{File: related.File, Module: related.Module, Layer: related.Layer, SuggestedAction: domain.ActionVerify, Origin: origin, Evidence: []EvidenceItem{}}
			for i, e := range related.Evidence {
				if i >= limits.EvidencePerCandidate {
					break
				}
				candidate.Evidence = append(candidate.Evidence, EvidenceItem{ID: fmt.Sprintf("CH%02d-R%02d-E%02d", changeIndex+1, added, i+1), Type: e.Type, Location: e.Location, Excerpt: boundedRunes(e.Excerpt, limits.ExcerptRunes)})
			}
			input.Candidates = append(input.Candidates, candidate)
		}
		input.Candidates = addPairedFiles(input.Candidates, change, changeIndex, added, limits, seen)
		bundle.Changes = append(bundle.Changes, input)
	}
	if limits.DisablePatternRules && bundle.ProcessContext != nil {
		pc := *bundle.ProcessContext // never mutate the stored report
		pc.DisablePatternRules = true
		bundle.ProcessContext = &pc
	}
	attachBranchOutcomes(&bundle)
	bundle.ContextID, _ = ComputeContextID(bundle)
	return bundle
}

func boundedContext(value string, limit int, truncated *bool) string {
	if len([]rune(value)) > limit {
		*truncated = true
	}
	return boundedRunes(value, limit)
}
func elementInput(e *domain.Element, truncated *bool) *ElementInput {
	if e == nil {
		return nil
	}
	v := &ElementInput{ID: boundedContext(e.ID, 256, truncated), Name: boundedContext(e.Name, 240, truncated), Type: boundedContext(e.Type, 64, truncated), Actor: boundedContext(e.Actor, 240, truncated), State: boundedContext(e.State, 240, truncated), Documentation: boundedContext(e.Documentation, 512, truncated)}
	v.GatewayDirection = boundedContext(e.GatewayDirection, 64, truncated)
	v.DefaultFlow = boundedContext(e.DefaultFlow, 256, truncated)
	v.AttachedToRef = boundedContext(e.AttachedToRef, 256, truncated)
	for _, s := range e.EventDefinitions {
		if len(v.EventDefinitions) >= 8 {
			*truncated = true
			break
		}
		v.EventDefinitions = append(v.EventDefinitions, boundedContext(s, 240, truncated))
	}
	for _, s := range e.DataRequirements {
		if len(v.DataRequirements) >= 8 {
			*truncated = true
			break
		}
		v.DataRequirements = append(v.DataRequirements, boundedContext(s, 240, truncated))
	}
	return v
}

// ComputeContextID hashes the canonical bundle content while excluding the ID
// field itself. The shortened SHA-256 value is an identity, not a security token.
func ComputeContextID(bundle EvidenceBundle) (string, error) {
	bundle.ContextID = ""
	encoded, err := json.Marshal(bundle)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(encoded)
	return hex.EncodeToString(hash[:])[:32], nil
}

func boundedRunes(value string, maximum int) string {
	runes := []rune(value)
	if len(runes) <= maximum {
		return value
	}
	return string(runes[:maximum-1]) + "…"
}

// warningReviewNotes turns analysis notes that only a person can settle into
// review issues. A non-free choice candidate comes from the diagram structure
// alone: it marks where a dependency on an earlier choice may hide.
func warningReviewNotes(b EvidenceBundle) []string {
	var out []string
	for _, w := range b.Warnings {
		if w.Code == "NFC_CANDIDATE" {
			out = append(out, "Possible non-free choice (needs human review): "+w.Message)
		}
	}
	return out
}

// addPairedFiles admits up to limits.PairedPerChange "paired-file" related
// files whose partner is a candidate of the change and that are not yet
// candidates. Their evidence IDs continue the change's related numbering.
func addPairedFiles(candidates []Candidate, change domain.Change, changeIndex, related int, limits Limits, seen map[string]bool) []Candidate {
	if limits.PairedPerChange <= 0 {
		return candidates
	}
	ranked := map[string]bool{}
	for _, c := range candidates {
		ranked[c.File] = true
	}
	added := 0
	for _, r := range change.RelatedFiles {
		if added >= limits.PairedPerChange {
			break
		}
		if r.Origin != "paired-file" || seen[r.File] || len(r.Evidence) == 0 || !ranked[r.SeedFile] {
			continue
		}
		seen[r.File] = true
		added++
		related++
		candidate := Candidate{File: r.File, Module: r.Module, Layer: r.Layer, SuggestedAction: domain.ActionVerify, Origin: r.Origin, PairedWith: r.SeedFile, Evidence: []EvidenceItem{}}
		for i, e := range r.Evidence {
			if i >= limits.EvidencePerCandidate {
				break
			}
			candidate.Evidence = append(candidate.Evidence, EvidenceItem{ID: fmt.Sprintf("CH%02d-R%02d-E%02d", changeIndex+1, related, i+1), Type: e.Type, Location: e.Location, Excerpt: boundedRunes(e.Excerpt, limits.ExcerptRunes)})
		}
		if limits.PairedPlacement != PairedAfterSeed {
			candidates = append(candidates, candidate)
			continue
		}
		at := len(candidates)
		for i, c := range candidates {
			if c.File == r.SeedFile {
				at = i + 1
				for at < len(candidates) && candidates[at].File == r.SeedFile {
					at++
				}
				break
			}
		}
		candidates = append(candidates[:at], append([]Candidate{candidate}, candidates[at:]...)...)
	}
	return candidates
}
