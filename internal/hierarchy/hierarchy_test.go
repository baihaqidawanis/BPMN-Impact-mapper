package hierarchy

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

const ns = `xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:c1="urn:child"`

func write(t *testing.T, root, name, body string) string {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`<definitions `+ns+`>`+body+`</definitions>`), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func fixture(t *testing.T) string {
	root := t.TempDir()
	write(t, root, "docs/level-1/role-l1-inv.bpmn", `<process id="P1" name="Inventory"><callActivity id="L1Call" name="Adjustment" calledElement="c1:P2"/></process>`)
	write(t, root, "docs/level-2/role-l2-adj.bpmn", `<process id="P2" name="Adjustment"><callActivity id="L2Call" name="Submit adjustment" calledElement="c1:P3"/></process>`)
	write(t, root, "docs/level-3/role-l3-submit.bpmn", `<process id="P3" name="Submit"><userTask id="T1" name="Isi alasan"/><serviceTask id="T2" name="Simpan adjustment"/></process>`)
	write(t, root, "node_modules/x/ignored.bpmn", `<process id="PX"><callActivity id="Bad" calledElement="P3"/></process>`)
	write(t, root, "docs/broken.bpmn", `<process`)
	return root
}

func TestParserStripsCalledElementPrefix(t *testing.T) {
	graph, err := bpmn.Parse([]byte(`<definitions `+ns+`><process id="P"><callActivity id="C" calledElement="c1:Child"/></process></definitions>`), bpmn.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if got := graph.Elements["C"].CalledElement; got != "Child" {
		t.Fatalf("called element %q", got)
	}
}

func TestScanBuildsPathsAndSkipsVendorAndBrokenModels(t *testing.T) {
	index := Scan(fixture(t))
	if index.Models() != 3 {
		t.Fatalf("models %d", index.Models())
	}
	paths := index.Paths("P3")
	if len(paths) != 1 || len(paths[0]) != 2 {
		t.Fatalf("paths %+v", paths)
	}
	if paths[0][0].Parent.ID != "P1" || paths[0][0].Parent.Level != 1 || paths[0][1].CallActivityName != "Submit adjustment" || paths[0][1].Parent.Level != 2 {
		t.Fatalf("path %+v", paths[0])
	}
	called := index.Called("P3")
	if !called.Resolved || called.File != "docs/level-3/role-l3-submit.bpmn" || called.Level != 3 || len(called.Tasks) != 2 {
		t.Fatalf("called %+v", called)
	}
	if index.Digest() == "" {
		t.Fatal("missing digest")
	}
}

func TestAnnotateChangesAddsCalledProcessAndRetargetWarning(t *testing.T) {
	index := Scan(fixture(t))
	oldGraph := &domain.Graph{ProcessNames: map[string]string{"P2": ""}, Elements: map[string]*domain.Element{"L2Call": {ID: "L2Call", Type: "callActivity", CalledElement: "P9"}}}
	newGraph := &domain.Graph{ProcessNames: map[string]string{"P2": "Adjustment"}, Elements: map[string]*domain.Element{"L2Call": {ID: "L2Call", Type: "callActivity", CalledElement: "P3", ProcessID: "P2"}}}
	changes := []domain.Change{{ChangeType: domain.AddTask, NewElement: newGraph.Elements["L2Call"]}}
	warnings := index.AnnotateChanges(oldGraph, newGraph, changes)
	if len(warnings) != 1 || warnings[0].Code != "CALL_ACTIVITY_RETARGETED" {
		t.Fatalf("warnings %+v", warnings)
	}
	terms := changes[0].Context.CalledProcessTerms()
	if len(terms) != 3 || terms[0] != "Submit" {
		t.Fatalf("terms %v", terms)
	}
	described := index.Describe(newGraph, "docs/level-2/after.bpmn")
	if described == nil || described.Process.Level != 2 || len(described.Paths) != 1 || len(described.Calls) != 1 || !described.Calls[0].Resolved {
		t.Fatalf("described %+v", described)
	}
}

func TestUnresolvedCalledProcessAddsNoQueryTerms(t *testing.T) {
	index := Scan(t.TempDir())
	changes := []domain.Change{{ChangeType: domain.AddTask, NewElement: &domain.Element{ID: "C", Type: "callActivity", CalledElement: "Missing"}}}
	index.AnnotateChanges(nil, nil, changes)
	if changes[0].Context.CalledProcess == nil || changes[0].Context.CalledProcess.Resolved || changes[0].Context.CalledProcessTerms() != nil {
		t.Fatalf("context %+v", changes[0].Context)
	}
}

func TestDescribeReturnsNilWithoutLinks(t *testing.T) {
	graph := &domain.Graph{ProcessNames: map[string]string{"Alone": ""}, Elements: map[string]*domain.Element{}}
	if Scan(fixture(t)).Describe(graph, "x.bpmn") != nil {
		t.Fatal("expected nil hierarchy")
	}
}

func TestLevel(t *testing.T) {
	for file, want := range map[string]int{"a/level-3/x.bpmn": 3, "role-staff-l2-inv.bpmn": 2, "plain.bpmn": -1, "x/level-0/a.bpmn": 0, "docs/level-2-p2p/l2-ap.bpmn": 2, "docs/bpm/l3-adj-submit.bpmn": 3, "docs/all-tasks.bpmn": -1} {
		if got := Level(file); got != want {
			t.Fatalf("%s: %d", file, got)
		}
	}
}

func TestResolveKeepsIdentityEmptyWithoutLinks(t *testing.T) {
	graph := &domain.Graph{ProcessNames: map[string]string{"Alone": ""}, Elements: map[string]*domain.Element{}}
	if described, warnings, identity := Resolve(fixture(t), nil, graph, graph, nil); described != nil || warnings != nil || identity != "" {
		t.Fatalf("got %+v %+v %q", described, warnings, identity)
	}
	linked := &domain.Graph{ProcessNames: map[string]string{"P3": "Submit"}, Elements: map[string]*domain.Element{}}
	if described, _, identity := Resolve(fixture(t), nil, linked, linked, nil, "", "docs/level-3/x.bpmn"); described == nil || identity == "" {
		t.Fatalf("got %+v %q", described, identity)
	}
}
