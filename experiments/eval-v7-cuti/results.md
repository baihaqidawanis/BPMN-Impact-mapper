# Evaluation v7 results (Simple-Cuti)

Runs recorded: 4. Valid (provenance matches the freeze): 4, of which 0 ended without a plan and score as method failures (F1 0, rubric 0).

## Per run

File P/R/F1 count edits of existing files (METHODOLOGY.md); files the plan creates are listed as new files and judged by the Prerequisites rubric item.

| Run | Case | Mode | Seed | Status | File P | File R | File F1 | New files | Rubric | Critical | Minutes | Detectors |
|---:|---|---|---:|---|---:|---:|---:|---|---:|---|---:|---|
| 1 | skip | on | 42 | NEEDS_REVIEW | 0.50 | 0.50 | 0.50 | - | - | - | 3.3 | skip_invisible_bypass |
| 2 | redo | on | 42 | NEEDS_REVIEW | 0.50 | 0.67 | 0.57 | - | - | - | 5.7 | redo_invisible_loop |
| 3 | switch | on | 42 | NEEDS_REVIEW | 0.00 | 0.00 | 0.00 | - | - | - | 6.4 | switch_invisible_branch |
| 4 | add-task | on | 42 | NEEDS_REVIEW | 0.50 | 0.33 | 0.40 | - | - | - | 2.0 | - |

## Per case and mode

| Case | Mode | File F1 | File recall | Rubric | Minutes |
|---|---|---|---|---|---|
| add-task | on | 0.400 (n=1) | 0.333 (n=1) | - | 2.020 (n=1) |
| redo | on | 0.571 (n=1) | 0.667 (n=1) | - | 5.674 (n=1) |
| skip | on | 0.500 (n=1) | 0.500 (n=1) | - | 3.264 (n=1) |
| switch | on | 0.000 (n=1) | 0.000 (n=1) | - | 6.415 (n=1) |

## Pattern rules on vs off (Mann-Whitney U, exact two-sided)

| Scope | Metric | On | Off | U | p |
|---|---|---|---|---:|---:|
