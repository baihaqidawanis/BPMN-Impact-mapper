"""Held-out cases for the v8 evaluation, built before the v8 freeze.

Both cases start from canonical Simple-ERP diagrams that no earlier case used
(before.bpmn is a byte copy). They cover the two patterns the v6 held-out
pair does not, Skip and the non-free choice (NFC), so every pattern has a
held-out case outside the development cases:

- skip-master-status-holdout: Supervisor master data Level 3 status change.
  A request whose status equals the stored status, with a matching version,
  goes from the check gateway straight to the result join: a success without
  update, new version or audit (invisible skip, rule R1).
- nfc-ap-invoice-holdout: Staff P2P Level 3 supplier invoice registration.
  Registration fixes a match route from the PO value and the authorisation
  threshold of that moment; the later match request, a separate HTTP request,
  is allowed or refused by the stored route (stored-route NFC).

Run from the repository root:

    python -B experiments/tools/build_holdout_v8.py --repo C:/Simple-ERP
"""

import argparse
from pathlib import Path
import xml.etree.ElementTree as ET

from build_poc_pattern_cases import automatic_step, gateway, lane
from build_structural_scenarios import diagram, flow, node, tag
from poc_diagram_layout import Layout

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "experiments" / "simple-erp" / "poc-patterns-v8"
ROLES = "docs/bpm-haqi/roles/"


def documented(element, text):
    """Documentation goes first among a BPMN element's children."""
    doc = ET.Element(tag("documentation"))
    doc.text = text
    element.insert(0, doc)
    return element


def skip_master_status(process, prefix, system, get):
    change = get("Flow_3")
    change.set("name", "Ya, status berubah")
    change.find(tag("conditionExpression")).text = "kind valid, versi cocok, dan status diminta berbeda dari status tersimpan"
    skip = flow(process, "SkipSameStatus", prefix + "valid", prefix + "result_merge",
                "kind valid, versi cocok, dan status diminta sama dengan status tersimpan")
    skip.set("name", "Ya, status sudah sama")
    documented(skip, "Jika kind valid, versi cocok, dan status aktif yang diminta sama dengan status tersimpan, request "
                     "selesai sebagai sukses tanpa update active, kenaikan versi, atau audit SET_MASTER_DATA_STATUS. "
                     "Respons sukses sama dengan perubahan status biasa. Versi usang tetap ditolak sebagai konflik "
                     "walaupun statusnya sama.")


NFC_REGISTER = (
    "Saat registrasi, hitung nilai PO yang dirujuk dari quantity × unit_price semua baris PO. Nilai ini yang akan "
    "diposting, karena match hanya memposting invoice yang barisnya sama persis dengan baris PO. Nilai di bawah ambang "
    "otorisasi match mendapat jalur STANDARD; nilai yang mencapai ambang mendapat HIGH_VALUE. Simpan jalur untuk ID "
    "invoice yang sama bersama status MATCH_PENDING dalam satu transaksi. Perubahan ambang berikutnya hanya berlaku "
    "pada registrasi baru."
)
NFC_MATCH = (
    "Pada request match, baca jalur invoice yang sama sebelum mutasi. Jalur STANDARD boleh di-match Supervisor atau "
    "Super Admin; HIGH_VALUE hanya oleh Super Admin. Ambang yang berubah dan resolve-match tidak mengubah jalur yang "
    "sudah tersimpan. Pertahankan pemeriksaan status MATCH_PENDING, self-review pembuat invoice, dan kecocokan baris "
    "dengan PO."
)
NFC_DENIED = ("Jika jalur kosong, tidak valid, atau role pemeriksa tidak cocok dengan jalur, tolak request match tanpa "
              "mengubah status, versi, atau audit invoice.")


def nfc_ap_invoice(process, prefix, system, get):
    checker = lane(process, "InvoiceChecker", "Pemeriksa invoice")
    automatic_step(process, system, "LockMatchRoute", "Tetapkan jalur match invoice", NFC_REGISTER)
    node(process, "sendTask", "ReturnInvoiceReceipt", "Konfirmasi registrasi invoice", system)
    request = node(process, "userTask", "RequestInvoiceMatch", "Kirim request match invoice", checker)
    ET.SubElement(request, tag("documentation")).text = (
        "Ini request match invoice yang sudah ada dan dapat datang setelah transaksi registrasi selesai."
    )
    automatic_step(process, system, "LoadMatchRoute", "Cek hak dari jalur invoice", NFC_MATCH)
    gateway(process, system, "MatchRouteDecision", "Match diizinkan?", default="MatchRouteDenied")
    node(process, "serviceTask", "ApplyInvoiceMatch", "Proses match invoice", system)
    automatic_step(process, system, "RejectInvoiceMatch", "Tolak request match", NFC_DENIED)
    for outcome in ("ApplyInvoiceMatch", "RejectInvoiceMatch"):
        flow(process, outcome + "Done", outcome, prefix + "result_merge")
    get("Flow_3").set("targetRef", "LockMatchRoute")
    get("Flow_5").set("targetRef", "ReturnInvoiceReceipt")
    get("Flow_5").attrib.pop("name", None)
    flow(process, "MatchRouteLocked", "LockMatchRoute", prefix + "effect0")
    later = flow(process, "ContinueToMatch", "ReturnInvoiceReceipt", "RequestInvoiceMatch")
    later.set("name", "Request match berikutnya")
    flow(process, "ReadMatchRoute", "RequestInvoiceMatch", "LoadMatchRoute")
    flow(process, "MatchRouteLoaded", "LoadMatchRoute", "MatchRouteDecision")
    allowed = flow(process, "MatchRouteAllowed", "MatchRouteDecision", "ApplyInvoiceMatch",
                   "(jalur tersimpan = STANDARD dan role Supervisor atau Super Admin) atau "
                   "(jalur tersimpan = HIGH_VALUE dan role Super Admin); syarat match lain lolos")
    allowed.set("name", "Ya")
    denied = flow(process, "MatchRouteDenied", "MatchRouteDecision", "RejectInvoiceMatch")
    denied.set("name", "Tidak")


def skip_layout(root, prefix):
    """The canonical arrangement: failure branch above, the skip below."""
    layout = Layout(root, prefix, right=1900, lane_bottoms=(195, 560))
    layout.show_gateway_markers("valid", "result_merge")
    layout.node("start", 90, 120)
    layout.node("input", 205, 120, 190)
    layout.node("check", 440, 373, 185)
    layout.node("valid", 700, 373, caption=(636, 405, 86, 30))
    layout.node("effect0", 840, 373, 190)
    layout.node("effect1", 1090, 373, 205)
    layout.node("Flow_6_prepare_result", 840, 253, 190)
    layout.node("result_merge", 1400, 373)
    layout.node("result_activity", 1530, 373, 200)
    layout.node("done", 1810, 373)

    layout.edge("Flow_0")
    layout.edge("Flow_1", ((415, 120), (415, 373)))
    layout.edge("Flow_2")
    layout.edge("Flow_3", caption=(760, 331, 76, 34))
    layout.edge("Flow_4")
    layout.edge("Flow_5", caption=(1300, 331, 96, 34))
    layout.edge("Flow_6", ((727.5, 253),), source="top", caption=(737, 262, 100, 44))
    layout.edge("Flow_6_prepared", ((1427.5, 253),), target="top")
    layout.edge("SkipSameStatus", ((727.5, 480), (1427.5, 480)), source="bottom", target="bottom",
                caption=(1000, 487, 160, 20))
    layout.edge("result_joined")
    layout.edge("result_to_end")


def nfc_layout(root, prefix):
    """The E3 NFC arrangement: the later match request in its own lane."""
    layout = Layout(root, prefix, right=2815, lane_bottoms=(190, 560, 710))
    layout.show_gateway_markers("valid", "MatchRouteDecision", "result_merge")
    layout.node("start", 90, 116)
    layout.node("input", 205, 116, 180)
    layout.node("check", 430, 360, 205)
    layout.node("valid", 690, 360, caption=(657, 403, 124, 30))
    layout.node("LockMatchRoute", 800, 360, 155)
    layout.node("effect0", 990, 360, 175)
    layout.node("effect1", 1200, 360, 150)
    layout.node("ReturnInvoiceReceipt", 1385, 360, 160)
    layout.node("RequestInvoiceMatch", 1580, 635, 160)
    layout.node("LoadMatchRoute", 1775, 360, 160)
    layout.node("MatchRouteDecision", 1985, 360, caption=(1945, 278, 135, 34))
    layout.node("ApplyInvoiceMatch", 2100, 360, 160)
    layout.node("RejectInvoiceMatch", 2100, 483, 160)
    layout.node("Flow_6_prepare_result", 990, 250, 176)
    layout.node("result_merge", 2355, 360)
    layout.node("result_activity", 2460, 360, 178)
    layout.node("done", 2710, 360)

    layout.edge("Flow_0")
    layout.edge("Flow_1", ((412, 116), (412, 360)))
    layout.edge("Flow_2")
    layout.edge("Flow_3", caption=(750, 320, 45, 30))
    layout.edge("MatchRouteLocked")
    layout.edge("Flow_4")
    layout.edge("Flow_5")
    layout.edge("Flow_6", ((717.5, 250),), source="top", caption=(735, 210, 245, 34))
    layout.edge("Flow_6_prepared", ((2382.5, 250),), target="top")
    layout.edge("ContinueToMatch", ((1562, 360), (1562, 635)), caption=(1370, 465, 185, 34))
    layout.edge("ReadMatchRoute", ((1757, 635), (1757, 360)))
    layout.edge("MatchRouteLoaded")
    layout.edge("MatchRouteAllowed", caption=(2045, 317, 50, 35))
    layout.edge("MatchRouteDenied", ((2012.5, 483),), source="bottom", caption=(2018, 445, 78, 30))
    layout.edge("ApplyInvoiceMatchDone")
    layout.edge("RejectInvoiceMatchDone", ((2382.5, 483),), target="bottom")
    layout.edge("result_joined")
    layout.edge("result_to_end")


CASES = {
    "skip-master-status-holdout": ("supervisor/master-data-konfigurasi/level-3/role-supervisor-l3-master-status.bpmn",
                                   skip_master_status, skip_layout),
    "nfc-ap-invoice-holdout": ("staff/p2p/level-3/role-staff-l3-ap-invoice.bpmn", nfc_ap_invoice, nfc_layout),
}


def build(repo):
    for name, (relative, change, layout) in CASES.items():
        data = (repo / ROLES / relative).read_bytes()
        root = ET.fromstring(data)
        process = root.find(tag("process"))
        system = process.findall(".//" + tag("lane"))[1]
        prefix = Path(relative).stem.replace("-", "_") + "_"
        elements = {element.get("id"): element for element in process}
        change(process, prefix, system, lambda suffix: elements[prefix + suffix])
        diagram(root)
        layout(root, prefix)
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
