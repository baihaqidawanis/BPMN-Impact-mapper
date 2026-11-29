"""Build experimental pairs from canonical Simple-ERP BPMN files."""

import argparse
from functools import partial
from io import BytesIO
from pathlib import Path
import xml.etree.ElementTree as ET

from build_structural_scenarios import diagram, flow, node, q, refresh, tag
from poc_diagram_layout import nfc_layout, pr_review_before_layout, redo_layout, skip_layout, submit_redo_layout, switch_layout
from route_active_diagrams import route


def gateway(process, lane, identifier, label, kind='exclusive', direction='Diverging', **attrs):
    node(process, kind + 'Gateway', identifier, label, lane, gatewayDirection=direction, **attrs)


def lane(process, identifier, label):
    return ET.SubElement(process.find(tag('laneSet')), tag('lane'), {'id': identifier, 'name': label})


def automatic_step(process, lane, identifier, label, requirement):
    task = node(process, 'serviceTask', identifier, label, lane)
    ET.SubElement(task, tag('documentation')).text = requirement


def join_review_decisions(process, prefix, system, get):
    gateway(process, system, 'DecisionAuditJoin', 'Gabung hasil keputusan', direction='Converging')
    get('Flow_7').set('targetRef', 'DecisionAuditJoin')
    get('Flow_8').set('targetRef', 'DecisionAuditJoin')
    flow(process, 'DecisionReadyForAudit', 'DecisionAuditJoin', prefix + 'effect1')


def skip(process, prefix, system, get):
    automatic_step(process, system, 'CheckZeroDelta', 'Periksa apakah semua selisih stok nol',
                   'Saat submit, setelah validasi DRAFT dan versi, bandingkan jumlah terhitung dengan snapshot per baris. '
                   'Satu baris berbeda cukup untuk mengikuti alur SUBMITTED biasa, meski jumlah seluruh selisih nol.')
    gateway(process, system, 'ZeroDeltaDecision', 'Semua selisih nol?')
    automatic_step(process, system, 'CloseWithoutAdjustment', 'Tutup sebagai NO_ADJUSTMENT tanpa posting stok',
                   'Jika semua baris berselisih nol, simpan NO_ADJUSTMENT, naikkan versi, dan audit dalam transaksi submit '
                   'sebelum commit dan respons sukses. Lewati antrean approval; posting stok tetap aksi terpisah. '
                   'Submit dengan versi usang gagal tanpa perubahan.')
    join = get('result_merge')
    if join.get('gatewayDirection') != 'Converging' or get('Flow_5').get('targetRef') != join.get('id'):
        raise ValueError('Skip requires the canonical Adjustment Submit outcome join')
    get('Flow_3').set('targetRef', 'CheckZeroDelta')
    flow(process, 'DeltaChecked', 'CheckZeroDelta', 'ZeroDeltaDecision')
    flow(process, 'BypassApproval', 'ZeroDeltaDecision', 'CloseWithoutAdjustment', 'semua selisih nol')
    flow(process, 'SubmitForApproval', 'ZeroDeltaDecision', prefix + 'effect0', 'ada baris dengan selisih nonnol')
    flow(process, 'BypassCompleted', 'CloseWithoutAdjustment', join.get('id'))


def redo(process, prefix, system, get):
    staff = lane(process, 'RevisionStaff', 'Staff')
    gateway(process, system, 'ReviewEntryJoin', 'Masuk ke review PR', direction='Converging')
    get('Flow_0').set('targetRef', 'ReviewEntryJoin')
    get('input').set('name', 'Pilih approve, reject, atau request revision')
    revision_task = node(process, 'userTask', 'EditReturnedPR', 'Perbaiki dan kirim ulang PR', staff)
    ET.SubElement(revision_task, tag('documentation')).text = (
        'Sebelum Staff mengedit, reviewer yang berwenang meminta revisi pada PR SUBMITTED dengan versi cocok dan catatan terisi. '
        'Sistem menyimpan REVISION_REQUIRED, catatan, audit, dan versi baru dalam satu transaksi. '
        'Kirim respons setelah commit sebelum menunggu perbaikan dari Staff. '
        'Pada request terpisah, hanya pembuat dapat mengirim ulang PR REVISION_REQUIRED dengan versi cocok. '
        'Sistem menyimpan revisi dan versi baru sebagai SUBMITTED pada ID yang sama, mencatat audit, lalu commit. '
        'Hanya resubmit yang berhasil kembali ke review. Request gagal tidak mengubah status atau versi. REJECTED tetap terminal.'
    )
    flow(process, 'EnterReview', 'ReviewEntryJoin', prefix + 'input')
    revision = flow(process, 'RevisionRequested', prefix + 'valid', 'EditReturnedPR',
                    'action = request_revision dan catatan tidak kosong')
    revision.set('name', 'Minta revisi')
    join_review_decisions(process, prefix, system, get)
    loop = flow(process, 'BackToReview', 'EditReturnedPR', 'ReviewEntryJoin')
    loop.set('name', 'Kirim ulang berhasil')
    return loop


def submit_redo(process, prefix, system, get, *, entity, label):
    staff = process.find('.//' + tag('lane'))
    refresh_draft = 'RefreshDraft' + entity

    retry = node(process, 'userTask', refresh_draft, 'Muat ulang dan tinjau draft', staff)
    ET.SubElement(retry, tag('documentation')).text = (
        f'Jika submit gagal karena versi usang dan {label} masih DRAFT, sistem mengirim respons konflik setelah '
        f'transaksi berakhir tanpa perubahan. Staff memuat ulang {label} dengan ID yang sama dan meninjau data terbaru. '
        'Staff mengonfirmasi pengiriman ulang secara manual dengan versi baru, melalui request submit terpisah. '
        f'Jika {label} tidak lagi DRAFT, retry tidak tersedia. Tidak ada perubahan status, versi, atau stok pada request yang gagal.'
    )
    valid = get('valid')
    valid.attrib.pop('default', None)
    get('Flow_3').find(tag('conditionExpression')).text = 'status DRAFT dan versi cocok'
    terminal = get('Flow_6')
    terminal.set('name', 'Konflik lain')
    terminal.find(tag('conditionExpression')).text = 'status bukan DRAFT'
    stale = flow(process, 'RetryStale' + entity, prefix + 'valid', refresh_draft,
                 f'versi usang dan {label} masih DRAFT')
    stale.set('name', 'Versi usang, masih DRAFT')
    loop = flow(process, 'Retry' + entity + 'Submit', refresh_draft, prefix + 'input')
    loop.set('name', 'Draft siap dikirim ulang')
    return loop


def switch(process, prefix, system, get):
    get('Flow_5').set('targetRef', 'CheckProductsAtApproval')
    automatic_step(process, system, 'CheckProductsAtApproval', 'Periksa produk di semua baris PR',
                   'Pada aksi approve yang lolos status, versi, hak akses, dan maker-checker, baca status terkini tiap produk. '
                   'Lakukan pemeriksaan dalam transaksi review sebelum mengubah PR. Jika pembacaan gagal, tolak request tanpa commit.')
    gateway(process, system, 'ApprovalProductDecision', 'Ada produk nonaktif?')
    automatic_step(process, system, 'PrepareInactiveReason', 'Siapkan alasan penolakan otomatis',
                   'Satu produk nonaktif cukup untuk memilih hasil REJECTED. Siapkan alasan otomatis untuk langkah penolakan bersama. '
                   'Reject manual tetap memakai alasan reviewer.')
    automatic_step(process, system, 'UseReviewerReason', 'Ambil alasan penolakan dari permintaan',
                   'Gunakan alasan dari permintaan reject yang sudah lolos validasi review.')
    gateway(process, system, 'RejectionJoin', '', direction='Converging')
    get('Flow_6').set('targetRef', 'UseReviewerReason')
    get('negative').set('name', 'Set PR REJECTED dan simpan alasan')
    ET.SubElement(get('negative'), tag('documentation')).text = (
        'Simpan hasil REJECTED dengan alasan dari cabang yang masuk. '
        'Audit harus mencerminkan hasil penolakan, meski aksi awal approve.'
    )
    flow(process, 'ProductsChecked', 'CheckProductsAtApproval', 'ApprovalProductDecision')
    flow(process, 'ContinueApproval', 'ApprovalProductDecision', prefix + 'positive', 'semua produk PR aktif')
    flow(process, 'SwitchToRejection', 'ApprovalProductDecision', 'PrepareInactiveReason', 'ada produk PR yang nonaktif')
    join_review_decisions(process, prefix, system, get)
    flow(process, 'ApplyExistingRejection', 'PrepareInactiveReason', 'RejectionJoin')
    flow(process, 'ReviewerReasonReady', 'UseReviewerReason', 'RejectionJoin')
    flow(process, 'RejectionReasonReady', 'RejectionJoin', prefix + 'negative')


def stack(process, prefix, system, get):
    second = lane(process, 'SecondApprover', 'Super Admin')
    node(process, 'serviceTask', 'ComputeApprovalTier', 'Hitung jalur approval dari nilai PR', system)
    gateway(process, system, 'ValueDecision', 'PR bernilai tinggi?', default='StandardApproval')
    node(process, 'serviceTask', 'PrepareParallelChecks', 'Siapkan data anggaran dan dokumen PR', system)
    gateway(process, system, 'ChecksSplit', 'Jalankan dua pemeriksaan', kind='parallel')
    gateway(process, system, 'ChecksJoin', 'Kedua pemeriksaan selesai', kind='parallel', direction='Converging')
    node(process, 'serviceTask', 'SummarizeChecks', 'Gabungkan hasil cek anggaran dan dokumen', system)
    gateway(process, system, 'ChecksDecision', 'Kedua cek lolos?', default='ChecksFailed')
    node(process, 'serviceTask', 'QueueSecondTierReview', 'Simpan persetujuan tingkat pertama dan buka antrean Super Admin', system)
    node(process, 'userTask', 'SecondTierReview', 'Review tingkat kedua setelah persetujuan supervisor', second)
    gateway(process, system, 'SecondTierDecision', 'Super Admin menyetujui?', default='SecondTierRejected')
    node(process, 'serviceTask', 'PrepareChecksFailure', 'Siapkan hasil gagal dan pertahankan status PR', system)
    get('Flow_5').set('targetRef', 'ComputeApprovalTier')
    flow(process, 'TierComputed', 'ComputeApprovalTier', 'ValueDecision')
    flow(process, 'StandardApproval', 'ValueDecision', prefix + 'positive')
    flow(process, 'HighValueApproval', 'ValueDecision', 'PrepareParallelChecks', 'nilai PR mencapai ambang approval tingkat kedua')
    flow(process, 'CheckInputsReady', 'PrepareParallelChecks', 'ChecksSplit')
    for identifier, label in [('CheckBudget', 'Periksa kecukupan anggaran PR'), ('CheckDocuments', 'Periksa kelengkapan dokumen PR')]:
        node(process, 'serviceTask', identifier, label, system)
        flow(process, identifier + 'Start', 'ChecksSplit', identifier)
        flow(process, identifier + 'Done', identifier, 'ChecksJoin')
    flow(process, 'AggregateChecks', 'ChecksJoin', 'SummarizeChecks')
    flow(process, 'DecideChecks', 'SummarizeChecks', 'ChecksDecision')
    flow(process, 'BothPassed', 'ChecksDecision', 'QueueSecondTierReview', 'anggaran cukup dan dokumen lengkap')
    flow(process, 'SecondTierQueued', 'QueueSecondTierReview', 'SecondTierReview')
    flow(process, 'ChecksFailed', 'ChecksDecision', 'PrepareChecksFailure')
    flow(process, 'ReturnChecksFailure', 'PrepareChecksFailure', prefix + 'result_activity')
    flow(process, 'SecondTierChoice', 'SecondTierReview', 'SecondTierDecision')
    flow(process, 'SecondTierApproved', 'SecondTierDecision', prefix + 'positive', 'Super Admin menyetujui')
    flow(process, 'SecondTierRejected', 'SecondTierDecision', prefix + 'negative')


NFC_SUBMIT = (
    'Saat submit, total PR di bawah ambang konfigurasi mendapat STANDARD; total yang mencapai ambang mendapat ESCALATED. '
    'Simpan rute untuk ID PR yang sama bersama status SUBMITTED dalam satu transaksi. '
    'Perubahan ambang berikutnya hanya berlaku pada submit baru.'
)
NFC_REVIEW = (
    'Pada request approve maupun reject, baca rute PR yang sama sebelum mutasi. '
    'STANDARD hanya untuk Supervisor dan ESCALATED hanya untuk Super Admin. '
    'Ambang yang berubah tidak mengubah rute PR yang sudah SUBMITTED. '
    'Pertahankan pemeriksaan status, versi, kewenangan, dan maker-checker.'
)
NFC_DENIED = 'Jika rute kosong, tidak valid, atau role tidak cocok, tolak request tanpa mengubah status atau versi.'


def non_free_choice_l2(data, root, process, prefix, elements):
    """Keep the L2 graph and DI; expose the two changed business stages."""
    submit = elements[prefix + 'stage1']
    submit.set('name', 'Submit PR dan simpan jalur review')
    submit.insert(0, ET.Element(tag('documentation')))
    submit[0].text = NFC_SUBMIT

    review = elements[prefix + 'stage2']
    # The new L2 stage describes both roles, so a static call to Supervisor L3 would be misleading.
    review.tag = tag('task')
    old_target = review.attrib.pop('calledElement')
    review.set('name', 'Review PR sesuai jalur tersimpan')
    review.insert(0, ET.Element(tag('documentation')))
    review[0].text = NFC_REVIEW + ' ' + NFC_DENIED
    process.findall('.//' + tag('lane'))[1].set('name', 'Reviewer PR')
    process.find(tag('documentation')).text = (
        'Level 2; skenario perubahan Submit dan Review PR dari perspektif Staff. '
        'Review memakai rute PR yang tersimpan dari transaksi submit sebelumnya.'
    )

    namespaces = dict(value for _, value in ET.iterparse(BytesIO(data), events=('start-ns',)))
    root.remove(next(item for item in root.findall(tag('import'))
                     if item.get('namespace') == namespaces[old_target.split(':', 1)[0]]))
    # ElementTree does not retain prefixes used only inside QName-valued attributes.
    for call in process.findall(tag('callActivity')):
        namespace = call.get('calledElement').split(':', 1)[0]
        root.set('xmlns:' + namespace, namespaces[namespace])


def non_free_choice(process, prefix, system, get):
    reviewer = lane(process, 'AssignedReviewer', 'Reviewer')
    automatic_step(process, system, 'LockApprovalRoute', 'Tetapkan jalur review PR', NFC_SUBMIT)
    node(process, 'sendTask', 'ReturnSubmitReceipt', 'Konfirmasi submit', system)
    request = node(process, 'userTask', 'RequestLockedReview', 'Kirim keputusan review', reviewer)
    ET.SubElement(request, tag('documentation')).text = (
        'Ini request review PR yang sudah ada dan dapat datang setelah transaksi submit selesai.'
    )
    automatic_step(process, system, 'LoadLockedApprovalRoute', 'Cek hak dari jalur PR', NFC_REVIEW)
    gateway(process, system, 'LockedRouteDecision', 'Review diizinkan?', default='MissingRoute')
    node(process, 'serviceTask', 'ApplyLockedReview', 'Proses approve atau reject', system)
    automatic_step(process, system, 'RejectUnknownRoute', 'Tolak request review', NFC_DENIED)
    for outcome in ('ApplyLockedReview', 'RejectUnknownRoute'):
        flow(process, outcome + 'Done', outcome, prefix + 'result_merge')
    get('Flow_3').set('targetRef', 'LockApprovalRoute')
    get('Flow_5').set('targetRef', 'ReturnSubmitReceipt')
    get('Flow_5').attrib.pop('name', None)
    flow(process, 'RouteLocked', 'LockApprovalRoute', prefix + 'effect0')
    continue_review = flow(process, 'ContinueToReview', 'ReturnSubmitReceipt', 'RequestLockedReview')
    continue_review.set('name', 'Request review berikutnya')
    flow(process, 'ReadLockedRoute', 'RequestLockedReview', 'LoadLockedApprovalRoute')
    flow(process, 'RouteLoaded', 'LoadLockedApprovalRoute', 'LockedRouteDecision')
    allowed = flow(process, 'AllowedLockedReview', 'LockedRouteDecision', 'ApplyLockedReview',
                   '(jalur tersimpan = STANDARD dan role Supervisor) atau (jalur tersimpan = ESCALATED dan role Super Admin); validasi review lolos')
    allowed.set('name', 'Ya')
    denied = flow(process, 'MissingRoute', 'LockedRouteDecision', 'RejectUnknownRoute')
    denied.set('name', 'Tidak')


def skip_evaluation_baseline(root, process, elements, prefix):
    """Keep the canonical graph and describe only observable behavior."""
    process.find(tag('documentation')).text = (
        'Level 3. Staff mengirim penyesuaian stok untuk ditinjau. '
        'Sistem memeriksa status dan versi sebelum memproses permintaan.'
    )
    conflict = elements[prefix + 'Flow_6_prepare_result']
    conflict.find(tag('documentation')).text = (
        'Jika versi tidak cocok atau status bukan DRAFT, siapkan respons konflik 409. '
        'Status penyesuaian stok tetap sama.'
    )
    return ET.tostring(root, encoding='utf-8', xml_declaration=True)


def review_evaluation_baseline(data, prefix):
    root = ET.fromstring(data)
    pr_review_before_layout(root, prefix)
    diagram = root.find(q('bpmndi', 'BPMNDiagram'))
    ET.indent(diagram, level=1)
    diagram.tail = None
    start = data.index(b'<bpmndi:BPMNDiagram')
    closing = b'</bpmndi:BPMNDiagram>'
    end = data.index(closing, start) + len(closing)
    return data[:start] + ET.tostring(diagram, encoding='utf-8') + data[end:]


def build(repo, output, scenario=None):
    sources = {
        'skip': ('staff/inventory/level-3/role-staff-l3-adj-submit.bpmn', skip),
        'redo': ('supervisor/p2p/level-3/role-supervisor-l3-pr-review.bpmn', redo),
        'redo-adjustment-submit': ('staff/inventory/level-3/role-staff-l3-adj-submit.bpmn', partial(submit_redo, entity='Adjustment', label='adjustment')),
        'redo-pr-submit': ('staff/p2p/level-3/role-staff-l3-pr-submit.bpmn', partial(submit_redo, entity='PR', label='PR')),
        'switch': ('supervisor/p2p/level-3/role-supervisor-l3-pr-review.bpmn', switch),
        'xor-and-stack': ('supervisor/p2p/level-3/role-supervisor-l3-pr-review.bpmn', stack),
        'non-free-choice': ('staff/p2p/level-3/role-staff-l3-pr-submit.bpmn', non_free_choice),
        'non-free-choice-l2': ('staff/p2p/level-2/role-staff-l2-pr.bpmn', None),
    }
    for name, (relative, change) in sources.items():
        if scenario is not None and scenario != name:
            continue
        data = (repo / 'docs/bpm-haqi/roles' / relative).read_bytes()
        root = ET.fromstring(data)
        process = root.find(tag('process'))
        system = process.findall('.//' + tag('lane'))[1]
        prefix = Path(relative).stem.replace('-', '_') + '_'
        elements = {element.get('id'): element for element in process}
        if name == 'skip':
            data = skip_evaluation_baseline(root, process, elements, prefix)
        elif name in ('redo', 'switch'):
            data = review_evaluation_baseline(data, prefix)
        if name == 'non-free-choice-l2':
            non_free_choice_l2(data, root, process, prefix, elements)
        else:
            loop = change(process, prefix, system, lambda suffix: elements[prefix + suffix])
            # Lay out the forward graph first, then route the loop around its shapes.
            if loop is not None:
                process.remove(loop)
            diagram(root)
            if loop is not None:
                process.append(loop)
                refresh(process)
                plane = root.find('.//' + q('bpmndi', 'BPMNPlane'))
                identifier = loop.get('id')
                ET.SubElement(plane, q('bpmndi', 'BPMNEdge'), {'id': identifier + '_di', 'bpmnElement': identifier})
            layout = {'skip': skip_layout, 'redo': redo_layout,
                      'redo-adjustment-submit': partial(submit_redo_layout, entity='Adjustment'),
                      'redo-pr-submit': partial(submit_redo_layout, entity='PR'),
                      'switch': switch_layout, 'non-free-choice': nfc_layout}.get(name)
            if layout:
                layout(root, prefix)
            else:
                route(root)
        ET.indent(root)
        folder = output / name
        folder.mkdir(parents=True, exist_ok=True)
        (folder / 'before.bpmn').write_bytes(data)
        ET.ElementTree(root).write(folder / 'after.bpmn', encoding='utf-8', xml_declaration=True)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--repo', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--scenario', choices=['skip', 'redo', 'redo-adjustment-submit', 'redo-pr-submit', 'switch', 'non-free-choice', 'non-free-choice-l2', 'xor-and-stack'])
    args = parser.parse_args()
    build(args.repo, args.output, args.scenario)
