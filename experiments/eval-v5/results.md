# Evaluation v5 results

Runs recorded: 30. Valid (provenance matches the freeze): 30, of which 1 ended without a plan and score as method failures (F1 0, rubric 0).

## Per run

File P/R/F1 count edits of existing files (METHODOLOGY.md); files the plan creates are listed as new files and judged by the Prerequisites rubric item.

| Run | Case | Mode | Seed | Status | File P | File R | File F1 | New files | Rubric | Critical | Minutes | Detectors |
|---:|---|---|---:|---|---:|---:|---:|---|---:|---|---:|---|
| 1 | skip | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 3.1 | skip_invisible_bypass |
| 2 | redo | on | 42 | NEEDS_REVIEW | 0.50 | 1.00 | 0.67 | - | - | - | 2.2 | redo_invisible_loop |
| 3 | switch | on | 42 | NEEDS_REVIEW | 1.00 | 0.50 | 0.67 | - | - | - | 2.2 | switch_invisible_branch |
| 4 | nfc | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 4.3 | nfc_stored_route |
| 5 | skip | off | 42 | NEEDS_REVIEW | 0.00 | 0.00 | 0.00 | - | - | - | 1.1 | - |
| 6 | redo | off | 42 | NEEDS_REVIEW | 0.00 | 0.00 | 0.00 | - | - | - | 1.3 | - |
| 7 | switch | off | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 10.5 | - |
| 8 | nfc | off | 42 | NEEDS_REVIEW | 0.50 | 1.00 | 0.67 | - | - | - | 9.1 | - |
| 9 | skip | on | 43 | NEEDS_REVIEW | 1.00 | 0.50 | 0.67 | - | - | - | 3.8 | skip_invisible_bypass |
| 10 | redo | on | 43 | PAUSED | - | 0.00 | 0.00 | - | 0.0 | yes | 1.7 | redo_invisible_loop |
| 11 | switch | on | 43 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 4.7 | switch_invisible_branch |
| 12 | nfc | on | 43 | NEEDS_REVIEW | 0.67 | 1.00 | 0.80 | - | - | - | 4.8 | nfc_stored_route |
| 13 | skip | off | 43 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 3.9 | - |
| 14 | redo | off | 43 | NEEDS_REVIEW | 0.33 | 1.00 | 0.50 | - | - | - | 2.3 | - |
| 15 | switch | off | 43 | NEEDS_REVIEW | 1.00 | 0.50 | 0.67 | - | - | - | 4.4 | - |
| 16 | nfc | off | 43 | NEEDS_REVIEW | 0.33 | 0.50 | 0.40 | - | - | - | 9.1 | - |
| 17 | skip | on | 44 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 3.8 | skip_invisible_bypass |
| 18 | redo | on | 44 | NEEDS_REVIEW | 0.50 | 1.00 | 0.67 | - | - | - | 2.6 | redo_invisible_loop |
| 19 | switch | on | 44 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 2.9 | switch_invisible_branch |
| 20 | nfc | on | 44 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 5.0 | nfc_stored_route |
| 21 | skip | off | 44 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 3.6 | - |
| 22 | redo | off | 44 | NEEDS_REVIEW | 0.00 | 0.00 | 0.00 | - | - | - | 2.1 | - |
| 23 | switch | off | 44 | NEEDS_REVIEW | 0.67 | 1.00 | 0.80 | - | - | - | 6.2 | - |
| 24 | nfc | off | 44 | NEEDS_REVIEW | 0.50 | 1.00 | 0.67 | - | - | - | 8.8 | - |
| 25 | redo-holdout | on | 42 | NEEDS_REVIEW | 0.33 | 1.00 | 0.50 | - | - | - | 6.0 | - |
| 26 | switch-holdout | on | 42 | NEEDS_REVIEW | 0.50 | 0.50 | 0.50 | - | - | - | 5.9 | - |
| 27 | add-task | on | 42 | COMPLETE | 1.00 | 1.00 | 1.00 | - | - | - | 2.4 | - |
| 28 | add-xor | on | 42 | NEEDS_REVIEW | 1.00 | 0.67 | 0.80 | - | - | - | 3.0 | - |
| 29 | combined | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 9.2 | - |
| 30 | unchanged | on | 42 | NO_CHANGE | - | - | - | - | - | - | 0.0 | - |

## No-change control

| Run | Seed | False edit | Files |
|---:|---:|---|---|
| 30 | 42 | no (diff found no change) | - |

## Per case and mode

| Case | Mode | File F1 | File recall | Rubric | Minutes |
|---|---|---|---|---|---|
| add-task | on | 1.000 (n=1) | 1.000 (n=1) | - | 2.362 (n=1) |
| add-xor | on | 0.800 (n=1) | 0.667 (n=1) | - | 2.965 (n=1) |
| combined | on | 1.000 (n=1) | 1.000 (n=1) | - | 9.185 (n=1) |
| nfc | off | 0.578 ± 0.154 (n=3) | 0.833 ± 0.289 (n=3) | - | 8.999 ± 0.201 (n=3) |
| nfc | on | 0.933 ± 0.115 (n=3) | 1.000 ± 0.000 (n=3) | - | 4.690 ± 0.326 (n=3) |
| redo | off | 0.167 ± 0.289 (n=3) | 0.333 ± 0.577 (n=3) | - | 1.920 ± 0.524 (n=3) |
| redo | on | 0.444 ± 0.385 (n=3) | 0.667 ± 0.577 (n=3) | 0.000 (n=1) | 2.163 ± 0.406 (n=3) |
| redo-holdout | on | 0.500 (n=1) | 1.000 (n=1) | - | 5.954 (n=1) |
| skip | off | 0.667 ± 0.577 (n=3) | 0.667 ± 0.577 (n=3) | - | 2.871 ± 1.557 (n=3) |
| skip | on | 0.889 ± 0.192 (n=3) | 0.833 ± 0.289 (n=3) | - | 3.549 ± 0.395 (n=3) |
| switch | off | 0.822 ± 0.168 (n=3) | 0.833 ± 0.289 (n=3) | - | 7.045 ± 3.136 (n=3) |
| switch | on | 0.889 ± 0.192 (n=3) | 0.833 ± 0.289 (n=3) | - | 3.250 ± 1.258 (n=3) |
| switch-holdout | on | 0.500 (n=1) | 0.500 (n=1) | - | 5.928 (n=1) |
| unchanged | on | - | - | - | - |

## Pattern rules on vs off (Mann-Whitney U, exact two-sided)

| Scope | Metric | On | Off | U | p |
|---|---|---|---|---:|---:|
| skip | file F1 | 0.889 ± 0.192 (n=3) | 0.667 ± 0.577 (n=3) | 5.0 | 1.0000 |
| redo | file F1 | 0.444 ± 0.385 (n=3) | 0.167 ± 0.289 (n=3) | 7.0 | 0.4000 |
| switch | file F1 | 0.889 ± 0.192 (n=3) | 0.822 ± 0.168 (n=3) | 5.5 | 1.0000 |
| nfc | file F1 | 0.933 ± 0.115 (n=3) | 0.578 ± 0.154 (n=3) | 9.0 | 0.1000 |
| all pattern cases | file F1 | 0.789 ± 0.294 (n=12) | 0.558 ± 0.386 (n=12) | 99.0 | 0.1190 |
