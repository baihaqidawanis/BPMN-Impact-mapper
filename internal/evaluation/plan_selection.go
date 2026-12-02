package evaluation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// PlanEntry represents one planned file target from an agent change plan.
// Keeping this value type in package evaluation preserves decoupling from
// package planning while enforcing the exact thesis file-selection protocol.
type PlanEntry struct {
	ChangeType domain.ChangeType     `json:"change_type"`
	ElementID  string                `json:"element_id"`
	File       string                `json:"file"`
	Action     domain.RequiredAction `json:"action"`
}

// PlanSelectionCase reports per-change file-selection accuracy for a single
// frozen ground-truth scope, separating concrete edits (ADD/MODIFY/REMOVE)
// from excluded non-edit assessments (NO_ACTION/VERIFY/UNRESOLVED).
type PlanSelectionCase struct {
	ChangeType         domain.ChangeType `json:"change_type"`
	ElementID          string            `json:"element_id"`
	ExpectedFiles      []string          `json:"expected_files"`
	ProposedEdits      []string          `json:"proposed_edits"`
	ExcludedNonEdit    []string          `json:"excluded_non_edit,omitempty"`
	TruePositiveFiles  []string          `json:"true_positive_files"`
	FalsePositiveFiles []string          `json:"false_positive_files"`
	FalseNegativeFiles []string          `json:"false_negative_files"`
	TruePositives      int               `json:"true_positives"`
	FalsePositives     int               `json:"false_positives"`
	FalseNegatives     int               `json:"false_negatives"`
	Precision          float64           `json:"precision"`
	Recall             float64           `json:"recall"`
	F1                 float64           `json:"f1"`
	MandatoryFound     bool              `json:"mandatory_found"`
	NoChangeControl    bool              `json:"no_change_control,omitempty"`
	FalseEdit          bool              `json:"false_edit,omitempty"`
}

// PlanSelectionWholePlan evaluates the deduplicated union of all concrete edit
// proposals (ADD/MODIFY/REMOVE) across the entire exported change plan against
// the deduplicated union of all expected files in the scenario GroundTruth.
// Extra edit files proposed on supporting BPMN elements outside labeled truth
// cases are still counted as false positives, matching the developer-facing
// whole-plan file-selection metric.
type PlanSelectionWholePlan struct {
	ExpectedFiles      []string `json:"expected_files"`
	ProposedEdits      []string `json:"proposed_edits"`
	ExcludedNonEdit    []string `json:"excluded_non_edit,omitempty"`
	TruePositiveFiles  []string `json:"true_positive_files"`
	FalsePositiveFiles []string `json:"false_positive_files"`
	FalseNegativeFiles []string `json:"false_negative_files"`
	TruePositives      int      `json:"true_positives"`
	FalsePositives     int      `json:"false_positives"`
	FalseNegatives     int      `json:"false_negatives"`
	Precision          float64  `json:"precision"`
	Recall             float64  `json:"recall"`
	F1                 float64  `json:"f1"`
	MandatoryFound     bool     `json:"mandatory_found"`
}

// PlanSelectionReport summarizes agent file-selection performance across a
// frozen ground-truth reference following docs/METHODOLOGY.md:
//   - deduplicate normalized existing file paths within each case scope AND at
//     the whole-plan scenario level;
//   - exclude NO_ACTION, VERIFY, and UNRESOLVED from proposed edits;
//   - score positive cases with equal weight for macro precision/recall/F1
//     (zero when a positive case has no proposed edits);
//   - report no-change controls separately by whether they trigger a false edit;
//   - report whole-plan unique edit TP/FP/FN files and P/R/F1 across all BPMN
//     elements in the exported plan.
type PlanSelectionReport struct {
	WholePlan           PlanSelectionWholePlan `json:"whole_plan"`
	PositiveCases       int                    `json:"positive_cases"`
	MacroPrecision      float64                `json:"macro_precision"`
	MacroRecall         float64                `json:"macro_recall"`
	MacroF1             float64                `json:"macro_f1"`
	AllMandatoryFound   bool                   `json:"all_mandatory_found"`
	NoChangeControls    int                    `json:"no_change_controls"`
	FalseEditControls   int                    `json:"false_edit_controls"`
	ExcludedNonEditRows int                    `json:"excluded_non_edit_rows"`
	Cases               []PlanSelectionCase    `json:"cases"`
}

func isProposedEditAction(action domain.RequiredAction) bool {
	switch action {
	case domain.ActionAdd, domain.ActionModify, domain.ActionRemove:
		return true
	default:
		return false
	}
}

type exportedChangePlanPayload struct {
	Plans []PlanEntry `json:"plans"`
}

// EvaluateChangePlanJSON parses an exported change-plan-*.json document and
// evaluates both per-case and whole-plan unique edit selection against truth.
func EvaluateChangePlanJSON(planJSON []byte, truth GroundTruth) (PlanSelectionReport, error) {
	var payload exportedChangePlanPayload
	if err := json.Unmarshal(planJSON, &payload); err != nil {
		return PlanSelectionReport{}, fmt.Errorf("parse change plan json: %w", err)
	}
	return EvaluatePlanSelection(payload.Plans, truth)
}

// EvaluatePlanSelection evaluates agent file-selection proposals against a
// frozen GroundTruth scope without mutating inputs.
func EvaluatePlanSelection(entries []PlanEntry, truth GroundTruth) (PlanSelectionReport, error) {
	if err := truth.Validate(); err != nil {
		return PlanSelectionReport{}, err
	}
	if len(truth.Cases) == 0 {
		return PlanSelectionReport{}, errors.New("ground truth requires at least one case")
	}
	editsByCase := map[string]map[string]bool{}
	excludedByCase := map[string]map[string]bool{}
	allEdits := map[string]bool{}
	allExcluded := map[string]bool{}
	excludedRows := 0
	for _, entry := range entries {
		file := normalizePath(entry.File)
		if file == "" {
			continue
		}
		key := caseKey(entry.ChangeType, entry.ElementID)
		if isProposedEditAction(entry.Action) {
			if editsByCase[key] == nil {
				editsByCase[key] = map[string]bool{}
			}
			editsByCase[key][file] = true
			allEdits[file] = true
		} else {
			excludedRows++
			if excludedByCase[key] == nil {
				excludedByCase[key] = map[string]bool{}
			}
			excludedByCase[key][file] = true
			allExcluded[file] = true
		}
	}

	sortedCases := append([]Case(nil), truth.Cases...)
	sort.Slice(sortedCases, func(i, j int) bool {
		return caseKey(sortedCases[i].ChangeType, sortedCases[i].ElementID) < caseKey(sortedCases[j].ChangeType, sortedCases[j].ElementID)
	})

	allExpected := map[string]bool{}
	report := PlanSelectionReport{
		AllMandatoryFound:   true,
		ExcludedNonEditRows: excludedRows,
		Cases:               make([]PlanSelectionCase, 0, len(sortedCases)),
	}
	var sumP, sumR float64
	for _, truthCase := range sortedCases {
		key := caseKey(truthCase.ChangeType, truthCase.ElementID)
		expected := expectedMap(truthCase.Expected)
		for f := range expected {
			allExpected[f] = true
		}
		edits := editsByCase[key]
		excluded := excludedByCase[key]
		var excludedFiles []string
		for f := range excluded {
			if !edits[f] {
				excludedFiles = append(excludedFiles, f)
			}
		}
		sort.Strings(excludedFiles)

		proposed := fileSetKeys(edits)
		item := PlanSelectionCase{
			ChangeType:      truthCase.ChangeType,
			ElementID:       truthCase.ElementID,
			ExpectedFiles:   sortedKeys(expected),
			ProposedEdits:   proposed,
			ExcludedNonEdit: excludedFiles,
		}
		if len(expected) == 0 {
			item.NoChangeControl = true
			item.FalsePositiveFiles = append([]string(nil), proposed...)
			item.FalsePositives = len(proposed)
			item.FalseEdit = len(proposed) > 0
			item.MandatoryFound = !item.FalseEdit
			report.NoChangeControls++
			if item.FalseEdit {
				report.FalseEditControls++
			}
			report.Cases = append(report.Cases, item)
			continue
		}

		var tpFiles, fpFiles, fnFiles []string
		for _, f := range proposed {
			if _, ok := expected[f]; ok {
				tpFiles = append(tpFiles, f)
			} else {
				fpFiles = append(fpFiles, f)
			}
		}
		for _, f := range item.ExpectedFiles {
			if !edits[f] {
				fnFiles = append(fnFiles, f)
			}
		}
		item.TruePositiveFiles = tpFiles
		item.FalsePositiveFiles = fpFiles
		item.FalseNegativeFiles = fnFiles
		item.TruePositives = len(tpFiles)
		item.FalsePositives = len(fpFiles)
		item.FalseNegatives = len(fnFiles)
		item.Precision = ratio(item.TruePositives, item.TruePositives+item.FalsePositives)
		item.Recall = ratio(item.TruePositives, item.TruePositives+item.FalseNegatives)
		if item.Precision+item.Recall > 0 {
			item.F1 = round(2 * item.Precision * item.Recall / (item.Precision + item.Recall))
		}
		item.MandatoryFound = item.FalseNegatives == 0
		if !item.MandatoryFound {
			report.AllMandatoryFound = false
		}
		report.PositiveCases++
		sumP += item.Precision
		sumR += item.Recall
		report.Cases = append(report.Cases, item)
	}
	if report.PositiveCases > 0 {
		report.MacroPrecision = round(sumP / float64(report.PositiveCases))
		report.MacroRecall = round(sumR / float64(report.PositiveCases))
		if report.MacroPrecision+report.MacroRecall > 0 {
			report.MacroF1 = round(2 * report.MacroPrecision * report.MacroRecall / (report.MacroPrecision + report.MacroRecall))
		}
	}

	wholeExpected := fileSetKeys(allExpected)
	wholeProposed := fileSetKeys(allEdits)
	var wholeExcluded []string
	for f := range allExcluded {
		if !allEdits[f] {
			wholeExcluded = append(wholeExcluded, f)
		}
	}
	sort.Strings(wholeExcluded)
	var wholeTP, wholeFP, wholeFN []string
	for _, f := range wholeProposed {
		if allExpected[f] {
			wholeTP = append(wholeTP, f)
		} else {
			wholeFP = append(wholeFP, f)
		}
	}
	for _, f := range wholeExpected {
		if !allEdits[f] {
			wholeFN = append(wholeFN, f)
		}
	}
	wp := PlanSelectionWholePlan{
		ExpectedFiles:      wholeExpected,
		ProposedEdits:      wholeProposed,
		ExcludedNonEdit:    wholeExcluded,
		TruePositiveFiles:  wholeTP,
		FalsePositiveFiles: wholeFP,
		FalseNegativeFiles: wholeFN,
		TruePositives:      len(wholeTP),
		FalsePositives:     len(wholeFP),
		FalseNegatives:     len(wholeFN),
		MandatoryFound:     len(wholeFN) == 0,
	}
	if len(wholeExpected) > 0 {
		wp.Precision = ratio(wp.TruePositives, wp.TruePositives+wp.FalsePositives)
		wp.Recall = ratio(wp.TruePositives, wp.TruePositives+wp.FalseNegatives)
		if wp.Precision+wp.Recall > 0 {
			wp.F1 = round(2 * wp.Precision * wp.Recall / (wp.Precision + wp.Recall))
		}
	} else {
		wp.MandatoryFound = wp.FalsePositives == 0
	}
	report.WholePlan = wp
	return report, nil
}

// FormatPlanSelectionMarkdown renders both whole-plan unique-file TP/FP/FN
// (primary scenario metric per Bab III) and per-change labeled scope metrics
// (per docs/METHODOLOGY.md) for reproducible thesis reporting.
func FormatPlanSelectionMarkdown(report PlanSelectionReport) []byte {
	var out bytes.Buffer
	wp := report.WholePlan
	out.WriteString("# Plan File Selection Evaluation\n\n")
	out.WriteString("## Whole-plan unique file selection (scenario primary metric)\n\n")
	fmt.Fprintf(&out, "| Metric | Value |\n|---|---:|\n")
	fmt.Fprintf(&out, "| Precision | %.4f (%d/%d) |\n", wp.Precision, wp.TruePositives, wp.TruePositives+wp.FalsePositives)
	fmt.Fprintf(&out, "| Recall | %.4f (%d/%d) |\n", wp.Recall, wp.TruePositives, wp.TruePositives+wp.FalseNegatives)
	fmt.Fprintf(&out, "| F1 | %.4f |\n", wp.F1)
	fmt.Fprintf(&out, "| TP / FP / FN | %d / %d / %d |\n", wp.TruePositives, wp.FalsePositives, wp.FalseNegatives)
	fmt.Fprintf(&out, "| All mandatory found (whole plan) | %t |\n\n", wp.MandatoryFound)
	fmt.Fprintf(&out, "- **TP files:** %s\n", formatFileList(wp.TruePositiveFiles))
	fmt.Fprintf(&out, "- **FP files:** %s\n", formatFileList(wp.FalsePositiveFiles))
	fmt.Fprintf(&out, "- **FN files:** %s\n", formatFileList(wp.FalseNegativeFiles))
	if len(wp.ExcludedNonEdit) > 0 {
		fmt.Fprintf(&out, "- **Excluded non-edit (`VERIFY`/`NO_ACTION`):** %s\n", formatFileList(wp.ExcludedNonEdit))
	}
	out.WriteString("\n## Per-change file selection (labeled scope diagnostic)\n\n")
	fmt.Fprintf(&out, "| Metric | Value |\n|---|---:|\n")
	fmt.Fprintf(&out, "| Positive labeled cases | %d |\n", report.PositiveCases)
	fmt.Fprintf(&out, "| Macro Precision / Recall / F1 | %.4f / %.4f / %.4f |\n", report.MacroPrecision, report.MacroRecall, report.MacroF1)
	fmt.Fprintf(&out, "| All mandatory found (every labeled case) | %t |\n", report.AllMandatoryFound)
	if report.NoChangeControls > 0 {
		fmt.Fprintf(&out, "| No-change controls (false edits) | %d (%d false) |\n", report.NoChangeControls, report.FalseEditControls)
	}
	out.WriteString("\n| Change | Element | Expected | Proposed | TP | FP | FN | P | R | F1 | Mandatory |\n")
	out.WriteString("|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---|\n")
	for _, c := range report.Cases {
		if c.NoChangeControl {
			fmt.Fprintf(&out, "| %s | `%s` (control) | 0 | %d | 0 | %d | 0 | n/a | n/a | n/a | %t |\n",
				c.ChangeType, c.ElementID, len(c.ProposedEdits), c.FalsePositives, c.MandatoryFound)
			continue
		}
		fmt.Fprintf(&out, "| %s | `%s` | %d | %d | %d | %d | %d | %.4f | %.4f | %.4f | %t |\n",
			c.ChangeType, c.ElementID, len(c.ExpectedFiles), len(c.ProposedEdits),
			c.TruePositives, c.FalsePositives, c.FalseNegatives, c.Precision, c.Recall, c.F1, c.MandatoryFound)
	}
	return out.Bytes()
}

func formatFileList(files []string) string {
	if len(files) == 0 {
		return "(none)"
	}
	quoted := make([]string, len(files))
	for i, f := range files {
		quoted[i] = "`" + f + "`"
	}
	return strings.Join(quoted, ", ")
}
