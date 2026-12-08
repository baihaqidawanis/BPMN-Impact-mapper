package planning

import (
	"context"
	"fmt"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// headFallbackTools answers every inspection with the file head, as the
// source tool does when no query word occurs in the file, and every read
// with the window that starts at the requested line.
type headFallbackTools struct{ requests *[]ToolRequest }

func (headFallbackTools) Identity() string { return "fake-head-fallback" }

func (f headFallbackTools) Execute(_ context.Context, q ToolRequest) (ToolResult, error) {
	*f.requests = append(*f.requests, q)
	line := 1
	if q.Name == "read_source" {
		line = q.StartLine
	}
	c := Candidate{File: q.File, Origin: "agent-source-tool", SuggestedAction: domain.ActionVerify}
	for n := line; n < line+3; n++ {
		c.Evidence = append(c.Evidence, EvidenceItem{ID: fmt.Sprintf("read-%d", n), Type: "SOURCE_TOOL", Location: fmt.Sprintf("%s:%d", q.File, n), Excerpt: fmt.Sprintf("line %d", n)})
	}
	return ToolResult{Candidates: []Candidate{c}, HeadFallback: q.Name == "inspect_source"}, nil
}

func TestHeadFallbackReadsTheRetrievalLineInstead(t *testing.T) {
	const test = "backend/internal/leave/domain/leave_request_test.go"
	const doc = "README.md"
	bundle := EvidenceBundle{Changes: []ChangeInput{{
		ChangeType: domain.AddTask, ElementID: "L3S-WORKDAYS", ElementName: "Hitung lama cuti dalam hari kerja",
		Candidates: []Candidate{
			{File: test, Layer: "domain", Evidence: []EvidenceItem{
				{ID: "E01", Type: "BM25", Location: test + ":17", Excerpt: "func TestNewRequestCountsDaysInclusive(t *testing.T) {"},
				{ID: "E02", Type: "SEMANTIC_SIMILARITY", Location: test + ":88", Excerpt: "{\"own request\", ...},"},
			}},
			{File: doc, Layer: "docs"},
		},
	}}}
	var requests []ToolRequest
	e := FocusedEngine{Tools: headFallbackTools{&requests}, UltraLight: true, Strategy: StrategyFast}
	out, read := e.precollectSource(context.Background(), bundle, 4)

	inspected := 0
	for _, q := range requests {
		if q.Name == "inspect_source" && q.File == test {
			inspected++
		}
	}
	if inspected != 1 {
		t.Fatalf("expected one inspection of the test, got %+v", requests)
	}
	var anchor *ToolObservation
	for i := range read {
		if read[i].Request.Name == "read_source" && read[i].Request.File == test {
			anchor = &read[i]
		}
	}
	if anchor == nil || anchor.Request.StartLine != 17 {
		t.Fatalf("expected a read from the BM25 line 17, got %+v", read)
	}
	var ids []string
	for _, c := range out.Changes[0].Candidates {
		if c.File != test {
			continue
		}
		for _, ev := range c.Evidence {
			ids = append(ids, ev.ID)
		}
	}
	have := map[string]bool{}
	for _, id := range ids {
		have[id] = true
	}
	if have["read-1"] || !have["read-17"] || !have["E01"] {
		t.Fatalf("seed should keep its retrieval items and gain the read window, not the file head: %v", ids)
	}
	// The head is kept in the record, before the read that replaced it.
	for i, o := range read {
		if o.Request.Name == "inspect_source" && o.Request.File == test {
			if i+1 >= len(read) || read[i+1].Request.Name != "read_source" || !o.Result.HeadFallback {
				t.Fatalf("head fallback should be recorded before its read: %+v", read)
			}
		}
	}
}

func TestHeadFallbackWithoutRetrievalLineKeepsTheHead(t *testing.T) {
	const test = "backend/internal/leave/domain/leave_request_test.go"
	bundle := EvidenceBundle{Changes: []ChangeInput{{
		ChangeType: domain.AddTask, ElementID: "L3S-WORKDAYS", ElementName: "Hitung lama cuti dalam hari kerja",
		Candidates: []Candidate{{File: test, Layer: "domain", Evidence: []EvidenceItem{
			// A source-tool line is not a retrieval anchor.
			{ID: "S01", Type: "SOURCE_TOOL", Location: test + ":40", Excerpt: "earlier read"},
		}}},
	}}}
	var requests []ToolRequest
	e := FocusedEngine{Tools: headFallbackTools{&requests}, UltraLight: true, Strategy: StrategyFast}
	out, read := e.precollectSource(context.Background(), bundle, 4)
	for _, q := range requests {
		if q.Name == "read_source" {
			t.Fatalf("no retrieval line, so no extra read: %+v", requests)
		}
	}
	if len(read) != 1 {
		t.Fatalf("expected the inspection alone, got %+v", read)
	}
	have := map[string]bool{}
	for _, ev := range out.Changes[0].Candidates[0].Evidence {
		have[ev.ID] = true
	}
	if !have["read-1"] {
		t.Fatalf("without an anchor the head stays as before: %v", have)
	}
}
