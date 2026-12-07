# Evaluation freeze v5

The system is frozen at git tag `freeze-eval-v5`. Every evaluation run below
uses the binary built from that tag (`provenance.mapper_commit` equal to the
tagged commit and `mapper_dirty == "false"`). The run list was fixed before
the first run, so cases cannot be added or dropped after seeing results.
Commits after the tag change only documents, tests and evaluation tooling;
the binary stays built from the tag.

`freeze-eval-v1` and `freeze-eval-v2` were superseded before any evaluation
run. v1 still read cue words in its Redo and Switch detectors; v2 still held
Simple-ERP rules in its Non-Free-Choice module and planned only the first τ of
each kind. `freeze-eval-v3` ran 8 of its 58 runs (seed 42, the four pattern
cases in both modes; `experiments/eval-v3/`). Those runs showed planned files
that production never reaches and tests that reach none of the planned code;
v4 removed both with generic import-graph facts and wrote the schema
prerequisite the runs left as a warning (see "Changes from v3").
`freeze-eval-v4` was superseded before any run: a final audit found that its
reach rule counted importers instead of following the program from its entry
points, so in a library without a `package main` every package would count as
test-only, a package imported only by dead code counted as reached, and a fake
that tests of other packages import counted as dead code (see "Changes from
v4"). The v3 runs are kept as the record that motivated v4 and v5 and are not
mixed with v5 results; the v5 run list starts from the first run.

## What is frozen

| Item | Value |
|---|---|
| Code | tag `freeze-eval-v5` |
| Binary | `go build -o bin/mapper-server.exe ./cmd/bpmn-impact-mapper-server` from the tag |
| Case study | `C:\Simple-ERP` at `c9344971a573d5c44d9d4e58f23657eda4d18a86`, read-only, with the working tree as it stood since 2026-11-18 (see below) |
| Model | Ollama `qwen3.5:35b-a3b` Q4, digest `3460ffeede54…` (recorded per run in `provenance.model_digest`) |
| Retrieval | Hybrid (BPMN-context BM25 + semantic, RRF k=60), Top 10 |
| Planning | Fast strategy, protocol `focused-ultra-light-v12-fast`, profile `coding` (temperature 0.6), seeds 42–46 (`--agent-seed`) |
| Pattern rules | on (`--pattern-rules=on`) for main runs, off for the ablation runs |
| τ context | on (`--tau-context=on`) |

The Simple-ERP working tree holds uncommitted changes from 2026-10-23 to
2026-11-18: the BPMN documents under `docs/bpm-haqi/` were reorganised (about
230 files), and `frontend/app/apple-theme.css` and `frontend/app/page.tsx`
carry a theme change. The index reads the working tree, so these files are in
the retrieval corpus of every run. None of them is a file in any reference,
and the tree did not change during the evaluation. Provenance records the HEAD
revision only.

## Rule policy

Only the pattern detectors are rule based, because the patterns come from
theory:

- **Invisible prime tasks (τ).** Skip, redo and switch are found only by the
  rule book in `internal/diff/invisible.go` (R1 skip, R2 redo, R3 switch, R4
  for a τ drawn as an unnamed or "τ" task). The rule book reads the graph, so
  it does not depend on the language or the words of the labels. Planning
  receives it through the hook `planning.InvisibleTaskRuleBook`, installed by
  the composition root.
- **Non-Free-Choice (stored choice).** `nfc_stored_route` fires when the
  change adds an XOR decision D and, upstream of it, a system activity R, with
  a request boundary between them: R reaches a send task B, B reaches a user
  step U (user, manual or receive task), and U reaches D. B and U may already
  exist. The choice taken at R can reach D only through stored data, so D
  must follow it instead of choosing again. A redo τ is excluded.

What the detectors drive is derived from the graph, not from a case:

- The planner line, the Analyst guidance and the reviewer instruction name the
  decision, the τ flow label and the activities the rule book reports
  (skipped, repeated, or switched-to). A change with several τ of one kind
  gets these texts, the validators and the polish checks for each τ.
- For a stored choice they name R, B, U, D and the activity that reads the
  choice before D: store the choice when R runs, read it at D and never
  recompute it, and stop a record without a stored choice instead of deciding
  it by a default. Upper-case tokens in R's text and D's branch labels name
  the choices, as enrichment.
- The code that owns a step follows its BPMN type: a user task belongs to the
  code that presents the step, a service, send or script task to the backend
  step. A redo that re-enters a user step is repeated by the user, never
  automatically. A switch with no user step at the decision or after it needs
  no user-interface change.
- Version and staleness rules are enrichment. They apply only when the τ flow
  label names a version or staleness, and the repeated system step that checks
  the version is named from the BPMN text.
- A file is client code when the repository index places it in the frontend
  (its path or its UI-framework imports) or when it is a UI markup format
  (TSX, JSX, Vue, Svelte). A plain `.ts` or `.js` file in a server layer is
  backend code, as in Node and Next.js repositories. The import cues are
  package names of the Node ecosystem (server frameworks, ORMs, database
  clients; UI libraries), and a `"use client"` directive wins.
- The Switch abort guard matches the switch label as written, in any
  language, and an Indonesian-English dictionary of general words only
  widens the match.

Every other change, for example an added task or gateway, goes through the
generic pipeline: retrieval, reach facts, Analyst, Planner, the generic
validators (schema facts, migration numbering, Go struct members, HTTP error
classes, test-layer facts, scope), the schema prerequisite and review. No rule
may name a domain concept of the case study.

### Reach facts (generic, both modes)

The Go import graph of the snapshot (`internal/agenttools/reach.go`) gives two
facts per file. Imports are exact language facts; call relations are not used
here because they miss wiring through function values and interfaces (in
Simple-ERP the router registers the idempotency middleware that no call
relation reaches). Import paths resolve against every `go.mod` module in the
snapshot.

- **Unreached code.** The program starts at its entry points (every
  `package main`). A production package that no entry point reaches through
  production imports never runs, so editing it changes no process behaviour.
  It is not seeded for the Analyst, and a RELEVANT verdict on it is demoted to
  WEAK before file planning. Reach is unknown, and nothing is demoted, for a
  module with no `package main` (a library is reached from outside the
  snapshot) and for test infrastructure: a package no entry point reaches that
  tests of other packages import, directly or through production imports
  (fakes, mocks, fixtures), since a change to the code it stands in for may
  have to reach it.
- **Test reach.** A test reaches its own package and every package it imports,
  directly or through the imports of production packages. A RELEVANT test
  that reaches none of the production files still RELEVANT is demoted to WEAK.
  A test that imports no package of the snapshot (it checks files, HTTP or a
  database from outside) has unknown reach and is kept.

The `/domain/` checks of the Switch and NFC guidance and of the scope
validator ask whether production reaches the file. They read the same facts;
a reloaded session reads the targets recorded from them. Files the graph does
not hold (other languages, no `go.mod`) get no reach fact and count as
reached, so nothing changes for them. In Simple-ERP the unreached packages are
the inventory, purchasing and sales `domain` packages, which only their own
tests exercise; the rule reads imports, not folder names. Pattern rules off
does not turn reach facts off.

### Schema prerequisite (generic, both modes)

When a plan writes a value that a CHECK constraint from the migrations
rejects and no plan in the draft creates the forward migration, the host adds
the step after the post-batch polish: a new forward migration with the next
unused number that replaces the constraint so it also allows the value, the
historical migration kept unchanged, and a `.down.sql` that blocks the
rollback while rows still hold the value. Every part comes from the schema
facts (table, column, constraint file, highest migration number), none from
the case.

### Non-free-choice candidates

A non-free choice is a decision whose choice depends on an earlier choice. The
structural note `NFC_CANDIDATE` (`internal/diff/nfc_candidate.go`) marks a
decision touched by the change that comes right after an XOR join merging
every branch of an earlier XOR split. The note reaches the analysis warnings
and the plan's review issues and keeps the plan in review. It never changes a
plan: the structure shows where a dependency can hide, not that it exists.

A dependency carried by stored data, with no structural trace, is not visible
to this note. The NFC L2 pair is such a case: only the labels change ("simpan
jalur review", "sesuai jalur tersimpan"). It is detected by neither the note
nor the stored-route detector, and is reported as a limitation.

## Detector survey at the freeze

Over the 38 fixture pairs in `experiments/` plus the five PLN variants:

| Pairs | τ (rule book) | Detectors |
|---|---|---|
| 25 ordinary changes (add task, XOR, AND, OR, combined, controls, history; add-gateway against the add-task baseline) | none | none |
| Skip L2 τ | skip/R1 | `skip_invisible_bypass` |
| Redo τ (PR submit) | redo/R2 | `redo_invisible_loop` |
| Switch τ (inactive product) | switch/R3 | `switch_invisible_branch` |
| XOR-and-stack | switch/R3 twice | `switch_invisible_branch` (both switches planned) |
| NFC L3 | none | `nfc_stored_route` |
| Named skip, redo, switch, both held-outs, PLN daily progress skip | none | none |
| NFC L2 | none | none (limitation above) |
| PLN `tau-skip`, `tau-skip-drawn`, `tau-redo`, `tau-switch` | skip/R1, skip/R4/R1, redo/R2, switch/R3 | their own detector |
| PLN `nfc-stored` | none | `nfc_stored_route` |

Only PLN `nfc-stored` raises an `NFC_CANDIDATE` note, and rightly: its new
decision comes after the join of the earlier "Boleh disimpan?" split and only
makes sense on the accepted branch. `TestPatternDetectionMatrix` and
`TestPatternDetectionOnAnotherRepository` in `internal/planning` keep this
table under test. The PLN variants come from
`experiments/tools/build_pln_tau_variants.py`; they use unusual mixed
English/Indonesian labels and carry no ground-truth plan, so they prove
detection only.

## Known limitations

- **NFC from data alone.** A dependency carried by stored data with no
  structural trace is not seen (NFC L2, see above).
- **Request boundary.** The stored-choice detector reads the boundary from a
  send task followed by a user, manual or receive task. A boundary drawn with
  message events, or across two separate processes, is not traced.
- **Rule book scope.** R1 to R3 read XOR splits and joins. A τ around an OR or
  AND gateway, or one that crosses process levels (call activity to its called
  process), is not labelled. An activity drawn with a name is a real step, not
  a τ, even when it only routes.
- **Reach facts cover Go.** The import graph is read for Go modules only. A
  TypeScript or JavaScript file, or a test drawn as an end-to-end browser test,
  gets no reach fact and is planned as before.
- **Sibling files.** Nothing separates two files of the same layer and module
  that both match the change, for example the panel of a sibling document type.
  The Analyst and the Planner decide; the file F1 shows the cost.
- **Live behaviour.** The detectors, texts and validators are tested
  deterministically. How the model follows them is what the run list
  measures; nothing in this freeze claims it in advance.

The named held-outs (Redo GR create, Switch AP payment) draw their routing
step as a real activity. They hold no τ and test the generic pipeline on
unseen cases.

## Experiments

The evaluation has three experiments. The first two are deterministic and run
as tests; the third runs the model.

| Experiment | Measures | Ground truth | Metric |
|---|---|---|---|
| **E1** Pattern detection | Which pattern detector fires on each BPMN pair | Manual annotation of the 25 current pairs in `experiments/` (`expectedPatterns` in `internal/planning/detection_scores_test.go`) | Precision, recall, F1 per pattern |
| **E2** Change detection | Whether the diff reports every change a reference scores, and none on an unchanged control | `cases` of every `reference.json` | Recall over reference cases |
| **E3** Plan quality | The Change Plan the model writes | `reference.json` (files) and the Change Plan rubric in `METHODOLOGY.md` (content) | File precision, recall, F1; rubric score and critical errors; pattern rules on vs off |

E1 and E2 at the freeze (`go test -run TestDetectionScores -v ./internal/planning/`):

| Pattern | TP | FP | FN | Precision | Recall | F1 |
|---|---:|---:|---:|---:|---:|---:|
| Skip | 3 | 0 | 0 | 1.00 | 1.00 | 1.00 |
| Redo | 2 | 0 | 0 | 1.00 | 1.00 | 1.00 |
| Switch | 3 | 0 | 0 | 1.00 | 1.00 | 1.00 |
| NFC | 2 | 0 | 1 | 1.00 | 0.67 | 0.80 |

The NFC miss is NFC L2 (see "Known limitations"). The diff reports all 27
reference cases, and the unchanged control reports no change.

## Run list (E3)

A run is a fresh analysis of one case (Hybrid, Top 10) and one Fast planning
session on the frozen binary. The backend is started for one mode and one seed
at a time:

```
bin/mapper-server.exe --agent-url http://127.0.0.1:11435 --agent-model qwen3.5:35b-a3b-q4_K_M --agent-profile coding --agent-fold-retargets --agent-seed <seed> --pattern-rules <on|off>
```

Seeds 42 to 46 give five repetitions. Each seed is used in both modes, so on
and off can be compared seed by seed.

| Block | Cases | Mode | Seeds | Runs |
|---|---|---|---|---:|
| Pattern | Skip L2 τ, Redo τ, Switch τ, NFC L3 | on | 42–46 | 20 |
| Ablation | the same four | off | 42–46 | 20 |
| Held-out, generic path | Redo GR create (named), Switch AP payment (named) | on | 42–44 | 6 |
| Generic | Add task, Add XOR, Combined, Unchanged control | on | 42–44 | 12 |
| | | | **Total** | **58** |

Pattern rules do not fire on the held-out and generic cases, so they run in
one mode only.

| Case key | Group | Fixture and reference |
|---|---|---|
| `skip` | Pattern | `experiments/simple-erp/poc-patterns-tau/skip-l2` |
| `redo` | Pattern | `experiments/simple-erp/poc-patterns-tau/redo-pr-submit` |
| `switch` | Pattern | `experiments/simple-erp/poc-patterns-tau/switch` |
| `nfc` | Pattern | `experiments/simple-erp/poc-patterns/non-free-choice` |
| `redo-holdout` | Held-out | `experiments/simple-erp/poc-patterns/redo-gr-create-holdout` |
| `switch-holdout` | Held-out | `experiments/simple-erp/poc-patterns/switch-ap-payment-holdout` |
| `add-task` | Generic | `experiments/simple-erp/current-staff-v2/add-task` |
| `add-xor` | Generic | `experiments/simple-erp/current-staff-v2/add-xor` |
| `combined` | Generic | `experiments/simple-erp/current-staff-v2/combined` |
| `unchanged` | Generic | `experiments/simple-erp/current-staff-v2/unchanged-control` |

`experiments/tools/eval_v5.py` drives and scores the runs (it reads the commit
of the tag `freeze-eval-v5` from git):

1. `run --mode <on|off> --seed <n> --cases <keys>` creates the analysis,
   starts the session, waits for it and appends the run to
   `experiments/eval-v5/runs.csv`. The mode and seed must match the backend.
   `campaign` runs the whole list, one backend per mode and seed, and resumes
   where it stopped.
2. `score` checks every plan's provenance (freeze commit, clean build, case
   study revision, Fast strategy, seed, pattern rules), runs `eval-plan`, and
   writes `results.md` and `results.json`. A run whose provenance does not
   match is listed as excluded, never scored.
3. `blind` copies the plans under random codes to `experiments/eval-v5/blind/`
   for rubric scoring. The code-to-run key stays in `.data/`, so the graders
   see the case but not the mode. Two graders score `rubric.csv`
   independently and reconcile, as `METHODOLOGY.md` requires; `score` then
   adds the rubric.

On vs off is tested with an exact two-sided Mann-Whitney U test per case and
over the four pattern cases together, for file F1 and for the rubric score.
A run that fails or pauses is kept in `runs.csv` and reported; it is not
re-run to get a better result.

## Changes from v4

v4 had no run. v5 differs from it only in the reach rule and the `/domain/`
checks:

- **Reach from entry points.** v4 called a package test-only when no
  production file outside it imported it. v5 follows production imports from
  every `package main`, so a package that only unreached code imports is
  unreached too, and imports resolve across all modules of the snapshot.
- **Unknown where the graph cannot decide.** A module with no `package main`
  is a library, so its packages get no reach fact; under v4 every package of a
  library would have been test-only. Test infrastructure (fakes, mocks,
  fixtures that tests of other packages import) gets no reach fact either; v4
  would have demoted it although an interface change must reach it.
- **`/domain/` checks read reach facts.** The Switch and NFC guidance and the
  scope validator asked the call graph whether production calls a `domain`
  file. They now ask the import graph, which also sees wiring through
  function values and interfaces; files it does not hold count as reached.
- The protocol is `focused-ultra-light-v12-fast` (v4: `v11`).
- On Simple-ERP the outcome is the same as under v4: the unreached packages
  are the inventory, purchasing and sales `domain` packages, every Go
  reference file is reached from `backend/cmd/api`, and every reference test
  reaches a reference production file.

## Changes from v3

- **Reach facts** (see "Reach facts"). Applied to the 8 v3 runs, they drop
  only files outside the references: the purchasing `domain` entity and its
  test, and the purchasing HTTP handler test, whose zero handler never reaches
  the store. No reference file is unreached, and every reference test reaches
  a reference production file.
- **Schema prerequisite** (see "Schema prerequisite"). The v3 Skip run left
  the missing `NO_ADJUSTMENT` migration as a review warning.
- Detection (E1, E2) is unchanged: the detectors, the rule book and the diff
  did not change.

## Changes from v2

- The Non-Free-Choice module is generic. v2 detected only an added send task,
  user task, service task and XOR in one shape, and its guidance, validators
  and polish named Simple-ERP facts: approval threshold, quantity × price
  totals, role lookup in a users table, migration numbering, HTTP 403/409,
  handler and authorization paths, and the review actions. All of it is gone
  (the module went from 882 to 306 lines); the contract comes from the graph.
- Every τ of a kind is planned. v2 used only the first skip, redo or switch.
- The Switch abort guard also matches the label as written.
- The index knows more Node server and UI packages. No Simple-ERP file
  changes layer (checked over the whole repository), so retrieval embeddings
  are unchanged.
- PLN `nfc-stored` tests the stored-choice detector on a second repository.

## Changes from v1

- Redo is the rule book's R2 τ. v1 also needed a retry cue in the BPMN text
  (reload, refresh, muat ulang, konflik, stale) and fired on named retry tasks.
- Switch is the rule book's R3 τ. v1 needed an added service task and a
  converging gateway into an existing service task, and a second detector
  (`switch_http_boundary`) read HTTP 400 and rejection cues.
- The redo and switch guidance, validators and polish checks no longer assume
  a Go backend, a TypeScript frontend, HTTP 409, HTTP 403, a GET collection
  endpoint, audit action names or product-specific conditions.
- The file layer of a plain script comes from repository facts, not its
  extension.
- `NFC_CANDIDATE` review notes are new.

## Change control during evaluation

No code changes while the run list is open. A defect found during the runs is
logged in `collab/PROGRESS.md` with the run that showed it. If it must be
fixed, the fix gets a new tag (`freeze-eval-v6`) and every run affected by the
changed code is repeated on the new tag, not only the run that failed. Results
from different tags are never mixed in one table.
