"""BPMN DI for the active pattern experiments, separate from the business graph."""

import xml.etree.ElementTree as ET

from build_structural_scenarios import q, tag


def set_bounds(bounds, box):
    bounds.attrib.update(dict(zip(("x", "y", "width", "height"), map(str, box))))


def set_label(diagram_element, box):
    label = diagram_element.find(q("bpmndi", "BPMNLabel"))
    if label is None:
        label = ET.SubElement(diagram_element, q("bpmndi", "BPMNLabel"))
    bounds = label.find(q("dc", "Bounds"))
    if bounds is None:
        bounds = ET.SubElement(label, q("dc", "Bounds"))
    set_bounds(bounds, box)


class Layout:
    def __init__(self, root, prefix, right, lane_bottoms):
        self.prefix = prefix
        self.flows = {flow.get("id"): flow for flow in root.iter(tag("sequenceFlow"))}
        self.shapes = {shape.get("bpmnElement"): shape for shape in root.iter(q("bpmndi", "BPMNShape"))}
        self.edges = {edge.get("bpmnElement"): edge for edge in root.iter(q("bpmndi", "BPMNEdge"))}
        self.boxes = {}
        participant = root.find(".//" + tag("participant"))
        set_bounds(self.shapes[participant.get("id")].find(q("dc", "Bounds")),
                   (20, 40, right - 20, lane_bottoms[-1] - 40))
        top = 40
        for lane, bottom in zip(root.iter(tag("lane")), lane_bottoms, strict=True):
            set_bounds(self.shapes[lane.get("id")].find(q("dc", "Bounds")), (50, top, right - 50, bottom - top))
            top = bottom

    def identifier(self, suffix):
        return suffix if suffix in self.shapes or suffix in self.edges else self.prefix + suffix

    def show_gateway_markers(self, *suffixes):
        for suffix in suffixes:
            self.shapes[self.identifier(suffix)].set("isMarkerVisible", "true")

    def node(self, suffix, x, center, width=None, caption=None):
        identifier = self.identifier(suffix)
        shape = self.shapes[identifier]
        bounds = shape.find(q("dc", "Bounds"))
        width = width or float(bounds.get("width"))
        height = float(bounds.get("height"))
        self.boxes[identifier] = (x, center - height / 2, width, height)
        set_bounds(bounds, self.boxes[identifier])
        if caption:
            set_label(shape, caption)
        elif shape.find(q("bpmndi", "BPMNLabel")) is not None:
            set_label(shape, (x + width / 2 - 65, center + height / 2 + 7, 130, 31))

    def port(self, identifier, side):
        x, y, width, height = self.boxes[identifier]
        return {
            "left": (x, y + height / 2),
            "right": (x + width, y + height / 2),
            "top": (x + width / 2, y),
            "bottom": (x + width / 2, y + height),
            # Lower-left quadrant of a gateway diamond.
            "diamond-lower-left": (x + width / 4, y + height * 3 / 4),
        }[side]

    def edge(self, suffix, via=(), source="right", target="left", caption=None):
        identifier = self.identifier(suffix)
        flow = self.flows[identifier]
        edge = self.edges[identifier]
        points = (self.port(flow.get("sourceRef"), source), *via, self.port(flow.get("targetRef"), target))
        if any((ax, ay) == (bx, by) or (ax != bx and ay != by)
               for (ax, ay), (bx, by) in zip(points, points[1:])):
            raise ValueError(f"Invalid orthogonal waypoints for {identifier}: {points}")
        for point in edge.findall(q("di", "waypoint")):
            edge.remove(point)
        for index, (x, y) in enumerate(points):
            edge.insert(index, ET.Element(q("di", "waypoint"), x=str(x), y=str(y)))
        if flow.get("name"):
            if caption is None:
                raise ValueError(f"Missing label placement for {identifier}")
            set_label(edge, caption)


def skip_layout(root, prefix):
    layout = Layout(root, prefix, right=2750, lane_bottoms=(195, 612))
    layout.node("start", 90, 120)
    layout.node("input", 220, 120, 205)
    layout.node("check", 500, 373, 208)
    layout.node("valid", 780, 373, caption=(743, 422, 130, 29))
    layout.node("CheckZeroDelta", 970, 373, 192)
    layout.node("ZeroDeltaDecision", 1225, 373, caption=(1100, 423, 140, 29))
    layout.node("effect0", 1475, 373, 186)
    layout.node("effect1", 1725, 373, 188)
    layout.node("Flow_6_prepare_result", 970, 253, 198)
    layout.node("CloseWithoutAdjustment", 1500, 537, 205)
    layout.node("result_merge", 2090, 373)
    layout.node("result_activity", 2315, 373, 198)
    layout.node("done", 2630, 373)

    layout.edge("Flow_0")
    layout.edge("Flow_1", ((460, 120), (460, 373)))
    layout.edge("Flow_2")
    layout.edge("Flow_3", caption=(857, 335, 80, 29))
    layout.edge("Flow_4")
    layout.edge("Flow_5")
    layout.edge("Flow_6", ((807.5, 253),), source="top", caption=(825, 210, 137, 35))
    layout.edge("result_to_end")
    layout.edge("DeltaChecked")
    layout.edge("SubmitForApproval", caption=(1291, 324, 176, 38))
    layout.edge("BypassApproval", ((1252.5, 537),), source="bottom", caption=(1285, 494, 150, 34))
    layout.edge("BypassCompleted", ((2117.5, 537),), target="bottom")
    layout.edge("Flow_6_prepared", ((2117.5, 253),), target="top")
    layout.edge("result_joined")


def pr_review_before_layout(root, prefix):
    layout = Layout(root, prefix, right=1880, lane_bottoms=(175, 600))
    layout.show_gateway_markers("valid", "result_merge")
    layout.node("start", 90, 106)
    layout.node("input", 205, 106, 230)
    layout.node("check", 480, 330, 210)
    layout.node("valid", 760, 330, 55, caption=(718, 372, 110, 30))
    layout.node("positive", 915, 247, 165)
    layout.node("negative", 915, 413, 165)
    layout.node("effect1", 1150, 330, 170)
    layout.node("Flow_4_prepare_result", 915, 536, 165)
    layout.node("result_merge", 1400, 330, 55)
    layout.node("result_activity", 1520, 330, 180)
    layout.node("done", 1780, 330)

    layout.edge("Flow_0")
    layout.edge("Flow_1", ((456, 106), (456, 330)))
    layout.edge("Flow_2")
    layout.edge("Flow_5", ((787.5, 247),), source="top", caption=(815, 217, 85, 24))
    layout.edge("Flow_6", ((787.5, 413),), source="bottom", caption=(815, 383, 85, 24))
    layout.edge("Flow_7", ((1235, 247),), target="top")
    layout.edge("Flow_8", ((1235, 413),), target="bottom")
    layout.edge("Flow_4", ((773.75, 536),), source="diamond-lower-left", caption=(782, 470, 126, 60))
    layout.edge("Flow_4_prepared", ((1427.5, 536),), target="bottom")
    layout.edge("Flow_3", caption=(1316, 271, 112, 48))
    layout.edge("result_joined")
    layout.edge("result_to_end")


def redo_layout(root, prefix):
    layout = Layout(root, prefix, right=2500, lane_bottoms=(210, 630, 850))
    layout.node("start", 90, 125, caption=(58, 152, 88, 31))
    layout.node("ReviewEntryJoin", 435, 395, caption=(291, 444, 150, 28))
    layout.node("input", 540, 125, 240)
    layout.node("check", 830, 395, 250)
    layout.node("valid", 1145, 395, caption=(1187, 444, 140, 28))
    layout.node("positive", 1300, 395)
    layout.node("negative", 1300, 528)
    layout.node("EditReturnedPR", 1300, 716, 225)
    layout.node("Flow_4_prepare_result", 1450, 259, 220)
    layout.node("DecisionAuditJoin", 1535, 395, caption=(1480, 436, 74, 34))
    layout.node("effect1", 1640, 395, 205)
    layout.node("result_merge", 1950, 395)
    layout.node("result_activity", 2080, 395, 210)
    layout.node("done", 2380, 395)

    layout.edge("Flow_0", ((462.5, 125),), target="top")
    layout.edge("EnterReview", ((515, 395), (515, 125)))
    layout.edge("Flow_1", ((805, 125), (805, 395)))
    layout.edge("Flow_2")
    layout.edge("Flow_4", ((1172.5, 259),), source="top",
                caption=(1215, 221, 220, 32))
    layout.edge("Flow_4_prepared", ((1977.5, 259),), target="top")
    layout.edge("Flow_5", caption=(1205, 357, 88, 30))
    layout.edge("Flow_6", ((1172.5, 528),), source="bottom", caption=(1203, 491, 90, 30))
    layout.edge("RevisionRequested", ((1158.75, 716),), source="diamond-lower-left",
                caption=(1168, 676, 125, 30))
    layout.edge("Flow_7")
    layout.edge("Flow_8", ((1562.5, 528),), target="bottom")
    layout.edge("DecisionReadyForAudit")
    layout.edge("Flow_3", caption=(1826, 308, 145, 38))
    layout.edge("result_joined")
    layout.edge("result_to_end")
    layout.edge("BackToReview", ((1412.5, 808), (462.5, 808)), source="bottom", target="bottom",
                caption=(810, 773, 190, 30))


def submit_redo_layout(root, prefix, *, entity):
    layout = Layout(root, prefix, right=2000, lane_bottoms=(200, 570))
    if entity == "PR":
        layout.show_gateway_markers("valid", "result_merge")
    layout.node("start", 85, 130)
    layout.node("input", 205, 130, 205)
    layout.node("RefreshDraft" + entity, 890, 130, 210)
    layout.node("check", 605, 360, 190)
    layout.node("valid", 855, 360, caption=(796, 398, 150, 32))
    layout.node("effect0", 1035, 360, 170)
    layout.node("effect1", 1260, 360, 170)
    layout.node("Flow_6_prepare_result", 1035, 510, 190)
    layout.node("result_merge", 1500, 360)
    layout.node("result_activity", 1635, 360, 195)
    layout.node("done", 1910, 360)

    layout.edge("Flow_0")
    layout.edge("Flow_1", ((570, 130), (570, 360)))
    layout.edge("Flow_2")
    layout.edge("Flow_3", caption=(945, 322, 62, 29))
    layout.edge("Flow_4")
    layout.edge("Flow_5", caption=(1422, 311, 79, 40))
    layout.edge("Flow_6", ((882.5, 510),), source="bottom", caption=(920, 468, 110, 32))
    layout.edge("Flow_6_prepared", ((1527.5, 510),), target="bottom")
    layout.edge("RetryStale" + entity, ((882.5, 130),), source="top", caption=(900, 224, 196, 33))
    layout.edge("Retry" + entity + "Submit", ((995, 62), (307.5, 62)), source="top", target="top",
                caption=(548, 46, 204, 31))
    layout.edge("result_joined")
    layout.edge("result_to_end")


def switch_layout(root, prefix):
    layout = Layout(root, prefix, right=3025, lane_bottoms=(200, 687))
    layout.node("start", 90, 120)
    layout.node("input", 220, 120, 226)
    layout.node("check", 515, 360, 224)
    layout.node("valid", 815, 360, caption=(860, 407, 130, 29))
    layout.node("CheckProductsAtApproval", 955, 360, 191)
    layout.node("ApprovalProductDecision", 1215, 360, caption=(1260, 409, 155, 29))
    layout.node("positive", 1445, 360, 180)
    layout.node("PrepareInactiveReason", 1445, 501, 180)
    layout.node("UseReviewerReason", 1445, 620, 180)
    layout.node("RejectionJoin", 1695, 620)
    layout.node("negative", 1795, 620, 180)
    layout.node("DecisionAuditJoin", 2050, 360, caption=(2015, 311, 120, 30))
    layout.node("Flow_4_prepare_result", 1445, 254, 225)
    layout.node("effect1", 2185, 360, 200)
    layout.node("result_merge", 2500, 360)
    layout.node("result_activity", 2625, 360, 200)
    layout.node("done", 2905, 360)
    layout.show_gateway_markers("valid", "ApprovalProductDecision", "RejectionJoin", "DecisionAuditJoin", "result_merge")

    layout.edge("Flow_0")
    layout.edge("Flow_1", ((480, 120), (480, 360)))
    layout.edge("Flow_2")
    layout.edge("Flow_4", ((842.5, 254),), source="top", caption=(884, 215, 235, 32))
    layout.edge("Flow_4_prepared", ((2527.5, 254),), target="top")
    layout.edge("Flow_5", caption=(874, 327, 78, 27))
    layout.edge("Flow_6", ((842.5, 620),), source="bottom", caption=(1030, 583, 130, 27))
    layout.edge("ProductsChecked")
    layout.edge("ContinueApproval", caption=(1275, 319, 160, 35))
    layout.edge("SwitchToRejection", ((1242.5, 501),), source="bottom", caption=(1276, 462, 147, 37))
    layout.edge("ApplyExistingRejection", ((1722.5, 501),), target="top")
    layout.edge("ReviewerReasonReady")
    layout.edge("RejectionReasonReady")
    layout.edge("Flow_7")
    layout.edge("Flow_8", ((2077.5, 620),), target="bottom")
    layout.edge("DecisionReadyForAudit")
    layout.edge("Flow_3", caption=(2395, 313, 105, 37))
    layout.edge("result_joined")
    layout.edge("result_to_end")


def nfc_layout(root, prefix):
    layout = Layout(root, prefix, right=2790, lane_bottoms=(190, 560, 710))
    layout.show_gateway_markers("valid", "LockedRouteDecision", "result_merge")
    layout.node("start", 90, 116)
    layout.node("input", 205, 116, 180)
    layout.node("check", 450, 360, 170)
    layout.node("valid", 680, 360, caption=(647, 403, 124, 30))
    layout.node("LockApprovalRoute", 790, 360, 150)
    layout.node("effect0", 980, 360, 160)
    layout.node("effect1", 1180, 360, 145)
    layout.node("ReturnSubmitReceipt", 1365, 360, 145)
    layout.node("RequestLockedReview", 1555, 635, 158)
    layout.node("LoadLockedApprovalRoute", 1750, 360, 155)
    layout.node("LockedRouteDecision", 1960, 360, caption=(1920, 278, 135, 34))
    layout.node("ApplyLockedReview", 2075, 360, 155)
    layout.node("RejectUnknownRoute", 2075, 483, 155)
    layout.node("Flow_6_prepare_result", 980, 250, 176)
    layout.node("result_merge", 2330, 360)
    layout.node("result_activity", 2435, 360, 178)
    layout.node("done", 2685, 360)

    layout.edge("Flow_0")
    layout.edge("Flow_1", ((412, 116), (412, 360)))
    layout.edge("Flow_2")
    layout.edge("Flow_3", caption=(736, 320, 52, 30))
    layout.edge("Flow_4")
    layout.edge("Flow_5")
    layout.edge("Flow_6", ((707.5, 250),), source="top", caption=(729, 210, 245, 34))
    layout.edge("Flow_6_prepared", ((2357.5, 250),), target="top")
    layout.edge("RouteLocked")
    layout.edge("ContinueToReview", ((1530, 360), (1530, 635)), caption=(1338, 465, 185, 34))
    layout.edge("ReadLockedRoute", ((1732, 635), (1732, 360)))
    layout.edge("RouteLoaded")
    layout.edge("AllowedLockedReview", caption=(2016, 317, 55, 35))
    layout.edge("MissingRoute", ((1987.5, 483),), source="bottom", caption=(1990, 445, 78, 30))
    layout.edge("ApplyLockedReviewDone")
    layout.edge("RejectUnknownRouteDone", ((2357.5, 483),), target="bottom")
    layout.edge("result_joined")
    layout.edge("result_to_end")
