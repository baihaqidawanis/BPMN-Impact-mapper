# Evaluation freeze v3

The system is frozen at git tag `freeze-eval-v3`. Every evaluation run below
uses the binary built from that tag (`provenance.mapper_commit` equal to the
tagged commit and `mapper_dirty == "false"`). The run list was fixed before
the first run, so cases cannot be added or dropped after seeing results.

`freeze-eval-v1` and `freeze-eval-v2` were superseded before any evaluation
run. v1 still read cue words in its Redo and Switch detectors; v2 still held
Simple-ERP rules in its Non-Free-Choice module and planned only the first τ of
each kind (see "Changes from v2" and "Changes from v1"). No result exists on
v1 or v2.

## What is frozen

| Item | Value |
|---|---|
| Code | tag `freeze-eval-v3` |
| Binary | `go build -o bin/mapper-server.exe ./cmd/bpmn-impact-mapper-server` from the tag |
| Case study | `C:\Simple-ERP` at `c9344971a573d5c44d9d4e58f23657eda4d18a86`, read-only |
| Model | Ollama `qwen3.5:35b-a3b` Q4, digest `3460ffeede54…` (recorded per run in `provenance.model_digest`) |
| Retrieval | Hybrid (BPMN-context BM25 + semantic, RRF k=60), Top 10 |
| Planning | Fast strategy, protocol `focused-ultra-light-v10-fast`, seed 42 |
| Pattern rules | on (`--pattern-rules=on`) for main runs, off for the ablation runs |
| τ context | on (`--tau-context=on`) |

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
generic pipeline: retrieval, Analyst, Planner, the generic validators (schema
facts, migration numbering, Go struct members, HTTP error classes, test-layer
facts, scope) and review. No rule may name a domain concept of the case study.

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
- **Live behaviour.** The detectors, texts and validators are tested
  deterministically. How the model follows them is what the run list
  measures; nothing in this freeze claims it in advance.

The named held-outs (Redo GR create, Switch AP payment) draw their routing
step as a real activity. They hold no τ and test the generic pipeline on
unseen cases.

## Run list

Each case gets a fresh analysis on the frozen build (Hybrid, Top 10), then one
Fast planning run. Score with
`go run ./cmd/eval-plan -plan .data/plans/<id>/change-plan.json -truth <reference.json>`
plus the Change Plan rubric in `METHODOLOGY.md`.

| # | Group | Case | Reference |
|---|---|---|---|
| 1 | Pattern | Skip L2 τ | `experiments/simple-erp/poc-patterns-tau/skip-l2/reference.json` |
| 2 | Pattern | Redo τ | `experiments/simple-erp/poc-patterns-tau/redo-pr-submit/reference.json` |
| 3 | Pattern | Switch τ | `experiments/simple-erp/poc-patterns-tau/switch/reference.json` |
| 4 | Pattern | NFC L3 | `experiments/simple-erp/poc-patterns/non-free-choice/reference.json` |
| 5 | Held-out, generic path | Redo GR create (named) | `experiments/simple-erp/poc-patterns/redo-gr-create-holdout/reference.json` |
| 6 | Held-out, generic path | Switch AP payment (named) | `experiments/simple-erp/poc-patterns/switch-ap-payment-holdout/reference.json` |
| 7 | Generic | Add task | `experiments/simple-erp/current-staff-v2/add-task/reference.json` |
| 8 | Generic | Add XOR | `experiments/simple-erp/current-staff-v2/add-xor/reference.json` |
| 9 | Generic | Combined | `experiments/simple-erp/current-staff-v2/combined/reference.json` |
| 10 | Generic | Unchanged control | `experiments/simple-erp/current-staff-v2/unchanged-control/reference.json` |
| 11-14 | Ablation | Cases 1-4 with `--pattern-rules=off` | as above |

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
fixed, the fix gets a new tag (`freeze-eval-v4`) and every run affected by the
changed code is repeated on the new tag, not only the run that failed. Results
from different tags are never mixed in one table.
