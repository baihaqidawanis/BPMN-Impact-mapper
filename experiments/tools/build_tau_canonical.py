"""Tau cases whose before.bpmn is the canonical Simple-ERP file, byte for byte.

Skip: before.bpmn is a byte copy of
docs/bpm-haqi/roles/staff/inventory/level-2/role-staff-l2-inv-adjustment.bpmn.
after.bpmn is the same bytes with exactly these edits, each applied once:

- a sequence flow `SkipReviewAndPost` from gateway `Adjustment SUBMITTED?`
  straight to the result join: an adjustment whose lines all have zero
  difference skips the `Review dan cek snapshot` and `Post selisih` stages.
  No activity sits on that branch, so the activity-graph reduction inserts a
  skip tau between the two gateways (rule R1);
- the existing `Ya` flow of that gateway becomes `Ya; ada selisih nonnol`;
- the `Submit adjustment` stage documents the new submit outcome;
- diagram: one edge for the new flow, routed above every shape, and a wider
  label for the renamed flow.

Every other byte stays as in Simple-ERP. Run from the repository root:

    python -B experiments/tools/build_skip_l2_canonical.py
"""
import shutil
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SIMPLE_ERP = Path("C:/Simple-ERP")
SOURCE = "docs/bpm-haqi/roles/staff/inventory/level-2/role-staff-l2-inv-adjustment.bpmn"
SEED = ROOT / "experiments/simple-erp/poc-patterns-tau/skip-l2"
OUT = ROOT / "experiments/simple-erp/poc-patterns-tau/skip-l2-canonical"
P = "role_staff_l2_inv_adjustment_"
SKIP = "SkipReviewAndPost"
SUBMIT_DOC = ("Jika selisih setiap baris nol, submit menyimpan status NO_ADJUSTMENT, versi baru, dan audit dalam transaksi "
              "submit, tanpa masuk antrean review. Satu baris nonnol, termasuk pasangan selisih berlawanan, tetap menjadi SUBMITTED.")
SKIP_DOC = "Adjustment NO_ADJUSTMENT melewati tahap Review dan Post. Stok tidak berubah dan tidak ada stock movement."
YES_NAME = "Ya; ada selisih nonnol"


def once(xml: str, old: str, new: str) -> str:
    count = xml.count(old)
    if count != 1:
        raise SystemExit(f"expected one occurrence, found {count}: {old[:90]!r}")
    return xml.replace(old, new, 1)


def build() -> None:
    data = (SIMPLE_ERP / SOURCE).read_bytes()
    xml = data.decode("utf-8")
    stage1 = f'<bpmn:callActivity id="{P}stage1" name="Submit adjustment" calledElement="c1:Process_role_staff_l3_adj_submit">'
    xml = once(xml, stage1, stage1 + f"\n      <bpmn:documentation>{SUBMIT_DOC}</bpmn:documentation>")
    gate_out = f"      <bpmn:outgoing>{P}Flow_6</bpmn:outgoing>\n    </bpmn:exclusiveGateway>"
    xml = once(xml, gate_out, f"      <bpmn:outgoing>{P}Flow_6</bpmn:outgoing>\n      <bpmn:outgoing>{SKIP}</bpmn:outgoing>\n    </bpmn:exclusiveGateway>")
    merge_in = f"      <bpmn:incoming>{P}Flow_13_prepared</bpmn:incoming>\n      <bpmn:outgoing>{P}result_joined</bpmn:outgoing>"
    xml = once(xml, merge_in, f"      <bpmn:incoming>{P}Flow_13_prepared</bpmn:incoming>\n      <bpmn:incoming>{SKIP}</bpmn:incoming>\n      <bpmn:outgoing>{P}result_joined</bpmn:outgoing>")
    yes = (f'<bpmn:sequenceFlow id="{P}Flow_6" name="Ya" sourceRef="{P}gate1" targetRef="{P}stage2">\n'
           '      <bpmn:conditionExpression xsi:type="bpmn:tFormalExpression" language="text/plain">Ya</bpmn:conditionExpression>')
    xml = once(xml, yes, f'<bpmn:sequenceFlow id="{P}Flow_6" name="{YES_NAME}" sourceRef="{P}gate1" targetRef="{P}stage2">\n'
                         '      <bpmn:conditionExpression xsi:type="bpmn:tFormalExpression" language="text/plain">Ya; ada baris dengan selisih nonnol</bpmn:conditionExpression>')
    skip_flow = (f'    <bpmn:sequenceFlow id="{SKIP}" name="Ya; semua selisih nol" sourceRef="{P}gate1" targetRef="{P}result_merge">\n'
                 f'      <bpmn:documentation>{SKIP_DOC}</bpmn:documentation>\n'
                 '      <bpmn:conditionExpression xsi:type="bpmn:tFormalExpression" language="text/plain">Ya; semua baris berselisih nol</bpmn:conditionExpression>\n'
                 '    </bpmn:sequenceFlow>\n')
    xml = once(xml, "  </bpmn:process>", skip_flow + "  </bpmn:process>")
    label = '<dc:Bounds x="1093" y="384" width="13" height="14"/>'
    xml = once(xml, label, f'<dc:Bounds x="1093" y="384" width="{7 * len(YES_NAME)}" height="14"/>')
    # Gateway top (1022, 173) -> above every shape (y 60) -> result join top (3144, 218).
    edge = (f'      <bpmndi:BPMNEdge id="{SKIP}_di" bpmnElement="{SKIP}">\n'
            '        <di:waypoint x="1022" y="173"/>\n'
            '        <di:waypoint x="1022" y="60"/>\n'
            '        <di:waypoint x="3144" y="60"/>\n'
            '        <di:waypoint x="3144" y="218"/>\n'
            '        <bpmndi:BPMNLabel>\n'
            '          <dc:Bounds x="1700" y="42" width="147" height="14"/>\n'
            '        </bpmndi:BPMNLabel>\n'
            '      </bpmndi:BPMNEdge>\n')
    xml = once(xml, "    </bpmndi:BPMNPlane>", edge + "    </bpmndi:BPMNPlane>")
    OUT.mkdir(parents=True, exist_ok=True)
    (OUT / "before.bpmn").write_bytes(data)
    (OUT / "after.bpmn").write_bytes(xml.encode("utf-8"))
    # Same decision, same reference: the reference was written for this rule.
    shutil.copy2(SEED / "reference.json", OUT / "reference.json")
    print(f"skip-l2-canonical: {SKIP} {P}gate1 -> {P}result_merge on the canonical Level 2 diagram")


SWITCH_SOURCE = "docs/bpm-haqi/roles/supervisor/p2p/level-3/role-supervisor-l3-pr-review.bpmn"
SWITCH_SEED = ROOT / "experiments/simple-erp/poc-patterns-tau/switch"
SWITCH_OUT = ROOT / "experiments/simple-erp/poc-patterns-tau/switch-canonical"


def build_switch() -> None:
    """Switch tau with the canonical Simple-ERP file as before.bpmn.

    poc-patterns-tau/switch/before.bpmn has the same process as the Simple-ERP
    file (nodes, flows, names, conditions, documentation); it differs in one
    display attribute (isMarkerVisible on one gateway shape). The after keeps
    its own layout, so the process diff is the same as in the seed case.
    """
    data = (SIMPLE_ERP / SWITCH_SOURCE).read_bytes()
    SWITCH_OUT.mkdir(parents=True, exist_ok=True)
    (SWITCH_OUT / "before.bpmn").write_bytes(data)
    for name in ("after.bpmn", "reference.json", "reference-notes.md"):
        shutil.copy2(SWITCH_SEED / name, SWITCH_OUT / name)
    print("switch-canonical: canonical before, tau switch after")


if __name__ == "__main__":
    build()
    build_switch()
