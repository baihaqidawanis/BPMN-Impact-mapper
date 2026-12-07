# Evaluation freeze v1

The system is frozen at git tag `freeze-eval-v1`. Every evaluation run below
uses the binary built from that tag (`provenance.mapper_commit` equal to the
tagged commit and `mapper_dirty == "false"`). The run list was fixed before
the first run, so cases cannot be added or dropped after seeing results.

## What is frozen

| Item | Value |
|---|---|
| Code | tag `freeze-eval-v1` |
| Binary | `go build -o bin/mapper-server.exe ./cmd/bpmn-impact-mapper-server` from the tag |
| Case study | `C:\Simple-ERP` at `c9344971a573d5c44d9d4e58f23657eda4d18a86`, read-only |
| Model | Ollama `qwen3.5:35b-a3b` Q4, digest `3460ffeede54…` (recorded per run in `provenance.model_digest`) |
| Retrieval | Hybrid (BPMN-context BM25 + semantic, RRF k=60), Top 10 |
| Planning | Fast strategy, protocol `focused-ultra-light-v10-fast`, seed 42 |
| Pattern rules | on (`--pattern-rules=on`) for main runs, off for the ablation runs |
| τ context | on (`--tau-context=on`) |

## Rule policy

Only the pattern detectors are rule based, because the patterns come from
theory: the invisible prime tasks skip, redo and switch (rule book R1 to R4 in
`internal/diff/invisible.go`) and Non-Free-Choice. Each detector reads the
BPMN graph; its guards fire only on the pairs it detects. Every other change,
for example an added task or gateway, goes through the generic pipeline:
retrieval, Analyst, Planner, the generic validators (schema facts, migration
numbering, Go struct members, HTTP error classes, test-layer facts, scope)
and review. No rule may name a domain concept of the case study.

Detector survey over the 38 fixture pairs in `experiments/` at the freeze:
the 25 ordinary changes fire no detector; Skip τ, Redo (τ, named, held-out),
Switch (τ, named, held-out) and NFC L3 fire only their own. Named variants
that draw a real activity on the routing branch (named Skip, the PLN daily
progress skip) are not τ and run through the generic pipeline. NFC L2 is not
detected (known `callActivity` limitation).

Known limitation: the Redo detector also needs a retry cue in the BPMN text
(reload, refresh, muat ulang, konflik, stale and similar) to tell a client
retry from a server revision loop.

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
| 5 | Held-out | Redo GR create | `experiments/simple-erp/poc-patterns/redo-gr-create-holdout/reference.json` |
| 6 | Held-out | Switch AP payment | `experiments/simple-erp/poc-patterns/switch-ap-payment-holdout/reference.json` |
| 7 | Generic | Add task | `experiments/simple-erp/current-staff-v2/add-task/reference.json` |
| 8 | Generic | Add XOR | `experiments/simple-erp/current-staff-v2/add-xor/reference.json` |
| 9 | Generic | Combined | `experiments/simple-erp/current-staff-v2/combined/reference.json` |
| 10 | Generic | Unchanged control | `experiments/simple-erp/current-staff-v2/unchanged-control/reference.json` |
| 11-14 | Ablation | Cases 1-4 with `--pattern-rules=off` | as above |

## Change control during evaluation

No code changes while the run list is open. A defect found during the runs is
logged in `collab/PROGRESS.md` with the run that showed it. If it must be
fixed, the fix gets a new tag (`freeze-eval-v2`) and every run affected by the
changed code is repeated on the new tag, not only the run that failed. Results
from different tags are never mixed in one table.
