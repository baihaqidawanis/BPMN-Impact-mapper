package filestore

import (
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmnver"
)

const testVersionBPMNv1 = `<?xml version="1.0" encoding="UTF-8"?>
<bpmn:definitions xmlns:bpmn="http://www.omg.org/spec/BPMN/20100524/MODEL" id="Defs_1">
  <bpmn:process id="Process_ReviewPR" name="Review PR" isExecutable="false">
    <bpmn:startEvent id="Start_1" name="Start"/>
    <bpmn:userTask id="Task_1" name="Review PR"/>
    <bpmn:endEvent id="End_1" name="Done"/>
    <bpmn:sequenceFlow id="Flow_1" sourceRef="Start_1" targetRef="Task_1"/>
    <bpmn:sequenceFlow id="Flow_2" sourceRef="Task_1" targetRef="End_1"/>
  </bpmn:process>
</bpmn:definitions>`

const testVersionBPMNv2 = `<?xml version="1.0" encoding="UTF-8"?>
<bpmn:definitions xmlns:bpmn="http://www.omg.org/spec/BPMN/20100524/MODEL" id="Defs_1">
  <bpmn:process id="Process_ReviewPR" name="Review PR" isExecutable="false">
    <bpmn:startEvent id="Start_1" name="Start"/>
    <bpmn:userTask id="Task_1" name="Review PR"/>
    <bpmn:serviceTask id="Task_2" name="Check Active Products"/>
    <bpmn:endEvent id="End_1" name="Done"/>
    <bpmn:sequenceFlow id="Flow_1" sourceRef="Start_1" targetRef="Task_1"/>
    <bpmn:sequenceFlow id="Flow_2" sourceRef="Task_1" targetRef="Task_2"/>
    <bpmn:sequenceFlow id="Flow_3" sourceRef="Task_2" targetRef="End_1"/>
  </bpmn:process>
</bpmn:definitions>`

func TestBPMNVersionStoreSaveDedupAndLink(t *testing.T) {
	store := NewBPMNVersionStore(t.TempDir())
	lvl := 3

	// Save v1 into a newly confirmed process.
	r1, err := store.SaveVersion(bpmnver.SaveVersionInput{
		Repository:     "Simple-ERP",
		RepositoryPath: `C:\Simple-ERP`,
		ProcessName:    "Review PR",
		Note:           "Initial baseline",
		Level:          &lvl,
		FileName:       "before.bpmn",
		XML:            testVersionBPMNv1,
	})
	if err != nil {
		t.Fatalf("save v1: %v", err)
	}
	if r1.Deduplicated || r1.Version.Label != "v1" || r1.Version.Level == nil || *r1.Version.Level != 3 {
		t.Fatalf("unexpected v1 result: %+v", r1)
	}

	// Re-saving identical XML into the same process reuses v1.
	r1Dup, err := store.SaveVersion(bpmnver.SaveVersionInput{
		ProcessID: r1.Process.ID,
		Label:     "v1-duplicate",
		XML:       testVersionBPMNv1,
	})
	if err != nil {
		t.Fatalf("save duplicate v1: %v", err)
	}
	if !r1Dup.Deduplicated || r1Dup.Version.ID != r1.Version.ID || r1Dup.Version.Label != "v1" {
		t.Fatalf("expected deduplicated v1, got %+v", r1Dup)
	}

	// Save v2 into the same process.
	r2, err := store.SaveVersion(bpmnver.SaveVersionInput{
		ProcessID: r1.Process.ID,
		Note:      "Added product check",
		FileName:  "after.bpmn",
		XML:       testVersionBPMNv2,
	})
	if err != nil {
		t.Fatalf("save v2: %v", err)
	}
	if r2.Deduplicated || r2.Version.Label != "v2" || len(r2.Process.Versions) != 2 {
		t.Fatalf("unexpected v2 result: %+v", r2)
	}

	// Link an analysis ID to v1 and v2 and verify versions remain readable.
	linked, err := store.LinkAnalysis(r1.Process.ID, r1.Version.ID, r2.Version.ID, "0123456789abcdef0123456789abcdef", "")
	if err != nil {
		t.Fatalf("link analysis: %v", err)
	}
	if len(linked.Versions[0].AnalysisIDs) != 1 || len(linked.Versions[1].AnalysisIDs) != 1 {
		t.Fatalf("expected analysis IDs linked on both versions: %+v", linked.Versions)
	}
	gotV1, err := store.GetVersion(r1.Version.ID)
	if err != nil || gotV1.XML != testVersionBPMNv1 {
		t.Fatalf("expected readable v1 XML, err=%v", err)
	}
}
