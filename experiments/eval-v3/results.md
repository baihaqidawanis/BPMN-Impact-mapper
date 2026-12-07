# Evaluation v3 results

Runs recorded: 8. Valid (provenance matches the freeze, plan scored): 8.

## Per run

| Run | Case | Mode | Seed | Status | File P | File R | File F1 | Rubric | Critical | Minutes | Detectors |
|---:|---|---|---:|---|---:|---:|---:|---:|---|---:|---|
| 1 | skip | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | 3.6 | skip_invisible_bypass |
| 2 | redo | on | 42 | NEEDS_REVIEW | 0.33 | 1.00 | 0.50 | - | - | 5.0 | redo_invisible_loop |
| 3 | switch | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | 11.5 | switch_invisible_branch |
| 4 | nfc | on | 42 | NEEDS_REVIEW | 0.50 | 1.00 | 0.67 | - | - | 6.6 | nfc_stored_route |
| 5 | skip | off | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | 3.4 | - |
| 6 | redo | off | 42 | NEEDS_REVIEW | 0.00 | 0.00 | 0.00 | - | - | 2.3 | - |
| 7 | switch | off | 42 | NEEDS_REVIEW | 0.50 | 1.00 | 0.67 | - | - | 6.4 | - |
| 8 | nfc | off | 42 | NEEDS_REVIEW | 0.14 | 0.50 | 0.22 | - | - | 10.5 | - |

## Per case and mode

| Case | Mode | File F1 | File recall | Rubric | Minutes |
|---|---|---|---|---|---|
| nfc | off | 0.222 (n=1) | 0.500 (n=1) | - | 10.549 (n=1) |
| nfc | on | 0.667 (n=1) | 1.000 (n=1) | - | 6.646 (n=1) |
| redo | off | 0.000 (n=1) | 0.000 (n=1) | - | 2.300 (n=1) |
| redo | on | 0.500 (n=1) | 1.000 (n=1) | - | 5.049 (n=1) |
| skip | off | 1.000 (n=1) | 1.000 (n=1) | - | 3.365 (n=1) |
| skip | on | 1.000 (n=1) | 1.000 (n=1) | - | 3.551 (n=1) |
| switch | off | 0.667 (n=1) | 1.000 (n=1) | - | 6.395 (n=1) |
| switch | on | 1.000 (n=1) | 1.000 (n=1) | - | 11.537 (n=1) |

## Pattern rules on vs off (Mann-Whitney U, exact two-sided)

| Scope | Metric | On | Off | U | p |
|---|---|---|---|---:|---:|
| skip | file F1 | 1.000 (n=1) | 1.000 (n=1) | 0.5 | 1.0000 |
| redo | file F1 | 0.500 (n=1) | 0.000 (n=1) | 1.0 | 1.0000 |
| switch | file F1 | 1.000 (n=1) | 0.667 (n=1) | 1.0 | 1.0000 |
| nfc | file F1 | 0.667 (n=1) | 0.222 (n=1) | 1.0 | 1.0000 |
| all pattern cases | file F1 | 0.792 ± 0.250 (n=4) | 0.472 ± 0.448 (n=4) | 11.5 | 0.4000 |
