// Command agent-bundle rebuilds the evidence bundle a planning session
// receives from a stored impact report, with the same limits and grouping the
// server uses (agentjobs.AgentLimits and planning.BuildAgentBundle). It prints
// the planner's units and candidate files as JSON, so evaluation can measure
// which reference files reach the planner without running a model.
//
//	agent-bundle -report impact-report.json -pair bpmn-inputs.json
//	agent-bundle -report impact-report.json -before before.bpmn -after after.bpmn
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/agentjobs"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/planning"
)

type candidate struct {
	File   string `json:"file"`
	Symbol string `json:"symbol,omitempty"`
	Origin string `json:"origin,omitempty"`
}

type unit struct {
	ChangeType      domain.ChangeType `json:"change_type"`
	ElementID       string            `json:"element_id"`
	SupportingFlows []string          `json:"supporting_flow_ids,omitempty"`
	Candidates      []candidate       `json:"candidates"`
}

func main() {
	reportPath := flag.String("report", "", "impact-report.json")
	pairPath := flag.String("pair", "", "bpmn-inputs.json of a server analysis")
	beforePath := flag.String("before", "", "before.bpmn (instead of -pair)")
	afterPath := flag.String("after", "", "after.bpmn (instead of -pair)")
	mode := flag.String("mode", "ultra-light", "review mode: focused, light, ultra-light or full")
	foldRetargets := flag.Bool("fold-retargets", true, "server --agent-fold-retargets")
	flag.Parse()
	if err := run(*reportPath, *pairPath, *beforePath, *afterPath, *mode, *foldRetargets); err != nil {
		fmt.Fprintln(os.Stderr, "agent-bundle:", err)
		os.Exit(1)
	}
}

func run(reportPath, pairPath, beforePath, afterPath, mode string, foldRetargets bool) error {
	data, err := os.ReadFile(reportPath)
	if err != nil {
		return err
	}
	var report domain.Report
	if err := json.Unmarshal(data, &report); err != nil {
		return fmt.Errorf("decode report: %w", err)
	}
	before, after, err := bpmnPair(pairPath, beforePath, afterPath)
	if err != nil {
		return err
	}
	beforeGraph, err := bpmn.Parse(before, bpmn.Limits{})
	if err != nil {
		return fmt.Errorf("parse before: %w", err)
	}
	afterGraph, err := bpmn.Parse(after, bpmn.Limits{})
	if err != nil {
		return fmt.Errorf("parse after: %w", err)
	}
	report.ProcessContext = &domain.ProcessContext{Before: beforeGraph, After: afterGraph}
	bundle := planning.BuildAgentBundle(report, agentjobs.AgentLimits(report, mode, foldRetargets, false))
	units := make([]unit, 0, len(bundle.Changes))
	for _, change := range bundle.Changes {
		u := unit{ChangeType: change.ChangeType, ElementID: change.ElementID, SupportingFlows: change.SupportingFlowIDs, Candidates: []candidate{}}
		for _, c := range change.Candidates {
			u.Candidates = append(u.Candidates, candidate{File: c.File, Symbol: c.Symbol, Origin: c.Origin})
		}
		units = append(units, u)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", " ")
	return encoder.Encode(map[string]any{"analysis_id": report.AnalysisID, "mode": mode, "units": units})
}

func bpmnPair(pairPath, beforePath, afterPath string) ([]byte, []byte, error) {
	if pairPath != "" {
		data, err := os.ReadFile(pairPath)
		if err != nil {
			return nil, nil, err
		}
		var pair domain.BPMNPair
		if err := json.Unmarshal(data, &pair); err != nil {
			return nil, nil, fmt.Errorf("decode BPMN pair: %w", err)
		}
		return []byte(pair.BeforeXML), []byte(pair.AfterXML), nil
	}
	if beforePath == "" || afterPath == "" {
		return nil, nil, fmt.Errorf("give -pair or both -before and -after")
	}
	before, err := os.ReadFile(beforePath)
	if err != nil {
		return nil, nil, err
	}
	after, err := os.ReadFile(afterPath)
	if err != nil {
		return nil, nil, err
	}
	return before, after, nil
}
