package relationprobe

import (
	"reflect"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

func pairArtifacts(files ...string) []domain.Artifact {
	var out []domain.Artifact
	for _, f := range files {
		out = append(out, domain.Artifact{ID: f, File: f, Layer: "backend"})
	}
	return out
}

func pairedFiles(change domain.Change, artifacts []domain.Artifact) []string {
	var files []string
	for _, r := range PairedFiles(change, artifacts) {
		if r.Origin != "paired-file" || len(r.Evidence) != 1 || r.Evidence[0].Type != "PAIRED_FILE" {
			panic("paired file without its origin or evidence")
		}
		files = append(files, r.File)
	}
	return files
}

func TestPairedFilesAddTheTestOfRankedCode(t *testing.T) {
	artifacts := pairArtifacts(
		"backend/leave/handler.go", "backend/leave/service.go", "backend/leave/service_test.go",
		"web/leave-form.tsx", "web/leave-form.test.tsx",
	)
	change := domain.Change{Impacts: []domain.Impact{{File: "backend/leave/handler.go"}, {File: "backend/leave/service.go"}, {File: "web/leave-form.tsx"}}}
	got := pairedFiles(change, artifacts)
	if want := []string{"backend/leave/service_test.go", "web/leave-form.test.tsx"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("paired = %v, want %v", got, want)
	}
}

func TestPairedFilesAddTheCodeOfARankedTestAndSkipRankedFiles(t *testing.T) {
	artifacts := pairArtifacts("app/orders.py", "app/test_orders.py", "src/main/java/a/Order.java", "src/test/java/a/OrderTest.java")
	change := domain.Change{Impacts: []domain.Impact{{File: "app/test_orders.py"}, {File: "src/test/java/a/OrderTest.java"}}}
	if got, want := pairedFiles(change, artifacts), []string{"app/orders.py", "src/main/java/a/Order.java"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("paired = %v, want %v", got, want)
	}
	ranked := domain.Change{Impacts: []domain.Impact{{File: "app/orders.py"}, {File: "app/test_orders.py"}}}
	if got := pairedFiles(ranked, artifacts); len(got) != 0 {
		t.Fatalf("ranked pair added again: %v", got)
	}
}
