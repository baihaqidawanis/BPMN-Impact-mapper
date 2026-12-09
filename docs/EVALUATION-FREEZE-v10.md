# Evaluation v10: tests and frontend files chosen from the server plans

Status: design locked 9 December 2026 (night), before any v10 run and
before any run on the ten new held-out cases. Everything not listed here is as
in `docs/EVALUATION-FREEZE.md` (freeze v5) and the v6 to v9 freeze documents:
model, retrieval settings, profile, rule policy, scoring and harness rules.
v10 results stay in `experiments/eval-v10/` and are never mixed with earlier
results in one table.

## Why v10

v9 on its six held-out cases (`test-v9`, one run each, seed 42): mean file
F1 0.700, precision 0.667, recall 0.750; pooled 9 true positives, 5 false
positives, 3 false negatives. The four pattern cases reached 0.825, the two
ordinary cases 0.45 (`add-task-pr-cancel-holdout` 0.40,
`add-gateway-gr-reverse-holdout` 0.50). Haqi's decision for v10: add-task and
add-gateway come first, because they are the most basic BPMN changes.

The false and missed files of `test-v9` (`experiments/eval-v9/test-v9/results.md`)
fall into three classes:

- a test that reaches the planned file but never calls the planned function:
  `operations_test.go` kept for the purchasing `ReverseReceipt` change while
  `finance_test.go`, which calls it, was never offered; the same test kept for
  `add-task-pr-cancel-holdout`, whose production edits are all frontend code;
- a frontend panel of another entity: `sales-order-panel.tsx` planned for a
  finance and a purchasing change, from the Analyst's verdict, which is
  given before any server plan exists;
- missed tests: `finance_test.go` in `redo-ap-resolve-holdout` was offered
  and planned, but as VERIFY although its summary adds test cases;
  `operations-workspaces.test.tsx` in `add-task-pr-cancel-holdout` was never
  offered.

The first two classes are decided by facts the host has only after the
production files are planned: which functions the plans edit, which tests
call them, and which frontend files call routes that reach them. The Analyst
gives its verdicts before that. v10 therefore checks the tests and frontend
files against the server plans before they are planned.

Not addressed in v10: script tests that retrieval does not offer (direct
importers of a planned script add none on the development runs; transitive
importers would add tests that three development references leave out), a
test plan marked VERIFY whose steps add tests (scoring it as an edit gains
one development run and loses five), plans the Reviewer contests shown as one
line in `change-plan.md`, and `super_admin.go` in NFC.

## Changes from v9

All generic: they read exact repository facts (Go call names, Go route
registrations, script path literals, import graphs) and the file plans of the
same session. No file name, path or word of a case is used. Where a fact is
unknown (a script that calls no route, a language without an import graph),
the rule does nothing.

1. **Tests are chosen from the production plans** (`eea3ca9`,
   `RetargetTests`). It runs once all production files are planned and before
   any test is planned. The planned functions of a Go file are the
   identifiers in code spans of its plan's summary, proposed changes and
   steps, plus the plan symbol, kept only when the file declares them. A test
   *exercises* a planned file when it calls one of them directly or through one
   production function inside its static reach (a test that calls a service
   method, which calls the planned store method under another name); names a
   `package main` also calls are wiring and do not count. Then:
   - when every production edit of the revision is frontend code, RELEVANT Go
     tests are demoted;
   - a RELEVANT Go test that reaches none of the Go files its change edits (or,
     when the change edits none, the revision) is demoted;
   - when no kept test exercises a planned file, the existing test that calls
     the most planned functions directly joins the changes that edit the file
     (ranked next by calls in total, direct import, narrowest reach, path); a
     WEAK test is promoted, otherwise the host reads it with `inspect_source`
     and adds it as a VERIFY candidate, at most two new files per revision;
   - a kept Go test is demoted when every planned file of its scope that it
     reaches has planned functions it does not call while another kept test
     calls them; a test that reaches an edited file without planned
     functions, or one it exercises, stays.
2. **Frontend files are planned after the server code** (`59f70c8`,
   `ConnectFrontendTargets`). Route facts: the path literals of a script file
   (quoted strings and templates, a `${...}` hole matching any segment) are
   matched by their last segments to the HTTP routes the Go code registers
   (method prefixes, path parameters, inline route groups, one level of
   mounted routers), then the handlers' calls are followed by name for three
   steps. When the revision edits Go code and some kept frontend file reaches
   a function the server plans name (all declared functions of a planned
   file when its plan names none), a kept frontend file that reaches none of
   them is demoted: it calls other server code. When no kept frontend file
   reaches them, nothing changes, since the facts cannot tell which side
   misses the process.
3. **Plan order.** File groups are planned in the order production code,
   frontend and migrations, tests, documentation; change 2 runs before the
   first frontend group and change 1 before the first test group.

The protocol is `focused-ultra-light-v16-fast` (v9: `v15`); the source tool
identity is `agent-source-tools-v16-call-route-reach` (`93f2d1a`). Retrieval,
prompts, validators, review and model settings are unchanged. The τ and NFC
detectors are unchanged; `TestDetectionScores`, which runs them over every
stored case pair, annotates the four v10 pattern pairs with their pattern.

## Offline check on development runs

Both changes act on verdicts after the production plans, so they were
replayed on every rules-on development run with a reference and a stored
session (39 runs): `RefineTargets` on the stored decisions with the real
snapshot (the v8 and v9 rules), then change 2 with the stored Go production
plans and change 1 with the stored production plans that change 2 keeps.
Edits after replay: the stored edits, minus frontend files and tests no
longer RELEVANT, plus tests newly RELEVANT. Counting a newly RELEVANT test as
an edit is optimistic, since the Planner may still leave it at NO_ACTION; a
demoted file is never planned, so the removals are exact.

| Stored runs | n | Stored F1 (TP, FP, FN) | `RefineTargets` | + v10 (TP, FP, FN) |
|---|---:|---|---:|---|
| `test-v9` (v9) | 6 | 0.700 (9, 5, 3) | 0.700 | 0.800 (10, 3, 2) |
| `test-v8` (v8) | 12 | 0.573 (16, 19, 5) | 0.692 | 0.726 (19, 13, 2) |
| `dev-v8` (v8) | 4 | 0.768 (7, 5, 0) | 0.768 | 0.810 (7, 4, 0) |
| E3 v5 | 17 | 0.839 (29, 6, 4) | 0.851 | 0.851 (31, 9, 2) |
| All | 39 | 0.729 | 0.770 | 0.800 |

The stored column, recomputed from the stored plans with the file rule of
`eval_v5.file_scores`, gives the reported means of `test-v8` (0.573) and
`test-v9` (0.700). The `test-v9` row isolates v10, since those runs already
had the v9 rules.
Against the `RefineTargets` column, v10 changes six runs, all up, and none
down:

| Run | `RefineTargets` | + v10 | Files |
|---|---:|---:|---|
| v9 `add-gateway-gr-reverse-holdout` | 0.50 | 1.00 | `finance_test.go` (calls `ReverseReceipt`) replaces `operations_test.go` |
| v9 `add-task-pr-cancel-holdout` | 0.40 | 0.50 | `operations_test.go` dropped: every production edit is frontend |
| v8 `redo-po-issue-holdout` seed 42 | 0.50 | 0.67 | `purchase-request-panel.tsx` dropped |
| v8 `redo-po-issue-holdout` seed 44 | 0.50 | 0.67 | `purchase-request-panel.tsx` dropped |
| v8 dev `redo` | 0.50 | 0.67 | `sales-order-panel.tsx` dropped |
| v8 `nfc-ap-invoice-holdout` seed 42 | 0.50 | 0.57 | `store_test.go` dropped |

In E3 `redo-holdout` the v9 discovery adds `handler_test.go` and v10 swaps
it for `operations_test.go`, both outside the reference (F1 0.40 either way).

The guard of change 2 (nothing changes when no kept frontend file is
connected) has a cost. Without it, E3 `redo` seed 44 lost its correct
purchase request panel, because its wrong store plan named `IssueOrder`, and
v9 `redo-ap-resolve-holdout` dropped its false `sales-order-panel.tsx`. With
the guard neither run changes. `sales-order-panel.tsx` also stays in v9
`add-task-pr-cancel-holdout`, whose revision edits no Go code, so change 2
does not apply.

The commit message of `59f70c8` gave 0.729 to 0.767 because its replay did
not count the tests the v9 discovery adds; the table counts them in both
columns.

## Cases

**Test (held-out).** Ten Simple-ERP cases built in `5a4cd21`
(`experiments/tools/build_holdout_v10.py`), before any v10 code change, from
Level 3 processes no earlier case used in any role. `before.bpmn` is a byte
copy, `bpmn-check` is clean, and E1 detects the four patterns with no false
pattern on the other cases. Five of the nine cases with a reference are
add-task or add-gateway, in several modules and layers.

| Case | Diagram | Kind | Reference files (symbol) |
|---|---|---|---|
| `add-task-adj-review-note-holdout` | Supervisor inventory L3 adjustment review | new user task (E3 shape) | `inventory-adjustment-panel.tsx`, inventory `store.go` (`Store.TransitionAdjustment`), `operations_test.go` |
| `add-task-ap-invoice-void-confirm-holdout` | Supervisor P2P L3 AP invoice void | new user task, frontend | `finance-workspace.tsx`, `frontend/tests/finance-workspace.test.tsx` |
| `add-task-master-create-audit-holdout` | Super Admin master data L3 create | new service task | masterdata `store.go` (`Store.Create`), `readiness_regression_test.go` |
| `add-gateway-ap-payment-void-period-holdout` | Supervisor P2P L3 AP payment void | new gateway and task | finance `store.go` (`Store.VoidSupplierPayment`), `finance_test.go` |
| `add-gateway-master-code-format-holdout` | Supervisor master data L3 create | new gateway and task | masterdata `domain/entity.go` (`NewRecord`), `domain/entity_test.go` |
| `skip-delivery-reverse-holdout` | Supervisor inventory L3 delivery reversal | skip, R1 | sales `store.go` (`Store.ReverseDelivery`), `finance_test.go` |
| `redo-settings-timezone-holdout` | Super Admin master data L3 settings update | redo, R2 | masterdata `domain/settings.go` (`OrganizationSettings.Validate`), `domain/settings_test.go` |
| `switch-ap-match-rounding-holdout` | Supervisor P2P L3 AP invoice match | switch, R3 | finance `domain/finance.go` (`ExactMatch`), `domain/finance_test.go` |
| `nfc-ap-payment-post-void-route-holdout` | Supervisor P2P L3 AP payment post | stored-route NFC | finance `store.go` (`Store.PostSupplierPayment`, `Store.VoidSupplierPayment`), `finance_test.go` |
| `unchanged-inv-movements-control` | Staff inventory L3 stock movements | control | none |

References follow the v9 convention: the files to edit plus the existing test
that runs the changed code. `add-task-adj-review-note-holdout` has the shape
of the E3 add-task case (panel, store, integration test) in another process
and role; `add-task-ap-invoice-void-confirm-holdout` lists its frontend test,
so its file F1 counts that test. Three cases put the change in a domain
function with a unit test next to it, a layer no v9 case used.

The same assessor wrote the held-out cases and the v10 code in one session.
The cases were committed first (22:31), the v10 changes after (`eea3ca9`
22:55, `59f70c8` 23:05), and they come from the stored development runs
above. No stored analysis matches the inputs of a v10 case (50 analyses in
`.data` checked on 9 December, 23:15). The reference file lists were printed
again while this document was written; no Mapper code changed after that
print.

**Development.** The six v9 held-out cases, the four v8 held-out cases, the
four v8 development cases and the E3 cases, through their stored runs. No
development block is run for v10.

## Run list

Ten runs, one per case, seed 42, pattern rules on. Backend, from the
repository root (data directory `.data`), with the SSH tunnel to the lab model
open:

    bin\mapper-server-v10.exe --agent-url http://127.0.0.1:11435 --agent-model qwen3.5:35b-a3b-q4_K_M --agent-profile coding --agent-fold-retargets --agent-seed 42 --pattern-rules on

`bin/mapper-server-v10.exe` is a clean build of `freeze-eval-v10`
(`vcs.modified=false`). Per case: Mapping in Product mode (BPMN-context-aware
hybrid), Top 10, repository `C:\Simple-ERP`, old BPMN `before.bpmn` and new
BPMN `after.bpmn` of the case folder in
`experiments/simple-erp/poc-patterns-v10/`; then Planning with Ultra Light,
Fast, all changes. The control needs Mapping only: a diff without a BPMN
change starts no planning and is recorded as NO_CHANGE.

Two ways to run, both through the API the web uses:

- `python -B experiments/tools/eval_v10.py run` checks the binary, starts a
  copy of it on port 18080 with the flags above, runs the cases without a row
  in `experiments/eval-v10/test-v10/runs.csv` in case order, then stops the
  copy and unloads the model;
- from the web, as in v9; `eval_v10.py collect` then finds the runs in
  `.data` and maps each to its case by the uploaded BPMN.

`score` and `blind` then work as in E3. Harness rules: a session stopped by
the model connection does not count and the case is run again; when a case
has more than one finished session, the first one counts; a run that ends
without a plan scores F1 0.

## Outcome and next step (written before any v10 run)

Primary outcome: whole-plan file precision, recall and F1 per run
(METHODOLOGY.md, `eval_v5.file_scores`), their means over the nine cases with
a reference, pooled true and false positives and false negatives, and the
false edit of the control. Secondary: the Change Plan rubric (METHODOLOGY.md,
100 points) and critical errors, graded on blind copies with the E3 protocol.
Claude's reading of each plan after the runs is a development note, not a
blind grade.

v10 is reported as an improvement over v9 if, on `test-v10`, the mean file
F1 over the nine cases with a reference is above the `test-v9` mean (0.700)
and the control has no false edit; otherwise v10 is reported as a negative
result. The five add-task and add-gateway cases are also reported as their
own mean, beside the 0.45 of the two v9 ordinary cases; that comparison is
descriptive and does not change the rule.

There is no v9 arm on these cases, so `test-v10` does not show that v10
beats v9 on the same input; the replay above is the only paired evidence,
and it is offline and file level. Either way the ten cases then become
development cases, and a v11 is judged on new held-out cases written and
committed before its code changes.

## Change control

No code, prompt or parameter change after the first `test-v10` run starts. A
fix found from these runs belongs to v11. A reference correction is allowed
only before any result of that case is read and is recorded here with its
reason.

## Result (10 December 2026, after midnight)

All ten cases ran between 9 December 23:20 and 10 December 00:17 through
`eval_v10.py run` (Claude, with the tunnel Haqi had opened; the lab GPU had no
model loaded at the start), seed 42, every run valid by provenance
(`experiments/eval-v10/test-v10/results.md`).

| Case | File P | File R | File F1 |
|---|---:|---:|---:|
| `add-task-adj-review-note-holdout` | 1.00 | 1.00 | 1.00 |
| `add-task-master-create-audit-holdout` | 1.00 | 1.00 | 1.00 |
| `add-task-ap-invoice-void-confirm-holdout` | 1.00 | 0.50 | 0.67 |
| `add-gateway-ap-payment-void-period-holdout` | 1.00 | 0.50 | 0.67 |
| `add-gateway-master-code-format-holdout` | 0.33 | 1.00 | 0.50 |
| `skip-delivery-reverse-holdout` | 1.00 | 1.00 | 1.00 |
| `nfc-ap-payment-post-void-route-holdout` | 0.67 | 1.00 | 0.80 |
| `redo-settings-timezone-holdout` | 0.00 | 0.00 | 0.00 |
| `switch-ap-match-rounding-holdout` | 0.00 | 0.00 | 0.00 |
| `unchanged-inv-movements-control` | no false edit (NO_CHANGE) | | |

Mean over the nine cases with a reference: precision 0.667, recall 0.667,
F1 0.626; pooled 13 true positives, 8 false positives, 6 false negatives. By
the rule above (F1 above 0.700 and no false edit on the control) v10 is
reported as a negative result. The five add-task and add-gateway cases reach
a mean F1 of 0.767 (v9 ordinary cases 0.45), with no false file in four of
them; the four pattern cases reach 0.45 (v9: 0.825).

Development findings for v11, from the plans and sessions:

- the redo and switch cases put the change in a domain function, a layer no
  earlier case used, and both lost it inside the host, not in retrieval
  (corrected 10 December after reading the checkpoints; the first version of
  this list said retrieval never offered the redo file). In the redo,
  retrieval ranked `domain/settings.go` fifth (`OrganizationSettings.Validate`,
  the timezone check line), but the Ultra Light seed selection
  (`seedCandidatesWithContext`: three files plus one per missing role) gave
  the Analyst the postgres `settings.go`, ranked fourth, as the one backend
  file and kept the domain file in reserve; the reserve batch only adds roles
  no plan covers, so the domain file was never judged, and its test was then
  demoted as reaching no planned file. In the switch, `domain/finance.go` was
  seeded, RELEVANT and planned (MODIFY in the session draft), but the export of
  the NEEDS_REVIEW session (`PartialPlan`) validates each proposal again with
  `sessionCallerCatalog`, which has no import-graph reach; the switch domain
  rule then found no production caller for the plan's empty symbol and
  withheld the proposal ("no production callers in the call graph"), although
  the live validation with the snapshot had accepted it;
- `add-gateway-master-code-format-holdout` found the domain rule and its test
  but also planned the HTTP handler, the store, the panel and an integration
  test (four false files);
- tests left out by the Planner or by retrieval: `finance_test.go` planned
  NO_ACTION in the payment void gateway; the frontend test of the invoice void
  confirmation never offered;
- the NFC plan also edited the purchasing store (one false file) and took
  15.9 minutes, against 2 to 7 for the other cases.
