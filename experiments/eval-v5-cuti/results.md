# Evaluation v5 results

Runs recorded: 8. Valid (provenance matches the freeze): 8, of which 0 ended without a plan and score as method failures (F1 0, rubric 0).

## Per run

File P/R/F1 count edits of existing files (METHODOLOGY.md); files the plan creates are listed as new files and judged by the Prerequisites rubric item.

| Run | Case | Mode | Seed | Status | File P | File R | File F1 | New files | Rubric | Critical | Minutes | Detectors |
|---:|---|---|---:|---|---:|---:|---:|---|---:|---|---:|---|
| 1 | skip | on | 42 | NEEDS_REVIEW | 0.00 | 0.00 | 0.00 | - | - | - | 3.0 | skip_invisible_bypass |
| 2 | redo | on | 42 | NEEDS_REVIEW | 0.33 | 0.33 | 0.33 | - | - | - | 3.6 | redo_invisible_loop |
| 3 | switch | on | 42 | NEEDS_REVIEW | 0.50 | 0.50 | 0.50 | - | - | - | 5.1 | switch_invisible_branch |
| 4 | skip | off | 42 | NEEDS_REVIEW | 0.00 | 0.00 | 0.00 | - | - | - | 2.8 | - |
| 5 | redo | off | 42 | NEEDS_REVIEW | 0.25 | 0.33 | 0.29 | - | - | - | 4.3 | - |
| 6 | switch | off | 42 | NEEDS_REVIEW | 0.33 | 0.50 | 0.40 | - | - | - | 4.9 | - |
| 7 | add-task | on | 42 | NEEDS_REVIEW | 0.50 | 0.33 | 0.40 | - | - | - | 1.8 | - |
| 8 | unchanged | on | 42 | NO_CHANGE | - | - | - | - | - | - | 0.0 | - |

## No-change control

| Run | Seed | False edit | Files |
|---:|---:|---|---|
| 8 | 42 | no (diff found no change) | - |

## Per case and mode

| Case | Mode | File F1 | File recall | Rubric | Minutes |
|---|---|---|---|---|---|
| add-task | on | 0.400 (n=1) | 0.333 (n=1) | - | 1.763 (n=1) |
| redo | off | 0.286 (n=1) | 0.333 (n=1) | - | 4.308 (n=1) |
| redo | on | 0.333 (n=1) | 0.333 (n=1) | - | 3.614 (n=1) |
| skip | off | 0.000 (n=1) | 0.000 (n=1) | - | 2.780 (n=1) |
| skip | on | 0.000 (n=1) | 0.000 (n=1) | - | 2.998 (n=1) |
| switch | off | 0.400 (n=1) | 0.500 (n=1) | - | 4.914 (n=1) |
| switch | on | 0.500 (n=1) | 0.500 (n=1) | - | 5.072 (n=1) |
| unchanged | on | - | - | - | - |

## Pattern rules on vs off (Mann-Whitney U, exact two-sided)

| Scope | Metric | On | Off | U | p |
|---|---|---|---|---:|---:|
| skip | file F1 | 0.000 (n=1) | 0.000 (n=1) | 0.5 | 1.0000 |
| redo | file F1 | 0.333 (n=1) | 0.286 (n=1) | 1.0 | 1.0000 |
| switch | file F1 | 0.500 (n=1) | 0.400 (n=1) | 1.0 | 1.0000 |
| all pattern cases | file F1 | 0.278 ± 0.255 (n=3) | 0.229 ± 0.206 (n=3) | 5.5 | 0.8000 |
