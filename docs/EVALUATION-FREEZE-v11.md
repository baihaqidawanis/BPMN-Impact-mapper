# Evaluation v11: domain functions in the pattern cases

Status: design locked 10 December 2026 (early morning), before any v11 run on
the eight new held-out cases. Everything not listed here is as in
`docs/EVALUATION-FREEZE.md` (freeze v5) and the v6 to v10 freeze documents:
model, retrieval settings, profile, rule policy, scoring and harness rules.
v11 results stay in `experiments/eval-v11/` and are never mixed with earlier
results in one table.

## Why v11

v10 on its nine held-out cases with a reference (`test-v10`, one run each,
seed 42): mean file F1 0.626, precision 0.667, recall 0.667; pooled 13 true
positives, 8 false positives, 6 false negatives. The five add-task and
add-gateway cases reached 0.767, the four pattern cases 0.45 (skip 1.00, NFC
0.80, redo 0.00, switch 0.00). Haqi's decision for v11: the four patterns
(skip, redo, switch, NFC) come first.

The redo and switch cases put the change in a domain function, and both lost
it inside the host (`9e92bc5`, from the stored checkpoints):

- switch: the Planner child of `domain/finance.go` validated its plan with the
  import graph and recorded the production-reach fact in its own session. The
  run took the plan over but not the fact, so the export of the NEEDS_REVIEW
  session, which has no import graph, withheld the plan ("no production
  callers");
- redo: the Ultra Light seed selection gave the Analyst the domain test
  `settings_test.go` (rank 1) and the postgres `settings.go`, and left the
  domain rule `settings.go` (`OrganizationSettings.Validate`, rank 4 and 5)
  in reserve, where it was never judged.

Keeping the child's fact in the run (change 1 below) makes the v10 NFC run
export one more file: a MODIFY of `Invoice.ApplyPayment` in
`domain/finance.go`, a method only tests call. The guard against editing such
a method reads `find_callers` observations, which the fast strategy never
makes, and the import graph decides reach per package, so the plan passed.

Not addressed in v11: the over-scoped plan of
`add-gateway-master-code-format-holdout` (handler, store, panel and
integration test), the frontend test never offered in
`add-task-ap-invoice-void-confirm-holdout`, `finance_test.go` planned
NO_ACTION in `add-gateway-ap-payment-void-period-holdout`, and the false
purchasing store and 15.9-minute run of the v10 NFC case (the plan takes the
goods receipt reversal of the purchasing store for the payment void; the
cross-submodule check lets it pass because `Receipt` shares a word prefix with
the case's `ReturnPaymentReceipt` step). Also not addressed: a plan the
Planner marks VERIFY although its proposed changes edit the file. Counting
such plans as edits would add 1 true and 15 false files over the 29 stored
v8 to v10 runs with a plan, so the host keeps the Planner's action.

## Changes from v10

All generic: they read exact repository facts (Go declarations and
identifiers, the import graph) and the sessions of the same run. No file
name, path or word of a case is used.

1. **Reach facts of planner children are kept** (`a087ce1`). A child session
   records the domain targets production reaches when its plans are
   validated. `planFileTarget`, the same-file consolidation, the review fix
   path and the full-repository batches now copy those facts into the run
   that takes the child's plans over, so the export validates a plan as the
   live run did.
2. **No runtime edit of a domain method only tests call** (`97177be`). The
   snapshot reports whether Go production code names an identifier outside
   the declarations of functions and methods (any use of the name counts,
   since names are not resolved to types; a production file that does not
   parse leaves the fact unknown). The plan scope validator rejects a MODIFY
   or ADD of a function or method that a domain file declares when no
   production code names it. The source tool identity is
   `agent-source-tools-v17-name-use`.
3. **A seeded domain test brings its package** (`2698474`). When the default
   seed selection holds a unit test of a domain package but no production
   file of that package, it adds the top-ranked production file of the
   package directory among the candidates, when production reaches it. The
   switch and NFC selections already seed a reached domain owner before its
   tests.
4. **The paired domain files are read** (`5aba774`, `954f3f5`). The
   per-role source reads before the Analyst (four tools) usually go to the
   other seeds, so the pair of change 3 reached the Analyst and the Planner
   as retrieval excerpts only, and the plan scope validator allows an edit
   only with source evidence: the first development run of the v10 redo
   case planned the right rule in `domain/settings.go` as VERIFY. The
   precollection now also inspects, beyond the per-role reads, each seeded
   domain production file and unit test whose directory holds both.

The protocol is `focused-ultra-light-v17-fast` (v10: `v16`). Retrieval,
prompts, review and model settings are unchanged. The τ and NFC detectors are
unchanged; `TestDetectionScores` annotates the seven v11 pattern pairs with
their pattern (`2831a4b`).

## Development check

**Offline, on the 31 stored evaluation sessions of v8 to v10** (twelve
`test-v8`, four `dev-v8`, six `test-v9` and nine `test-v10` runs; the commit
messages of the first three changes say 30).

- Change 1, replayed by exporting each stored session again with the facts
  its children recorded: two exports change. The v10 switch run gains
  `domain/finance.go` (file F1 0.00 to 0.40); the v10 NFC run gains the
  `Invoice.ApplyPayment` plan (0.80 to 0.67). The other 29 exports are
  unchanged.
- Change 2: two domain plans in the 31 sessions name a symbol. The v10
  master-code-format plan edits `NewRecord`, which `service.go` calls, and
  the v10 NFC plan edits `Invoice.ApplyPayment`, which no production code
  names. On the Simple-ERP snapshot the fact agrees with a text search for
  six finance and master data functions.
- Change 3, replayed on the seed selection of every change with the
  Simple-ERP import graph: six changes get another seed. Both changes of the
  v10 redo case gain `domain/settings.go`; four NFC changes that fell through
  to the default selection gain `domain/finance.go`, which the Analyst of
  those runs had already judged in another change (RELEVANT in the v10 NFC
  run, REJECT in the three v8 `nfc-ap-invoice-holdout` runs). The
  alternative, seeding the top reached domain owner whenever none is seeded,
  would also add `domain/finance.go` to two add-gateway cases and one redo
  case whose references hold no domain file.
- Change 4, replayed on the precollection of every change after change 3:
  both changes of the v10 redo case get two more reads
  (`domain/settings.go` and `domain/settings_test.go`), and the
  `RejectInvoiceMatchDone` change of the three v8 `nfc-ap-invoice-holdout`
  runs gets one (`domain/finance.go`, whose `ExactMatch` the match service
  calls; its test was already read). In those v8 runs the Analyst rejected
  `domain/finance.go` in the other change, and a domain test that reaches no
  edited file is demoted by the test retargeting. Reading source for every RELEVANT candidate
  without it instead was rejected: in the stored plans that rule would reach
  27 plan entries outside the references and 4 inside.

**Through the API, on the four v10 pattern cases** (development since
`test-v10` was scored), with development builds (not a freeze), seed 42,
pattern rules on, the same flags and API path as the run list below. One run
per build; `.data/dev-v11`, `dev-v11b` and `dev-v11c`.

| Case | Build | Status | File F1 | Note | v10 |
|---|---|---|---:|---|---:|
| skip | `2698474` | COMPLETE | 1.00 | | 1.00 |
| switch | `2698474` | NEEDS_REVIEW | 0.40 | gains `domain/finance.go`; false finance store and integration `finance_test.go` | 0.00 |
| NFC | `2698474` | NEEDS_REVIEW | 0.40 | loses the integration `finance_test.go`, gains `operations_test.go` | 0.80 |
| redo | `2698474` | NEEDS_REVIEW | 0.00 | `domain/settings.go` seeded and planned, as VERIFY | 0.00 |
| redo | `5aba774` | NEEDS_REVIEW | 0.67 | rule MODIFY, its test VERIFY | 0.00 |
| redo | `954f3f5` | NEEDS_REVIEW | 1.00 | rule and test MODIFY | 0.00 |

The NFC drop is not from the v11 code. The candidates, the seeds, the Analyst
inputs and outputs and the input of the Planner of the finance store are byte
for byte those of the v10 run. That Planner this time also named
`PostSupplierPayment`, which `operations_test.go` calls, so the test
retargeting kept `operations_test.go` and added no caller of the void
functions (in v10 it demoted `operations_test.go` and added the integration
`finance_test.go`). The same input gives a different plan between runs, which
one run per case cannot separate from a change. Change 4 alters no input of
the skip, switch and NFC cases (replay above), so they were not run again.

## Cases

**Test (held-out).** Eight Simple-ERP cases built in `2831a4b`
(`experiments/tools/build_holdout_v11.py`) before any v11 code change, from
Level 3 processes no earlier case used in any role. `before.bpmn` is a byte
copy, `bpmn-check` is clean, and E1 detects each annotated pattern with no
pattern on the control. Since Haqi's focus is the four patterns, the seven
unused mutating processes carry pattern cases, two for each of redo, switch
and NFC.

| Case | Diagram | Kind | Reference files (symbol) |
|---|---|---|---|
| `skip-adj-cancel-repeat-holdout` | Staff inventory L3 adjustment cancel | skip, R1 | inventory `store.go` (`Store.TransitionAdjustment`), `operations_test.go` |
| `redo-pr-create-duplicate-product-holdout` | Staff P2P L3 purchase request create | redo, R2 | purchasing `store.go` (`Store.CreateRequest`), `operations_test.go` |
| `redo-gr-cancel-reason-length-holdout` | Staff P2P L3 goods receipt cancel | redo, R2 | purchasing `store.go` (`Store.CancelReceipt`), `operations_test.go` |
| `switch-pr-copy-active-lines-holdout` | Staff P2P L3 purchase request copy | switch, R3 | purchasing `store.go` (`Store.CopyRequest`), `operations_test.go` |
| `switch-adj-reverse-approver-holdout` | Supervisor inventory L3 adjustment reversal | switch, R3 | inventory `store.go` (`Store.ReverseAdjustment`), `operations_test.go` |
| `nfc-po-convert-issue-route-holdout` | Staff P2P L3 purchase order convert | stored-route NFC | purchasing `store.go` (`Store.ConvertToOrder`, `Store.IssueOrder`), `operations_test.go` |
| `nfc-gr-post-reverse-route-holdout` | Supervisor P2P L3 goods receipt post | stored-route NFC | purchasing `store.go` (`Store.PostReceipt`, `Store.ReverseReceipt`), `finance_test.go` |
| `unchanged-master-list-control` | Supervisor master data L3 master list | control | none |

References follow the v9 convention: the files to edit plus the existing test
that runs the changed code; each `reference-notes.md` cites the source lines.
No v11 reference holds a domain file: the four v11 changes come from the
v10 development cases, where three references do. On these cases the changes
cannot add a true positive (changes 1, 3 and 4 can only add domain files,
change 2 can only remove them), so the cases test whether the pattern
handling holds on new processes and whether the changes add false files.

The same assessor wrote the held-out cases and the v11 code in one session.
The cases were committed first (01:58), the v11 changes after (`a087ce1`
02:15, `97177be` 02:19, `2698474` 02:24, `5aba774` 03:01, `954f3f5` 03:08),
and they come from the stored development runs and the v10 cases above. No
stored analysis has the new BPMN of a v11 case (60 analyses in
`.data/analyses` checked on 10 December, 03:14).

## Run list

Eight runs, one per case, seed 42, pattern rules on. Backend, from the
repository root (data directory `.data`), with the SSH tunnel to the lab model
open:

    bin\mapper-server-v11.exe --agent-url http://127.0.0.1:11435 --agent-model qwen3.5:35b-a3b-q4_K_M --agent-profile coding --agent-fold-retargets --agent-seed 42 --pattern-rules on

`bin/mapper-server-v11.exe` is a clean build of `freeze-eval-v11`
(`vcs.modified=false`). Per case: Mapping in Product mode (BPMN-context-aware
hybrid), Top 10, repository `C:\Simple-ERP`, old BPMN `before.bpmn` and new
BPMN `after.bpmn` of the case folder in
`experiments/simple-erp/poc-patterns-v11/`; then Planning with Ultra Light,
Fast, all changes. The control needs Mapping only.

`python -B experiments/tools/eval_v11.py run` checks the binary, starts a
copy of it on port 18080 with the flags above, runs the cases without a row
in `experiments/eval-v11/test-v11/runs.csv` in case order, then stops the
copy and unloads the model. A web run is found by `eval_v11.py collect`, as
in v10. `score` and `blind` then work as in E3. Harness rules: a session
stopped by the model connection does not count and the case is run again;
when a case has more than one finished session, the first one counts; a run
that ends without a plan scores F1 0.

## Outcome and next step (written before any v11 run)

Primary outcome: whole-plan file precision, recall and F1 per run
(METHODOLOGY.md, `eval_v5.file_scores`), their means over the seven cases with
a reference, pooled true and false positives and false negatives, and the
false edit of the control. Secondary: the Change Plan rubric (METHODOLOGY.md,
100 points) and critical errors, graded on blind copies with the E3 protocol.
Claude's reading of each plan after the runs is a development note, not a
blind grade.

v11 is reported as an improvement over v10 if, on `test-v11`, the mean file
F1 over the seven cases with a reference is above the `test-v10` mean (0.626)
and the control has no false edit; otherwise v11 is reported as a negative
result. The mean of each pattern is also reported beside the v10 pattern
cases (skip 1.00, redo 0.00, switch 0.00, NFC 0.80; mean 0.45) and the v9
pattern cases (mean 0.825); that comparison is descriptive and does not change
the rule.

There is no v10 arm on these cases, so `test-v11` does not show that v11
beats v10 on the same input; the development check above is the only paired
evidence. Either way the eight cases then become development cases, and a
v12 is judged on new held-out cases written and committed before its code
changes.

## Change control

No code, prompt or parameter change after the first `test-v11` run starts. A
fix found from these runs belongs to v12. A reference correction is allowed
only before any result of that case is read and is recorded here with its
reason.
