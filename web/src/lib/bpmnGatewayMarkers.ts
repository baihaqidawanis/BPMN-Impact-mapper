const bpmnNamespace = "http://www.omg.org/spec/BPMN/20100524/MODEL";
const diagramNamespace = "http://www.omg.org/spec/BPMN/20100524/DI";

export function showExclusiveGatewayMarkers(xml: string): string {
  const document = new DOMParser().parseFromString(xml, "application/xml");
  const gateways = new Set(
    Array.from(document.getElementsByTagNameNS(bpmnNamespace, "exclusiveGateway"),
      gateway => gateway.getAttribute("id")),
  );
  let changed = false;
  for (const shape of Array.from(document.getElementsByTagNameNS(diagramNamespace, "BPMNShape"))) {
    const reference = shape.getAttribute("bpmnElement")?.split(":").pop();
    const visible = shape.getAttribute("isMarkerVisible");
    if (reference && gateways.has(reference) && visible !== "true" && visible !== "1") {
      shape.setAttribute("isMarkerVisible", "true");
      changed = true;
    }
  }
  return changed ? new XMLSerializer().serializeToString(document) : xml;
}
