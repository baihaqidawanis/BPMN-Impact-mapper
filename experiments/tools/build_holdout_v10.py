"""Held-out cases for the v10 evaluation, built before any v10 code change.

Every case starts from a canonical Simple-ERP Level 3 diagram of a process
that no earlier case used in any role (before.bpmn is a byte copy). Haqi's
decision of 9 December 2026: one seed, new held-outs every round, and for v10
add-task and add-gateway first, in several modules and layers, plus the four
patterns and a control:

- add-task-adj-review-note-holdout: Supervisor inventory adjustment review. A
  new user task: the Supervisor writes a review note, now required for
  approve (panel, store and integration test, the shape of E3).
- add-task-ap-invoice-void-confirm-holdout: Supervisor AP invoice void. A new
  user task: the Supervisor retypes the invoice number before Void is enabled
  (frontend only).
- add-task-master-create-audit-holdout: Super Admin master data create. A new
  automatic task: the audit of a created record carries its kind, code and
  name (store and integration test).
- add-gateway-ap-payment-void-period-holdout: Supervisor AP payment void. A
  new gateway refuses voiding a payment dated in an earlier month.
- add-gateway-master-code-format-holdout: Supervisor master data create. A new
  gateway refuses a code outside the allowed format (domain rule and its unit
  test).
- skip-delivery-reverse-holdout: Supervisor delivery reversal. A reversal
  request for a delivery that is already REVERSED goes from the check gateway
  straight to the result join (invisible skip, rule R1).
- redo-settings-timezone-holdout: Super Admin organization settings update. A
  timezone that is not a known IANA zone loops back to the form without any
  change (invisible redo, rule R2).
- switch-ap-match-rounding-holdout: Supervisor AP invoice match. Lines that
  differ only by rounding of the unit price (at most Rp1) move from the
  MATCH_EXCEPTION branch to the existing POSTED branch (invisible switch,
  rule R3).
- nfc-ap-payment-post-void-route-holdout: Supervisor AP payment post. Posting
  fixes a void route from the amount; the later void request, a separate HTTP
  request, is allowed or refused by the stored route (stored-route NFC).
- unchanged-inv-movements-control: Staff inventory stock movements, after.bpmn
  identical to before.bpmn.

Run from the repository root:

    python -B experiments/tools/build_holdout_v10.py --repo C:/Simple-ERP
"""

import argparse
from pathlib import Path
import xml.etree.ElementTree as ET

from build_holdout_v9 import base_head, condition, documented
from build_poc_pattern_cases import automatic_step, gateway, lane
from build_structural_scenarios import diagram, flow, node, q, refresh, tag
from poc_diagram_layout import Layout

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "experiments" / "simple-erp" / "poc-patterns-v10"
ROLES = "docs/bpm-haqi/roles/"


def actor_lane(process):
    return process.findall(".//" + tag("lane"))[0]


# ---------------------------------------------------------------- add task

def add_task_adj_review_note(process, prefix, system, get):
    write = node(process, "userTask", "WriteReviewNote", "Tulis catatan review adjustment", actor_lane(process))
    ET.SubElement(write, tag("documentation")).text = (
        "Supervisor menulis catatan review di panel stock adjustment sebelum menekan Approve. Approve kini wajib membawa "
        "catatan yang tidak kosong setelah spasi di awal dan akhir dibuang; tanpa catatan, tombol Approve tidak aktif dan "
        "request approve tanpa catatan ditolak sebagai konflik tanpa mengubah status, versi, reviewer, atau audit. "
        "Catatan disimpan sebagai alasan review adjustment dan ikut tercatat di audit INV-ADJ-003. Reject tetap memakai "
        "alasan yang sudah wajib; submit, post, cancel, dan reverse tidak berubah."
    )
    get("Flow_0").set("targetRef", "WriteReviewNote")
    flow(process, "ReviewNoteWritten", "WriteReviewNote", prefix + "input")
    return None


def add_task_invoice_void_confirm(process, prefix, system, get):
    confirm = node(process, "userTask", "ConfirmInvoiceVoid", "Ketik ulang nomor invoice yang di-void",
                   actor_lane(process))
    ET.SubElement(confirm, tag("documentation")).text = (
        "Sebelum void invoice supplier, Supervisor mengetik ulang nomor dokumen invoice (misalnya SINV-001) di workspace "
        "finance sebagai konfirmasi. Tombol Void invoice supplier hanya aktif pada baris yang nomor dokumennya sama persis "
        "dengan nomor yang diketik dan bila alasan void terisi; selain itu request void tidak dikirim. Isi request void, "
        "alasan, dan guard backend tidak berubah. Void payment dan void invoice customer tidak berubah."
    )
    get("Flow_0").set("targetRef", "ConfirmInvoiceVoid")
    flow(process, "InvoiceVoidConfirmed", "ConfirmInvoiceVoid", prefix + "input")
    return None


def add_task_master_create_audit(process, prefix, system, get):
    automatic_step(process, system, "RecordMasterSnapshot", "Siapkan metadata audit data master",
                   "Setelah data master tersimpan, siapkan jenis data master, kode yang sudah dinormalisasi (huruf besar, "
                   "tanpa spasi di awal dan akhir), dan nama sebagai metadata audit CREATE_MASTER_DATA, sehingga audit "
                   "pembuatan menunjukkan data yang dibuat tanpa membaca tabel master. Metadata ditulis dalam transaksi "
                   "yang sama dengan insert; bila insert gagal, tidak ada audit. Status ACTIVE dan trace CAP-MDM-001 "
                   "tidak berubah.")
    get("Flow_4").set("targetRef", "RecordMasterSnapshot")
    flow(process, "MasterSnapshotReady", "RecordMasterSnapshot", prefix + "effect1")
    return None


# ---------------------------------------------------------------- add gateway

def add_gateway_payment_void_period(process, prefix, system, get):
    get("Flow_3").set("targetRef", "VoidPeriodDecision")
    decision = node(process, "exclusiveGateway", "VoidPeriodDecision", "Tanggal payment di bulan berjalan?",
                    system, gatewayDirection="Diverging")
    ET.SubElement(decision, tag("documentation")).text = (
        "Bulan dan tahun payment_date payment dibandingkan dengan tanggal server saat request void."
    )
    inside = flow(process, "VoidInPeriod", "VoidPeriodDecision", prefix + "effect0",
                  "payment_date berada pada bulan dan tahun yang sama dengan tanggal server")
    inside.set("name", "Ya")
    automatic_step(process, system, "RejectClosedPeriodVoid", "Tolak void payment periode lalu",
                   "Jika payment_date berada pada bulan sebelum bulan berjalan, tolak void tanpa mengubah outstanding atau "
                   "status invoice, status PO atau PR, status atau versi payment, maupun audit. Respons berupa konflik "
                   "seperti penolakan void lain.")
    late = flow(process, "VoidOutOfPeriod", "VoidPeriodDecision", "RejectClosedPeriodVoid",
                "payment_date berada pada bulan sebelum bulan berjalan")
    late.set("name", "Tidak")
    flow(process, "ClosedPeriodVoidRejected", "RejectClosedPeriodVoid", prefix + "result_merge")
    return None


def add_gateway_master_code_format(process, prefix, system, get):
    get("Flow_3").set("targetRef", "CodeFormatDecision")
    decision = node(process, "exclusiveGateway", "CodeFormatDecision", "Format kode valid?", system,
                    gatewayDirection="Diverging")
    ET.SubElement(decision, tag("documentation")).text = (
        "Format diperiksa pada kode yang sudah dinormalisasi (huruf besar, tanpa spasi di awal dan akhir), untuk semua "
        "jenis data master."
    )
    valid = flow(process, "CodeFormatValid", "CodeFormatDecision", prefix + "effect0",
                 "kode 1 sampai 20 karakter, hanya huruf A sampai Z, angka 0 sampai 9, dan tanda hubung, serta tidak "
                 "diawali atau diakhiri tanda hubung")
    valid.set("name", "Ya")
    automatic_step(process, system, "RejectInvalidCode", "Tolak kode data master tidak valid",
                   "Jika kode tidak memenuhi format, tolak request tanpa menyimpan data master maupun audit. Respons "
                   "berupa pesan validasi seperti kode atau nama kosong.")
    invalid = flow(process, "CodeFormatInvalid", "CodeFormatDecision", "RejectInvalidCode",
                   "kode memuat karakter lain, lebih dari 20 karakter, atau diawali atau diakhiri tanda hubung")
    invalid.set("name", "Tidak")
    flow(process, "InvalidCodeRejected", "RejectInvalidCode", prefix + "result_merge")
    return None


# ---------------------------------------------------------------- patterns

def skip_delivery_reverse(process, prefix, system, get):
    proceed = get("Flow_3")
    proceed.set("name", "Ya, delivery masih POSTED")
    condition(proceed, "delivery POSTED, tidak ada invoice penjualan non-VOID, dan alasan ada")
    skip = flow(process, "SkipReversedDelivery", prefix + "valid", prefix + "result_merge",
                "delivery sudah REVERSED dan alasan ada")
    skip.set("name", "Ya, delivery sudah REVERSED")
    documented(skip, "Jika delivery yang diminta direverse sudah berstatus REVERSED, misalnya request ulang setelah respons "
                     "pertama hilang, request selesai sebagai sukses dengan data delivery saat ini tanpa mengubah saldo "
                     "stok, stock movement, delivered quantity, status atau versi delivery dan sales order, maupun audit "
                     "REVERSE_DELIVERY. Delivery dengan status lain di luar POSTED dan REVERSED tetap ditolak.")
    return None


def redo_settings_timezone(process, prefix, system, get):
    proceed = get("Flow_3")
    proceed.set("name", "Ya, timezone dikenal")
    condition(proceed, "currency 3 karakter, warehouse terisi, dan timezone adalah nama zona IANA yang dikenal")
    condition(get("Flow_6"), "currency tidak 3 karakter, atau timezone atau warehouse kosong")
    loop = flow(process, "RetryUnknownTimezone", prefix + "valid", prefix + "input",
                "timezone terisi tetapi bukan nama zona IANA yang dikenal")
    loop.set("name", "Timezone tidak dikenal")
    documented(loop, "Jika timezone terisi tetapi bukan nama zona IANA yang dikenal (misalnya salah ketik Asia/Jakrta), "
                     "respons validasi dikirim tanpa mengubah organization_settings maupun audit UPDATE_SETTINGS. Super "
                     "Admin memperbaiki timezone di form pengaturan lalu menyimpan lagi pada request baru.")
    return loop


def switch_ap_match_rounding(process, prefix, system, get):
    get("Flow_6").set("targetRef", "CheckRoundingDifference")
    automatic_step(process, system, "CheckRoundingDifference", "Periksa selisih pembulatan harga",
                   "Pada hasil mismatch, bandingkan lagi baris invoice dengan baris PO yang sama: jumlah baris dan "
                   "quantity tiap baris harus sama persis, dan selisih harga satuan tiap baris paling besar Rp1.")
    gateway(process, system, "RoundingDecision", "Selisih hanya pembulatan?")
    flow(process, "RoundingChecked", "CheckRoundingDifference", "RoundingDecision")
    keep = flow(process, "KeepMismatch", "RoundingDecision", prefix + "negative",
                "ada selisih jumlah baris atau quantity, atau selisih harga satuan lebih dari Rp1")
    keep.set("name", "Tidak")
    switch = flow(process, "SwitchToMatched", "RoundingDecision", prefix + "positive",
                  "quantity sama dan selisih harga satuan tiap baris paling besar Rp1")
    switch.set("name", "Ya")
    documented(switch, "Invoice yang hanya berbeda karena pembulatan harga satuan (paling besar Rp1 per baris) pindah dari "
                       "cabang MATCH_EXCEPTION ke cabang yang sudah ada: invoice POSTED tanpa mismatch_reason, dengan "
                       "versi dan audit PUR-INV-002 seperti match yang cocok. Total dan outstanding tetap dari baris "
                       "invoice. Selisih quantity atau harga di atas Rp1 tetap MATCH_EXCEPTION.")
    return None


NFC_LOCK = (
    "Saat payment diposting, tetapkan jalur void dari jumlah payment: jumlah di bawah ambang void mendapat jalur STANDARD; "
    "jumlah yang mencapai ambang mendapat SENIOR. Simpan jalur untuk ID payment yang sama dalam transaksi posting. "
    "Perubahan ambang berikutnya hanya berlaku pada payment yang diposting sesudahnya."
)
NFC_LOAD = (
    "Pada request void, baca jalur payment yang sama sebelum mutasi. Jalur STANDARD boleh di-void Supervisor atau Super "
    "Admin; SENIOR hanya oleh Super Admin. Ambang yang berubah tidak mengubah jalur yang sudah tersimpan. Pertahankan "
    "pemeriksaan status POSTED, alasan, dan pengembalian outstanding saat void."
)
NFC_DENIED = ("Jika jalur kosong, tidak valid, atau role peminta tidak cocok dengan jalur, tolak request void tanpa "
              "mengubah outstanding atau status invoice, status PO atau PR, status atau versi payment, maupun audit.")


def nfc_ap_payment_post(process, prefix, system, get):
    requester = lane(process, "PaymentVoidRequester", "Peminta void payment")
    automatic_step(process, system, "LockVoidRoute", "Tetapkan jalur void payment", NFC_LOCK)
    node(process, "sendTask", "ReturnPaymentReceipt", "Konfirmasi payment POSTED", system)
    request = node(process, "userTask", "RequestPaymentVoid", "Kirim request void payment", requester)
    ET.SubElement(request, tag("documentation")).text = (
        "Ini request void untuk payment yang sama setelah diposting, dan dapat datang setelah transaksi posting selesai."
    )
    automatic_step(process, system, "LoadVoidRoute", "Cek hak dari jalur void payment", NFC_LOAD)
    gateway(process, system, "VoidRouteDecision", "Void diizinkan?", default="VoidRouteDenied")
    node(process, "serviceTask", "ApplyPaymentVoid", "Proses void payment", system)
    automatic_step(process, system, "RejectVoidRequest", "Tolak request void", NFC_DENIED)
    for outcome in ("ApplyPaymentVoid", "RejectVoidRequest"):
        flow(process, outcome + "Done", outcome, prefix + "result_merge")
    get("Flow_5").set("targetRef", "LockVoidRoute")
    get("Flow_6").set("targetRef", "ReturnPaymentReceipt")
    get("Flow_6").attrib.pop("name", None)
    flow(process, "VoidRouteLocked", "LockVoidRoute", prefix + "effect2")
    later = flow(process, "ContinueToVoid", "ReturnPaymentReceipt", "RequestPaymentVoid")
    later.set("name", "Void berikutnya")
    flow(process, "ReadVoidRoute", "RequestPaymentVoid", "LoadVoidRoute")
    flow(process, "VoidRouteLoaded", "LoadVoidRoute", "VoidRouteDecision")
    allowed = flow(process, "VoidRouteAllowed", "VoidRouteDecision", "ApplyPaymentVoid",
                   "(jalur tersimpan = STANDARD dan role Supervisor atau Super Admin) atau "
                   "(jalur tersimpan = SENIOR dan role Super Admin); syarat void lain lolos")
    allowed.set("name", "Ya")
    denied = flow(process, "VoidRouteDenied", "VoidRouteDecision", "RejectVoidRequest")
    denied.set("name", "Tidak")
    return None


# ---------------------------------------------------------------- layouts

def review_note_layout(root, prefix):
    layout = Layout(root, prefix, right=2050, lane_bottoms=(195, 600))
    layout.show_gateway_markers("valid", "result_merge")
    layout.node("start", 90, 120)
    layout.node("WriteReviewNote", 190, 120, 180)
    layout.node("input", 410, 120, 200)
    layout.node("check", 660, 373, 185)
    layout.node("valid", 900, 373, caption=(850, 280, 75, 45))
    layout.node("positive", 1030, 373, 190)
    layout.node("negative", 1030, 500, 190)
    layout.node("Flow_4_prepare_result", 1030, 253, 190)
    layout.node("effect1", 1290, 373, 205)
    layout.node("result_merge", 1580, 373)
    layout.node("result_activity", 1700, 373, 200)
    layout.node("done", 1970, 373)
    layout.edge("Flow_0")
    layout.edge("ReviewNoteWritten")
    layout.edge("Flow_1", ((635, 120), (635, 373)))
    layout.edge("Flow_2")
    layout.edge("Flow_5", caption=(960, 331, 60, 30))
    layout.edge("Flow_6", ((927.5, 500),), source="bottom", caption=(935, 440, 60, 30))
    layout.edge("Flow_4", ((927.5, 253),), source="top", caption=(937, 262, 90, 44))
    layout.edge("Flow_7")
    layout.edge("Flow_8", ((1392.5, 500),), target="bottom")
    layout.edge("Flow_3", caption=(1497, 331, 80, 34))
    layout.edge("Flow_4_prepared", ((1607.5, 253),), target="top")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def invoice_void_confirm_layout(root, prefix):
    layout = Layout(root, prefix, right=2050, lane_bottoms=(195, 560))
    layout.show_gateway_markers("valid", "result_merge")
    layout.node("start", 90, 120)
    layout.node("ConfirmInvoiceVoid", 190, 120, 180)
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
    layout.edge("InvoiceVoidConfirmed")
    layout.edge("Flow_1", ((635, 120), (635, 373)))
    layout.edge("Flow_2")
    layout.edge("Flow_3", caption=(960, 331, 60, 30))
    layout.edge("Flow_4")
    layout.edge("Flow_5", caption=(1478, 331, 78, 34))
    layout.edge("Flow_6", ((927.5, 253),), source="top", caption=(937, 262, 90, 44))
    layout.edge("Flow_6_prepared", ((1587.5, 253),), target="top")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def master_audit_layout(root, prefix):
    layout = Layout(root, prefix, right=2110, lane_bottoms=(195, 560))
    layout.show_gateway_markers("valid", "result_merge")
    base_head(layout)
    layout.node("valid", 700, 373, caption=(636, 405, 86, 30))
    layout.edge("Flow_2")
    layout.node("effect0", 840, 373, 190)
    layout.node("RecordMasterSnapshot", 1080, 373, 190)
    layout.node("effect1", 1320, 373, 205)
    layout.node("Flow_6_prepare_result", 840, 253, 190)
    layout.node("result_merge", 1610, 373)
    layout.node("result_activity", 1740, 373, 200)
    layout.node("done", 2020, 373)
    layout.edge("Flow_3", caption=(758, 331, 60, 30))
    layout.edge("Flow_4")
    layout.edge("MasterSnapshotReady")
    layout.edge("Flow_5", caption=(1527, 331, 80, 34))
    layout.edge("Flow_6", ((727.5, 253),), source="top", caption=(737, 262, 100, 44))
    layout.edge("Flow_6_prepared", ((1637.5, 253),), target="top")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def payment_void_period_layout(root, prefix):
    layout = Layout(root, prefix, right=2150, lane_bottoms=(195, 560))
    layout.show_gateway_markers("valid", "VoidPeriodDecision", "result_merge")
    base_head(layout)
    layout.node("valid", 700, 373, caption=(636, 405, 86, 30))
    layout.edge("Flow_2")
    layout.node("VoidPeriodDecision", 820, 373, caption=(770, 300, 160, 30))
    layout.node("effect0", 940, 373, 200)
    layout.node("effect1", 1190, 373, 190)
    layout.node("effect2", 1430, 373, 180)
    layout.node("RejectClosedPeriodVoid", 940, 480, 200)
    layout.node("Flow_7_prepare_result", 940, 253, 200)
    layout.node("result_merge", 1670, 373)
    layout.node("result_activity", 1790, 373, 200)
    layout.node("done", 2060, 373)
    layout.edge("Flow_3", caption=(760, 331, 50, 30))
    layout.edge("VoidInPeriod", caption=(880, 331, 55, 30))
    layout.edge("VoidOutOfPeriod", ((847.5, 480),), source="bottom", caption=(855, 440, 80, 30))
    layout.edge("ClosedPeriodVoidRejected", ((1697.5, 480),), target="bottom")
    layout.edge("Flow_4")
    layout.edge("Flow_5")
    layout.edge("Flow_6", caption=(1612, 300, 56, 60))
    layout.edge("Flow_7", ((727.5, 253),), source="top", caption=(737, 262, 100, 44))
    layout.edge("Flow_7_prepared", ((1697.5, 253),), target="top")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def code_format_layout(root, prefix):
    layout = Layout(root, prefix, right=1940, lane_bottoms=(195, 560))
    layout.show_gateway_markers("valid", "CodeFormatDecision", "result_merge")
    base_head(layout)
    layout.node("valid", 700, 373, caption=(636, 405, 86, 30))
    layout.edge("Flow_2")
    layout.node("CodeFormatDecision", 820, 373, caption=(790, 300, 110, 30))
    layout.node("effect0", 940, 373, 200)
    layout.node("effect1", 1190, 373, 205)
    layout.node("RejectInvalidCode", 940, 480, 200)
    layout.node("Flow_6_prepare_result", 940, 253, 200)
    layout.node("result_merge", 1460, 373)
    layout.node("result_activity", 1580, 373, 200)
    layout.node("done", 1850, 373)
    layout.edge("Flow_3", caption=(760, 331, 50, 30))
    layout.edge("CodeFormatValid", caption=(880, 331, 55, 30))
    layout.edge("CodeFormatInvalid", ((847.5, 480),), source="bottom", caption=(855, 440, 80, 30))
    layout.edge("InvalidCodeRejected", ((1487.5, 480),), target="bottom")
    layout.edge("Flow_4")
    layout.edge("Flow_5", caption=(1397, 300, 60, 60))
    layout.edge("Flow_6", ((727.5, 253),), source="top", caption=(737, 262, 100, 44))
    layout.edge("Flow_6_prepared", ((1487.5, 253),), target="top")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def skip_delivery_layout(root, prefix):
    layout = Layout(root, prefix, right=2060, lane_bottoms=(195, 560))
    layout.show_gateway_markers("valid", "result_merge")
    base_head(layout)
    layout.node("valid", 700, 373, caption=(636, 405, 86, 30))
    layout.edge("Flow_2")
    layout.node("effect0", 840, 373, 190)
    layout.node("effect1", 1080, 373, 200)
    layout.node("effect2", 1330, 373, 170)
    layout.node("Flow_7_prepare_result", 840, 253, 190)
    layout.node("result_merge", 1580, 373)
    layout.node("result_activity", 1700, 373, 200)
    layout.node("done", 1970, 373)
    layout.edge("Flow_3", caption=(758, 318, 80, 45))
    layout.edge("Flow_4")
    layout.edge("Flow_5")
    layout.edge("Flow_6", caption=(1502, 300, 76, 60))
    layout.edge("Flow_7", ((727.5, 253),), source="top", caption=(737, 262, 100, 44))
    layout.edge("Flow_7_prepared", ((1607.5, 253),), target="top")
    layout.edge("SkipReversedDelivery", ((727.5, 480), (1607.5, 480)), source="bottom", target="bottom",
                caption=(1040, 487, 190, 20))
    layout.edge("result_joined")
    layout.edge("result_to_end")


def redo_timezone_layout(root, prefix):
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
    layout.edge("RetryUnknownTimezone", ((727.5, 480), (300, 480)), source="bottom", target="bottom",
                caption=(430, 487, 190, 20))
    layout.edge("result_joined")
    layout.edge("result_to_end")


def switch_rounding_layout(root, prefix):
    layout = Layout(root, prefix, right=2190, lane_bottoms=(195, 620))
    layout.show_gateway_markers("valid", "RoundingDecision", "result_merge")
    base_head(layout)
    layout.node("valid", 700, 373, caption=(640, 290, 85, 45))
    layout.edge("Flow_2")
    layout.node("Flow_4_prepare_result", 820, 253, 190)
    layout.node("positive", 1180, 373, 190)
    layout.node("CheckRoundingDifference", 820, 540, 190)
    layout.node("RoundingDecision", 1060, 540, caption=(1020, 580, 135, 30))
    layout.node("negative", 1180, 540, 190)
    layout.node("effect1", 1420, 373, 205)
    layout.node("result_merge", 1700, 373)
    layout.node("result_activity", 1820, 373, 200)
    layout.node("done", 2100, 373)
    layout.edge("Flow_5", caption=(770, 331, 60, 30))
    layout.edge("Flow_6", ((727.5, 540),), source="bottom", caption=(735, 470, 70, 30))
    layout.edge("Flow_4", ((727.5, 253),), source="top", caption=(737, 262, 75, 44))
    layout.edge("RoundingChecked")
    layout.edge("KeepMismatch", caption=(1118, 505, 55, 30))
    layout.edge("SwitchToMatched", ((1087.5, 460), (1275, 460)), source="top", target="bottom",
                caption=(1092, 466, 30, 25))
    layout.edge("Flow_7")
    layout.edge("Flow_8", ((1522.5, 540),), target="bottom")
    layout.edge("Flow_3", caption=(1627, 331, 70, 34))
    layout.edge("Flow_4_prepared", ((1727.5, 253),), target="top")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def nfc_void_layout(root, prefix):
    layout = Layout(root, prefix, right=3045, lane_bottoms=(190, 560, 710))
    layout.show_gateway_markers("valid", "VoidRouteDecision", "result_merge")
    layout.node("start", 90, 116)
    layout.node("input", 205, 116, 180)
    layout.node("check", 430, 360, 205)
    layout.node("valid", 690, 360, caption=(657, 403, 124, 30))
    layout.node("effect0", 800, 360, 175)
    layout.node("effect1", 1010, 360, 175)
    layout.node("LockVoidRoute", 1220, 360, 160)
    layout.node("effect2", 1415, 360, 170)
    layout.node("ReturnPaymentReceipt", 1620, 360, 160)
    layout.node("RequestPaymentVoid", 1815, 635, 160)
    layout.node("LoadVoidRoute", 2010, 360, 160)
    layout.node("VoidRouteDecision", 2220, 360, caption=(2180, 278, 135, 34))
    layout.node("ApplyPaymentVoid", 2330, 360, 160)
    layout.node("RejectVoidRequest", 2330, 483, 160)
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
    layout.edge("VoidRouteLocked")
    layout.edge("Flow_6")
    layout.edge("Flow_7", ((717.5, 250),), source="top", caption=(735, 210, 245, 34))
    layout.edge("Flow_7_prepared", ((2612.5, 250),), target="top")
    layout.edge("ContinueToVoid", ((1797, 360), (1797, 635)), caption=(1625, 465, 165, 34))
    layout.edge("ReadVoidRoute", ((1992, 635), (1992, 360)))
    layout.edge("VoidRouteLoaded")
    layout.edge("VoidRouteAllowed", caption=(2278, 317, 50, 35))
    layout.edge("VoidRouteDenied", ((2247.5, 483),), source="bottom", caption=(2253, 445, 78, 30))
    layout.edge("ApplyPaymentVoidDone")
    layout.edge("RejectVoidRequestDone", ((2612.5, 483),), target="bottom")
    layout.edge("result_joined")
    layout.edge("result_to_end")


def check_layout(root):
    """Every edge has waypoints and no segment runs through a node that is not
    its own end; no two nodes overlap."""
    lanes = {e.get("id") for e in root.iter(tag("lane"))} | {e.get("id") for e in root.iter(tag("participant"))}
    flows = {f.get("id"): f for f in root.iter(tag("sequenceFlow"))}
    boxes = {}
    for shape in root.iter(q("bpmndi", "BPMNShape")):
        if shape.get("bpmnElement") not in lanes:
            b = shape.find(q("dc", "Bounds"))
            boxes[shape.get("bpmnElement")] = tuple(float(b.get(k)) for k in ("x", "y", "width", "height"))
    problems = []
    for edge in root.iter(q("bpmndi", "BPMNEdge")):
        f = flows[edge.get("bpmnElement")]
        points = [(float(w.get("x")), float(w.get("y"))) for w in edge.findall(q("di", "waypoint"))]
        if len(points) < 2:
            problems.append(f"{f.get('id')}: no waypoints")
        for (ax, ay), (bx, by) in zip(points, points[1:]):
            for nid, (x, y, w, h) in boxes.items():
                if nid in (f.get("sourceRef"), f.get("targetRef")):
                    continue
                if (ax == bx and x < ax < x + w and min(ay, by) < y + h and max(ay, by) > y) or \
                        (ay == by and y < ay < y + h and min(ax, bx) < x + w and max(ax, bx) > x):
                    problems.append(f"{f.get('id')} crosses {nid}")
    ids = sorted(boxes)
    for i, a in enumerate(ids):
        for b in ids[i + 1:]:
            x1, y1, w1, h1 = boxes[a]
            x2, y2, w2, h2 = boxes[b]
            if x1 < x2 + w2 and x2 < x1 + w1 and y1 < y2 + h2 and y2 < y1 + h1:
                problems.append(f"{a} overlaps {b}")
    if problems:
        raise ValueError("; ".join(problems))


CASES = {
    # name: (diagram under docs/bpm-haqi/roles/, change, layout); change None keeps after.bpmn identical.
    "add-task-adj-review-note-holdout": ("supervisor/inventory/level-3/role-supervisor-l3-adj-review.bpmn",
                                         add_task_adj_review_note, review_note_layout),
    "add-task-ap-invoice-void-confirm-holdout": ("supervisor/p2p/level-3/role-supervisor-l3-ap-invoice-void.bpmn",
                                                 add_task_invoice_void_confirm, invoice_void_confirm_layout),
    "add-task-master-create-audit-holdout": (
        "super-admin/master-data-konfigurasi/level-3/role-super-admin-l3-master-create.bpmn",
        add_task_master_create_audit, master_audit_layout),
    "add-gateway-ap-payment-void-period-holdout": ("supervisor/p2p/level-3/role-supervisor-l3-ap-payment-void.bpmn",
                                                   add_gateway_payment_void_period, payment_void_period_layout),
    "add-gateway-master-code-format-holdout": (
        "supervisor/master-data-konfigurasi/level-3/role-supervisor-l3-master-create.bpmn",
        add_gateway_master_code_format, code_format_layout),
    "skip-delivery-reverse-holdout": ("supervisor/inventory/level-3/role-supervisor-l3-delivery-reverse.bpmn",
                                      skip_delivery_reverse, skip_delivery_layout),
    "redo-settings-timezone-holdout": (
        "super-admin/master-data-konfigurasi/level-3/role-super-admin-l3-settings-update.bpmn",
        redo_settings_timezone, redo_timezone_layout),
    "switch-ap-match-rounding-holdout": ("supervisor/p2p/level-3/role-supervisor-l3-ap-match.bpmn",
                                         switch_ap_match_rounding, switch_rounding_layout),
    "nfc-ap-payment-post-void-route-holdout": ("supervisor/p2p/level-3/role-supervisor-l3-ap-payment-post.bpmn",
                                               nfc_ap_payment_post, nfc_void_layout),
    "unchanged-inv-movements-control": ("staff/inventory/level-3/role-staff-l3-inv-movements.bpmn", None, None),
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
