"""Build invisible-task (tau) variants of the prime-pattern fixtures.

In the activity-graph reduction used by Sungkono et al., an invisible prime task
is not drawn in BPMN. It is inserted when a branch reaches a join or an earlier
activity without passing through a named activity. The named-task fixtures in
poc-patterns draw those routing steps as named tasks, so the reduction finds no
tau. This script copies a fixture and replaces the routing task by a direct
sequence flow, keeping the business behavior in the flow documentation.

Run from the repository root:
    python -B experiments/tools/build_tau_variants.py
"""

import re
import shutil
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SRC = ROOT / "experiments/simple-erp/poc-patterns"
DST = ROOT / "experiments/simple-erp/poc-patterns-tau"

# case -> (task to remove, flow to retarget, new target, flow that left the task, flow documentation)
VARIANTS = {
    "switch": (
        "PrepareInactiveReason",
        "SwitchToRejection",
        "RejectionJoin",
        "ApplyExistingRejection",
        "Satu produk nonaktif cukup untuk mengalihkan approve ke jalur penolakan bersama dengan alasan "
        "otomatis. Reject manual tetap memakai alasan reviewer.",
    ),
    "redo-pr-submit": (
        "RefreshDraftPR",
        "RetryStalePR",
        "role_staff_l3_pr_submit_input",
        "RetryPRSubmit",
        "Jika submit gagal karena versi usang dan PR masih DRAFT, respons konflik dikirim tanpa perubahan. "
        "Staff memuat ulang draft terbaru lalu mengirim ulang PR yang sama secara manual pada request baru.",
    ),
}


# case -> (side the τ leaves the source from, y of the free horizontal lane, label position)
ROUTES = {
    "switch": ("bottom", 500, (1260, 482)),
    "redo-pr-submit": ("top", 250, (520, 232)),
}


def element_block(xml: str, tag: str, elem_id: str) -> re.Match:
    pattern = rf'\n[ \t]*<bpmn:{tag} id="{elem_id}"[^>]*?(?:/>|>.*?</bpmn:{tag}>)'
    m = re.search(pattern, xml, flags=re.S)
    if not m:
        raise SystemExit(f"{tag} {elem_id} not found")
    return m


def remove_any(xml: str, pattern: str) -> str:
    new, n = re.subn(pattern, "", xml, flags=re.S)
    if n == 0:
        raise SystemExit(f"pattern not found: {pattern}")
    return new


def bounds(xml: str, elem_id: str) -> tuple[float, float, float, float]:
    m = re.search(rf'bpmnElement="{elem_id}"[^>]*>\s*<dc:Bounds x="([\d.]+)" y="([\d.]+)" width="([\d.]+)" height="([\d.]+)"', xml)
    if not m:
        raise SystemExit(f"bounds for {elem_id} not found")
    return tuple(float(v) for v in m.groups())


def build(case: str) -> None:
    task, flow, target, old_out, doc = VARIANTS[case]
    out = DST / case
    out.mkdir(parents=True, exist_ok=True)
    for name in ("before.bpmn", "after.bpmn"):
        shutil.copy2(SRC / case / name, out / name)
    # Tau references are edited by hand; seed them only on the first build.
    for name in ("reference.json", "reference-notes.md"):
        if not (out / name).exists():
            shutil.copy2(SRC / case / name, out / name)
    path = out / "after.bpmn"
    xml = path.read_text(encoding="utf-8")

    tag = re.search(rf'<bpmn:(\w+) id="{task}"', xml).group(1)
    xml = xml.replace(element_block(xml, tag, task).group(0), "", 1)
    xml = xml.replace(element_block(xml, "sequenceFlow", old_out).group(0), "", 1)
    xml = remove_any(xml, rf'\n[ \t]*<bpmn:flowNodeRef>{task}</bpmn:flowNodeRef>')
    xml = remove_any(xml, rf'\n[ \t]*<bpmn:incoming>{old_out}</bpmn:incoming>')
    xml = re.sub(rf'(<bpmn:\w+ id="{target}"[^>]*>)', rf'\1\n      <bpmn:incoming>{flow}</bpmn:incoming>', xml, count=1)
    xml = re.sub(rf'(<bpmn:sequenceFlow id="{flow}" sourceRef="[^"]+" targetRef=")[^"]+(")', rf'\g<1>{target}\2', xml)
    flow_block = element_block(xml, "sequenceFlow", flow).group(0)
    if "<bpmn:documentation>" not in flow_block:
        if flow_block.rstrip().endswith("/>"):
            new_block = flow_block.rstrip()[:-2] + f'>\n      <bpmn:documentation>{doc}</bpmn:documentation>\n    </bpmn:sequenceFlow>'
        else:
            new_block = flow_block.replace(">", f">\n      <bpmn:documentation>{doc}</bpmn:documentation>", 1)
        xml = xml.replace(flow_block, new_block, 1)

    xml = remove_any(xml, rf'\n[ \t]*<bpmndi:BPMNShape id="{task}_di".*?</bpmndi:BPMNShape>')
    xml = remove_any(xml, rf'\n[ \t]*<bpmndi:BPMNEdge id="{old_out}_di".*?</bpmndi:BPMNEdge>')
    source = re.search(rf'<bpmn:sequenceFlow id="{flow}" sourceRef="([^"]+)"', xml).group(1)
    sx, sy, sw, sh = bounds(xml, source)
    tx, ty, tw, th = bounds(xml, target)
    # Route through empty space: leave the source from one side, run along a
    # free horizontal lane, enter the target from the other side.
    exit_side, lane_y, label_xy = ROUTES[case]
    sxc, txc = sx + sw / 2, tx + tw / 2
    if exit_side == "bottom":
        start, end = (sxc, sy + sh), (txc, ty)
    else:
        start, end = (sxc, sy), (txc, ty + th)
    name = re.search(rf'<bpmn:sequenceFlow id="{flow}"[^>]*?name="([^"]*)"', xml)
    width = 7 * len(name.group(1)) if name else 120
    waypoints = (
        f'<di:waypoint x="{start[0]:.0f}" y="{start[1]:.0f}" />'
        f'<di:waypoint x="{start[0]:.0f}" y="{lane_y:.0f}" />'
        f'<di:waypoint x="{end[0]:.0f}" y="{lane_y:.0f}" />'
        f'<di:waypoint x="{end[0]:.0f}" y="{end[1]:.0f}" />'
        f'<bpmndi:BPMNLabel><dc:Bounds x="{label_xy[0]}" y="{label_xy[1]}" width="{width}" height="14" /></bpmndi:BPMNLabel>'
    )
    xml = re.sub(
        rf'(<bpmndi:BPMNEdge id="{flow}_di" bpmnElement="{flow}">).*?(</bpmndi:BPMNEdge>)',
        rf'\1{waypoints}\2',
        xml,
        count=1,
        flags=re.S,
    )
    if task in xml or old_out in xml:
        raise SystemExit(f"{case}: leftover reference to {task} or {old_out}")
    path.write_text(xml, encoding="utf-8")
    print(f"{case}: removed {task}, {flow} now -> {target}")


SIMPLE_ERP = Path("C:/Simple-ERP")
L2_ADJUSTMENT = "docs/bpm-haqi/roles/staff/inventory/level-2/role-staff-l2-inv-adjustment.bpmn"
P = "role_staff_l2_inv_adjustment_"
SKIP_FLOW = "SkipReviewAndPost"
PREPARE_DOC = ("Hasil mengikuti kondisi cabang yang masuk. Langkah ini memodelkan penyiapan hasil aksi yang sudah ada "
               "tanpa menambah aksi bisnis atau perubahan status.")
RESULT_DOC = ("Staff reads the existing result/status/message in the UI. This makes the existing review-of-result visible; "
              "no new approval, API request or state change.")
SUBMIT_DOC = ("Jika selisih setiap baris nol, submit menyimpan status NO_ADJUSTMENT, versi baru, dan audit dalam transaksi "
              "submit, tanpa masuk antrean review. Satu baris nonnol, termasuk pasangan selisih berlawanan, tetap menjadi SUBMITTED.")


def esc(text: str) -> str:
    return text.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;").replace('"', "&quot;")


def l2_adjustment_xml(skip: bool) -> str:
    """Level 2 stock adjustment, laid out cleanly.

    Same stages, gateways, conditions, calledElements and IDs as the Simple-ERP
    diagram. Its six identical "Siapkan hasil cabang" tasks (one per outcome)
    are merged into one task after the result join, so every outcome flows
    into the join. With skip=True the diagram gains the skip τ: a flow from
    "Adjustment SUBMITTED?" straight to the result join.
    """
    STAFF, SUP = 140, 350  # row centre y per lane
    # id: (type, name, x, y, w, h, extra attributes, documentation)
    nodes = {
        "start": ("startEvent", "Kebutuhan dokumen", 70, STAFF, 36, 36, "", ""),
        "stage0": ("callActivity", "Catat hasil hitung dan snapshot", 150, STAFF, 130, 70, 'calledElement="c0:Process_role_staff_l3_adj_create"', ""),
        "gate0": ("exclusiveGateway", "Adjustment DRAFT?", 340, STAFF, 50, 50, 'gatewayDirection="Diverging"', ""),
        "stage1": ("callActivity", "Submit adjustment", 430, STAFF, 130, 70, 'calledElement="c1:Process_role_staff_l3_adj_submit"', SUBMIT_DOC if skip else ""),
        "gate1": ("exclusiveGateway", "Adjustment SUBMITTED?", 620, STAFF, 50, 50, 'gatewayDirection="Diverging"', ""),
        "stage2": ("callActivity", "Review dan cek snapshot", 710, SUP, 130, 70, 'calledElement="c2:Process_role_supervisor_l3_adj_review"', ""),
        "gate2": ("exclusiveGateway", "Hasil review?", 900, SUP, 50, 50, 'gatewayDirection="Diverging"', ""),
        "stage3": ("callActivity", "Post selisih", 990, STAFF, 130, 70, 'calledElement="c3:Process_role_staff_l3_adj_post"', ""),
        "gate3": ("exclusiveGateway", "Adjustment COMPLETED?", 1180, STAFF, 50, 50, 'gatewayDirection="Diverging"', ""),
        "result_merge": ("exclusiveGateway", "", 1380, STAFF, 50, 50, 'gatewayDirection="Converging"', ""),
        "prepare_result": ("task", "Siapkan hasil cabang", 1470, STAFF, 130, 70, "", PREPARE_DOC),
        "result_activity": ("userTask", "Periksa hasil dan status proses", 1650, STAFF, 130, 70, "", RESULT_DOC),
        "end": ("endEvent", "Hasil proses diperiksa", 1830, STAFF, 36, 36, "", ""),
    }

    def box(nid):
        _, _, x, cy, w, h, _, _ = nodes[nid]
        return x, cy - h / 2, w, h

    def left(n): x, y, w, h = box(n); return (x, y + h / 2)
    def right(n): x, y, w, h = box(n); return (x + w, y + h / 2)
    def top(n): x, y, w, h = box(n); return (x + w / 2, y)
    def bottom(n): x, y, w, h = box(n); return (x + w / 2, y + h)

    mx = box("result_merge")[0] + 25
    flows = [  # id, source, target, name, condition, waypoints, label (x, y), documentation
        ("Flow_0", "start", "stage0", "", "", [right("start"), left("stage0")], None, ""),
        ("Flow_1", "stage0", "gate0", "", "", [right("stage0"), left("gate0")], None, ""),
        ("Flow_3", "gate0", "stage1", "Ya", "Ya", [right("gate0"), left("stage1")], (392, 120), ""),
        ("Flow_4", "stage1", "gate1", "", "", [right("stage1"), left("gate1")], None, ""),
        ("Flow_6", "gate1", "stage2", "Ya; ada selisih nonnol" if skip else "Ya",
         "Ya; ada baris dengan selisih nonnol" if skip else "Ya",
         [bottom("gate1"), (645, SUP), left("stage2")], (651, 250), ""),
        ("Flow_7", "stage2", "gate2", "", "", [right("stage2"), left("gate2")], None, ""),
        ("Flow_12", "gate2", "stage3", "APPROVED", "APPROVED", [top("gate2"), (925, STAFF), left("stage3")], (931, 250), ""),
        ("Flow_8", "stage3", "gate3", "", "", [right("stage3"), left("gate3")], None, ""),
        ("Flow_10", "gate3", "result_merge", "Ya; Tahap selesai", "Ya", [right("gate3"), left("result_merge")], (1234, 120), ""),
        ("Flow_2", "gate0", "result_merge", "Tidak; Draft belum dibuat", "Tidak",
         [bottom("gate0"), (365, 225), (mx - 12, 225), (mx - 12, STAFF + 21)], (380, 228), ""),
        ("Flow_5", "gate1", "result_merge", "Tidak; Submit belum berhasil", "Tidak",
         [right("gate1"), (690, STAFF), (690, 205), (mx - 4, 205), (mx - 4, STAFF + 25)], (700, 188), ""),
        ("Flow_9", "gate3", "result_merge", "Tidak; Posting belum berhasil", "Tidak",
         [bottom("gate3"), (1205, 190), (mx + 4, 190), (mx + 4, STAFF + 25)], (1212, 170), ""),
        ("Flow_11", "gate2", "result_merge", "Adjustment REJECTED", "Adjustment REJECTED",
         [right("gate2"), (mx + 12, SUP), (mx + 12, STAFF + 21)], (1000, 330), ""),
        ("Flow_13", "gate2", "result_merge", "Review gagal; Review belum berhasil", "Review gagal",
         [bottom("gate2"), (925, 420), (mx + 20, 420), (mx + 20, STAFF + 17)], (950, 424), ""),
        ("result_joined", "result_merge", "prepare_result", "", "", [right("result_merge"), left("prepare_result")], None, ""),
        ("prepared", "prepare_result", "result_activity", "", "", [right("prepare_result"), left("result_activity")], None, ""),
        ("result_to_end", "result_activity", "end", "", "", [right("result_activity"), left("end")], None, ""),
    ]
    if skip:
        flows.append((SKIP_FLOW, "gate1", "result_merge", "Ya; semua selisih nol", "Ya; semua baris berselisih nol",
                      [top("gate1"), (645, 50), (mx, 50), top("result_merge")], (940, 30),
                      "Adjustment NO_ADJUSTMENT melewati tahap Review dan Post. Stok tidak berubah dan tidak ada stock movement."))

    def nid(n):
        return SKIP_FLOW if n == SKIP_FLOW else P + n

    incoming = {n: [] for n in nodes}
    outgoing = {n: [] for n in nodes}
    for f in flows:
        outgoing[f[1]].append(nid(f[0]))
        incoming[f[2]].append(nid(f[0]))
    lanes = {"Lane_role_staff_l2_inv_adjustment_0": ("Staff", [n for n in nodes if nodes[n][3] == STAFF]),
             "Lane_role_staff_l2_inv_adjustment_1": ("Supervisor", [n for n in nodes if nodes[n][3] == SUP])}
    out = ['<?xml version="1.0" encoding="UTF-8"?>',
           '<bpmn:definitions xmlns:bpmn="http://www.omg.org/spec/BPMN/20100524/MODEL" '
           'xmlns:bpmndi="http://www.omg.org/spec/BPMN/20100524/DI" xmlns:dc="http://www.omg.org/spec/DD/20100524/DC" '
           'xmlns:di="http://www.omg.org/spec/DD/20100524/DI" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" '
           'id="Definitions_role_staff_l2_inv_adjustment" targetNamespace="https://simple-erp.local/bpm-haqi/role-staff-l2-inv-adjustment">',
           '  <bpmn:collaboration id="Collab_role_staff_l2_inv_adjustment">',
           '    <bpmn:participant id="Pool_role_staff_l2_inv_adjustment" name="Simple ERP" processRef="Process_role_staff_l2_inv_adjustment"/>',
           '  </bpmn:collaboration>',
           '  <bpmn:process id="Process_role_staff_l2_inv_adjustment" name="Stock adjustment end-to-end - perspektif Staff" isExecutable="false">',
           '    <bpmn:laneSet id="LaneSet_role_staff_l2_inv_adjustment">']
    for lid, (lname, members) in lanes.items():
        out.append(f'      <bpmn:lane id="{lid}" name="{lname}">')
        out += [f'        <bpmn:flowNodeRef>{nid(m)}</bpmn:flowNodeRef>' for m in members]
        out.append('      </bpmn:lane>')
    out.append('    </bpmn:laneSet>')
    for n, (kind, name, _, _, _, _, extra, doc) in nodes.items():
        attrs = f'id="{nid(n)}"' + (f' name="{esc(name)}"' if name else "") + (f" {extra}" if extra else "")
        out.append(f"    <bpmn:{kind} {attrs}>")
        if doc:
            out.append(f"      <bpmn:documentation>{esc(doc)}</bpmn:documentation>")
        out += [f"      <bpmn:incoming>{i}</bpmn:incoming>" for i in incoming[n]]
        out += [f"      <bpmn:outgoing>{o}</bpmn:outgoing>" for o in outgoing[n]]
        out.append(f"    </bpmn:{kind}>")
    for fid, src, tgt, name, cond, _, _, doc in flows:
        attrs = f'id="{nid(fid)}"' + (f' name="{esc(name)}"' if name else "") + f' sourceRef="{nid(src)}" targetRef="{nid(tgt)}"'
        if not cond and not doc:
            out.append(f"    <bpmn:sequenceFlow {attrs}/>")
            continue
        out.append(f"    <bpmn:sequenceFlow {attrs}>")
        if doc:
            out.append(f"      <bpmn:documentation>{esc(doc)}</bpmn:documentation>")
        if cond:
            out.append(f'      <bpmn:conditionExpression xsi:type="bpmn:tFormalExpression" language="text/plain">{esc(cond)}</bpmn:conditionExpression>')
        out.append("    </bpmn:sequenceFlow>")
    out += ['  </bpmn:process>', '  <bpmndi:BPMNDiagram id="Diagram_role_staff_l2_inv_adjustment">',
            '    <bpmndi:BPMNPlane id="Plane_role_staff_l2_inv_adjustment" bpmnElement="Collab_role_staff_l2_inv_adjustment">',
            '      <bpmndi:BPMNShape id="Pool_role_staff_l2_inv_adjustment_di" bpmnElement="Pool_role_staff_l2_inv_adjustment" isHorizontal="true">',
            '        <dc:Bounds x="0" y="0" width="1910" height="470"/>', '      </bpmndi:BPMNShape>',
            '      <bpmndi:BPMNShape id="Lane_role_staff_l2_inv_adjustment_0_di" bpmnElement="Lane_role_staff_l2_inv_adjustment_0" isHorizontal="true">',
            '        <dc:Bounds x="30" y="0" width="1880" height="270"/>', '      </bpmndi:BPMNShape>',
            '      <bpmndi:BPMNShape id="Lane_role_staff_l2_inv_adjustment_1_di" bpmnElement="Lane_role_staff_l2_inv_adjustment_1" isHorizontal="true">',
            '        <dc:Bounds x="30" y="270" width="1880" height="200"/>', '      </bpmndi:BPMNShape>']
    for n, (kind, name, *_rest) in nodes.items():
        x, y, w, h = box(n)
        marker = ' isMarkerVisible="true"' if kind == "exclusiveGateway" else ""
        expanded = ' isExpanded="false"' if kind == "callActivity" else ""
        out.append(f'      <bpmndi:BPMNShape id="{nid(n)}_di" bpmnElement="{nid(n)}"{marker}{expanded}>')
        out.append(f'        <dc:Bounds x="{x:.0f}" y="{y:.0f}" width="{w:.0f}" height="{h:.0f}"/>')
        if kind in ("exclusiveGateway", "startEvent", "endEvent") and name:
            if kind == "exclusiveGateway":
                # Above the diamond, on the side no flow leaves from.
                lw = 7 * len(name)
                side = {"gate2": -1, "gate3": -1}.get(n, 1)
                lx = x + w / 2 + 6 if side > 0 else x + w / 2 - lw - 6
                ly = y - 30
            else:
                lw, lx, ly = 120, x + w / 2 - 60, y + h + 4
            out.append(f'        <bpmndi:BPMNLabel><dc:Bounds x="{lx:.0f}" y="{ly:.0f}" width="{lw:.0f}" height="14"/></bpmndi:BPMNLabel>')
        out.append("      </bpmndi:BPMNShape>")
    for fid, _, _, name, _, points, label, _ in flows:
        out.append(f'      <bpmndi:BPMNEdge id="{nid(fid)}_di" bpmnElement="{nid(fid)}">')
        out += [f'        <di:waypoint x="{px:.0f}" y="{py:.0f}"/>' for px, py in points]
        if name and label:
            out.append(f'        <bpmndi:BPMNLabel><dc:Bounds x="{label[0]:.0f}" y="{label[1]:.0f}" width="{7 * len(name):.0f}" height="14"/></bpmndi:BPMNLabel>')
        out.append("      </bpmndi:BPMNEdge>")
    out += ['    </bpmndi:BPMNPlane>', '  </bpmndi:BPMNDiagram>', '</bpmn:definitions>', '']
    return "\n".join(out)


def build_skip_l2() -> None:
    """Skip τ on the Level 2 stock adjustment flow (see l2_adjustment_xml)."""
    out = DST / "skip-l2"
    out.mkdir(parents=True, exist_ok=True)
    if not (SIMPLE_ERP / L2_ADJUSTMENT).exists():
        raise SystemExit("Simple-ERP Level 2 adjustment diagram not found")
    (out / "before.bpmn").write_text(l2_adjustment_xml(skip=False), encoding="utf-8")
    (out / "after.bpmn").write_text(l2_adjustment_xml(skip=True), encoding="utf-8")
    print(f"skip-l2: {SKIP_FLOW} gate1 -> result_merge (skips Review and Post)")


if __name__ == "__main__":
    DST.mkdir(parents=True, exist_ok=True)
    for name in VARIANTS:
        build(name)
    build_skip_l2()
