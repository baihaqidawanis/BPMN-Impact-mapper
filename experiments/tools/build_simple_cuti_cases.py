"""Cross-repository held-out cases on Simple-Cuti (C:/simple-cuti/Simple-Cuti).

Every before.bpmn is a byte copy of a Simple-Cuti diagram under docs/bpmn.
after.bpmn is the same bytes with the edits listed per case, each applied
exactly once: process elements in the repository's own style (business
language, rules in notes or flow documentation, no status codes or trace
IDs) and diagram shapes and orthogonal edges for every element.

| Case | Simple-Cuti file | Change |
|---|---|---|
| skip-approve-repeat | level-3/l3-setujui-permintaan-cuti.bpmn | flow from `Boleh disetujui?` straight to the join (R1) |
| redo-overlap | level-3/l3-ajukan-permintaan-cuti.bpmn | overlap check whose `Ya` flow returns to the form (R2) |
| switch-late-start | level-2/l2-permintaan-cuti.bpmn | start-date check inside the approve branch that enters the reject branch (R3) |
| add-task-workdays | level-3/l3-ajukan-permintaan-cuti.bpmn | new task counting working days (generic) |
| unchanged-control | level-3/l3-ajukan-permintaan-cuti.bpmn | none |

The cases and references were written from the Simple-Cuti source before any
Mapper run on this repository; the Mapper code was not changed for them.
snapshot.json records the SHA-256 of every file the Mapper reads, so a run
can prove it saw the same tree (the repository has no commit yet).

Run from the repository root:

    python -B experiments/tools/build_simple_cuti_cases.py
"""
import hashlib
import json
import re
import xml.etree.ElementTree as ET
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CUTI = Path("C:/simple-cuti/Simple-Cuti")
OUT = ROOT / "experiments" / "simple-cuti"
L2 = "docs/bpmn/pengajuan-cuti/level-2/l2-permintaan-cuti.bpmn"
AJUKAN = "docs/bpmn/pengajuan-cuti/level-3/l3-ajukan-permintaan-cuti.bpmn"
SETUJUI = "docs/bpmn/pengajuan-cuti/level-3/l3-setujui-permintaan-cuti.bpmn"

# Directories and files the Mapper inventory skips (internal/ingest) or the
# repository ignores; everything else is part of the snapshot.
SKIP_DIRS = {".git", "node_modules", ".next", "coverage", "test-results", "dist", "build", "vendor"}
SKIP_FILES = {".DS_Store", ".env", "next-env.d.ts"}

MODEL = "{http://www.omg.org/spec/BPMN/20100524/MODEL}"
DI = "{http://www.omg.org/spec/BPMN/20100524/DI}"
DD = "{http://www.omg.org/spec/DD/20100524/DI}"
DC = "{http://www.omg.org/spec/DD/20100524/DC}"


# ---------------------------------------------------------------- editing

def once(xml: str, old: str, new: str) -> str:
    count = xml.count(old)
    if count != 1:
        raise SystemExit(f"expected one occurrence, found {count}: {old[:100]!r}")
    return xml.replace(old, new, 1)


def _block(xml: str, kind: str, element: str) -> re.Match:
    pattern = re.compile(rf'      <bpmndi:{kind} id="[^"]+" bpmnElement="{re.escape(element)}"[^>]*>.*?</bpmndi:{kind}>\n', re.S)
    found = list(pattern.finditer(xml))
    if len(found) != 1:
        raise SystemExit(f"expected one {kind} for {element}, found {len(found)}")
    return found[0]


def move(xml: str, element: str, x: int, y: int, label=None) -> str:
    """Set the bounds of an existing shape (and its label) without touching its size."""
    m = _block(xml, "BPMNShape", element)
    block = re.sub(r'(<dc:Bounds )x="[^"]+" y="[^"]+"', rf'\g<1>x="{x}" y="{y}"', m.group(0), count=1)
    if label is not None:
        lx, ly = label
        block = re.sub(r'(<bpmndi:BPMNLabel><dc:Bounds )x="[^"]+" y="[^"]+"', rf'\g<1>x="{lx}" y="{ly}"', block, count=1)
    return xml[:m.start()] + block + xml[m.end():]


def resize(xml: str, element: str, width: int, height: int) -> str:
    m = _block(xml, "BPMNShape", element)
    block = re.sub(r'width="[^"]+" height="[^"]+"', f'width="{width}" height="{height}"', m.group(0), count=1)
    return xml[:m.start()] + block + xml[m.end():]


def edge_xml(element: str, points, label=None) -> str:
    lines = [f'      <bpmndi:BPMNEdge id="{element}_di" bpmnElement="{element}">']
    lines += [f'        <di:waypoint x="{x}" y="{y}"/>' for x, y in points]
    if label:
        x, y, w, h = label
        lines.append(f'        <bpmndi:BPMNLabel><dc:Bounds x="{x}" y="{y}" width="{w}" height="{h}"/></bpmndi:BPMNLabel>')
    lines.append("      </bpmndi:BPMNEdge>")
    return "\n".join(lines) + "\n"


def route(xml: str, element: str, points, label=None) -> str:
    """Replace the waypoints of an existing edge, keeping its label size."""
    m = _block(xml, "BPMNEdge", element)
    if label is None:
        old = re.search(r'<dc:Bounds x="([^"]+)" y="([^"]+)" width="([^"]+)" height="([^"]+)"/>', m.group(0))
        label = tuple(int(float(v)) for v in old.groups()) if old else None
    elif len(label) == 2:
        old = re.search(r'width="([^"]+)" height="([^"]+)"/></bpmndi:BPMNLabel>', m.group(0))
        label = (*label, int(old.group(1)), int(old.group(2)))
    return xml[:m.start()] + edge_xml(element, points, label) + xml[m.end():]


def shape_xml(element: str, x, y, w, h, label=None, marker=False) -> str:
    attrs = ' isMarkerVisible="true"' if marker else ""
    lines = [f'      <bpmndi:BPMNShape id="{element}_di" bpmnElement="{element}"{attrs}>',
             f'        <dc:Bounds x="{x}" y="{y}" width="{w}" height="{h}"/>']
    if label:
        lx, ly, lw, lh = label
        lines.append(f'        <bpmndi:BPMNLabel><dc:Bounds x="{lx}" y="{ly}" width="{lw}" height="{lh}"/></bpmndi:BPMNLabel>')
    lines.append("      </bpmndi:BPMNShape>")
    return "\n".join(lines) + "\n"


def add_di(xml: str, text: str) -> str:
    return once(xml, "    </bpmndi:BPMNPlane>", text + "    </bpmndi:BPMNPlane>")


def add_process(xml: str, text: str) -> str:
    """New process elements go after the last existing element, before </process>."""
    return once(xml, "  </bpmn:process>", text + "  </bpmn:process>")


def lane_add(xml: str, lane_last: str, *ids: str) -> str:
    refs = "".join(f"\n        <bpmn:flowNodeRef>{i}</bpmn:flowNodeRef>" for i in ids)
    return once(xml, f"<bpmn:flowNodeRef>{lane_last}</bpmn:flowNodeRef>", f"<bpmn:flowNodeRef>{lane_last}</bpmn:flowNodeRef>{refs}")


def note(note_id: str, element: str, text: str) -> str:
    return (f'    <bpmn:textAnnotation id="{note_id}"><bpmn:text>{text}</bpmn:text></bpmn:textAnnotation>\n'
            f'    <bpmn:association id="{note_id}-LINK" sourceRef="{element}" targetRef="{note_id}"/>\n')


def flow(flow_id: str, source: str, target: str, name=None, condition=None, doc=None) -> str:
    named = f' name="{name}"' if name else ""
    head = f'    <bpmn:sequenceFlow id="{flow_id}"{named} sourceRef="{source}" targetRef="{target}"'
    body = []
    if doc:
        body.append(f"      <bpmn:documentation>{doc}</bpmn:documentation>")
    if condition:
        body.append(f'      <bpmn:conditionExpression xsi:type="bpmn:tFormalExpression">{condition}</bpmn:conditionExpression>')
    if not body:
        return head + "/>\n"
    return head + ">\n" + "\n".join(body) + "\n    </bpmn:sequenceFlow>\n"


def node(kind: str, node_id: str, name, incoming, outgoing, default=None) -> str:
    named = f' name="{name}"' if name else ""
    dflt = f' default="{default}"' if default else ""
    lines = [f'    <bpmn:{kind} id="{node_id}"{named}{dflt}>']
    lines += [f"      <bpmn:incoming>{i}</bpmn:incoming>" for i in incoming]
    lines += [f"      <bpmn:outgoing>{o}</bpmn:outgoing>" for o in outgoing]
    lines.append(f"    </bpmn:{kind}>")
    return "\n".join(lines) + "\n"


# ---------------------------------------------------------------- cases

SKIP_FLOW = "FLOW-CUTI-L3-SETUJUI-13"
SKIP_DOC = ("Atasan yang sama menyetujui lagi permintaan yang sudah ia setujui, misalnya karena klik ganda atau mengirim ulang "
            "setelah koneksi terputus. Tidak ada yang disimpan dan riwayat keputusan tidak bertambah; atasan langsung melihat "
            "permintaan yang sudah disetujui. Permintaan yang diputuskan atasan lain atau yang sudah ditolak tetap masuk cabang "
            "Sudah diputuskan.")


def skip_approve_repeat(xml: str) -> str:
    g = "GW-CUTI-L3-SETUJUI-CHECK"
    xml = once(xml, "      <bpmn:outgoing>FLOW-CUTI-L3-SETUJUI-12</bpmn:outgoing>\n",
               f"      <bpmn:outgoing>FLOW-CUTI-L3-SETUJUI-12</bpmn:outgoing>\n      <bpmn:outgoing>{SKIP_FLOW}</bpmn:outgoing>\n")
    xml = once(xml, "      <bpmn:incoming>FLOW-CUTI-L3-SETUJUI-22</bpmn:incoming>\n",
               f"      <bpmn:incoming>FLOW-CUTI-L3-SETUJUI-22</bpmn:incoming>\n      <bpmn:incoming>{SKIP_FLOW}</bpmn:incoming>\n")
    last = '    <bpmn:sequenceFlow id="FLOW-CUTI-L3-SETUJUI-22" sourceRef="L3A-DECIDED" targetRef="GW-CUTI-L3-SETUJUI-MERGE"/>\n'
    xml = once(xml, last, last + flow(SKIP_FLOW, g, "GW-CUTI-L3-SETUJUI-MERGE", "Sudah disetujui atasan ini",
                                      "permintaan sudah Disetujui oleh atasan yang sama", SKIP_DOC))
    # Diagram: a taller system lane so the new edge runs below every task.
    xml = resize(xml, "PART-CUTI-L3-SETUJUI", 1400, 540)
    xml = resize(xml, "LANE-CUTI-L3-SETUJUI-SYSTEM", 1370, 360)
    xml = move(xml, "NOTE-L3A-02", 300, 640)
    xml = route(xml, "NOTE-L3A-02-LINK", [(420, 450), (420, 640)])
    return add_di(xml, edge_xml(SKIP_FLOW, [(590, 435), (590, 585), (1100, 585), (1100, 435)], (610, 567, 160, 14)))


OVERLAP_TASK = "L3S-OVERLAP"
OVERLAP_GATE = "GW-CUTI-L3-AJUKAN-OVERLAP"
OVERLAP_NOTE = ("Dua permintaan bertumpuk bila ada satu hari yang sama, termasuk hari pertama dan terakhir. Yang dibandingkan "
                "hanya permintaan milik karyawan yang sama yang masih Menunggu atau sudah Disetujui; permintaan yang Ditolak "
                "tidak dihitung.")
REDO_DOC = ("Permintaan tidak disimpan. Karyawan kembali ke formulir dengan isian yang masih ada, diberi tahu bahwa tanggalnya "
            "bertumpuk dengan cuti lain, lalu memilih tanggal lain dan mengajukan lagi.")


def redo_overlap(xml: str) -> str:
    p = "FLOW-CUTI-L3-AJUKAN-"
    xml = lane_add(xml, "L3S-CHECK", OVERLAP_TASK, OVERLAP_GATE)
    xml = once(xml, f'<bpmn:sequenceFlow id="{p}03" name="Ya" sourceRef="GW-CUTI-L3-AJUKAN-CHECK" targetRef="L3S-SAVE">',
               f'<bpmn:sequenceFlow id="{p}03" name="Ya" sourceRef="GW-CUTI-L3-AJUKAN-CHECK" targetRef="{OVERLAP_TASK}">')
    xml = once(xml, f'<bpmn:serviceTask id="L3S-SAVE" name="Simpan permintaan dengan status Menunggu">\n      <bpmn:incoming>{p}03</bpmn:incoming>',
               f'<bpmn:serviceTask id="L3S-SAVE" name="Simpan permintaan dengan status Menunggu">\n      <bpmn:incoming>{p}09</bpmn:incoming>')
    xml = once(xml, f'<bpmn:userTask id="L3S-FORM" name="Isi tanggal dan alasan">\n      <bpmn:incoming>{p}00</bpmn:incoming>',
               f'<bpmn:userTask id="L3S-FORM" name="Isi tanggal dan alasan">\n      <bpmn:incoming>{p}00</bpmn:incoming>\n      <bpmn:incoming>{p}10</bpmn:incoming>')
    xml = add_process(xml,
                      node("serviceTask", OVERLAP_TASK, "Periksa cuti lain pada tanggal yang sama", [f"{p}03"], [f"{p}08"])
                      + node("exclusiveGateway", OVERLAP_GATE, "Tanggal bertumpuk?", [f"{p}08"], [f"{p}09", f"{p}10"], default=f"{p}09")
                      + flow(f"{p}08", OVERLAP_TASK, OVERLAP_GATE)
                      + flow(f"{p}09", OVERLAP_GATE, "L3S-SAVE", "Tidak")
                      + flow(f"{p}10", OVERLAP_GATE, "L3S-FORM", "Ya, pilih tanggal lain",
                             "ada hari yang sama dengan permintaan lain milik karyawan itu yang masih Menunggu atau sudah Disetujui", REDO_DOC)
                      + note("NOTE-L3S-03", OVERLAP_TASK, OVERLAP_NOTE))
    # Diagram: the check and its gateway take the old place of the save task;
    # everything after them moves 300 to the right.
    xml = resize(xml, "PART-CUTI-L3-AJUKAN", 1870, 480)
    for lane in ("LANE-CUTI-L3-AJUKAN-ACTOR", "LANE-CUTI-L3-AJUKAN-SYSTEM"):
        m = _block(xml, "BPMNShape", lane)
        height = re.search(r'height="([^"]+)"', m.group(0)).group(1)
        xml = resize(xml, lane, 1840, int(height))
    xml = move(xml, "L3S-SAVE", 1170, 270)
    xml = move(xml, "L3S-LOG", 1340, 270)
    xml = move(xml, "GW-CUTI-L3-AJUKAN-MERGE", 1545, 385)
    xml = move(xml, "L3S-SHOW", 1680, 130)
    xml = move(xml, "CUTI-L3-AJUKAN-END", 1892, 152, label=(1850, 194))
    xml = move(xml, "NOTE-L3S-02", 1110, 8)
    xml = route(xml, "NOTE-L3S-02-LINK", [(1230, 270), (1230, 64)])
    xml = route(xml, f"{p}04", [(1290, 310), (1340, 310)])
    xml = route(xml, f"{p}05", [(1460, 310), (1570, 310), (1570, 385)])
    xml = route(xml, f"{p}21", [(990, 410), (1545, 410)])
    xml = route(xml, f"{p}22", [(990, 510), (1570, 510), (1570, 435)])
    xml = route(xml, f"{p}06", [(1570, 385), (1570, 170), (1680, 170)])
    xml = route(xml, f"{p}07", [(1800, 170), (1892, 170)])
    return add_di(xml,
                  shape_xml(OVERLAP_TASK, 870, 270, 120, 80)
                  + shape_xml(OVERLAP_GATE, 1045, 285, 50, 50, (1025, 342, 90, 14), marker=True)
                  + edge_xml(f"{p}08", [(990, 310), (1045, 310)])
                  + edge_xml(f"{p}09", [(1095, 310), (1170, 310)], (1112, 292, 40, 14))
                  + edge_xml(f"{p}10", [(1070, 285), (1070, 100), (420, 100), (420, 130)], (640, 82, 150, 14))
                  + shape_xml("NOTE-L3S-03", 800, -30, 260, 84)
                  + edge_xml("NOTE-L3S-03-LINK", [(930, 270), (930, 54)]))


LATE_TASK = "LV-010"
LATE_GATE = "GW-LV-LATE"
REJECT_JOIN = "GW-LV-REJECT-JOIN"
LATE_NOTE = ("Hanya keputusan setuju yang diperiksa. Bila tanggal mulai cuti lebih awal dari tanggal keputusan, cuti dicatat "
             "sebagai ditolak dengan catatan otomatis 'Tanggal mulai cuti sudah lewat saat diputuskan.' Riwayat mencatat "
             "penolakan, bukan persetujuan. Cuti yang mulai pada hari keputusan masih boleh disetujui.")
SWITCH_DOC = ("Persetujuan tidak dicatat. Permintaan dicatat sebagai ditolak dengan catatan otomatis: Tanggal mulai cuti "
              "sudah lewat saat diputuskan.")


MANAGER_NOTE = "LV-011"


def switch_late_start(xml: str) -> str:
    # The manager's own rejection passes a named task before the join, as in
    # the Simple-ERP switch, so the only gateway-to-gateway flow is the τ.
    xml = lane_add(xml, "GW-LV-MERGE", LATE_TASK, LATE_GATE, MANAGER_NOTE, REJECT_JOIN)
    xml = once(xml, '<bpmn:sequenceFlow id="FLOW-LV-004" name="Disetujui" sourceRef="GW-LV-DECISION" targetRef="LV-003">',
               f'<bpmn:sequenceFlow id="FLOW-LV-004" name="Disetujui" sourceRef="GW-LV-DECISION" targetRef="{LATE_TASK}">')
    xml = once(xml, '<bpmn:sequenceFlow id="FLOW-LV-005" name="Ditolak" sourceRef="GW-LV-DECISION" targetRef="LV-004"/>',
               f'<bpmn:sequenceFlow id="FLOW-LV-005" name="Ditolak" sourceRef="GW-LV-DECISION" targetRef="{MANAGER_NOTE}"/>')
    xml = once(xml, "      <bpmn:incoming>FLOW-LV-004</bpmn:incoming>\n      <bpmn:outgoing>FLOW-LV-006</bpmn:outgoing>",
               "      <bpmn:incoming>FLOW-LV-014</bpmn:incoming>\n      <bpmn:outgoing>FLOW-LV-006</bpmn:outgoing>")
    xml = once(xml, "      <bpmn:incoming>FLOW-LV-005</bpmn:incoming>\n      <bpmn:outgoing>FLOW-LV-007</bpmn:outgoing>",
               "      <bpmn:incoming>FLOW-LV-016</bpmn:incoming>\n      <bpmn:outgoing>FLOW-LV-007</bpmn:outgoing>")
    xml = add_process(xml,
                      node("serviceTask", LATE_TASK, "Periksa tanggal mulai cuti", ["FLOW-LV-004"], ["FLOW-LV-013"])
                      + node("exclusiveGateway", LATE_GATE, "Tanggal mulai sudah lewat?", ["FLOW-LV-013"], ["FLOW-LV-014", "FLOW-LV-015"], default="FLOW-LV-014")
                      + node("serviceTask", MANAGER_NOTE, "Pakai catatan penolakan dari atasan", ["FLOW-LV-005"], ["FLOW-LV-017"])
                      + node("exclusiveGateway", REJECT_JOIN, None, ["FLOW-LV-017", "FLOW-LV-015"], ["FLOW-LV-016"])
                      + flow("FLOW-LV-013", LATE_TASK, LATE_GATE)
                      + flow("FLOW-LV-014", LATE_GATE, "LV-003", "Belum")
                      + flow("FLOW-LV-015", LATE_GATE, REJECT_JOIN, "Sudah lewat", "tanggal mulai cuti lebih awal dari tanggal keputusan", SWITCH_DOC)
                      + flow("FLOW-LV-016", REJECT_JOIN, "LV-004")
                      + flow("FLOW-LV-017", MANAGER_NOTE, REJECT_JOIN)
                      + note("NOTE-LV-010", LATE_TASK, LATE_NOTE))
    # Diagram: the check takes the old place of LV-003; everything after the
    # decision moves 330 to the right.
    xml = resize(xml, "PART-CUTI-L2-PERMINTAAN", 1710, 620)
    for lane in ("LANE-LV-EMPLOYEE", "LANE-LV-MANAGER", "LANE-LV-SYSTEM"):
        m = _block(xml, "BPMNShape", lane)
        height = re.search(r'height="([^"]+)"', m.group(0)).group(1)
        xml = resize(xml, lane, 1680, int(height))
    xml = move(xml, "LV-003", 1200, 470)
    xml = move(xml, "LV-004", 1200, 590)
    xml = move(xml, "GW-LV-MERGE", 1405, 545)
    xml = move(xml, "LV-007", 1540, 130)
    xml = move(xml, "LV-END", 1752, 152, label=(1710, 194))
    xml = move(xml, "NOTE-LV-003", 1140, 8)
    xml = route(xml, "NOTE-LV-003-LINK", [(1260, 470), (1260, 64)])
    xml = move(xml, "NOTE-LV-004", 1140, 720)
    xml = route(xml, "NOTE-LV-004-LINK", [(1260, 670), (1260, 720)])
    xml = move(xml, "NOTE-LV-007", 1540, 20)
    xml = route(xml, "NOTE-LV-007-LINK", [(1600, 130), (1600, 64)])
    xml = route(xml, "FLOW-LV-005", [(760, 375), (760, 630), (870, 630)])
    xml = route(xml, "FLOW-LV-006", [(1320, 510), (1430, 510), (1430, 545)])
    xml = route(xml, "FLOW-LV-007", [(1320, 630), (1430, 630), (1430, 595)])
    xml = route(xml, "FLOW-LV-008", [(1430, 545), (1430, 170), (1540, 170)])
    xml = route(xml, "FLOW-LV-012", [(1660, 170), (1752, 170)])
    return add_di(xml,
                  shape_xml(LATE_TASK, 870, 470, 120, 80)
                  + shape_xml(LATE_GATE, 1035, 485, 50, 50, (1010, 452, 100, 27), marker=True)
                  + shape_xml(MANAGER_NOTE, 870, 590, 120, 80)
                  + shape_xml(REJECT_JOIN, 1035, 605, 50, 50, marker=True)
                  + edge_xml("FLOW-LV-013", [(990, 510), (1035, 510)])
                  + edge_xml("FLOW-LV-014", [(1085, 510), (1200, 510)], (1125, 492, 40, 14))
                  + edge_xml("FLOW-LV-015", [(1060, 535), (1060, 605)], (1068, 563, 70, 14))
                  + edge_xml("FLOW-LV-016", [(1085, 630), (1200, 630)])
                  + edge_xml("FLOW-LV-017", [(990, 630), (1035, 630)])
                  + shape_xml("NOTE-LV-010", 800, -40, 300, 98)
                  + edge_xml("NOTE-LV-010-LINK", [(930, 470), (930, 58)]))


WORKDAYS = "L3S-WORKDAYS"
WORKDAYS_NOTE = ("Lama cuti dihitung dalam hari kerja, Senin sampai Jumat; Sabtu dan Minggu tidak dihitung. Batas 30 hari pada "
                 "pemeriksaan isian berlaku untuk hari kerja. Rentang tanggal yang tidak memuat hari kerja termasuk isian salah, "
                 "dengan pesan 'Rentang tanggal tidak memuat hari kerja.'")


def add_task_workdays(xml: str) -> str:
    p = "FLOW-CUTI-L3-AJUKAN-"
    xml = lane_add(xml, "L3S-CHECK", WORKDAYS)
    xml = once(xml, f'<bpmn:sequenceFlow id="{p}01" sourceRef="L3S-FORM" targetRef="L3S-CHECK"/>',
               f'<bpmn:sequenceFlow id="{p}01" sourceRef="L3S-FORM" targetRef="{WORKDAYS}"/>')
    xml = once(xml, f'<bpmn:serviceTask id="L3S-CHECK" name="Periksa pengaju dan isian">\n      <bpmn:incoming>{p}01</bpmn:incoming>',
               f'<bpmn:serviceTask id="L3S-CHECK" name="Periksa pengaju dan isian">\n      <bpmn:incoming>{p}31</bpmn:incoming>')
    xml = add_process(xml,
                      node("serviceTask", WORKDAYS, "Hitung lama cuti dalam hari kerja", [f"{p}01"], [f"{p}31"])
                      + flow(f"{p}31", WORKDAYS, "L3S-CHECK")
                      + note("NOTE-L3S-03", WORKDAYS, WORKDAYS_NOTE))
    xml = route(xml, f"{p}01", [(420, 210), (420, 370)])
    return add_di(xml,
                  shape_xml(WORKDAYS, 360, 370, 120, 80)
                  + edge_xml(f"{p}31", [(480, 410), (530, 410)])
                  + shape_xml("NOTE-L3S-03", 200, 580, 250, 98)
                  + edge_xml("NOTE-L3S-03-LINK", [(420, 450), (420, 580)]))


def unchanged(xml: str) -> str:
    return xml


S = "backend/internal/leave/"
CASES = {
    "skip-approve-repeat": {
        "source": SETUJUI, "build": skip_approve_repeat, "pattern": "skip",
        "reference": [{"change_type": "MODIFY_SEQUENCE_FLOW", "element_id": SKIP_FLOW, "expected": [
            {"file": S + "application/service.go", "symbol": "Service.Review", "required_action": "MODIFY"},
            {"file": S + "application/service_test.go", "required_action": "MODIFY"}]}],
    },
    "redo-overlap": {
        "source": AJUKAN, "build": redo_overlap, "pattern": "redo",
        "reference": [{"change_type": "ADD_GATEWAY", "element_id": OVERLAP_GATE, "expected": [
            {"file": S + "application/service.go", "symbol": "Service.Submit", "required_action": "MODIFY"},
            {"file": S + "adapter/http/handler.go", "symbol": "failures", "required_action": "MODIFY"},
            {"file": S + "application/service_test.go", "required_action": "MODIFY"}]}],
    },
    "switch-late-start": {
        "source": L2, "build": switch_late_start, "pattern": "switch",
        "reference": [{"change_type": "ADD_GATEWAY", "element_id": LATE_GATE, "expected": [
            {"file": S + "application/service.go", "symbol": "Service.Review", "required_action": "MODIFY"},
            {"file": S + "application/service_test.go", "required_action": "MODIFY"}]}],
    },
    "add-task-workdays": {
        "source": AJUKAN, "build": add_task_workdays, "pattern": None,
        "reference": [{"change_type": "ADD_TASK", "element_id": WORKDAYS, "expected": [
            {"file": S + "domain/leave_request.go", "symbol": "NewRequest", "required_action": "MODIFY"},
            {"file": S + "adapter/http/handler.go", "symbol": "failures", "required_action": "MODIFY"},
            {"file": S + "domain/leave_request_test.go", "required_action": "MODIFY"}]}],
    },
    "unchanged-control": {"source": AJUKAN, "build": unchanged, "pattern": None, "reference": []},
}


# ---------------------------------------------------------------- checks

def sha(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def snapshot() -> dict:
    files = {}
    for path in sorted(CUTI.rglob("*")):
        rel = path.relative_to(CUTI)
        if any(part in SKIP_DIRS for part in rel.parts) or not path.is_file():
            continue
        if path.name in SKIP_FILES or path.suffix == ".tsbuildinfo":
            continue
        files[rel.as_posix()] = sha(path.read_bytes())
    tree = sha("".join(f"{k}\0{v}\n" for k, v in files.items()).encode())
    return {"repository": str(CUTI).replace("\\", "/"), "git_commit": None, "tree_sha256": tree, "files": files}


def check_diagram(path: Path) -> None:
    """Every node has one shape, every flow an orthogonal edge that crosses no unrelated node."""
    root = ET.fromstring(path.read_bytes())
    process = root.find(MODEL + "process")
    nodes = {e.get("id"): e for e in process if e.get("id") and e.tag not in (MODEL + "laneSet", MODEL + "sequenceFlow", MODEL + "association", MODEL + "textAnnotation")}
    flows = process.findall(MODEL + "sequenceFlow")
    shapes = {s.get("bpmnElement"): s.find(DC + "Bounds") for s in root.iter(DI + "BPMNShape")}
    edges = {e.get("bpmnElement"): e for e in root.iter(DI + "BPMNEdge")}
    for node_id in nodes:
        if node_id not in shapes:
            raise SystemExit(f"{path}: no shape for {node_id}")
    for f in flows:
        fid, src, dst = f.get("id"), f.get("sourceRef"), f.get("targetRef")
        if src not in nodes or dst not in nodes:
            raise SystemExit(f"{path}: flow {fid} has an unknown end")
        if fid not in edges:
            raise SystemExit(f"{path}: no edge for {fid}")
        src_el, dst_el = nodes[src], nodes[dst]
        if fid not in [o.text for o in src_el.findall(MODEL + "outgoing")] or fid not in [i.text for i in dst_el.findall(MODEL + "incoming")]:
            raise SystemExit(f"{path}: {fid} is not listed as outgoing of {src} and incoming of {dst}")
        points = [(float(p.get("x")), float(p.get("y"))) for p in edges[fid] if p.tag == DD + "waypoint"]
        for a, b in zip(points, points[1:]):
            if a[0] != b[0] and a[1] != b[1]:
                raise SystemExit(f"{path}: {fid} is not orthogonal")
            for node_id, box in shapes.items():
                if node_id not in nodes or node_id in (src, dst):
                    continue
                x, y, w, h = (float(box.get(k)) for k in ("x", "y", "width", "height"))
                hit = (a[0] == b[0] and x < a[0] < x + w and max(min(a[1], b[1]), y) < min(max(a[1], b[1]), y + h)) or \
                      (a[1] == b[1] and y < a[1] < y + h and max(min(a[0], b[0]), x) < min(max(a[0], b[0]), x + w))
                if hit:
                    raise SystemExit(f"{path}: {fid} crosses {node_id}")
    for n in nodes.values():
        nid = n.get("id")
        listed = [i.text for i in n.findall(MODEL + "incoming")] + [o.text for o in n.findall(MODEL + "outgoing")]
        actual = [f.get("id") for f in flows if nid in (f.get("sourceRef"), f.get("targetRef"))]
        if sorted(listed) != sorted(actual):
            raise SystemExit(f"{path}: {nid} lists {sorted(listed)}, flows are {sorted(actual)}")
        if n.tag.endswith("exclusiveGateway") and n.get("default"):
            if n.get("default") not in [o.text for o in n.findall(MODEL + "outgoing")]:
                raise SystemExit(f"{path}: default flow of {nid} is not outgoing")
    lanes = [r.text for r in process.iter(MODEL + "flowNodeRef")]
    for node_id in nodes:
        if lanes.count(node_id) != 1:
            raise SystemExit(f"{path}: {node_id} is in {lanes.count(node_id)} lanes")


def build() -> None:
    OUT.mkdir(parents=True, exist_ok=True)
    manifest = []
    for case, spec in CASES.items():
        folder = OUT / case
        folder.mkdir(parents=True, exist_ok=True)
        before = (CUTI / spec["source"]).read_bytes()
        after = spec["build"](before.decode("utf-8")).encode("utf-8")
        if (after == before) != (spec["build"] is unchanged):
            raise SystemExit(f"{case}: after.bpmn should {'equal' if spec['build'] is unchanged else 'differ from'} before.bpmn")
        (folder / "before.bpmn").write_bytes(before)
        (folder / "after.bpmn").write_bytes(after)
        check_diagram(folder / "after.bpmn")
        reference = {"version": "1", "cases": spec["reference"]}
        for item in spec["reference"]:
            for expected in item["expected"]:
                if not (CUTI / expected["file"]).is_file():
                    raise SystemExit(f"{case}: reference file {expected['file']} is missing")
        (folder / "reference.json").write_text(json.dumps(reference, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
        manifest.append({"case": case, "source": spec["source"], "pattern": spec["pattern"],
                         "before_sha256": sha(before), "after_sha256": sha(after),
                         "reference_sha256": sha((folder / "reference.json").read_bytes())})
    snap = snapshot()
    (OUT / "snapshot.json").write_text(json.dumps(snap, indent=1) + "\n", encoding="utf-8")
    (OUT / "manifest.json").write_text(json.dumps({"version": "1", "case_study": snap["repository"], "tree_sha256": snap["tree_sha256"],
                                                   "cases": manifest}, indent=1) + "\n", encoding="utf-8")
    print(f"{len(manifest)} cases written to {OUT.relative_to(ROOT)}; Simple-Cuti tree {snap['tree_sha256'][:12]} ({len(snap['files'])} files)")


if __name__ == "__main__":
    build()
