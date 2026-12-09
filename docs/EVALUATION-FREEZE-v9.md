# Evaluation v9: tests chosen by what they exercise, redo and NFC plans kept to their contract

Status: design locked 9 December 2026, before any v9 run and before any run
on the seven new held-out cases. Everything not listed here is as in
`docs/EVALUATION-FREEZE.md` (freeze v5) and the v6 to v8 freeze documents:
model, retrieval settings, profile, rule policy, scoring and harness rules.
v9 results stay in `experiments/eval-v9/` and are never mixed with earlier
results in one table.

## Why v9

v8 on its four held-out cases (`test-v8`, 12 runs): mean file F1 0.573,
pooled recall 16/21 and precision 16/35. On the four E3 pattern cases
(`dev-v8`) it reached 0.768 against 0.833 for the stored E3 v5 runs, so the
development guard of v8 failed. Reading the stored E3 v5, `test-v8`,
`dev-v8` and Simple-Cuti runs gave these failure classes:

- false files: a server store in a version redo given "a distinct stale
  error" (six plans); in NFC, the HTTP handler and its test, code that never
  reads the stored choice (about eight plans); a test kept for a BPMN change
  whose production files it does not reach, because another change planned a
  file it reaches; frontend tests of another screen, never judged because no
  script test had reach facts;
- missed files: the existing test that runs a planned file when retrieval
  never offered it (`readiness_regression_test.go` in three `test-v8` skip
  runs; Simple-Cuti `service_test.go`).

Not addressed in v9: a wrong-entity frontend panel offered by retrieval, a
store of another module planned in a finance NFC, `super_admin.go`, and tests
the Planner leaves at NO_ACTION.

## Changes from v8

All generic: they read exact repository facts (Go and script import graphs,
tsconfig and jsconfig path aliases, Go call names) or the BPMN contract of
the τ and NFC detectors, the only rule-based parts allowed. No file name,
path or word of a case is used. Where a fact is unknown (a language without
an import graph, an end-to-end test), the rule does nothing.

1. **A test is judged by its own BPMN change** (`e2d1fd0`). A RELEVANT test
   is demoted in a change when its static reach holds none of the production
   files that stay RELEVANT in that change; a change without such a file
   still compares with the whole revision (the v8 rule).
2. **Script tests get reach facts** (`923f55b`). The import graph of
   JavaScript and TypeScript files follows relative specifiers and the
   `paths` and `baseUrl` of the nearest `tsconfig.json` or `jsconfig.json`.
   A test reaches the non-test scripts it imports, directly or through other
   modules; a test that imports no script of the snapshot stays unknown.
3. **A planned file gets the existing test that calls it** (`42dc0d8`). When
   no test offered to the Analyst reaches a planned Go production file, file
   planning adds one from the import graph: a test that reaches the file and
   calls one of its functions or methods other than the names a `package
   main` also calls (constructors, route registration). Ranked by: calls the
   planned symbol, same package or direct import, narrowest reach, path. The
   host reads it with `inspect_source`; it joins the bundle as a VERIFY
   candidate paired with the file and is RELEVANT where the file is; the
   Planner decides the edit. At most two per revision; script tests are not
   discovered.
4. **A version redo keeps the server's single failure answer** (`4cfc95f`, τ
   rule). In a redo that re-enters a user step after a version conflict and
   adds no check, a server MODIFY or ADD whose step names the version or
   staleness and gives it an answer of its own (a specific or distinct
   error, code or status, a new error, an error named after staleness, or
   telling staleness apart) is rejected, with a request for NO_CHANGE unless
   source shows the record cannot be read again. Clients, tests,
   documentation and redos with a new check are not judged.
5. **An NFC decision sits where the record is changed** (`617bc96`, NFC
   rule). The Planner line and Analyst guidance say that the stored choice is
   read in the code that loads and changes the record in the later request,
   inside the transaction of its write; code in front of it that never reads
   the record keeps its checks unless source shows it does not hand over
   something the decision needs, such as the actor's role.

The protocol is `focused-ultra-light-v15-fast` (v8: `v14`). Retrieval,
query bridge, paired files and model settings are unchanged.

## Offline check on development runs

Changes 1 to 3 act on the Analyst's stored verdicts, so they were replayed on
every stored development run with a reference and a session checkpoint
(`RefineTargets` on the stored decisions with the real snapshot). Edits after
replay: the stored edits, minus files no longer RELEVANT in any change, plus
files newly RELEVANT. Counting a newly RELEVANT test as an edit is
optimistic, since the Planner may still leave it at NO_ACTION. Changes 4 and
5 act through the model and have only unit tests.

| Stored runs | n | Stored F1 (P, R) | Change 1 | + change 2 | + change 3 (P, R) |
|---|---:|---|---:|---:|---|
| `test-v8` (v8) | 12 | 0.573 (0.56, 0.75) | 0.601 | 0.609 | 0.692 (0.65, 0.88) |
| `dev-v8` (v8) | 4 | 0.768 (0.68, 1.00) | 0.768 | 0.768 | 0.768 (0.68, 1.00) |
| E3 v5 | 16 | 0.829 (0.84, 0.89) | 0.842 | 0.842 | 0.842 (0.83, 0.95) |
| Simple-Cuti v5 | 4 | 0.308 (0.33, 0.29) | 0.308 | 0.333 | 0.408 (0.50, 0.42) |
| Simple-Cuti v7 | 4 | 0.368 (0.38, 0.37) | 0.368 | 0.368 | 0.368 (0.38, 0.37) |

The E3 v5 and Simple-Cuti v5 runs predate v8, so their "change 1" column
also holds the v8 coverage promotion (`7349291`); only the `test-v8` and
`dev-v8` columns isolate v9. Change 3 added `readiness_regression_test.go` in
the three `test-v8` skip runs and `service_test.go` in one Simple-Cuti run,
all reference files. Before the wiring rule it also added an HTTP handler
test that calls only route registration (Simple-Cuti, four runs) and one that
calls nothing of the file (E3 `add-xor`); with the rule it adds neither.

## Cases

**Test (held-out).** Seven Simple-ERP cases built in `735fb10`
(`experiments/tools/build_holdout_v9.py`), before any v9 code change, from
Level 3 processes no earlier case used in any role. `before.bpmn` is a byte
copy, `bpmn-check` is clean, and E1 detects the four patterns with no false
pattern on the other three.

| Case | Diagram | Kind | Reference files (symbol) |
|---|---|---|---|
| `skip-po-cancel-holdout` | Supervisor P2P L3 PO cancel | skip, R1 | purchasing `store.go` (`Store.CancelOrder`), `operations_test.go` |
| `redo-ap-resolve-holdout` | Staff P2P L3 supplier invoice resolve | redo, R2 | finance `store.go` (`Store.ResolveSupplierInvoice`), `finance_test.go` |
| `switch-adj-post-holdout` | Staff inventory L3 adjustment post | switch, R3 | inventory `store.go` (`Store.PostAdjustment`), `operations_test.go` |
| `nfc-adj-create-holdout` | Staff inventory L3 adjustment create | stored-route NFC | inventory `store.go` (`Store.CreateAdjustment`, `Store.TransitionAdjustment`), `operations_test.go` |
| `add-task-pr-cancel-holdout` | Staff P2P L3 PR cancel | new task and label | `purchase-request-panel.tsx`, `frontend/tests/operations-workspaces.test.tsx` |
| `add-gateway-gr-reverse-holdout` | Supervisor P2P L3 GR reversal | new gateway and task | purchasing `store.go` (`Store.ReverseReceipt`), `finance_test.go` |
| `unchanged-inv-balances-control` | Staff inventory L3 stock balances | control | none |

References follow the v8 convention: the files to edit plus the existing test
that runs the changed code. No E3 reference lists a frontend test: the redo
cases list the panel only ("test paths are assessed in the plan rubric",
their reference notes), and the add-task cases list the panel with the
backend files and the backend test. `add-task-pr-cancel-holdout` lists its
frontend test, so its file F1 counts that test, unlike E3. The book states
this difference.

The same assessor wrote the held-out cases and the v9 code in one session;
the cases were committed first, the v9 changes come from the stored
development runs above, and no Mapper analysis of a v9 case exists (no stored
analysis matched their inputs on 9 December). The reference file lists were
printed again while this document was written; one code change came after
that print, the narrowing of "new" in the cue of change 4 (now in
`4cfc95f`), made from the guard's own pattern so that a step writing a
record's new status is not read as an error answer. It uses no word of a
case.

**Development.** The four v8 held-out cases, the ten E3 cases and the four
Simple-Cuti cases, through their stored runs. No development block is run for
v9.

## Run list

Seven runs, one per case, seed 42, pattern rules on, run by Haqi from the
web, as a user would. Backend, from the repository root (data directory
`.data`), with the SSH tunnel to the lab model open:

    bin\mapper-server-v9.exe --agent-url http://127.0.0.1:11435 --agent-model qwen3.5:35b-a3b-q4_K_M --agent-profile coding --agent-fold-retargets --agent-seed 42 --pattern-rules on

`bin/mapper-server-v9.exe` is a clean build of `freeze-eval-v9`
(`vcs.modified=false`). Frontend: `npm run dev` in `web/`. Per case:
Mapping in Product mode (BPMN-context-aware hybrid), Top 10, repository
`C:\Simple-ERP`, old BPMN `before.bpmn` and new BPMN `after.bpmn` of the case
folder in `experiments/simple-erp/poc-patterns-v9/`; then Planning with Ultra
Light, Fast, all changes. The control needs Mapping only: a diff without a
BPMN change starts no planning and is recorded as NO_CHANGE.

`python -B experiments/tools/eval_v9.py collect` finds the runs in `.data`,
maps each to its case by the uploaded BPMN and links its plan through the
running server; `score` and `blind` then work as in E3. Harness rules: a
session stopped by the model connection does not count and the case is run
again (Resume or a new session); when a case has more than one finished
session, the first one counts; a run that ends without a plan scores F1 0.

## Outcome and next step (written before any v9 run)

Primary outcome: whole-plan file precision, recall and F1 per run
(METHODOLOGY.md, `eval_v5.file_scores`), their means over the six cases with
a reference, pooled true and false positives and false negatives, and the
false edit of the control. Secondary: the Change Plan rubric (METHODOLOGY.md,
100 points) and critical errors, graded on blind copies with the E3 protocol.
Claude's reading of each plan after the runs is a development note, not a
blind grade.

There is no v8 arm on these cases, so `test-v9` does not show that v9 beats
v8 on the same input; the v8 held-out numbers come from other cases. The
replay above is the only paired evidence, and it is offline and file level.
v9 is reported as an improvement over v8 if, on `test-v9`, the mean file F1
over the six cases with a reference is above the `test-v8` mean (0.573) and
the control has no false edit; otherwise v9 is reported as a negative
result. Either way the seven cases then become development cases, and a v10
is judged on new held-out cases written and committed before its code
changes.

## Run list change (9 December 2026, evening)

Before any v9 run, Haqi asked Claude to run the four pattern cases first
(`skip-po-cancel-holdout`, `redo-ap-resolve-holdout`,
`switch-adj-post-holdout`, `nfc-adj-create-holdout`) and to check them
against their references. They run through the same API the web uses (Mapping
hybrid, Top 10; Planning Ultra Light, Fast, all changes), with a copy of
`bin/mapper-server-v9.exe` and the flags above, recorded by `eval_v5.cmd_run`
in `experiments/eval-v9/test-v9/runs.csv`. The three other cases stay in the
run list and may be run later the same way or from the web; the outcome rule
then reads over the cases that were run, and the book states which.

## Change control

No code, prompt or parameter change after the first `test-v9` run starts. A
fix found from these runs belongs to v10. A reference correction is allowed
only before any result of that case is read and is recorded here with its
reason.

## Result (9 December 2026, night)

All seven cases ran on 9 December between 21:00 and 22:30 (four pattern
cases, then the other three after Haqi's go-ahead), seed 42, every run valid
by provenance (`experiments/eval-v9/test-v9/results.md`).

| Case | File P | File R | File F1 |
|---|---:|---:|---:|
| `skip-po-cancel-holdout` | 1.00 | 1.00 | 1.00 |
| `switch-adj-post-holdout` | 1.00 | 1.00 | 1.00 |
| `nfc-adj-create-holdout` | 0.67 | 1.00 | 0.80 |
| `redo-ap-resolve-holdout` | 0.50 | 0.50 | 0.50 |
| `add-gateway-gr-reverse-holdout` | 0.50 | 0.50 | 0.50 |
| `add-task-pr-cancel-holdout` | 0.33 | 0.50 | 0.40 |
| `unchanged-inv-balances-control` | no false edit (NO_CHANGE) | | |

Mean over the six cases with a reference: precision 0.667, recall 0.750,
F1 0.700; pooled 9 true positives, 5 false positives, 3 false negatives.
By the rule above (F1 above 0.573 and no false edit on the control) v9 is
reported as an improvement over v8, on different cases than `test-v8`.

The pattern cases reach a mean F1 of 0.825, the two ordinary cases 0.45.
Misses seen in the plans, carried to v10 as development findings:
`sales-order-panel.tsx` planned for a purchasing and a finance change; a test
that reaches the planned store but never calls the planned function
(`operations_test.go`) kept while the test that calls it (`finance_test.go`)
was never offered; a frontend test not offered; a test plan marked VERIFY
whose steps add tests; and plans the Reviewer contests shown as one line in
`change-plan.md`, so their steps are missing from the Markdown. Claude's
non-blind rubric reading of the four pattern plans: skip 95, switch 90, redo
65, NFC 60.
