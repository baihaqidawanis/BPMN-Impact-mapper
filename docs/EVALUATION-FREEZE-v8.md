# Evaluation v8: the planner receives and reads what retrieval found

Status: design locked 8 December 2026, before any v8 run and before any run
on the two new held-out cases. Everything not listed here is as in
`docs/EVALUATION-FREEZE.md` (freeze v5) and the v6 and v7 freeze documents:
model, retrieval settings, profile, rule policy, scoring and harness rules.
v8 results stay in `experiments/eval-v8/` and are never mixed with earlier
results in one table.

## Why v8

The v7 correction (`docs/EVALUATION-FREEZE-v7.md`) showed that the query
bridge finds reference files at the retrieval stage (Simple-Cuti 5 to 9 of
10 in the report) but most are lost in the handoff: the evaluated
`ultra-light` planner receives no related files, so a paired file found by
v7 never reaches it (Simple-Cuti bundle 5 of 10). Reading the stored runs
(E3 v5 and Simple-Cuti v7) showed two further losses after the handoff: a
production file the Analyst kept RELEVANT while the test that covers it stayed
WEAK, and an inspection whose query words do not occur in the file, which then
shows only the file's first lines.

## Changes from v7

All generic: no glossary, no repository-specific word or path.

1. **Paired files reach the planner** (`515e511`). In non-full modes the
   agent limits admit up to two paired related files per change, after the
   ranked candidates and marked `paired_with`. The one reserve supplement
   first reads the pair of a file the Analyst judged RELEVANT, then one file
   per uncovered role as before. Offline check: Simple-Cuti v7 bundle 5 to 6
   of 10; Simple-ERP E3 53 of 53 reference files in bundle and seeds,
   unchanged.
2. **A planned production file gets a test** (`7349291`). When file planning
   starts, every RELEVANT Go production file that no RELEVANT test reaches
   through the static import graph gets one: the first test in bundle order
   that reaches it and that the Analyst kept WEAK in a change where the file
   is RELEVANT becomes RELEVANT there. The Planner still decides the test
   edit.
3. **An inspection that matches no word reads the retrieval line**
   (`c75a3aa`). `inspect_source` marks a head fallback; host source
   collection then reads the window at the seed's first retrieval line and
   attaches it instead of the file head.
4. **Bridge vocabulary of non-Go files** (`8779122`, policy
   `repo-vocabulary-llm-v2`). The vocabulary also reads names declared in
   files the Go parser does not read (functions, classes, components, SQL
   tables).
5. **Bridge answers kept across restarts** (`45c5ff2`). Answers are stored
   under `<data-dir>/query-bridge-cache`, keyed by prompt, model, seed and
   context size, so every run of a case after the first retrieves with the
   same words and seeds differ only in planning. In v7 the same input got
   different words after a server restart.

The protocol is `focused-ultra-light-v14-fast` (v7: `v13`). Changes that do
not touch the method: bounded keep-alive and idle unload of the model
(`ee47071`), the workspace upload of separate repositories (`f38f972`) and
the web progress tab.

## Cases

**Test (held-out).** Four Simple-ERP cases, one per pattern, none used to
develop v8:

| Case | Diagram | Pattern | Reference | Built |
|---|---|---|---|---|
| `redo-po-issue-holdout` | Supervisor P2P L3 PO issue | redo, R2 | `purchase-order-panel.tsx` | v6, `d78112c` |
| `switch-delivery-post-holdout` | Staff inventory L3 delivery post | switch, R3 | sales `store.go` `Store.PostDelivery`, `operations_test.go` | v6, `d78112c` |
| `skip-master-status-holdout` | Supervisor master data L3 status | skip, R1 | masterdata `store.go` `Store.SetActive`, `readiness_regression_test.go` | v8, `build_holdout_v8.py` |
| `nfc-ap-invoice-holdout` | Staff P2P L3 supplier invoice | stored-route NFC | finance `store.go` `Store.CreateSupplierInvoice` and `Store.MatchSupplierInvoice`, `finance_test.go` | v8, `build_holdout_v8.py` |

The v8 pair was written on 8 December 2026 after the v8 code changes and
before the freeze, from diagrams no earlier case used (`before.bpmn` is a byte
copy). No Mapper run has touched them; the detectors were run once to check
the drawings (skip R1 and `nfc_stored_route` fire; E1 now has 29 pairs, see
`TestDetectionScores`). No planning run of the v6 pair exists (the v6
campaign was not run); their retrieval ranks were read in the v7 quick
retrieval test. References and acceptance checks: `reference-notes.md` in
each case folder, written by one assessor from source and reviewed by Haqi
before any result of these cases is read.

**Development.** The ten Simple-ERP E3 cases (`skip` with the simplified Level
2 diagram as in v7, `redo`, `switch`, `nfc`, the v5 held-outs `redo-holdout`
and `switch-holdout`, `add-task`, `add-xor`, `combined`, `unchanged`) and
the four Simple-Cuti cases. The stored E3 and Simple-Cuti v7 runs were read
to build changes 1 to 3, so these numbers show whether v8 keeps what worked;
they are not evidence that v8 generalises.

## Run list

Two arms: `v7` (`bin/mapper-server-v7.exe`, clean build of `freeze-eval-v7`)
and `v8` (`bin/mapper-server-v8.exe`, clean build of `freeze-eval-v8`). Same
flags as v7 (`--agent-profile coding --agent-fold-retargets --pattern-rules on`,
query bridge and paired files on), model `qwen3.5:35b-a3b-q4_K_M`.

| Block | Arm | Cases | Seeds | Runs |
|---|---|---|---|---:|
| `test-v8` | v8 | 4 held-out | 42, 43, 44 | 12 |
| `test-v7` | v7 | 4 held-out | 42, 43, 44 | 12 |
| `dev-v8` | v8 | 10 Simple-ERP E3 | 42 | 10 |
| `dev-v7` | v7 | 10 Simple-ERP E3 | 42 | 10 |
| `cuti-v8` | v8 | 4 Simple-Cuti | 42 | 4 |

48 runs, in the order of the table (`python -B experiments/tools/eval_v8.py
--block <block> campaign`). The v7 Simple-Cuti arm is the 4 stored runs of
`experiments/eval-v7-cuti/`. The harness rules of v5 apply unchanged: an
interrupted model connection is not recorded and the run is repeated; a run
without a plan scores F1 0; a diff without a BPMN change is recorded as
NO_CHANGE.

## Decision rule (written before any v8 run)

Outcome: whole-plan file F1 per run (METHODOLOGY.md, `eval_v5.file_scores`).

v8 replaces v7 as the reported system if both hold:

1. **Test.** The mean F1 of `test-v8` is higher than the mean F1 of
   `test-v7` (12 runs each).
2. **Development guard.** The mean F1 of `dev-v8` over the nine cases with a
   reference is at least the mean of `dev-v7` minus 0.05, and v8 makes no
   false edit on `unchanged` unless v7 also does.

Otherwise v7 stays the reported system and the v8 numbers are reported as a
negative result.

Reported with the rule, not part of it: the exact two-sided Wilcoxon
signed-rank test on the 12 test pairs (same case and seed, difference v8 minus
v7, zero differences dropped), wins, ties and losses per pair and per case,
and the reference files in the report, in the planner's bundle and in the plan
(`experiments/tools/funnel.py`). Pairs of the same case share their retrieval
(bridge cache, fixed bridge seed), so the 12 pairs are not independent; the
per-case direction (4 cases) is reported beside the test. With 12 pairs only a
large effect can reach p < 0.05; if v8 is adopted without it, the book states
that the held-out gain is not shown to be significant.

Rubric grading is not part of the rule. Blind codes are made for every plan
(`eval_v8.py --block <block> blind`) so the plans can be graded later with the
E3 protocol.

## Run list cut (8 December 2026, 23:30)

After run 1 of `test-v8` and before any result was read, Haqi cut the run list
to 32 runs (about 3.3 hours): `test-v8` and `test-v7` unchanged (24 runs), and
`dev-v8` and `dev-v7` on the four E3 pattern cases only (`skip`, `redo`,
`switch`, `nfc`, seed 42; `DEV_RUN` in `eval_v8.py`). The four were picked as
the pattern cases of E3, not by any result. `cuti-v8` is not run (`DROPPED`).
Rule 2 now reads: the mean F1 of `dev-v8` over the four cases is at least the
mean of `dev-v7` minus 0.05. Without the generic cases, the v5 held-outs and
the control, a drop there would go unseen; the book states this limit. The v7
arm stays the comparison
because it was already set up; v7 did not pass its own rule (see the v7
correction), so a v8 win means "better than v7", not "better than the v5
system reported in E3".

Second cut, the same night, during run 4 of `test-v8` and still before any
result was read: `dev-v7` is dropped as well (`DROPPED`), leaving 28 runs.
The development guard compares `dev-v8` with the stored E3 v5 runs of the
same four cases (seed 42, rules on, `experiments/eval-v5/results.json`;
`DEV_BASELINE` in `eval_v8.py`). Rule 2 now reads: the mean F1 of `dev-v8`
over the four cases is at least the mean of those v5 runs minus 0.05. For
the same inputs, `dev-v8` runs `skip` on the canonical diagram
`poc-patterns-tau/skip-l2-canonical`, as E3 did, instead of the simplified
`skip-l2` of the v7 block. The two rules then answer two questions: rule 1
(held-out) whether the v8 changes beat v7, and rule 2 (development) whether
v8 as a whole keeps the level of the system reported in E3. The v5 runs were
made earlier on the same model and tunnel, so day-to-day drift of the
inference server is not controlled; the book states this.

## Change control

No code, prompt or parameter change after the first `test-*` run is read. A
fix found during the campaign becomes v9 with its own held-out cases. A
reference correction is allowed only before any result of that case is read
(runs may already exist; scoring is automatic and is not opened before the
review) and is recorded here with its reason.

On 9 December 2026, after `test-v8` finished, Haqi asked for its results
before reviewing the references of `skip-master-status-holdout` and
`nfc-ap-invoice-holdout`. The `test-v8` scores were read at 17:10; the
references of all four held-out cases are therefore locked as committed in
`c854919`, and no correction is allowed from here on.

## Third cut: test-v7 dropped (9 December 2026, 17:20)

After reading `test-v8` (mean file F1 0.573 over 12 runs; pooled recall
16/21, precision 16/35), Haqi dropped `test-v7` before it started. Rule 1
(v8 against v7) is therefore not decided, and the book may not claim that v8
beats v7. v8 is reported descriptively on its held-out cases and, through
`dev-v8`, against the stored E3 v5 runs. From here the work goes version by
version: v9 is judged on new held-out cases written and committed before any
v9 code change, the four v8 held-out cases become development cases, and
runs use one seed (42) because a user runs the tool once.
