// Command agent-bundle rebuilds the evidence bundle a planning session
// receives from a stored impact report, with the same limits and grouping the
// server uses (agentjobs.AgentLimits and planning.BuildAgentBundle). It prints
// the planner's units and candidate files as JSON, so evaluation can measure
// which reference files reach the planner without running a model.
//
//	agent-bundle -report impact-report.json -pair bpmn-inputs.json
//	agent-bundle -report impact-report.json -before before.bpmn -after after.bpmn
//
// With -repo it also loads the source snapshot the server would load and
// prints, per unit, the candidates an ultra-light Analyst reads first
// (initial) and those it keeps in reserve (planning.LightSeedPreview).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/agentjobs"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/agenttools"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/ingest"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/planning"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/wiring"
)

type candidate struct {
	File       string `json:"file"`
	Symbol     string `json:"symbol,omitempty"`
	Origin     string `json:"origin,omitempty"`
	PairedWith string `json:"paired_with,omitempty"`
}

type unit struct {
	ChangeType      domain.ChangeType `json:"change_type"`
	ElementID       string            `json:"element_id"`
	SupportingFlows []string          `json:"supporting_flow_ids,omitempty"`
	Candidates      []candidate       `json:"candidates"`
	Initial         []candidate       `json:"initial,omitempty"`
	Reserve         []candidate       `json:"reserve,omitempty"`
}

type options struct {
	reportPath, pairPath, beforePath, afterPath, mode, repo string
	foldRetargets, patternRulesOff                          bool
	paired                                                  int
	pairedPlacement                                         string
}

func main() {
	reportPath := flag.String("report", "", "impact-report.json")
	pairPath := flag.String("pair", "", "bpmn-inputs.json of a server analysis")
	beforePath := flag.String("before", "", "before.bpmn (instead of -pair)")
	afterPath := flag.String("after", "", "after.bpmn (instead of -pair)")
	mode := flag.String("mode", "ultra-light", "review mode: focused, light, ultra-light or full")
	foldRetargets := flag.Bool("fold-retargets", true, "server --agent-fold-retargets")
	patternRules := flag.String("pattern-rules", "on", "server --pattern-rules: on or off")
	repo := flag.String("repo", "", "repository the server analysed; adds the ultra-light seed split per unit")
	paired := flag.Int("paired", -1, "override Limits.PairedPerChange (-1 keeps the server's value; 0 rebuilds v7 bundles)")
	pairedPlacement := flag.String("paired-placement", "", "override Limits.PairedPlacement: append or after-seed")
	flag.Parse()
	// The server installs the τ rule book at start; seeding reads it.
	wiring.InstallInvisibleTaskRuleBook()
	if *patternRules != "on" && *patternRules != "off" {
		fmt.Fprintln(os.Stderr, "agent-bundle: -pattern-rules must be on or off")
		os.Exit(2)
	}
	o := options{reportPath: *reportPath, pairPath: *pairPath, beforePath: *beforePath, afterPath: *afterPath, mode: *mode, repo: *repo, foldRetargets: *foldRetargets, patternRulesOff: *patternRules == "off", paired: *paired, pairedPlacement: *pairedPlacement}
	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "agent-bundle:", err)
		os.Exit(1)
	}
}

func run(o options) error {
	reportPath, pairPath, beforePath, afterPath, mode := o.reportPath, o.pairPath, o.beforePath, o.afterPath, o.mode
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
	limits := agentjobs.AgentLimits(report, mode, o.foldRetargets, o.patternRulesOff)
	if o.paired >= 0 {
		limits.PairedPerChange = o.paired
	}
	switch o.pairedPlacement {
	case "":
	case "append":
		limits.PairedPlacement = planning.PairedAppend
	case "after-seed":
		limits.PairedPlacement = planning.PairedAfterSeed
	default:
		return fmt.Errorf("-paired-placement must be append or after-seed")
	}
	bundle := planning.BuildAgentBundle(report, limits)
	var initial, reserve [][]planning.Candidate
	if o.repo != "" {
		tools, err := agenttools.New(context.Background(), o.repo, ingest.Options{})
		if err != nil {
			return fmt.Errorf("load source snapshot: %w", err)
		}
		initial, reserve = planning.LightSeedPreview(bundle, tools)
	}
	list := func(cs []planning.Candidate) []candidate {
		out := []candidate{}
		for _, c := range cs {
			out = append(out, candidate{File: c.File, Symbol: c.Symbol, Origin: c.Origin, PairedWith: c.PairedWith})
		}
		return out
	}
	units := make([]unit, 0, len(bundle.Changes))
	for i, change := range bundle.Changes {
		u := unit{ChangeType: change.ChangeType, ElementID: change.ElementID, SupportingFlows: change.SupportingFlowIDs, Candidates: list(change.Candidates)}
		if initial != nil {
			u.Initial, u.Reserve = list(initial[i]), list(reserve[i])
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
