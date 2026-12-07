"""Build the generic Staff cases on the current Simple-ERP baseline.

Same requirements, node IDs and provisional references as
build_current_staff_cases.py (current-staff-v2). The Simple-ERP baseline
`role-staff-l3-adj-submit.bpmn` changed after v2 was built: every exit now
passes an explicit XOR join (`result_merge`) before the response activity, and
each failure branch has its own named response task before that join (the
existing `Siapkan respons konflik (409)`). The new failure branches follow the
same convention: new XOR -> named response task -> `result_merge`. A branch
from a split straight into the join would add a skip tau (rule R1) to a case
that must stay on the generic path, and a second incoming flow on the
response activity would break the explicit-join convention.

before.bpmn is a byte copy of the Simple-ERP file. Run from the repository
root:

    python -B experiments/tools/build_current_staff_v3.py --repo C:/Simple-ERP --output experiments/simple-erp/current-staff-v3
    python -B experiments/tools/verify_current_staff_pack.py --repo C:/Simple-ERP --pack experiments/simple-erp/current-staff-v3
"""
import argparse
import copy
import json
from pathlib import Path
import xml.etree.ElementTree as ET

from build_structural_scenarios import tag, node, flow, diagram, sha
from route_active_diagrams import route

BASELINE = 'docs/bpm-haqi/roles/staff/inventory/level-3/role-staff-l3-adj-submit.bpmn'


def failure_branch(p, lane, merge, flow_id, source, task_id, task_name, doc):
    """A failure branch ends in its own response task, then the result join."""
    task = node(p, 'task', task_id, task_name, lane)
    ET.SubElement(task, tag('documentation')).text = doc
    flow(p, flow_id, source, task_id)
    flow(p, task_id + 'Prepared', task_id, merge)


def build(repo, output, case_prefix):
    output.mkdir(parents=True, exist_ok=False)
    data = (repo / BASELINE).read_bytes()
    base = ET.fromstring(data)
    prefix = 'role_staff_l3_adj_submit_'
    merge = prefix + 'result_merge'
    ids = {e.get('id') for e in base.iter()}
    if merge not in ids or prefix + 'result_activity' not in ids:
        raise ValueError('Baseline has no explicit result join and response activity')
    store = 'backend/internal/inventory/adapter/postgres/store.go'
    panel = 'frontend/features/inventory/inventory-adjustment-panel.tsx'
    test = 'backend/test/integration/operations_test.go'
    references = {
        'add-task': ('ADD_TASK', 'ReasonReview', [panel, store, test]),
        'add-xor': ('ADD_GATEWAY', 'ReasonDecision', [panel, store, test]),
        'add-and': ('ADD_GATEWAY', 'MasterChecksSplit', [store, test]),
        'combined': ('ADD_GATEWAY', 'ReasonDecision', [panel, store, test]),
    }
    scenarios = []
    for name in ['add-task', 'add-xor', 'add-and', 'combined', 'unchanged-control']:
        folder = output / name
        folder.mkdir()
        (folder / 'before.bpmn').write_bytes(data)
        root = copy.deepcopy(base)
        p = root.find(tag('process'))
        staff, system = p.findall('.//' + tag('lane'))[:2]
        bridge = next(f for f in p.findall(tag('sequenceFlow'))
                      if f.get('sourceRef') == prefix + 'input' and f.get('targetRef') == prefix + 'check')
        entry = prefix + 'check'
        if name in ['add-and', 'combined']:
            node(p, 'parallelGateway', 'MasterChecksSplit', 'Run both stock adjustment master-data checks', system, gatewayDirection='Diverging')
            node(p, 'parallelGateway', 'MasterChecksJoin', 'Both validation results collected', system, gatewayDirection='Converging')
            for id, label in [('CheckWarehouse', 'Validate warehouse is still active'), ('CheckProducts', 'Validate all products are still active')]:
                node(p, 'serviceTask', id, label, system)
                flow(p, id + 'Start', 'MasterChecksSplit', id)
                flow(p, id + 'Done', id, 'MasterChecksJoin')
            node(p, 'serviceTask', 'CombineValidation', 'Aggregate validation results without changing stock or status', system)
            flow(p, 'CombineResults', 'MasterChecksJoin', 'CombineValidation')
            node(p, 'exclusiveGateway', 'MasterDecision', 'Both checks passed?', system, gatewayDirection='Diverging', default='InvalidMasters')
            flow(p, 'DecideResults', 'CombineValidation', 'MasterDecision')
            flow(p, 'ValidMasters', 'MasterDecision', prefix + 'check', 'warehouse active and all products active')
            failure_branch(p, system, merge, 'InvalidMasters', 'MasterDecision', 'InactiveMasterResponse',
                           'Prepare inactive master-data failure response',
                           'If the warehouse or any product is no longer active, prepare the failure response; '
                           'the adjustment status, version and audit stay unchanged.')
            entry = 'MasterChecksSplit'
        if name in ['add-xor', 'combined']:
            if name == 'combined':
                # Read the IDs required by both checks before the AND split;
                # avoid a direct XOR->AND connection in the local convention.
                node(p, 'serviceTask', 'CollectMasterContext', 'Read warehouse and product references for both submit checks', system)
                flow(p, 'MasterContextReady', 'CollectMasterContext', entry)
                entry = 'CollectMasterContext'
            node(p, 'exclusiveGateway', 'ReasonDecision', 'Is stock adjustment submit reason provided?', system,
                 gatewayDirection='Diverging', default='ReasonMissing')
            flow(p, 'ReasonProvided', 'ReasonDecision', entry, 'reason is not empty')
            failure_branch(p, system, merge, 'ReasonMissing', 'ReasonDecision', 'MissingReasonResponse',
                           'Prepare missing-reason failure response',
                           'If the submit reason is empty, prepare the failure response; '
                           'the adjustment status, version and audit stay unchanged.')
            entry = 'ReasonDecision'
        if name == 'add-task':
            node(p, 'userTask', 'ReasonReview', 'Enter and validate stock adjustment reason before submit', staff)
            flow(p, 'ReasonChecked', 'ReasonReview', entry)
            entry = 'ReasonReview'
        bridge.set('targetRef', entry)
        if name == 'unchanged-control':
            after = data
        else:
            diagram(root)
            route(root)
            ET.indent(root)
            after = ET.tostring(root, encoding='utf-8', xml_declaration=True)
        (folder / 'after.bpmn').write_bytes(after)
        cases = []
        if name in references:
            kind, id, files = references[name]
            cases = [{'change_type': kind, 'element_id': id, 'expected': [{'file': f, 'required_action': 'MODIFY'} for f in files]}]
        truth = json.dumps({'version': '1', 'cases': cases}, indent=2) + '\n'
        (folder / 'reference.json').write_bytes(truth.encode('utf-8'))
        requirement = ('No BPMN or software change.' if name == 'unchanged-control' else
                       'Require non-empty reason before adjustment submit.' if name in ['add-task', 'add-xor'] else
                       'At submit, revalidate active warehouse AND all active products; collect both results, reject on failure, retain state/access/version guards.' if name == 'add-and' else
                       'Require submit reason and both active-master validations. Any failure must not submit; existing state/access/version guards remain.')
        evidence = {'requirement': requirement,
                    'scope': 'one selected primary change; other changes not labelled or counted as negatives',
                    'reference_status': 'provisional source-derived diagnostic; prepared before inference, not independent ground truth',
                    'source_hashes': {f: sha((repo / f).read_bytes()) for f in [store, panel, test]},
                    'reasoning': 'Submit currently only checks DRAFT/version. Reason field exists but UI submits empty reason. '
                                 'Master active checks during create do not ensure they remain active at submit. Operations '
                                 'integration tests exercise existing submit/guards. No schema or new endpoint required.'}
        (folder / 'requirements.md').write_text('# ' + name + '\n\n' + requirement + '\n\n' + evidence['reasoning'] +
                                                '\n\nReference scope: ' + evidence['scope'] + '.\nReference status: ' +
                                                evidence['reference_status'] + '.\n', encoding='utf-8')
        (folder / 'source-review.json').write_text(json.dumps(evidence, indent=2) + '\n')
        scenarios.append({'id': case_prefix + '-' + name, 'repository_path': '../Simple-ERP', 'repository_name': 'Simple-ERP',
                          'revision': 'local-' + case_prefix,
                          'old_bpmn_path': (folder / 'before.bpmn').as_posix(), 'old_bpmn_sha256': sha(data),
                          'new_bpmn_path': (folder / 'after.bpmn').as_posix(), 'new_bpmn_sha256': sha(after),
                          'ground_truth_path': (folder / 'reference.json').as_posix(), 'ground_truth_sha256': sha(truth.encode()),
                          'truth_scope': 'complete' if name == 'unchanged-control' else 'subset'})
    manifest = {'version': '1', 'repetitions': 2, 'top_k': 10, 'label_provenance': 'single-source-review',
                'methods': ['bm25', 'semantic', 'fusion', 'hybrid'], 'scenarios': scenarios}
    (output / 'manifest.json').write_text(json.dumps(manifest, indent=2) + '\n')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--repo', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--case-prefix', default='current-staff-v3')
    a = parser.parse_args()
    build(a.repo, a.output, a.case_prefix)
