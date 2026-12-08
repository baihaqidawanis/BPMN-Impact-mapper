"""Held-out cases for the v6 evaluation, built before any v6 code change.

Both cases start from canonical Simple-ERP diagrams that no earlier case used
(before.bpmn is a byte copy). They target the two weak patterns of E3 v5,
Redo and Switch, so v6 changes to these patterns are measured on processes
they were not tuned on:

- redo-po-issue-holdout: Supervisor P2P Level 3 PO issue. A stale-version
  conflict on a PO that is still DRAFT loops back to the issue task as a
  direct flow (invisible redo, rule R2).
- switch-delivery-post-holdout: Staff inventory Level 3 delivery post. A
  posting whose sales-order customer was deactivated moves from the posting
  branch to the existing failure branch (invisible switch, rule R3).

Run from the repository root:

    python -B experiments/tools/build_holdout_v6.py --repo C:/Simple-ERP
"""

import argparse
from pathlib import Path
import xml.etree.ElementTree as ET

from build_poc_pattern_cases import automatic_step, gateway
from build_structural_scenarios import diagram, flow, q, refresh, tag
from route_active_diagrams import route

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "experiments" / "simple-erp" / "poc-patterns-v6"
ROLES = "docs/bpm-haqi/roles/"


def documented(element, text):
    """Documentation goes first among a BPMN element's children."""
    doc = ET.Element(tag("documentation"))
    doc.text = text
    element.insert(0, doc)
    return element


def redo_po_issue(process, prefix, system, get):
    get("Flow_3").find(tag("conditionExpression")).text = "PO DRAFT, versi cocok, dan Supervisor boleh issue"
    terminal = get("Flow_6")
    terminal.set("name", "Konflik lain")
    terminal.find(tag("conditionExpression")).text = "PO bukan DRAFT atau Supervisor tidak boleh issue"
    loop = flow(process, "RetryStalePO", prefix + "valid", prefix + "input", "versi usang dan PO masih DRAFT")
    loop.set("name", "Versi usang, PO masih DRAFT")
    documented(loop, "Jika issue gagal karena versi usang dan PO masih DRAFT, respons konflik dikirim tanpa perubahan. "
                     "Supervisor memuat ulang PO yang sama, meninjau data terbaru, lalu menerbitkan ulang secara manual "
                     "pada request baru dengan versi terbaru. Konflik karena status atau maker-checker tidak ditawarkan ulang.")
    return loop


def switch_delivery_post(process, prefix, system, get):
    get("Flow_3").set("targetRef", "CheckCustomerAtPost")
    automatic_step(process, system, "CheckCustomerAtPost", "Periksa status pelanggan SO",
                   "Pada posting yang lolos status delivery, versi, status SO induk, sisa, dan stok, baca status aktif "
                   "pelanggan SO dalam transaksi posting sebelum stok berubah. Jika pembacaan gagal, tolak request tanpa commit.")
    gateway(process, system, "PostCustomerDecision", "Pelanggan SO masih aktif?")
    flow(process, "CustomerChecked", "CheckCustomerAtPost", "PostCustomerDecision")
    flow(process, "ContinuePosting", "PostCustomerDecision", prefix + "effect0", "pelanggan SO aktif")
    switch = flow(process, "SwitchToFailedPost", "PostCustomerDecision", prefix + "Flow_7_prepare_result",
                  "pelanggan SO nonaktif")
    documented(switch, "Pelanggan yang dinonaktifkan setelah SO disetujui memindahkan posting ke jalur gagal yang sudah ada: "
                       "respons konflik tanpa pengurangan stok, stock movement, perubahan status, versi, atau audit posting. "
                       "Delivery tetap DRAFT dan dapat dibatalkan lewat aksi yang sudah ada.")
    return None


CASES = {
    "redo-po-issue-holdout": ("supervisor/p2p/level-3/role-supervisor-l3-po-issue.bpmn", redo_po_issue),
    "switch-delivery-post-holdout": ("staff/inventory/level-3/role-staff-l3-delivery-post.bpmn", switch_delivery_post),
}


def build(repo):
    for name, (relative, change) in CASES.items():
        data = (repo / ROLES / relative).read_bytes()
        root = ET.fromstring(data)
        process = root.find(tag("process"))
        system = process.findall(".//" + tag("lane"))[1]
        prefix = Path(relative).stem.replace("-", "_") + "_"
        elements = {element.get("id"): element for element in process}
        loop = change(process, prefix, system, lambda suffix: elements[prefix + suffix])
        # Lay out the forward graph first, then route the loop around its shapes.
        if loop is not None:
            process.remove(loop)
        diagram(root)
        if loop is not None:
            process.append(loop)
            refresh(process)
            plane = root.find(".//" + q("bpmndi", "BPMNPlane"))
            ET.SubElement(plane, q("bpmndi", "BPMNEdge"), {"id": loop.get("id") + "_di", "bpmnElement": loop.get("id")})
        route(root)
        ET.indent(root)
        folder = OUT / name
        folder.mkdir(parents=True, exist_ok=True)
        (folder / "before.bpmn").write_bytes(data)
        ET.ElementTree(root).write(folder / "after.bpmn", encoding="utf-8", xml_declaration=True)
        print(f"{name}: {relative}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", type=Path, required=True)
    build(parser.parse_args().repo)
