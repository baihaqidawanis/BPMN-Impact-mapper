"""Held-out cases for the v9 evaluation, built before any v9 code change.

Every case starts from a canonical Simple-ERP Level 3 diagram of a process
that no earlier case used in any role (before.bpmn is a byte copy). Haqi's
decision of 9 December 2026: one seed, the four patterns plus ordinary
changes and a control, so v9 is judged on recall, precision and the plan
itself across every kind of change:

- skip-po-cancel-holdout: Supervisor P2P PO cancel. A cancel request for a PO
  that is already CANCELLED goes from the check gateway straight to the
  result join: a success without status, PR reopening, version or audit
  change (invisible skip, rule R1).
- redo-ap-resolve-holdout: Staff P2P supplier invoice resolve. Revised lines
  that are valid but still differ from the PO lines loop back to the revise
  task without any change (invisible redo, rule R2).
- switch-adj-post-holdout: Staff inventory adjustment post. A posting whose
  warehouse was deactivated after the adjustment was created moves from the
  posting branch to the existing failure branch (invisible switch, rule R3).
- nfc-adj-create-holdout: Staff inventory adjustment create. Creation fixes
  a review route from the counted differences; the later approve or reject
  request, a separate HTTP request, is allowed or refused by the stored
  route (stored-route NFC).
- add-task-pr-cancel-holdout: Staff P2P PR cancel. A new user task: the Staff
  writes the cancel reason in the PR panel instead of the demo text.
- add-gateway-gr-reverse-holdout: Supervisor P2P GR reversal. A new gateway
  refuses a reversal 30 days or more after the GR was posted.
- unchanged-inv-balances-control: Staff inventory stock balances, after.bpmn
  identical to before.bpmn.

Run from the repository root:

    python -B experiments/tools/build_holdout_v9.py --repo C:/Simple-ERP
"""

import argparse
from pathlib import Path
import xml.etree.ElementTree as ET

from build_poc_pattern_cases import automatic_step, gateway, lane
from build_structural_scenarios import diagram, flow, node, q, refresh, tag
from poc_diagram_layout import Layout

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "experiments" / "simple-erp" / "poc-patterns-v9"
ROLES = "docs/bpm-haqi/roles/"


def documented(element, text):
    """Documentation goes first among a BPMN element's children."""
    doc = ET.Element(tag("documentation"))
    doc.text = text
    element.insert(0, doc)
    return element


def condition(element, text):
    element.find(tag("conditionExpression")).text = text


# ---------------------------------------------------------------- changes

def skip_po_cancel(process, prefix, system, get):
    proceed = get("Flow_3")
    proceed.set("name", "Ya, PO masih aktif")
    condition(proceed, "PO DRAFT atau ISSUED, tidak ada GR POSTED, dan alasan ada")
    skip = flow(process, "SkipCancelledPO", prefix + "valid", prefix + "result_merge",
                "PO sudah CANCELLED dan alasan ada")
    skip.set("name", "Ya, PO sudah CANCELLED")
    documented(skip, "Jika PO yang diminta dibatalkan sudah berstatus CANCELLED, misalnya request ulang setelah respons "
                     "pertama hilang, request selesai sebagai sukses dengan data PO saat ini tanpa mengubah status, "
                     "alasan, atau versi PO, tanpa membuka ulang PR asal, dan tanpa audit CANCEL_PO maupun "
                     "REOPEN_PR_AFTER_PO_CANCEL. PO dengan status lain di luar DRAFT dan ISSUED tetap ditolak.")
    return None


def redo_ap_resolve(process, prefix, system, get):
    proceed = get("Flow_3")
    proceed.set("name", "Ya, baris sama dengan PO")
    condition(proceed, "invoice MATCH_EXCEPTION, qty dan harga valid, dan baris sama persis dengan baris PO")
    condition(get("Flow_6"), "invoice bukan MATCH_EXCEPTION atau qty/harga tidak valid")
    loop = flow(process, "RetryResolveLines", prefix + "valid", prefix + "input",
                "qty dan harga valid tetapi baris belum sama persis dengan baris PO")
    loop.set("name", "Baris masih beda dengan PO")
    documented(loop, "Jika baris revisi valid tetapi belum sama persis dengan baris PO, dengan aturan exact match yang "
                     "sama seperti saat match invoice (baris PO, quantity, dan harga satuan), respons konflik dikirim "
                     "tanpa mengganti baris, total, outstanding, status, versi, atau audit. Invoice tetap "
                     "MATCH_EXCEPTION. Staff memperbaiki baris di form resolve lalu mengirim resolve lagi pada "
                     "request baru.")
    return loop


def switch_adj_post(process, prefix, system, get):
    get("Flow_3").set("targetRef", "CheckWarehouseAtPost")
    automatic_step(process, system, "CheckWarehouseAtPost", "Periksa status gudang adjustment",
                   "Pada posting yang lolos status APPROVED, versi, dan snapshot saldo, baca status aktif gudang "
                   "adjustment dalam transaksi posting sebelum saldo berubah. Jika pembacaan gagal, tolak request "
                   "tanpa commit.")
    gateway(process, system, "PostWarehouseDecision", "Gudang masih aktif?")
    flow(process, "WarehouseChecked", "CheckWarehouseAtPost", "PostWarehouseDecision")
    flow(process, "ContinuePosting", "PostWarehouseDecision", prefix + "effect0", "gudang aktif")
    switch = flow(process, "SwitchToFailedPost", "PostWarehouseDecision", prefix + "Flow_7_prepare_result",
                  "gudang nonaktif")
    documented(switch, "Gudang yang dinonaktifkan setelah adjustment dibuat memindahkan posting ke jalur gagal yang "
                       "sudah ada: respons konflik tanpa perubahan saldo, stock movement, status, versi, atau audit "
                       "posting. Adjustment tetap APPROVED dan dapat dibatalkan lewat aksi cancel yang sudah ada.")
    return None


NFC_LOCK = (
    "Setelah snapshot saldo disimpan, hitung total selisih absolut |counted quantity - snapshot quantity| semua baris "
    "adjustment. Total di bawah ambang review mendapat jalur STANDARD; total yang mencapai ambang mendapat SENIOR. "
    "Simpan jalur untuk ID adjustment yang sama dalam transaksi pembuatan DRAFT. Perubahan ambang berikutnya hanya "
    "berlaku pada adjustment baru."
)
NFC_LOAD = (
    "Pada request approve atau reject, baca jalur adjustment yang sama sebelum mutasi. Jalur STANDARD boleh direview "
    "Supervisor atau Super Admin; SENIOR hanya oleh Super Admin. Ambang yang berubah tidak mengubah jalur yang sudah "
    "tersimpan. Pertahankan pemeriksaan status SUBMITTED, versi, self-review, alasan reject, dan snapshot saldo saat "
    "approve."
)
NFC_DENIED = ("Jika jalur kosong, tidak valid, atau role peninjau tidak cocok dengan jalur, tolak request review tanpa "
              "mengubah status, versi, reviewer, alasan, atau audit adjustment.")


def nfc_adj_create(process, prefix, system, get):
    reviewer = lane(process, "AdjustmentReviewer", "Peninjau adjustment")
    automatic_step(process, system, "LockReviewRoute", "Tetapkan jalur review adjustment", NFC_LOCK)
    node(process, "sendTask", "ReturnAdjustmentReceipt", "Konfirmasi adjustment DRAFT", system)
    request = node(process, "userTask", "RequestAdjustmentReview", "Kirim keputusan review adjustment", reviewer)
    ET.SubElement(request, tag("documentation")).text = (
        "Ini request approve atau reject untuk adjustment yang sama setelah disubmit, dan dapat datang setelah "
        "transaksi pembuatan selesai."
    )
    automatic_step(process, system, "LoadReviewRoute", "Cek hak dari jalur adjustment", NFC_LOAD)
    gateway(process, system, "ReviewRouteDecision", "Review diizinkan?", default="ReviewRouteDenied")
    node(process, "serviceTask", "ApplyAdjustmentReview", "Proses approve atau reject", system)
    automatic_step(process, system, "RejectReviewRequest", "Tolak request review", NFC_DENIED)
    for outcome in ("ApplyAdjustmentReview", "RejectReviewRequest"):
        flow(process, outcome + "Done", outcome, prefix + "result_merge")
    get("Flow_4").set("targetRef", "LockReviewRoute")
    get("Flow_5").set("targetRef", "ReturnAdjustmentReceipt")
    get("Flow_5").attrib.pop("name", None)
    flow(process, "ReviewRouteLocked", "LockReviewRoute", prefix + "effect1")
    later = flow(process, "ContinueToReview", "ReturnAdjustmentReceipt", "RequestAdjustmentReview")
    later.set("name", "Review berikutnya")
    flow(process, "ReadReviewRoute", "RequestAdjustmentReview", "LoadReviewRoute")
    flow(process, "ReviewRouteLoaded", "LoadReviewRoute", "ReviewRouteDecision")
    allowed = flow(process, "ReviewRouteAllowed", "ReviewRouteDecision", "ApplyAdjustmentReview",
                   "(jalur tersimpan = STANDARD dan role Supervisor atau Super Admin) atau "
                   "(jalur tersimpan = SENIOR dan role Super Admin); syarat review lain lolos")
    allowed.set("name", "Ya")
    denied = flow(process, "ReviewRouteDenied", "ReviewRouteDecision", "RejectReviewRequest")
    denied.set("name", "Tidak")
    return None


def add_task_pr_cancel(process, prefix, system, get):
    user = process.findall(".//" + tag("lane"))[0]
    write = node(process, "userTask", "WriteCancelReason", "Isi alasan pembatalan PR", user)
    ET.SubElement(write, tag("documentation")).text = (
        "Staff menulis alasan pembatalan di panel PR sebelum mengirim cancel. Alasan wajib terisi setelah spasi di awal "
        "dan akhir dibuang; tanpa alasan, request cancel tidak dikirim dan panel menampilkan pesan. Alasan yang ditulis "
        "dikirim sebagai reason dan menggantikan teks demo. Aksi submit, approve, reject, dan copy tidak berubah."
    )
    get("Flow_0").set("targetRef", "WriteCancelReason")
    flow(process, "CancelReasonWritten", "WriteCancelReason", prefix + "input")
    # The old label and note say the UI sends a demo reason; the modeller updates them with the new task.
    cancel = get("input")
    cancel.set("name", "Cancel PR draft dengan alasan tertulis")
    cancel.find(tag("documentation")).text = (
        "Request ini dijalankan oleh Staff; guard backend tetap berlaku. Reason berisi alasan yang ditulis Staff."
    )
    return None


def add_gateway_gr_reverse(process, prefix, system, get):
    get("Flow_3").set("targetRef", "ReversalPeriodDecision")
    decision = node(process, "exclusiveGateway", "ReversalPeriodDecision", "Masih dalam 30 hari sejak posting?",
                    system, gatewayDirection="Diverging")
    ET.SubElement(decision, tag("documentation")).text = (
        "Batas dihitung dari posted_at GR yang disimpan saat posting dan waktu server saat request reversal."
    )
    inside = flow(process, "ReversalInPeriod", "ReversalPeriodDecision", prefix + "effect0",
                  "GR diposting kurang dari 30 hari sebelum request reversal")
    inside.set("name", "Ya")
    automatic_step(process, system, "RejectLateReversal", "Tolak reversal di luar periode",
                   "Jika GR diposting 30 hari atau lebih sebelum request reversal, tolak reversal tanpa mengubah saldo, "
                   "received quantity, stock movement, status GR atau PO, versi, atau audit. Respons berupa konflik "
                   "seperti penolakan reversal lain.")
    late = flow(process, "ReversalOutOfPeriod", "ReversalPeriodDecision", "RejectLateReversal",
                "GR diposting 30 hari atau lebih sebelum request reversal")
    late.set("name", "Tidak")
    flow(process, "LateReversalRejected", "RejectLateReversal", prefix + "result_merge")
    return None


# ---------------------------------------------------------------- layouts

def base_head(layout, check_x=440):
    layout.node("start", 90, 120)
    layout.node("input", 205, 120, 190)
    layout.node("check", check_x, 373, 185)
    layout.edge("Flow_0")
    layout.edge("Flow_1", ((415, 120), (415, 373)))


def skip_layout(root, prefix):
    layout = Layout(root, prefix, right=1900, lane_bottoms=(195, 560))
    layout.show_gateway_markers("valid", "result_merge")
    base_head(layout)
    layout.node("valid", 700, 373, caption=(636, 405, 86, 30))
    layout.edge("Flow_2")
    layout.node("effect0", 840, 373, 190)
    layout.node("effect1", 1090, 373, 205)
    layout.node("Flow_6_prepare_result", 840, 253, 190)
    layout.node("result_merge", 1400, 373)
    layout.node("result_activity", 1530, 373, 200)
    layout.node("done", 1810, 373)
    layout.edge("Flow_3", caption=(758, 318, 80, 45))
    layout.edge("Flow_4")
    layout.edge("Flow_5", caption=(1300, 331, 96, 34))
    layout.edge("Flow_6", ((727.5, 253),), source="top", caption=(737, 262, 100, 44))
    layout.edge("Flow_6_prepared", ((1427.5, 253),), target="top")
    layout.edge("SkipCancelledPO", ((727.5, 480), (1427.5, 480)), source="bottom", target="bottom",
                caption=(1000, 487, 170, 20))
    layout.edge("result_joined")
    layout.edge("result_to_end")


def redo_layout(root, prefix):
    layout = Layout(root, prefix, right=1900, lane_bottoms=(195, 560))
    layout.show_gateway_markers("valid", "result_merge")
    base_head(layout)
    layout.node("valid", 700, 373, caption=(636, 405, 86, 30))
    layout.edge("Flow_2")
    layout.node("effect0", 840, 373, 190)
    layout.node("effect1", 1090, 373, 205)
    layout.node("Flow_6_prepare_result", 840, 253, 190)
    layout.node("result_merge", 1400, 373)
    layout.node("result_activity", 1530, 373, 200)
    layout.node("done", 1810, 373)
    layout.edge("Flow_3", caption=(758, 318, 80, 45))
    layout.edge("Flow_4")
    layout.edge("Flow_5", caption=(1300, 331, 96, 34))
    layout.edge("Flow_6", ((727.5, 253),), source="top", caption=(737, 262, 100, 44))
    layout.edge("Flow_6_prepared", ((1427.5, 253),), target="top")
    layout.edge("RetryResolveLines", ((727.5, 480), (300, 480)), source="bottom", target="bottom",
                caption=(430, 487, 190, 20))
    layout.edge("result_joined")
    layout.edge("result_to_end")


def switch_layout(root, prefix):
    layout = Layout(root, prefix, right=2400, lane_bottoms=(195, 560))
    layout.show_gateway_markers("valid", "PostWarehouseDecision", "result_merge")
    base_head(layout)
    layout.node("valid", 700, 373, caption=(636, 300, 86, 30))
    layout.edge("Flow_2")
    layout.node("CheckWarehouseAtPost", 820, 373, 180)
    layout.node("PostWarehouseDecision", 1060, 373, caption=(1020, 300, 135, 30))
    layout.node("effect0", 1180, 373, 200)
    layout.node("effect1", 1430, 373, 170)
    layout.node("effect2", 1650, 373, 200)
    layout.node("Flow_7_prepare_result", 830, 480, 180)
    layout.node("result_merge", 1920, 373)
    layout.node("result_activity", 2040, 373, 200)
    layout.node("done", 2310, 373)
    layout.edge("Flow_3", caption=(760, 331, 50, 30))
    layout.edge("WarehouseChecked")
    layout.edge("ContinuePosting", caption=(1118, 331, 60, 34))
    layout.edge("Flow_4")
    layout.edge("Flow_5")
    layout.edge("Flow_6", caption=(1852, 300, 66, 60))
    layout.edge("Flow_7", ((727.5, 480),), source="bottom", caption=(600, 425, 120, 50))
    layout.edge("SwitchToFailedPost", ((1087.5, 480),), source="bottom", target="right", caption=(1095, 440, 90, 30))
    layout.edge("Flow_7_prepared", ((920, 540), (1947.5, 540)), source="bottom", target="bottom")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def nfc_layout(root, prefix):
    layout = Layout(root, prefix, right=2815, lane_bottoms=(190, 560, 710))
    layout.show_gateway_markers("valid", "ReviewRouteDecision", "result_merge")
    layout.node("start", 90, 116)
    layout.node("input", 205, 116, 180)
    layout.node("check", 430, 360, 205)
    layout.node("valid", 690, 360, caption=(657, 403, 124, 30))
    layout.node("effect0", 800, 360, 175)
    layout.node("LockReviewRoute", 1010, 360, 160)
    layout.node("effect1", 1205, 360, 150)
    layout.node("ReturnAdjustmentReceipt", 1390, 360, 160)
    layout.node("RequestAdjustmentReview", 1585, 635, 160)
    layout.node("LoadReviewRoute", 1780, 360, 160)
    layout.node("ReviewRouteDecision", 1990, 360, caption=(1950, 278, 135, 34))
    layout.node("ApplyAdjustmentReview", 2100, 360, 160)
    layout.node("RejectReviewRequest", 2100, 483, 160)
    layout.node("Flow_6_prepare_result", 990, 250, 176)
    layout.node("result_merge", 2355, 360)
    layout.node("result_activity", 2460, 360, 178)
    layout.node("done", 2710, 360)

    layout.edge("Flow_0")
    layout.edge("Flow_1", ((412, 116), (412, 360)))
    layout.edge("Flow_2")
    layout.edge("Flow_3", caption=(750, 320, 45, 30))
    layout.edge("Flow_4")
    layout.edge("ReviewRouteLocked")
    layout.edge("Flow_5")
    layout.edge("Flow_6", ((717.5, 250),), source="top", caption=(735, 210, 245, 34))
    layout.edge("Flow_6_prepared", ((2382.5, 250),), target="top")
    layout.edge("ContinueToReview", ((1567, 360), (1567, 635)), caption=(1395, 465, 165, 34))
    layout.edge("ReadReviewRoute", ((1762, 635), (1762, 360)))
    layout.edge("ReviewRouteLoaded")
    layout.edge("ReviewRouteAllowed", caption=(2048, 317, 50, 35))
    layout.edge("ReviewRouteDenied", ((2017.5, 483),), source="bottom", caption=(2023, 445, 78, 30))
    layout.edge("ApplyAdjustmentReviewDone")
    layout.edge("RejectReviewRequestDone", ((2382.5, 483),), target="bottom")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def add_task_layout(root, prefix):
    layout = Layout(root, prefix, right=2050, lane_bottoms=(195, 560))
    layout.show_gateway_markers("valid", "result_merge")
    layout.node("start", 90, 120)
    layout.node("WriteCancelReason", 190, 120, 180)
    layout.node("input", 410, 120, 200)
    layout.node("check", 660, 373, 185)
    layout.node("valid", 900, 373, caption=(884, 405, 86, 30))
    layout.node("effect0", 1030, 373, 190)
    layout.node("effect1", 1270, 373, 205)
    layout.node("Flow_6_prepare_result", 1030, 253, 190)
    layout.node("result_merge", 1560, 373)
    layout.node("result_activity", 1680, 373, 200)
    layout.node("done", 1960, 373)
    layout.edge("Flow_0")
    layout.edge("CancelReasonWritten")
    layout.edge("Flow_1", ((635, 120), (635, 373)))
    layout.edge("Flow_2")
    layout.edge("Flow_3", caption=(960, 331, 60, 30))
    layout.edge("Flow_4")
    layout.edge("Flow_5", caption=(1478, 331, 78, 34))
    layout.edge("Flow_6", ((927.5, 253),), source="top", caption=(937, 262, 90, 44))
    layout.edge("Flow_6_prepared", ((1587.5, 253),), target="top")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def add_gateway_layout(root, prefix):
    layout = Layout(root, prefix, right=2150, lane_bottoms=(195, 560))
    layout.show_gateway_markers("valid", "ReversalPeriodDecision", "result_merge")
    base_head(layout)
    layout.node("valid", 700, 373, caption=(636, 405, 86, 30))
    layout.edge("Flow_2")
    layout.node("ReversalPeriodDecision", 820, 373, caption=(770, 300, 160, 30))
    layout.node("effect0", 940, 373, 200)
    layout.node("effect1", 1190, 373, 190)
    layout.node("effect2", 1430, 373, 180)
    layout.node("RejectLateReversal", 940, 480, 200)
    layout.node("Flow_7_prepare_result", 940, 253, 200)
    layout.node("result_merge", 1670, 373)
    layout.node("result_activity", 1790, 373, 200)
    layout.node("done", 2060, 373)
    layout.edge("Flow_3", caption=(760, 331, 50, 30))
    layout.edge("ReversalInPeriod", caption=(880, 331, 55, 30))
    layout.edge("ReversalOutOfPeriod", ((847.5, 480),), source="bottom", caption=(855, 440, 80, 30))
    layout.edge("LateReversalRejected", ((1697.5, 480),), target="bottom")
    layout.edge("Flow_4")
    layout.edge("Flow_5")
    layout.edge("Flow_6", caption=(1612, 300, 56, 60))
    layout.edge("Flow_7", ((727.5, 253),), source="top", caption=(737, 262, 100, 44))
    layout.edge("Flow_7_prepared", ((1697.5, 253),), target="top")
    layout.edge("result_joined")
    layout.edge("result_to_end")


CASES = {
    # name: (diagram under docs/bpm-haqi/roles/, change, layout); change None keeps after.bpmn identical.
    "skip-po-cancel-holdout": ("supervisor/p2p/level-3/role-supervisor-l3-po-cancel.bpmn", skip_po_cancel, skip_layout),
    "redo-ap-resolve-holdout": ("staff/p2p/level-3/role-staff-l3-ap-resolve.bpmn", redo_ap_resolve, redo_layout),
    "switch-adj-post-holdout": ("staff/inventory/level-3/role-staff-l3-adj-post.bpmn", switch_adj_post, switch_layout),
    "nfc-adj-create-holdout": ("staff/inventory/level-3/role-staff-l3-adj-create.bpmn", nfc_adj_create, nfc_layout),
    "add-task-pr-cancel-holdout": ("staff/p2p/level-3/role-staff-l3-pr-cancel.bpmn", add_task_pr_cancel,
                                   add_task_layout),
    "add-gateway-gr-reverse-holdout": ("supervisor/p2p/level-3/role-supervisor-l3-gr-reverse.bpmn",
                                       add_gateway_gr_reverse, add_gateway_layout),
    "unchanged-inv-balances-control": ("staff/inventory/level-3/role-staff-l3-inv-balances.bpmn", None, None),
}


def build(repo):
    for name, (relative, change, layout) in CASES.items():
        data = (repo / ROLES / relative).read_bytes()
        folder = OUT / name
        folder.mkdir(parents=True, exist_ok=True)
        (folder / "before.bpmn").write_bytes(data)
        if change is None:
            (folder / "after.bpmn").write_bytes(data)
            print(f"{name}: {relative} (unchanged)")
            continue
        root = ET.fromstring(data)
        process = root.find(tag("process"))
        system = process.findall(".//" + tag("lane"))[1]
        prefix = Path(relative).stem.replace("-", "_") + "_"
        elements = {element.get("id"): element for element in process}
        loop = change(process, prefix, system, lambda suffix: elements[prefix + suffix])
        # The layout pass needs an acyclic graph: lay out without the loop, then add its edge.
        if loop is not None:
            process.remove(loop)
        diagram(root)
        if loop is not None:
            process.append(loop)
            refresh(process)
            plane = root.find(".//" + q("bpmndi", "BPMNPlane"))
            ET.SubElement(plane, q("bpmndi", "BPMNEdge"), {"id": loop.get("id") + "_di", "bpmnElement": loop.get("id")})
        layout(root, prefix)
        ET.indent(root)
        ET.ElementTree(root).write(folder / "after.bpmn", encoding="utf-8", xml_declaration=True)
        print(f"{name}: {relative}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", type=Path, required=True)
    build(parser.parse_args().repo)
