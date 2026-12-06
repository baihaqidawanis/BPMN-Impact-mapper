package hierarchy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

const relatedParent = `<?xml version="1.0" encoding="UTF-8"?>
<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" id="d">
  <process id="P_L2" name="Level two">
    <startEvent id="s"/><callActivity id="call" name="Review" calledElement="P_L3"/><endEvent id="e"/>
    <callActivity id="missing" name="Archive" calledElement="P_GONE"/>
    <sequenceFlow id="f1" sourceRef="s" targetRef="call"/><sequenceFlow id="f2" sourceRef="call" targetRef="missing"/>
    <sequenceFlow id="f3" sourceRef="missing" targetRef="e"/>
  </process>
</definitions>`

func relatedChild(task string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" id="d">
  <process id="P_L3" name="Level three">
    <startEvent id="s"/><serviceTask id="t" name="` + task + `"/><endEvent id="e"/>
    <sequenceFlow id="f1" sourceRef="s" targetRef="t"/><sequenceFlow id="f2" sourceRef="t" targetRef="e"/>
  </process>
</definitions>`
}

func writeModel(t *testing.T, path, xml string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(xml), 0o600); err != nil {
		t.Fatal(err)
	}
}

// An uploaded related level wins over the repository copy of the same
// process, and a call into a level found nowhere is reported.
func TestResolveRelatedLevelsOverrideRepositoryAndWarnUnresolved(t *testing.T) {
	root := t.TempDir()
	writeModel(t, filepath.Join(root, "level-3", "repo-l3-review.bpmn"), relatedChild("Repository review"))
	uploaded := filepath.Join(t.TempDir(), "role-l3-review.bpmn")
	writeModel(t, uploaded, relatedChild("Uploaded review"))
	graph, err := bpmn.Parse([]byte(relatedParent), bpmn.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	changes := []domain.Change{{ChangeType: domain.AddTask, NewElement: graph.Elements["call"]}}

	described, warnings, identity := Resolve(root, []string{uploaded}, graph, graph, changes)
	if identity == "" || described == nil || described.Uploaded != 1 {
		t.Fatalf("described=%+v identity=%q", described, identity)
	}
	called := changes[0].Context.CalledProcess
	if called == nil || called.File != UploadedPrefix+"role-l3-review.bpmn" || called.Level != 3 || len(called.Tasks) != 1 || called.Tasks[0] != "Uploaded review" {
		t.Fatalf("called = %+v", called)
	}
	found := false
	for _, warning := range warnings {
		if warning.Code == "CALL_ACTIVITY_UNRESOLVED" && strings.Contains(warning.Message, "P_GONE") {
			found = true
		}
		if strings.Contains(warning.Message, "P_L3") {
			t.Fatalf("resolved call reported: %+v", warning)
		}
	}
	if !found {
		t.Fatalf("missing unresolved warning: %+v", warnings)
	}

	// Without the upload the repository model is used.
	changes = []domain.Change{{ChangeType: domain.AddTask, NewElement: graph.Elements["call"]}}
	Resolve(root, nil, graph, graph, changes)
	if got := changes[0].Context.CalledProcess; got == nil || got.Tasks[0] != "Repository review" {
		t.Fatalf("repository fallback = %+v", got)
	}
}
