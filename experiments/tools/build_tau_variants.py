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
    p1 = (sx + sw / 2, sy + sh / 2)
    p2 = (tx + tw / 2, ty + th / 2)
    waypoints = (
        f'<di:waypoint x="{p1[0]:.0f}" y="{p1[1]:.0f}" />'
        f'<di:waypoint x="{p2[0]:.0f}" y="{p1[1]:.0f}" />'
        f'<di:waypoint x="{p2[0]:.0f}" y="{p2[1]:.0f}" />'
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


if __name__ == "__main__":
    DST.mkdir(parents=True, exist_ok=True)
    for name in VARIANTS:
        build(name)
