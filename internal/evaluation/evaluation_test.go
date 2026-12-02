package evaluation_test

import (
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/evaluation"
)

func TestEvaluateComputesHandCheckableMetrics(t *testing.T) {
	prediction := domain.Report{AnalysisID: "analysis", Method: domain.MethodHybrid, Changes: []domain.Change{
		{ChangeType: domain.AddTask, NewElement: &domain.Element{ID: "A", Type: "task"}, Impacts: []domain.Impact{
			{File: "wrong.go", Module: "other", Layer: "test", RequiredAction: domain.ActionVerify},
			{File: "a.go", Module: "core", Layer: "application", RequiredAction: domain.ActionVerify},
		}},
		{ChangeType: domain.ModifyTaskLabel, NewElement: &domain.Element{ID: "B", Type: "task"}, Impacts: []domain.Impact{
			{File: "b.go", Module: "core", Layer: "domain", RequiredAction: domain.ActionModify},
		}},
	}}
	truth := evaluation.GroundTruth{Version: "1", Cases: []evaluation.Case{
		{ChangeType: domain.AddTask, ElementID: "A", Expected: []evaluation.ExpectedImpact{{File: "a.go", Module: "core", Layer: "application", Action: domain.ActionAdd}}},
		{ChangeType: domain.ModifyTaskLabel, ElementID: "B", Expected: []evaluation.ExpectedImpact{{File: "b.go", Module: "core", Layer: "domain", Action: domain.ActionModify}}},
	}}
	result, err := evaluation.Evaluate(prediction, []byte("prediction"), truth, []byte("truth"))
	if err != nil {
		t.Fatal(err)
	}
	metrics := result.Metrics
	if metrics.Recall.At1 != 0.5 || metrics.Recall.At3 != 1 || metrics.Precision.At3 != 0.3333 || metrics.MRR != 0.75 || metrics.MAP != 0.75 {
		t.Fatalf("ranking metrics=%#v", metrics)
	}
	if metrics.FilePrecision != 0.6667 || metrics.FileRecall != 1 || metrics.FileF1 != 0.8 || metrics.ActionAccuracy != 0.5 {
		t.Fatalf("classification metrics=%#v", metrics)
	}
	if metrics.ActionMacroF1 != 0.5 || metrics.ActionConfusion.Rows[0][3] != 1 || metrics.ActionConfusion.Rows[1][1] != 1 {
		t.Fatalf("action classification=%#v", metrics)
	}
	if metrics.FalsePositiveRate != 0.3333 || metrics.UnresolvedRate != 0 {
		t.Fatalf("rates=%#v", metrics)
	}
}

func TestEvaluateCountsMissedExpectedFileAsUnresolvedAction(t *testing.T) {
	prediction := domain.Report{AnalysisID: "analysis", Method: domain.MethodHybrid, Changes: []domain.Change{{ChangeType: domain.AddTask, NewElement: &domain.Element{ID: "A", Type: "task"}}}}
	truth := evaluation.GroundTruth{Version: "1", Cases: []evaluation.Case{{ChangeType: domain.AddTask, ElementID: "A", Expected: []evaluation.ExpectedImpact{{File: "missing.go", Action: domain.ActionAdd}}}}}
	result, err := evaluation.Evaluate(prediction, []byte("prediction"), truth, []byte("truth"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Metrics.ActionConfusion.Rows[0][5] != 1 || result.Metrics.ActionMacroF1 != 0 {
		t.Fatalf("missed action=%#v", result.Metrics)
	}
}

func TestEvaluateSeparatesCorrectNegativeControlsFromAbstention(t *testing.T) {
	prediction := domain.Report{Changes: []domain.Change{
		{ChangeType: domain.ModifySequenceFlow, NewElement: &domain.Element{ID: "FLOW-A", Type: "sequenceFlow"}, UnresolvedImpact: []string{"no direct source reference"}},
		{ChangeType: domain.ModifySequenceFlow, NewElement: &domain.Element{ID: "FLOW-B", Type: "sequenceFlow"}, Impacts: []domain.Impact{{File: "unrelated.go", RequiredAction: domain.ActionVerify}}},
	}}
	truth := evaluation.GroundTruth{Version: "1", Cases: []evaluation.Case{
		{ChangeType: domain.ModifySequenceFlow, ElementID: "FLOW-A", Expected: []evaluation.ExpectedImpact{}},
		{ChangeType: domain.ModifySequenceFlow, ElementID: "FLOW-B", Expected: []evaluation.ExpectedImpact{}},
	}}
	result, err := evaluation.Evaluate(prediction, []byte("prediction"), truth, []byte("truth"))
	if err != nil {
		t.Fatal(err)
	}
	metrics := result.Metrics
	if metrics.NegativeControls != 2 || metrics.CorrectAbstentions != 1 || metrics.NegativeControlAccuracy != 0.5 || metrics.UnresolvedRate != 0.5 {
		t.Fatalf("negative-control and abstention metrics conflated: %#v", metrics)
	}
	if metrics.FalsePositiveRate != 1 {
		t.Fatalf("false discovery proportion=%v, want 1", metrics.FalsePositiveRate)
	}
	if !strings.Contains(string(evaluation.Markdown(result)), "Correct negative controls | 1 / 2 (0.5000)") {
		t.Fatal("negative-control result missing from Markdown")
	}
}

func TestEvaluateRejectsMismatchedBindingAndDuplicates(t *testing.T) {
	prediction := domain.Report{AnalysisID: "one", Method: domain.MethodHybrid}
	truth := evaluation.GroundTruth{Version: "1", AnalysisID: "two"}
	if _, err := evaluation.Evaluate(prediction, nil, truth, nil); err == nil {
		t.Fatal("expected analysis binding error")
	}
	truth = evaluation.GroundTruth{Version: "1", Cases: []evaluation.Case{
		{ChangeType: domain.AddTask, ElementID: "A"}, {ChangeType: domain.AddTask, ElementID: "A"},
	}}
	if err := truth.Validate(); err == nil {
		t.Fatal("expected duplicate case rejection")
	}
}

func TestEvaluateDistinguishesMissingDiffNegativeControlFromAbstention(t *testing.T) {
	// FLOW-DETECTED is present in diff with zero impacts (earns abstention credit).
	// FLOW-MISSING is absent from diff entirely (must NOT earn abstention credit).
	prediction := domain.Report{Changes: []domain.Change{
		{ChangeType: domain.ModifySequenceFlow, NewElement: &domain.Element{ID: "FLOW-DETECTED", Type: "sequenceFlow"}},
	}}
	truth := evaluation.GroundTruth{Version: "1", Cases: []evaluation.Case{
		{ChangeType: domain.ModifySequenceFlow, ElementID: "FLOW-DETECTED", Expected: []evaluation.ExpectedImpact{}},
		{ChangeType: domain.ModifySequenceFlow, ElementID: "FLOW-MISSING", Expected: []evaluation.ExpectedImpact{}},
	}}
	res, err := evaluation.Evaluate(prediction, []byte("p"), truth, []byte("t"))
	if err != nil {
		t.Fatal(err)
	}
	m := res.Metrics
	if m.NegativeControls != 2 || m.CorrectAbstentions != 1 || m.MissingNegativeControls != 1 || m.MissingDiffChanges != 1 || m.NegativeControlAccuracy != 0.5 {
		t.Fatalf("missing diff control wrongly credited: %+v", m)
	}
	if !res.Changes[0].DetectedInDiff || res.Changes[1].DetectedInDiff {
		t.Fatalf("expected DetectedInDiff true/false, got %+v", res.Changes)
	}
	md := string(evaluation.Markdown(res))
	if !strings.Contains(md, "1 missing from diff") {
		t.Fatalf("expected missing-from-diff note in Markdown:\n%s", md)
	}
}

func TestEvaluateCountsModuleAndLayerAccuracyOnlyWhenLabeled(t *testing.T) {
	prediction := domain.Report{AnalysisID: "a1", Method: domain.MethodHybrid, Changes: []domain.Change{
		{ChangeType: domain.AddTask, NewElement: &domain.Element{ID: "T1", Type: "serviceTask"}, Impacts: []domain.Impact{
			{File: "a.go", Module: "wrong_mod", Layer: "adapter", RequiredAction: domain.ActionModify},
			{File: "b.go", Module: "finance", Layer: "adapter", RequiredAction: domain.ActionModify},
		}},
	}}
	// a.go has NO module/layer label; b.go has ONLY module label (layer empty).
	truth := evaluation.GroundTruth{Version: "1", Cases: []evaluation.Case{{
		ChangeType: domain.AddTask,
		ElementID:  "T1",
		Expected: []evaluation.ExpectedImpact{
			{File: "a.go", Action: domain.ActionModify},
			{File: "b.go", Module: "finance", Action: domain.ActionModify},
		},
	}}}
	res, err := evaluation.Evaluate(prediction, []byte("p"), truth, []byte("t"))
	if err != nil {
		t.Fatal(err)
	}
	m := res.Metrics
	if m.ModuleEvaluated != 1 || m.ModuleAccuracy != 1 {
		t.Fatalf("expected ModuleEvaluated=1 ModuleAccuracy=1, got %+v", m)
	}
	if m.LayerEvaluated != 0 || m.LayerAccuracy != 0 {
		t.Fatalf("expected unlabeled Layer to have LayerEvaluated=0 LayerAccuracy=0 (not 100%%), got %+v", m)
	}
	if m.ActionEvaluated != 2 || m.ActionAccuracy != 1 {
		t.Fatalf("expected ActionEvaluated=2 ActionAccuracy=1, got %+v", m)
	}
	md := string(evaluation.Markdown(res))
	if !strings.Contains(md, "1.0000 (1) / N/A (0) / 1.0000 (2)") {
		t.Fatalf("expected N/A (0) for unlabeled layer in Markdown:\n%s", md)
	}
}
