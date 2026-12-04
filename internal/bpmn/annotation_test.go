package bpmn_test

import (
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
)

const annotatedProcess = `<?xml version="1.0" encoding="UTF-8"?>
<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" id="defs">
  <process id="P" name="Approval">
    <startEvent id="S"/>
    <serviceTask id="Check" name="Check products">
      <documentation>Reads every line product.</documentation>
    </serviceTask>
    <endEvent id="E"/>
    <sequenceFlow id="f1" sourceRef="S" targetRef="Check"/>
    <sequenceFlow id="f2" sourceRef="Check" targetRef="E"/>
    <textAnnotation id="A1"><text>Inactive products
      reject the request automatically.</text></textAnnotation>
    <textAnnotation id="A2"><text>Ignored: attached to a flow.</text></textAnnotation>
    <textAnnotation id="A3"><text>  </text></textAnnotation>
    <association id="as1" sourceRef="Check" targetRef="A1"/>
    <association id="as2" sourceRef="A2" targetRef="f1"/>
    <association id="as3" sourceRef="A3" targetRef="E"/>
  </process>
</definitions>`

func TestParseAttachesTextAnnotationsAsNotes(t *testing.T) {
	graph, err := bpmn.Parse([]byte(annotatedProcess), bpmn.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	want := "Reads every line product.\nNote: Inactive products reject the request automatically."
	if got := graph.Elements["Check"].Documentation; got != want {
		t.Fatalf("documentation=%q", got)
	}
	if got := graph.Elements["E"].Documentation; got != "" {
		t.Fatalf("empty annotation must not add a note: %q", got)
	}
	if _, ok := graph.Elements["A1"]; ok {
		t.Fatal("annotations are notes, not process elements")
	}
}
