# Evaluation v8: v8 against v7

Decision rule and outcome as in docs/EVALUATION-FREEZE-v8.md: whole-plan file F1 per run.

## Test: held-out cases (pairs of the same case and seed)

Not scored yet: run `score` for test-v8 and test-v7.

## Development guard: the four Simple-ERP E3 pattern cases, seed 42, against E3 v5

| Case | F1 v5 (E3) | F1 v8 |
|---|---:|---:|
| skip | 1.000 | 1.000 |
| redo | 0.667 | 0.500 |
| switch | 0.667 | 1.000 |
| nfc | 1.000 | 0.571 |

Mean F1 over the 4 cases scored in both: v5 0.833, v8 0.768; the guard needs v8 at least 0.783.

## Simple-Cuti (descriptive, development)

Not scored yet: run `score` for cuti-v8.

## Decision

Not decided: a block is missing or incomplete.
