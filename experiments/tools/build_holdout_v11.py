"""Held-out cases for the v11 evaluation, built before any v11 code change.

Every case starts from a canonical Simple-ERP Level 3 diagram of a process
that no earlier case used in any role (before.bpmn is a byte copy). Haqi's
decision of 10 December 2026: v11 focuses on the four patterns. The seven
mutating processes still unused carry seven pattern cases, two for each of
the weaker patterns (redo, switch, NFC) and one skip, plus a control:

- skip-adj-cancel-repeat-holdout: Staff inventory adjustment cancel. A cancel
  request for an adjustment that is already CANCELLED goes from the check
  gateway straight to the result join (invisible skip, rule R1).
- redo-pr-create-duplicate-product-holdout: Staff purchase request create. A
  product that appears on more than one line loops back to the PR form
  without saving anything (invisible redo, rule R2).
- redo-gr-cancel-reason-length-holdout: Staff goods receipt cancel. A reason
  shorter than 10 characters after trimming loops back to the reason input
  (invisible redo, rule R2).
- switch-pr-copy-active-lines-holdout: Staff purchase request copy. A
  REJECTED source with at least one active-product line moves from the
  rejection branch to the existing copy branch, copying only the active
  lines (invisible switch, rule R3).
- switch-adj-reverse-approver-holdout: Supervisor inventory adjustment
  reversal. A reversal by the Supervisor who approved the adjustment moves
  from the reversal branch to the existing rejection branch (invisible
  switch, rule R3).
- nfc-po-convert-issue-route-holdout: Staff PR to PO conversion. Conversion
  fixes an issue route from the PO total; the later issue request, a
  separate HTTP request, is allowed or refused by the stored route
  (stored-route NFC).
- nfc-gr-post-reverse-route-holdout: Supervisor goods receipt post. Posting
  fixes a reversal route from the receipt value; the later reversal request
  is allowed or refused by the stored route (stored-route NFC).
- unchanged-master-list-control: Supervisor master data list, after.bpmn
  identical to before.bpmn.

Run from the repository root:

    python -B experiments/tools/build_holdout_v11.py --repo C:/Simple-ERP
"""

import argparse
from pathlib import Path
import xml.etree.ElementTree as ET

from build_holdout_v9 import base_head, condition, documented
from build_holdout_v10 import check_layout
from build_poc_pattern_cases import automatic_step, gateway, lane
from build_structural_scenarios import diagram, flow, node, q, refresh, tag
from poc_diagram_layout import Layout

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "experiments" / "simple-erp" / "poc-patterns-v11"
ROLES = "docs/bpm-haqi/roles/"


# ---------------------------------------------------------------- skip

def skip_adj_cancel(process, prefix, system, get):
    proceed = get("Flow_3")
    proceed.set("name", "Ya, adjustment belum dibatalkan")
    condition(proceed, "adjustment DRAFT atau APPROVED, versi cocok, peminta creator atau Super Admin aktif, dan "
                       "alasan ada")
    skip = flow(process, "SkipCancelledAdjustment", prefix + "valid", prefix + "result_merge",
                "adjustment sudah CANCELLED dan alasan ada")
    skip.set("name", "Ya, adjustment sudah CANCELLED")
    documented(skip, "Jika adjustment yang diminta dibatalkan sudah berstatus CANCELLED, misalnya request ulang setelah "
                     "respons pertama hilang, request selesai sebagai sukses dengan data adjustment saat ini tanpa "
                     "mengubah status, versi, alasan, maupun audit ACT-INV-ADJ-CANCEL. Versi pada request tidak "
                     "dibandingkan karena pembatalan pertama sudah menaikkan versi. Adjustment dengan status lain di luar "
                     "DRAFT, APPROVED, dan CANCELLED tetap ditolak.")
    return None


# ---------------------------------------------------------------- redo

def redo_pr_create_duplicate(process, prefix, system, get):
    proceed = get("Flow_3")
    proceed.set("name", "Ya, tiap produk satu line")
    condition(proceed, "tujuan terisi, line ada, qty positif, harga nonnegatif, produk aktif, dan tiap produk hanya "
                       "muncul di satu line")
    condition(get("Flow_6"), "tujuan atau line kosong, qty atau harga tidak valid, atau produk nonaktif")
    loop = flow(process, "RetryDuplicateProduct", prefix + "valid", prefix + "input",
                "produk yang sama muncul di lebih dari satu line")
    loop.set("name", "Produk muncul di dua line")
    documented(loop, "Jika produk yang sama muncul di lebih dari satu line PR, respons validasi dikirim tanpa menyimpan PR, "
                     "line, maupun audit PUR-PR-001. Staff menggabungkan quantity produk itu ke satu line di form PR lalu "
                     "mengirim lagi pada request baru.")
    return loop


def redo_gr_cancel_reason(process, prefix, system, get):
    proceed = get("Flow_3")
    proceed.set("name", "Ya, alasan cukup jelas")
    condition(proceed, "GR DRAFT dan alasan minimal 10 karakter setelah spasi di awal dan akhir dibuang")
    condition(get("Flow_6"), "GR bukan DRAFT atau alasan kosong")
    loop = flow(process, "RetryShortCancelReason", prefix + "valid", prefix + "input",
                "alasan terisi tetapi kurang dari 10 karakter setelah spasi di awal dan akhir dibuang")
    loop.set("name", "Alasan terlalu pendek")
    documented(loop, "Jika alasan pembatalan terisi tetapi kurang dari 10 karakter setelah spasi di awal dan akhir dibuang "
                     "(misalnya \"salah\"), respons validasi dikirim tanpa mengubah status, versi, atau alasan GR maupun "
                     "audit ACT-PUR-GR-CANCEL. Staff memperjelas alasan di form goods receipt lalu mengirim cancel lagi pada "
                     "request baru. Reversal GR tidak berubah.")
    return loop


# ---------------------------------------------------------------- switch

def switch_pr_copy_active_lines(process, prefix, system, get):
    get("Flow_6").set("targetRef", "CheckActiveCopyLines")
    automatic_step(process, system, "CheckActiveCopyLines", "Periksa line produk aktif",
                   "Pada hasil penolakan, periksa lagi PR sumber dalam transaksi yang sama: status harus REJECTED dan "
                   "sedikitnya satu line memakai produk yang masih aktif.")
    gateway(process, system, "ActiveLinesDecision", "Ada line produk aktif?")
    flow(process, "ActiveLinesChecked", "CheckActiveCopyLines", "ActiveLinesDecision")
    keep = flow(process, "KeepCopyRejected", "ActiveLinesDecision", prefix + "Flow_6_prepare_result",
                "PR sumber bukan REJECTED, atau semua line memakai produk nonaktif")
    keep.set("name", "Tidak")
    switch = flow(process, "SwitchToPartialCopy", "ActiveLinesDecision", prefix + "effect0",
                  "PR sumber REJECTED dan sedikitnya satu line memakai produk aktif")
    switch.set("name", "Ya")
    documented(switch, "PR sumber REJECTED yang sebagian line-nya memakai produk nonaktif pindah dari cabang penolakan ke "
                       "cabang salin yang sudah ada: PR DRAFT baru dibuat dengan purpose dan copied_from_id seperti salinan "
                       "biasa, tetapi hanya line dengan produk aktif yang disalin, dan audit COPY_REJECTED_PR tetap "
                       "ditulis. PR sumber tetap REJECTED. Bila semua line memakai produk nonaktif atau PR sumber bukan "
                       "REJECTED, salinan tetap ditolak.")
    return None


def switch_adj_reverse_approver(process, prefix, system, get):
    get("Flow_3").set("targetRef", "CheckReverseApprover")
    automatic_step(process, system, "CheckReverseApprover", "Bandingkan peminta dengan approver",
                   "Pada reversal yang lolos status COMPLETED dan alasan, bandingkan peminta dengan reviewer yang "
                   "meng-approve adjustment (reviewer_id) dan baca role peminta dalam transaksi reversal sebelum saldo "
                   "berubah.")
    gateway(process, system, "ReverseApproverDecision", "Peminta bukan approver?")
    flow(process, "ApproverCompared", "CheckReverseApprover", "ReverseApproverDecision")
    proceed = flow(process, "ContinueReversal", "ReverseApproverDecision", prefix + "effect0",
                   "peminta bukan reviewer yang meng-approve adjustment, atau peminta Super Admin aktif")
    proceed.set("name", "Ya")
    switch = flow(process, "SwitchToRejectedReversal", "ReverseApproverDecision", prefix + "Flow_6_prepare_result",
                  "peminta adalah reviewer yang meng-approve adjustment dan bukan Super Admin aktif")
    switch.set("name", "Tidak")
    documented(switch, "Reversal oleh Supervisor yang sama dengan reviewer yang meng-approve adjustment pindah dari cabang "
                       "reversal ke cabang penolakan yang sudah ada: respons konflik tanpa movement inverse, perubahan "
                       "saldo, status, versi, alasan, maupun audit ACT-INV-ADJ-REVERSE. Supervisor lain dan Super Admin "
                       "aktif tetap boleh me-reverse. Syarat COMPLETED, alasan, dan saldo nonnegatif tidak berubah.")
    return None


# ---------------------------------------------------------------- NFC

ISSUE_LOCK = (
    "Setelah line PR disalin ke PO, hitung total PO dari quantity dikali harga satuan semua line. Total di bawah ambang "
    "issue mendapat jalur STANDARD; total yang mencapai ambang mendapat SENIOR. Simpan jalur untuk ID PO yang sama dalam "
    "transaksi konversi. Perubahan ambang berikutnya hanya berlaku pada PO yang dikonversi sesudahnya."
)
ISSUE_LOAD = (
    "Pada request issue, baca jalur PO yang sama sebelum mutasi. Jalur STANDARD boleh di-issue Supervisor atau Super "
    "Admin; SENIOR hanya oleh Super Admin. Ambang yang berubah tidak mengubah jalur yang sudah tersimpan. Pertahankan "
    "pemeriksaan status DRAFT, versi, dan larangan pembuat PO meng-issue PO sendiri kecuali Super Admin aktif."
)
ISSUE_DENIED = ("Jika jalur kosong, tidak valid, atau role peminta tidak cocok dengan jalur, tolak request issue tanpa "
                "mengubah status atau versi PO maupun audit PUR-PO-002.")


def nfc_po_convert(process, prefix, system, get):
    issuer = lane(process, "PurchaseOrderIssuer", "Penerbit PO")
    automatic_step(process, system, "LockIssueRoute", "Tetapkan jalur issue PO", ISSUE_LOCK)
    node(process, "sendTask", "ReturnOrderDraft", "Konfirmasi PO DRAFT", system)
    request = node(process, "userTask", "RequestOrderIssue", "Kirim request issue PO", issuer)
    ET.SubElement(request, tag("documentation")).text = (
        "Ini request issue untuk PO yang sama setelah dikonversi, dan dapat datang setelah transaksi konversi selesai."
    )
    automatic_step(process, system, "LoadIssueRoute", "Cek hak dari jalur issue PO", ISSUE_LOAD)
    gateway(process, system, "IssueRouteDecision", "Issue diizinkan?", default="IssueRouteDenied")
    node(process, "serviceTask", "ApplyOrderIssue", "Proses issue PO", system)
    automatic_step(process, system, "RejectIssueRequest", "Tolak request issue", ISSUE_DENIED)
    for outcome in ("ApplyOrderIssue", "RejectIssueRequest"):
        flow(process, outcome + "Done", outcome, prefix + "result_merge")
    get("Flow_4").set("targetRef", "LockIssueRoute")
    get("Flow_5").set("targetRef", "ReturnOrderDraft")
    get("Flow_5").attrib.pop("name", None)
    flow(process, "IssueRouteLocked", "LockIssueRoute", prefix + "effect1")
    later = flow(process, "ContinueToIssue", "ReturnOrderDraft", "RequestOrderIssue")
    later.set("name", "Issue berikutnya")
    flow(process, "ReadIssueRoute", "RequestOrderIssue", "LoadIssueRoute")
    flow(process, "IssueRouteLoaded", "LoadIssueRoute", "IssueRouteDecision")
    allowed = flow(process, "IssueRouteAllowed", "IssueRouteDecision", "ApplyOrderIssue",
                   "(jalur tersimpan = STANDARD dan role Supervisor atau Super Admin) atau "
                   "(jalur tersimpan = SENIOR dan role Super Admin); syarat issue lain lolos")
    allowed.set("name", "Ya")
    denied = flow(process, "IssueRouteDenied", "IssueRouteDecision", "RejectIssueRequest")
    denied.set("name", "Tidak")
    return None


REVERSE_LOCK = (
    "Saat GR diposting, hitung nilai GR dari quantity tiap line GR dikali harga satuan line PO-nya. Nilai di bawah ambang "
    "reversal mendapat jalur STANDARD; nilai yang mencapai ambang mendapat SENIOR. Simpan jalur untuk ID GR yang sama "
    "dalam transaksi posting. Perubahan ambang berikutnya hanya berlaku pada GR yang diposting sesudahnya."
)
REVERSE_LOAD = (
    "Pada request reversal, baca jalur GR yang sama sebelum mutasi. Jalur STANDARD boleh di-reverse Supervisor atau Super "
    "Admin; SENIOR hanya oleh Super Admin. Ambang yang berubah tidak mengubah jalur yang sudah tersimpan. Pertahankan "
    "pemeriksaan status POSTED, alasan, invoice supplier aktif, dan saldo stok saat reversal."
)
REVERSE_DENIED = ("Jika jalur kosong, tidak valid, atau role peminta tidak cocok dengan jalur, tolak request reversal tanpa "
                  "mengubah saldo stok, stock movement, received quantity, status atau versi GR dan PO, maupun audit "
                  "ACT-PUR-GR-REVERSE.")


def nfc_gr_post(process, prefix, system, get):
    requester = lane(process, "ReceiptReversalRequester", "Peminta reversal GR")
    automatic_step(process, system, "LockReverseRoute", "Tetapkan jalur reversal GR", REVERSE_LOCK)
    node(process, "sendTask", "ReturnReceiptPosted", "Konfirmasi GR POSTED", system)
    request = node(process, "userTask", "RequestReceiptReversal", "Kirim request reversal GR", requester)
    ET.SubElement(request, tag("documentation")).text = (
        "Ini request reversal untuk GR yang sama setelah diposting, dan dapat datang setelah transaksi posting selesai."
    )
    automatic_step(process, system, "LoadReverseRoute", "Cek hak dari jalur reversal GR", REVERSE_LOAD)
    gateway(process, system, "ReverseRouteDecision", "Reversal diizinkan?", default="ReverseRouteDenied")
    node(process, "serviceTask", "ApplyReceiptReversal", "Proses reversal GR", system)
    automatic_step(process, system, "RejectReversalRequest", "Tolak request reversal", REVERSE_DENIED)
    for outcome in ("ApplyReceiptReversal", "RejectReversalRequest"):
        flow(process, outcome + "Done", outcome, prefix + "result_merge")
    get("Flow_5").set("targetRef", "LockReverseRoute")
    get("Flow_6").set("targetRef", "ReturnReceiptPosted")
    get("Flow_6").attrib.pop("name", None)
    flow(process, "ReverseRouteLocked", "LockReverseRoute", prefix + "effect2")
    later = flow(process, "ContinueToReversal", "ReturnReceiptPosted", "RequestReceiptReversal")
    later.set("name", "Reversal berikutnya")
    flow(process, "ReadReverseRoute", "RequestReceiptReversal", "LoadReverseRoute")
    flow(process, "ReverseRouteLoaded", "LoadReverseRoute", "ReverseRouteDecision")
    allowed = flow(process, "ReverseRouteAllowed", "ReverseRouteDecision", "ApplyReceiptReversal",
                   "(jalur tersimpan = STANDARD dan role Supervisor atau Super Admin) atau "
                   "(jalur tersimpan = SENIOR dan role Super Admin); syarat reversal lain lolos")
    allowed.set("name", "Ya")
    denied = flow(process, "ReverseRouteDenied", "ReverseRouteDecision", "RejectReversalRequest")
    denied.set("name", "Tidak")
    return None


# ---------------------------------------------------------------- layouts

def two_effect_layout(root, prefix, extra, extra_via, extra_caption, proceed_caption=(758, 308, 80, 58)):
    """The two-effect diagram of v9 with one extra τ edge from the check
    gateway along the bottom of the system lane (skip or redo)."""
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
    layout.edge("Flow_3", caption=proceed_caption)
    layout.edge("Flow_4")
    layout.edge("Flow_5", caption=(1300, 331, 96, 34))
    layout.edge("Flow_6", ((727.5, 253),), source="top", caption=(737, 262, 100, 44))
    layout.edge("Flow_6_prepared", ((1427.5, 253),), target="top")
    layout.edge(extra, extra_via, source="bottom", target="bottom", caption=extra_caption)
    layout.edge("result_joined")
    layout.edge("result_to_end")


def skip_cancel_layout(root, prefix):
    two_effect_layout(root, prefix, "SkipCancelledAdjustment", ((727.5, 480), (1427.5, 480)), (990, 487, 190, 20))


def redo_duplicate_layout(root, prefix):
    two_effect_layout(root, prefix, "RetryDuplicateProduct", ((727.5, 480), (300, 480)), (420, 487, 190, 20))


def redo_reason_layout(root, prefix):
    two_effect_layout(root, prefix, "RetryShortCancelReason", ((727.5, 480), (300, 480)), (430, 487, 170, 20))


def switch_copy_layout(root, prefix):
    layout = Layout(root, prefix, right=2190, lane_bottoms=(195, 620))
    layout.show_gateway_markers("valid", "ActiveLinesDecision", "result_merge")
    base_head(layout)
    layout.node("valid", 700, 373, caption=(640, 290, 85, 45))
    layout.edge("Flow_2")
    layout.node("effect0", 1180, 373, 190)
    layout.node("CheckActiveCopyLines", 820, 540, 190)
    layout.node("ActiveLinesDecision", 1060, 540, caption=(1020, 580, 135, 30))
    layout.node("Flow_6_prepare_result", 1180, 540, 190)
    layout.node("effect1", 1420, 373, 205)
    layout.node("result_merge", 1700, 373)
    layout.node("result_activity", 1820, 373, 200)
    layout.node("done", 2100, 373)
    layout.edge("Flow_3", caption=(770, 331, 60, 30))
    layout.edge("Flow_6", ((727.5, 540),), source="bottom", caption=(735, 440, 80, 60))
    layout.edge("ActiveLinesChecked")
    layout.edge("KeepCopyRejected", caption=(1118, 505, 55, 30))
    layout.edge("SwitchToPartialCopy", ((1087.5, 460), (1275, 460)), source="top", target="bottom",
                caption=(1092, 466, 30, 25))
    layout.edge("Flow_4")
    layout.edge("Flow_5", caption=(1627, 300, 70, 60))
    layout.edge("Flow_6_prepared", ((1727.5, 540),), target="bottom")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def switch_approver_layout(root, prefix):
    layout = Layout(root, prefix, right=2180, lane_bottoms=(195, 560))
    layout.show_gateway_markers("valid", "ReverseApproverDecision", "result_merge")
    base_head(layout)
    layout.node("valid", 700, 373, caption=(636, 300, 86, 30))
    layout.edge("Flow_2")
    layout.node("CheckReverseApprover", 820, 373, 180)
    layout.node("ReverseApproverDecision", 1060, 373, caption=(1020, 300, 135, 30))
    layout.node("effect0", 1180, 373, 200)
    layout.node("effect1", 1430, 373, 200)
    layout.node("Flow_6_prepare_result", 830, 480, 180)
    layout.node("result_merge", 1700, 373)
    layout.node("result_activity", 1820, 373, 200)
    layout.node("done", 2090, 373)
    layout.edge("Flow_3", caption=(760, 331, 50, 30))
    layout.edge("ApproverCompared")
    layout.edge("ContinueReversal", caption=(1118, 331, 60, 34))
    layout.edge("Flow_4")
    layout.edge("Flow_5", caption=(1632, 300, 66, 60))
    layout.edge("Flow_6", ((727.5, 480),), source="bottom", caption=(600, 425, 120, 50))
    layout.edge("SwitchToRejectedReversal", ((1087.5, 480),), source="bottom", target="right",
                caption=(1095, 440, 90, 30))
    layout.edge("Flow_6_prepared", ((920, 540), (1727.5, 540)), source="bottom", target="bottom")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def nfc_issue_layout(root, prefix):
    """The v9 NFC layout (two effects, the lock between them)."""
    layout = Layout(root, prefix, right=2815, lane_bottoms=(190, 560, 710))
    layout.show_gateway_markers("valid", "IssueRouteDecision", "result_merge")
    layout.node("start", 90, 116)
    layout.node("input", 205, 116, 180)
    layout.node("check", 430, 360, 205)
    layout.node("valid", 690, 360, caption=(657, 403, 124, 30))
    layout.node("effect0", 800, 360, 175)
    layout.node("LockIssueRoute", 1010, 360, 160)
    layout.node("effect1", 1205, 360, 150)
    layout.node("ReturnOrderDraft", 1390, 360, 160)
    layout.node("RequestOrderIssue", 1585, 635, 160)
    layout.node("LoadIssueRoute", 1780, 360, 160)
    layout.node("IssueRouteDecision", 1990, 360, caption=(1950, 278, 135, 34))
    layout.node("ApplyOrderIssue", 2100, 360, 160)
    layout.node("RejectIssueRequest", 2100, 483, 160)
    layout.node("Flow_6_prepare_result", 990, 250, 176)
    layout.node("result_merge", 2355, 360)
    layout.node("result_activity", 2460, 360, 178)
    layout.node("done", 2710, 360)
    layout.edge("Flow_0")
    layout.edge("Flow_1", ((412, 116), (412, 360)))
    layout.edge("Flow_2")
    layout.edge("Flow_3", caption=(750, 320, 45, 30))
    layout.edge("Flow_4")
    layout.edge("IssueRouteLocked")
    layout.edge("Flow_5")
    layout.edge("Flow_6", ((717.5, 250),), source="top", caption=(735, 210, 245, 34))
    layout.edge("Flow_6_prepared", ((2382.5, 250),), target="top")
    layout.edge("ContinueToIssue", ((1567, 360), (1567, 635)), caption=(1395, 465, 165, 34))
    layout.edge("ReadIssueRoute", ((1762, 635), (1762, 360)))
    layout.edge("IssueRouteLoaded")
    layout.edge("IssueRouteAllowed", caption=(2048, 317, 50, 35))
    layout.edge("IssueRouteDenied", ((2017.5, 483),), source="bottom", caption=(2023, 445, 78, 30))
    layout.edge("ApplyOrderIssueDone")
    layout.edge("RejectIssueRequestDone", ((2382.5, 483),), target="bottom")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def nfc_reverse_layout(root, prefix):
    """The v10 NFC layout (three effects, the lock before the last one)."""
    layout = Layout(root, prefix, right=3045, lane_bottoms=(190, 560, 710))
    layout.show_gateway_markers("valid", "ReverseRouteDecision", "result_merge")
    layout.node("start", 90, 116)
    layout.node("input", 205, 116, 180)
    layout.node("check", 430, 360, 205)
    layout.node("valid", 690, 360, caption=(657, 403, 124, 30))
    layout.node("effect0", 800, 360, 175)
    layout.node("effect1", 1010, 360, 175)
    layout.node("LockReverseRoute", 1220, 360, 160)
    layout.node("effect2", 1415, 360, 170)
    layout.node("ReturnReceiptPosted", 1620, 360, 160)
    layout.node("RequestReceiptReversal", 1815, 635, 160)
    layout.node("LoadReverseRoute", 2010, 360, 160)
    layout.node("ReverseRouteDecision", 2220, 360, caption=(2180, 278, 135, 34))
    layout.node("ApplyReceiptReversal", 2330, 360, 160)
    layout.node("RejectReversalRequest", 2330, 483, 160)
    layout.node("Flow_7_prepare_result", 1000, 250, 176)
    layout.node("result_merge", 2585, 360)
    layout.node("result_activity", 2690, 360, 178)
    layout.node("done", 2940, 360)
    layout.edge("Flow_0")
    layout.edge("Flow_1", ((412, 116), (412, 360)))
    layout.edge("Flow_2")
    layout.edge("Flow_3", caption=(750, 320, 45, 30))
    layout.edge("Flow_4")
    layout.edge("Flow_5")
    layout.edge("ReverseRouteLocked")
    layout.edge("Flow_6")
    layout.edge("Flow_7", ((717.5, 250),), source="top", caption=(735, 210, 245, 34))
    layout.edge("Flow_7_prepared", ((2612.5, 250),), target="top")
    layout.edge("ContinueToReversal", ((1797, 360), (1797, 635)), caption=(1625, 465, 165, 34))
    layout.edge("ReadReverseRoute", ((1992, 635), (1992, 360)))
    layout.edge("ReverseRouteLoaded")
    layout.edge("ReverseRouteAllowed", caption=(2278, 317, 50, 35))
    layout.edge("ReverseRouteDenied", ((2247.5, 483),), source="bottom", caption=(2253, 445, 78, 30))
    layout.edge("ApplyReceiptReversalDone")
    layout.edge("RejectReversalRequestDone", ((2612.5, 483),), target="bottom")
    layout.edge("result_joined")
    layout.edge("result_to_end")


CASES = {
    # name: (diagram under docs/bpm-haqi/roles/, change, layout); change None keeps after.bpmn identical.
    "skip-adj-cancel-repeat-holdout": ("staff/inventory/level-3/role-staff-l3-adj-cancel.bpmn",
                                       skip_adj_cancel, skip_cancel_layout),
    "redo-pr-create-duplicate-product-holdout": ("staff/p2p/level-3/role-staff-l3-pr-create.bpmn",
                                                 redo_pr_create_duplicate, redo_duplicate_layout),
    "redo-gr-cancel-reason-length-holdout": ("staff/p2p/level-3/role-staff-l3-gr-cancel.bpmn",
                                             redo_gr_cancel_reason, redo_reason_layout),
    "switch-pr-copy-active-lines-holdout": ("staff/p2p/level-3/role-staff-l3-pr-copy.bpmn",
                                            switch_pr_copy_active_lines, switch_copy_layout),
    "switch-adj-reverse-approver-holdout": ("supervisor/inventory/level-3/role-supervisor-l3-adj-reverse.bpmn",
                                            switch_adj_reverse_approver, switch_approver_layout),
    "nfc-po-convert-issue-route-holdout": ("staff/p2p/level-3/role-staff-l3-po-convert.bpmn",
                                           nfc_po_convert, nfc_issue_layout),
    "nfc-gr-post-reverse-route-holdout": ("supervisor/p2p/level-3/role-supervisor-l3-gr-post.bpmn",
                                          nfc_gr_post, nfc_reverse_layout),
    "unchanged-master-list-control": ("supervisor/master-data-konfigurasi/level-3/role-supervisor-l3-master-list.bpmn",
                                      None, None),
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
        check_layout(root)
        ET.indent(root)
        ET.ElementTree(root).write(folder / "after.bpmn", encoding="utf-8", xml_declaration=True)
        print(f"{name}: {relative}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", type=Path, required=True)
    build(parser.parse_args().repo)
