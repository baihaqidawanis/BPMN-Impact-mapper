# Evaluation v7: retrieval across languages and repositories

Status: design locked 8 December 2026, before any v7 retrieval number was
read. The v6 freeze (`freeze-eval-v6`) was not run; v7 replaces it.

## Why v7

The v5 Simple-Cuti runs showed a retrieval ceiling: with MiniLM only 5 of the
10 reference files reached the planner, so Simple-Cuti skip scored F1 0 in
every run whatever the planner did. The cause is the vocabulary gap between
the diagram and the code. Simple-ERP labels borrow the code's English words
("Submit adjustment", "DRAFT"), while Simple-Cuti labels are Indonesian only
("Setujui permintaan cuti") and its code is English (`Service.Review`,
`LeaveRequest`). BM25 finds no shared word and the English-only MiniLM scores
stay under its threshold (0 of 20 Top 10 impacts in Simple-Cuti skip carry a
semantic signal). The same gap appears without a second language when a label
says "Approve leave" and the code says `Review`.

## Changes from v6

Both are generic: no glossary, no repository-specific word or path.

1. **Query bridge** (`internal/querybridge`, policy `repo-vocabulary-llm-v1`).
   Before retrieval, the BPMN texts that retrieval reads for each change
   (names, states, documentation, process name, neighbouring activities,
   activities around an invisible task, branch conditions) go to the local
   model in one call per analysis, together with the repository's identifier
   vocabulary: the words of symbol, receiver and file names, without
   programming keywords and without words in more than 40% of the files, at
   most 600 words. For each label the model picks up to six vocabulary words.
   Words outside the vocabulary are dropped, so the model cannot add a term
   the code does not contain. Up to 16 words per change are added to the BM25
   query, the semantic query ("Code terms: …") and the source-caller seed.
   Temperature 0, `top_k` 1, seed 42, and the planning agent's context size
   (so Ollama does not reload the model between bridge and agent calls);
   answers are cached per prompt. When the
   model is unavailable the analysis continues without the bridge and reports
   `QUERY_BRIDGE_UNAVAILABLE`. Server: `--query-bridge on|off` (default on,
   uses `--agent-model`); CLI: `BPMN_IMPACT_QUERY_BRIDGE_MODEL`.
2. **Paired files** (`internal/relationprobe`, policy
   `test-implementation-pair-top5-cap2-v1`). For the top five ranked files of a
   change, the test of an implementation file and the implementation of a test
   file are added ahead of source callers to the planner's related candidates
   (at most two per change), by common naming conventions (Go `_test.go`,
   JS/TS `.test.`/`.spec.`, Python `test_`, Java/Kotlin/C# `Test(s)`). Server:
   `--paired-files on|off` (default on); CLI: `BPMN_IMPACT_PAIRED_FILES=0`.

The MiniLM encoder, the static `alasan`/`versi` aliases and all planning rules
stay as in v6.

## Quick retrieval test (decides whether v7 is used)

Measure: reference files among the files the planner receives (the Top 10 of
every change plus up to three related files per change), per case.

Cases: Simple-ERP `skip`, `redo`, `switch`, `nfc` (development) and the two v6
held-out cases; Simple-Cuti `skip`, `redo`, `switch`, `add-task`.

Variants: v6 (existing reports), v7 with paired files only (no model), v7
with bridge and paired files (`qwen3.5:35b-a3b-q4_K_M`).

Rule, written before the numbers: v7 is used if Simple-Cuti receives more
than 5 of its 10 reference files **and** no Simple-ERP case receives fewer
reference files than in v6. One pass, no prompt or parameter change after
the Simple-Cuti numbers are read; a later change makes Simple-Cuti a
development set and is reported as such.

Partial result (8 December 2026, paired files only, no model):

| Case | Refs | v6 | v7 paired files only |
|---|---:|---|---|
| Simple-ERP, 6 cases | 10 | 10 | 10 |
| Simple-Cuti skip | 2 | 0 | 0 |
| Simple-Cuti redo | 3 | 2 | 3 (`service_test.go` as the pair of `service.go`) |
| Simple-Cuti switch | 2 | 2 | 2 |
| Simple-Cuti add-task | 3 | 1 | 1 |
| Simple-Cuti total | 10 | 5 | 6 |

Pairing raises the number of files the planner receives by 0 to 2 per case
(paired files can push source callers out of the three related slots); they
enter as VERIFY candidates.

The variant with the query bridge needs the model (SSH tunnel) and is run
next; it decides by the rule above.

Result with the bridge (8 December 2026, `qwen3.5:35b-a3b-q4_K_M`): **v7 passes**.

| Case | Refs | v6 | v7 paired files only | v7 full (ranks) |
|---|---:|---|---|---|
| Simple-ERP skip | 2 | 2 | 2 | 2 (1, 2) |
| Simple-ERP redo | 1 | 1 | 1 | 1 (10; v6: 2) |
| Simple-ERP switch | 2 | 2 | 2 | 2 (1, 1) |
| Simple-ERP nfc | 2 | 2 | 2 | 2 (1, 1; v6: 1, 3) |
| Simple-ERP redo PO issue (v6 held-out) | 1 | 1 | 1 | 1 (9) |
| Simple-ERP switch delivery (v6 held-out) | 2 | 2 | 2 | 2 (1, 2) |
| Simple-Cuti skip | 2 | 0 | 0 | 2 (8, 4) |
| Simple-Cuti redo | 3 | 2 | 3 | 3 (5, 1, 3) |
| Simple-Cuti switch | 2 | 2 | 2 | 2 (8, 3) |
| Simple-Cuti add-task | 3 | 1 | 1 | 2 (3, -, 2) |
| Simple-ERP total | 10 | 10 | 10 | 10 |
| Simple-Cuti total | 10 | 5 | 6 | 9 |

Simple-Cuti receives 9 of 10 reference files and no Simple-ERP case loses
one. The bridge moves Simple-ERP redo's reference file from rank 2 to rank 10
(still received) and NFC's second file from rank 3 to rank 1. Words chosen for
Simple-Cuti skip: `approve, request, review, leave, decision, save, reject`;
add-task: `counts, days, dates, request, submit`. One bridge call per
analysis; the first call loads the model.

### Correction: the measure counted the report, not the planner's bundle

Found on 8 December 2026 after the quick planning pass, while tracing why the
planning F1 barely moved. The test above counted the Top 10 of every report
change plus three related files. The evaluated planner (`ultra-light`, the
mode of every campaign) receives a smaller set:

- Subordinate sequence-flow changes are folded into the gateway or task that
  owns them. A flow without its own context passes on only files the owner
  already has (`mergeAgentLead` with `existingOnly`,
  `internal/planning/agent_bundle_grouping.go`); its other files are dropped.
- Modes other than `full` build the bundle with `RelatedPerChange = -1`
  (`internal/agentjobs/service.go`), so no related file, and therefore no
  paired file of v7, reaches the planner.

`cmd/agent-bundle` rebuilds the bundle with the server's own limits and
grouping (`agentjobs.AgentLimits`, `planning.BuildAgentBundle`); for all 40
stored campaign sessions (E3, Simple-Cuti v5 and v7) the rebuilt bundle equals
the stored one. `experiments/tools/funnel.py reports` recounts the same
reports at both stages:

| Case | Refs | v6 report / bundle | v7 paired files only report / bundle | v7 full report / bundle |
|---|---:|---|---|---|
| Simple-ERP, 6 cases | 10 | 10 / 10 | 10 / 10 | 10 / 10 |
| Simple-Cuti skip | 2 | 0 / 0 | 0 / 0 | 2 / 2 |
| Simple-Cuti redo | 3 | 2 / 2 | 3 / 2 | 3 / 1 |
| Simple-Cuti switch | 2 | 2 / 1 | 2 / 1 | 2 / 0 |
| Simple-Cuti add-task | 3 | 1 / 1 | 1 / 1 | 2 / 2 |
| Simple-Cuti total | 10 | 5 / **4** | 6 / **4** | 9 / **5** |

Measured as the rule states it (files the planner receives), Simple-Cuti goes
from 4 to 5 of 10, which does not exceed 5: **v7 does not pass its own rule.**
The bridge works at the retrieval stage (5 to 9 of 10 in the report); the
files it finds are lost in the handoff to the planner. The v7 runs remain
valid measurements of v7. The handoff is addressed in v8
(`docs/EVALUATION-FREEZE-v8.md`).

The bridge is also not reproducible in practice. The same Simple-Cuti skip
input (fingerprint `e2d934db`) got `approve, request, repeatable, review,
save, decision, trace` in the quick test and `approve, request, role,
repeatable, twice, review, save, decision, trace, records` in the campaign
run, with the same model, seed 42, temperature 0 and context 32768; the
planner bundle then held 2 and 1 of the 2 reference files.

## Quick planning pass

v7 was taken as passed at the time (see the correction above), and by Haqi's decision the quick planning pass is the Simple-Cuti
block only: `python -B experiments/tools/eval_v7.py --block cuti campaign`,
skip, redo, switch and add-task with pattern rules on and seed 42 (4 runs). It is compared with the v5
runs of the same case and seed; the planning rules of v6 are part of v7, so
that comparison mixes both changes and is reported as such.

## Simplified Skip Level 2 diagram for the Simple-ERP block

On 8 December 2026, before any Simple-ERP planning run on v7, Haqi asked for the
Skip Level 2 case to use a simplified diagram. The Simple-ERP original ends in six
`Siapkan hasil cabang` tasks that each feed the result join, which is hard to
read. The `--block erp` skip case therefore uses `poc-patterns-tau/skip-l2`
(one result join, then one `Siapkan hasil cabang` task, without the
`Adjustment DRAFT?` and `Adjustment COMPLETED?` checks) instead of
`skip-l2-canonical`. The added flow `SkipReviewAndPost` and the reference files
are the same in both. Its `before.bpmn` is no longer a byte copy of the
case-study file, so `eval_v7.py` exempts this one case (`SIMPLIFIED`) from that
check. The server binary is unchanged; only the evaluation input changed after
the tag. E3 v5 and the quick retrieval test above used `skip-l2-canonical`, so a
v7 skip result is not a like-for-like comparison with them.

## Quick planning pass result (Simple-Cuti, 8 December 2026)

Four runs, pattern rules on, seed 42, build `freeze-eval-v7`, all valid. Full
table: `experiments/eval-v7-cuti/results.md`.

| Case | Reference files in the report / in the planner's bundle | F1 v5 | F1 v7 | v7 TP / FP / FN | Minutes v7 |
|---|---|---:|---:|---|---:|
| skip | 2/2 / 1/2 | 0 | 0.50 | 1 / 1 / 1 | 3.3 |
| redo | 3/3 / 2/3 | 0.33 | 0.57 | 2 / 2 / 1 | 5.7 |
| switch | 2/2 / 0/2 | 0.50 | 0 | 0 / 1 / 2 | 6.4 |
| add-task | 2/3 / 2/3 | 0.40 | 0.40 | 1 / 1 / 2 | 2.0 |
| mean | 9/10 / 5/10 | 0.31 | 0.37 | 4 / 5 / 6 | 4.4 |

The first column was first reported as files reaching the planner; it counts
the report. The planner's bundle (`funnel.py runs`) held 5 of the 10 reference
files and the plans edit 4 of them (v5: bundle 4, edited 3), with 5 wrong files
(v5: 7). Switch drops to 0 because both of its reference files sit only in
flows without context that are folded into the gateways, so neither reaches
the planner (see the correction above). The v6 planning rules are part of v7, so
the difference mixes both changes. One run per case: an indication, not a test.
