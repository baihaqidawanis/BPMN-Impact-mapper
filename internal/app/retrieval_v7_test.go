package app_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/app"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/mapping"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/planning"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/wiring"
)

type recordingBridge struct {
	calls     int
	artifacts int
}

func (b *recordingBridge) Annotate(_ context.Context, changes []domain.Change, artifacts []domain.Artifact) ([]domain.Warning, map[string]string) {
	b.calls++
	b.artifacts = len(artifacts)
	for i := range changes {
		changes[i].BridgeTerms = []string{"bridged"}
	}
	return []domain.Warning{{Code: "QUERY_BRIDGE_TEST", Message: "recorded"}}, map[string]string{"query_bridge_policy": "test"}
}

// The query bridge runs before retrieval and its terms, warning and metadata
// reach the report; paired files reach the planner as related candidates.
func TestQueryBridgeAndPairedFilesReachReportAndPlanner(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("..", "..", "testdata", "source-callers"))); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"handler", "service", "store"} {
		test := "package backend\n\nimport \"testing\"\n\nfunc Test" + strings.ToUpper(name[:1]) + name[1:] + "(t *testing.T) {}\n"
		if err := os.WriteFile(filepath.Join(root, "backend", name+"_test.go"), []byte(test), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	request := app.Request{RepositoryPath: root, OldBPMNPath: filepath.Join(root, "old.bpmn"), NewBPMNPath: filepath.Join(root, "new.bpmn"), Method: domain.MethodBM25, Retrieval: mapping.Options{TopK: 3}}
	analyzer := wiring.NewAnalyzerWithSemanticEmbedder(&constantTestEmbedder{})
	bridge := &recordingBridge{}
	analyzer.QueryBridge = bridge
	report, err := analyzer.Analyze(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if bridge.calls != 1 || bridge.artifacts == 0 {
		t.Fatalf("bridge calls = %d with %d artifacts", bridge.calls, bridge.artifacts)
	}
	if report.MethodMetadata["query_bridge_policy"] != "test" || report.MethodMetadata["paired_file_policy"] == "" {
		t.Fatalf("metadata = %v", report.MethodMetadata)
	}
	warned := false
	for _, w := range report.Warnings {
		warned = warned || w.Code == "QUERY_BRIDGE_TEST"
	}
	if !warned {
		t.Fatal("bridge warning dropped")
	}
	pairs := 0
	for _, c := range report.Changes {
		if len(c.BridgeTerms) != 1 {
			t.Fatalf("bridge terms lost: %+v", c.BridgeTerms)
		}
		ranked := map[string]bool{}
		for _, impact := range c.Impacts {
			ranked[impact.File] = true
		}
		for _, r := range c.RelatedFiles {
			if r.Origin != "paired-file" {
				continue
			}
			pairs++
			if !strings.HasSuffix(r.File, "_test.go") || !ranked[strings.TrimSuffix(r.File, "_test.go")+".go"] {
				t.Fatalf("pair %s is not the test of a ranked file", r.File)
			}
		}
	}
	if pairs == 0 {
		t.Fatal("no ranked backend file received its test")
	}
	bundle := planning.BuildEvidenceBundle(report, planning.DefaultLimits())
	for _, c := range bundle.Changes {
		for _, candidate := range c.Candidates {
			if candidate.Origin == "paired-file" {
				if candidate.RetrievalScore != nil || candidate.SuggestedAction != domain.ActionVerify {
					t.Fatalf("paired candidate has a score or action: %+v", candidate)
				}
				return
			}
		}
	}
	t.Fatal("planner did not receive a paired file")
}
