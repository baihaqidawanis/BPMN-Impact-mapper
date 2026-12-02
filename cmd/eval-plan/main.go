package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/evaluation"
)

func main() {
	planPath := flag.String("plan", "", "path to exported change-plan-*.json")
	truthPath := flag.String("truth", "", "path to frozen ground-truth reference.json")
	asJSON := flag.Bool("json", false, "output JSON instead of Markdown")
	flag.Parse()

	if *planPath == "" || *truthPath == "" {
		fmt.Fprintln(os.Stderr, "usage: eval-plan -plan <change-plan.json> -truth <reference.json> [-json]")
		os.Exit(2)
	}
	planBytes, err := os.ReadFile(*planPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read plan: %v\n", err)
		os.Exit(1)
	}
	truthBytes, err := os.ReadFile(*truthPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read truth: %v\n", err)
		os.Exit(1)
	}
	var truth evaluation.GroundTruth
	if err := json.Unmarshal(truthBytes, &truth); err != nil {
		fmt.Fprintf(os.Stderr, "parse truth: %v\n", err)
		os.Exit(1)
	}
	report, err := evaluation.EvaluateChangePlanJSON(planBytes, truth)
	if err != nil {
		fmt.Fprintf(os.Stderr, "evaluate plan: %v\n", err)
		os.Exit(1)
	}
	if *asJSON {
		out, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "marshal json: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(string(out))
		return
	}
	fmt.Print(string(evaluation.FormatPlanSelectionMarkdown(report)))
}
