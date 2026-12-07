"""Build invisible prime task (tau) variants on the PLN Project Tracker process.

The tau rule book was written against Simple-ERP diagrams. These variants test
it on another repository's process (saving a daily progress record) with
unusual, mixed English/Indonesian labels, so detection cannot lean on the
vocabulary of the first case study. Each variant changes only the structure
the rule needs:

    tau-skip        a new decision "Content berubah?" whose "No diff" branch
                    goes straight to the write join (R1)
    tau-skip-drawn  the same skip drawn as an unnamed "τ" task (R4 then R1)
    tau-redo        the check's decision returns straight to the user's edit
                    step on a stale version (R2)
    tau-switch      a new due-date decision on the accepted branch jumps into
                    the rejection branch (R3)
    nfc-stored      a new step records a verification lane (FAST or FULL) while
                    saving; after the response a supervisor verifies in a later
                    request, and a new decision there must follow the stored
                    lane (stored-choice non-free choice)

They are detection fixtures only (no ground-truth file plans). Run from the
repository root:
    python -B experiments/tools/build_pln_tau_variants.py
"""

from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
DST = ROOT / "experiments/pln-project-tracker"

SIZES = {
    "startEvent": (36, 36), "endEvent": (36, 36), "exclusiveGateway": (50, 50),
    "userTask": (130, 70), "serviceTask": (130, 70), "sendTask": (130, 70), "task": (90, 60),
}
USER, SYSTEM, LOW = 120, 300, 460  # row centre y

# id: (type, name, x, row)
BASE_NODES = {
    "ProgressStart": ("startEvent", "Mulai ubah progres", 60, USER),
    "SubmitDailyProgress": ("userTask", "Ubah progres harian", 150, USER),
    "CheckProgressRequest": ("serviceTask", "Periksa permintaan dan versi data", 330, SYSTEM),
    "ProgressRequestAllowed": ("exclusiveGateway", "Boleh disimpan?", 510, SYSTEM),
    "SaveDailyProgress": ("serviceTask", "Simpan progres harian", 1040, SYSTEM),
    "PrepareProgressRejection": ("serviceTask", "Siapkan respons penolakan", 1040, LOW),
    "ProgressResultJoin": ("exclusiveGateway", "", 1500, SYSTEM),
    "SendProgressResponse": ("sendTask", "Kirim hasil perubahan", 1600, SYSTEM),
    "ProgressEnd": ("endEvent", "Hasil diterima", 1790, SYSTEM),
}
# id, source, target, name
BASE_FLOWS = [
    ("ProgressStartToEdit", "ProgressStart", "SubmitDailyProgress", ""),
    ("ProgressEditToCheck", "SubmitDailyProgress", "CheckProgressRequest", ""),
    ("ProgressRequestChecked", "CheckProgressRequest", "ProgressRequestAllowed", ""),
    ("ProgressRequestAccepted", "ProgressRequestAllowed", "SaveDailyProgress", "Ya"),
    ("ProgressRequestRejected", "ProgressRequestAllowed", "PrepareProgressRejection", "Tidak"),
    ("DailyProgressSaved", "SaveDailyProgress", "ProgressResultJoin", ""),
    ("ProgressRejectedResult", "PrepareProgressRejection", "ProgressResultJoin", ""),
    ("ProgressResultReady", "ProgressResultJoin", "SendProgressResponse", ""),
    ("ProgressResponseSent", "SendProgressResponse", "ProgressEnd", ""),
]


def with_changes(nodes=None, flows=None, drop=()):
    n = dict(BASE_NODES)
    n.update(nodes or {})
    f = {fid: (s, t, name) for fid, s, t, name in BASE_FLOWS if fid not in drop}
    for fid, s, t, name in flows or []:
        f[fid] = (s, t, name)
    return n, [(fid, *v) for fid, v in f.items()]


SKIP_NODES = {
    "CompareDailyProgress": ("serviceTask", "Cek diff isi progres", 690, SYSTEM),
    "DailyProgressChanged": ("exclusiveGateway", "Content berubah?", 870, SYSTEM),
    "ProgressWriteJoin": ("exclusiveGateway", "", 1230, SYSTEM),
    "PrepareProgressOutcome": ("serviceTask", "Siapkan hasil simpan", 1320, SYSTEM),
}
SKIP_FLOWS = [
    ("ProgressRequestAccepted", "ProgressRequestAllowed", "CompareDailyProgress", "Ya"),
    ("DailyProgressCompared", "CompareDailyProgress", "DailyProgressChanged", ""),
    ("DailyProgressChangedYes", "DailyProgressChanged", "SaveDailyProgress", "Yes, ada perubahan"),
    ("DailyProgressSaved", "SaveDailyProgress", "ProgressWriteJoin", ""),
    ("ProgressWriteJoined", "ProgressWriteJoin", "PrepareProgressOutcome", ""),
    ("ProgressOutcomePrepared", "PrepareProgressOutcome", "ProgressResultJoin", ""),
]

VARIANTS = {
    "tau-skip": with_changes(SKIP_NODES, SKIP_FLOWS + [
        ("DailyProgressUnchanged", "DailyProgressChanged", "ProgressWriteJoin", "No diff, skip save"),
    ]),
    "tau-skip-drawn": with_changes(
        {**SKIP_NODES, "DailyProgressTau": ("task", "τ", 1060, 200)},
        SKIP_FLOWS + [
            ("DailyProgressUnchanged", "DailyProgressChanged", "DailyProgressTau", "No diff, skip save"),
            ("DailyProgressTauDone", "DailyProgressTau", "ProgressWriteJoin", ""),
        ]),
    "tau-redo": with_changes(flows=[
        ("StaleEditAgain", "ProgressRequestAllowed", "SubmitDailyProgress", "Stale version? edit ulang"),
        ("ProgressRequestRejected", "ProgressRequestAllowed", "PrepareProgressRejection", "Tidak (lainnya)"),
    ]),
    "tau-switch": with_changes(
        {
            "CheckTargetDate": ("serviceTask", "Cek target date", 690, SYSTEM),
            "TargetDateOverdue": ("exclusiveGateway", "Overdue?", 870, SYSTEM),
        },
        [
            ("ProgressRequestAccepted", "ProgressRequestAllowed", "CheckTargetDate", "Ya"),
            ("TargetDateChecked", "CheckTargetDate", "TargetDateOverdue", ""),
            ("TargetDateOnTime", "TargetDateOverdue", "SaveDailyProgress", "Masih on time"),
            ("TargetDateLate", "TargetDateOverdue", "PrepareProgressRejection", "Overdue, tolak saja"),
        ]),
    "nfc-stored": with_changes(
        {
            "MarkVerificationLane": ("serviceTask", "Tandai jalur verifikasi FAST atau FULL", 760, SYSTEM),
            "VerifyProgress": ("userTask", "Verifikasi progres oleh atasan", 1790, USER),
            "ReadStoredLane": ("serviceTask", "Baca jalur tersimpan", 1970, SYSTEM),
            "LaneMatches": ("exclusiveGateway", "Jalur cocok?", 2150, SYSTEM),
            "RecordVerification": ("serviceTask", "Catat hasil verifikasi", 2280, SYSTEM),
            "RejectVerification": ("serviceTask", "Tolak tanpa perubahan", 2280, LOW),
            "ProgressEnd": ("endEvent", "Hasil diterima", 2500, SYSTEM),
        },
        [
            ("ProgressRequestAccepted", "ProgressRequestAllowed", "MarkVerificationLane", "Ya"),
            ("VerificationLaneMarked", "MarkVerificationLane", "SaveDailyProgress", ""),
            ("ProgressResponseSent", "SendProgressResponse", "VerifyProgress", ""),
            ("ProgressVerified", "VerifyProgress", "ReadStoredLane", ""),
            ("StoredLaneRead", "ReadStoredLane", "LaneMatches", ""),
            ("LaneMatchesYes", "LaneMatches", "RecordVerification", "Cocok, lanjut"),
            ("LaneMatchesNo", "LaneMatches", "RejectVerification", "Tidak cocok"),
            ("VerificationRecorded", "RecordVerification", "ProgressEnd", ""),
            ("VerificationRejected", "RejectVerification", "ProgressEnd", ""),
        ]),
}


def esc(text):
    return text.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;").replace('"', "&quot;")


def box(nodes, nid):
    typ, _, x, row = nodes[nid]
    w, h = SIZES[typ]
    return x, row - h / 2, w, h


def waypoints(nodes, src, tgt):
    sx, sy, sw, sh = box(nodes, src)
    tx, ty, tw, th = box(nodes, tgt)
    if tx <= sx:  # a loop back: over the top of the diagram
        return [(sx + sw / 2, sy), (sx + sw / 2, 40), (tx + tw / 2, 40), (tx + tw / 2, ty)]
    a, b = (sx + sw, sy + sh / 2), (tx, ty + th / 2)
    if a[1] == b[1]:
        return [a, b]
    mid = a[0] + 30
    return [a, (mid, a[1]), (mid, b[1]), b]


def bpmn_xml(nodes, flows):
    incoming, outgoing = {}, {}
    for fid, s, t, _ in flows:
        outgoing.setdefault(s, []).append(fid)
        incoming.setdefault(t, []).append(fid)
    lines = [
        '<?xml version="1.0" encoding="UTF-8"?>',
        '<bpmn:definitions xmlns:bpmn="http://www.omg.org/spec/BPMN/20100524/MODEL" '
        'xmlns:bpmndi="http://www.omg.org/spec/BPMN/20100524/DI" xmlns:dc="http://www.omg.org/spec/DD/20100524/DC" '
        'xmlns:di="http://www.omg.org/spec/DD/20100524/DI" id="DailyProgressDefinitions" '
        'targetNamespace="http://bpmn.io/schema/bpmn">',
        '  <bpmn:process id="DailyProgressUpdate" name="Simpan Perubahan Progres Harian" isExecutable="false">',
    ]
    for nid, (typ, name, _, _) in nodes.items():
        attrs = f' name="{esc(name)}"' if name else ""
        lines.append(f'    <bpmn:{typ} id="{nid}"{attrs}>')
        lines += [f"      <bpmn:incoming>{f}</bpmn:incoming>" for f in incoming.get(nid, [])]
        lines += [f"      <bpmn:outgoing>{f}</bpmn:outgoing>" for f in outgoing.get(nid, [])]
        lines.append(f"    </bpmn:{typ}>")
    for fid, s, t, name in flows:
        attrs = f' name="{esc(name)}"' if name else ""
        lines.append(f'    <bpmn:sequenceFlow id="{fid}" sourceRef="{s}" targetRef="{t}"{attrs} />')
    lines += [
        "  </bpmn:process>",
        '  <bpmndi:BPMNDiagram id="DailyProgressDiagram">',
        '    <bpmndi:BPMNPlane id="DailyProgressPlane" bpmnElement="DailyProgressUpdate">',
    ]
    for nid in nodes:
        x, y, w, h = box(nodes, nid)
        lines.append(f'      <bpmndi:BPMNShape id="{nid}_di" bpmnElement="{nid}"><dc:Bounds x="{x:.0f}" y="{y:.0f}" width="{w}" height="{h}" /></bpmndi:BPMNShape>')
    for fid, s, t, _ in flows:
        points = "".join(f'<di:waypoint x="{px:.0f}" y="{py:.0f}" />' for px, py in waypoints(nodes, s, t))
        lines.append(f'      <bpmndi:BPMNEdge id="{fid}_di" bpmnElement="{fid}">{points}</bpmndi:BPMNEdge>')
    lines += ["    </bpmndi:BPMNPlane>", "  </bpmndi:BPMNDiagram>", "</bpmn:definitions>", ""]
    return "\n".join(lines)


def main():
    before = bpmn_xml(BASE_NODES, BASE_FLOWS)
    for case, (nodes, flows) in VARIANTS.items():
        out = DST / case
        out.mkdir(parents=True, exist_ok=True)
        (out / "before.bpmn").write_text(before, encoding="utf-8")
        (out / "after.bpmn").write_text(bpmn_xml(nodes, flows), encoding="utf-8")
        print(f"{case}: {len(nodes)} nodes, {len(flows)} flows")


if __name__ == "__main__":
    main()
