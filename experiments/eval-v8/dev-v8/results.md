# Evaluation v8 results, Simple-ERP development block, arm v8

Runs recorded: 4. Valid (provenance matches the freeze): 4, of which 0 ended without a plan and score as method failures (F1 0, rubric 0).

## Per run

File P/R/F1 count edits of existing files (METHODOLOGY.md); files the plan creates are listed as new files and judged by the Prerequisites rubric item.

| Run | Case | Mode | Seed | Status | File P | File R | File F1 | New files | Rubric | Critical | Minutes | Detectors |
|---:|---|---|---:|---|---:|---:|---:|---|---:|---|---:|---|
| 1 | skip | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 3.7 | skip_invisible_bypass |
| 2 | redo | on | 42 | NEEDS_REVIEW | 0.33 | 1.00 | 0.50 | - | - | - | 6.7 | redo_invisible_loop |
| 3 | switch | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 4.1 | switch_invisible_branch |
| 4 | nfc | on | 42 | NEEDS_REVIEW | 0.40 | 1.00 | 0.57 | - | - | - | 6.4 | nfc_stored_route |

## Per case and mode

| Case | Mode | File F1 | File recall | Rubric | Minutes |
|---|---|---|---|---|---|
| nfc | on | 0.571 (n=1) | 1.000 (n=1) | - | 6.416 (n=1) |
| redo | on | 0.500 (n=1) | 1.000 (n=1) | - | 6.743 (n=1) |
| skip | on | 1.000 (n=1) | 1.000 (n=1) | - | 3.750 (n=1) |
| switch | on | 1.000 (n=1) | 1.000 (n=1) | - | 4.059 (n=1) |

## Pattern rules on vs off (Mann-Whitney U, exact two-sided)

| Scope | Metric | On | Off | U | p |
|---|---|---|---|---:|---:|
