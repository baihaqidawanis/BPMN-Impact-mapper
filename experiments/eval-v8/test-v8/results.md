# Evaluation v8 results, held-out block, arm v8

Runs recorded: 12. Valid (provenance matches the freeze): 12, of which 0 ended without a plan and score as method failures (F1 0, rubric 0).

## Per run

File P/R/F1 count edits of existing files (METHODOLOGY.md); files the plan creates are listed as new files and judged by the Prerequisites rubric item.

| Run | Case | Mode | Seed | Status | File P | File R | File F1 | New files | Rubric | Critical | Minutes | Detectors |
|---:|---|---|---:|---|---:|---:|---:|---|---:|---|---:|---|
| 1 | redo-po-issue-holdout | on | 42 | COMPLETE | 0.25 | 1.00 | 0.40 | - | - | - | 4.8 | redo_invisible_loop |
| 2 | switch-delivery-post-holdout | on | 42 | NEEDS_REVIEW | 1.00 | 0.50 | 0.67 | - | - | - | 2.3 | switch_invisible_branch |
| 3 | skip-master-status-holdout | on | 42 | NEEDS_REVIEW | 0.50 | 0.50 | 0.50 | - | - | - | 3.1 | skip_invisible_bypass |
| 4 | nfc-ap-invoice-holdout | on | 42 | NEEDS_REVIEW | 0.33 | 1.00 | 0.50 | - | - | - | 11.8 | nfc_stored_route |
| 5 | redo-po-issue-holdout | on | 43 | NEEDS_REVIEW | 0.00 | 0.00 | 0.00 | - | - | - | 3.4 | redo_invisible_loop |
| 6 | switch-delivery-post-holdout | on | 43 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 2.3 | switch_invisible_branch |
| 7 | skip-master-status-holdout | on | 43 | NEEDS_REVIEW | 1.00 | 0.50 | 0.67 | - | - | - | 4.2 | skip_invisible_bypass |
| 8 | nfc-ap-invoice-holdout | on | 43 | NEEDS_REVIEW | 0.40 | 1.00 | 0.57 | - | - | - | 11.1 | nfc_stored_route |
| 9 | redo-po-issue-holdout | on | 44 | NEEDS_REVIEW | 0.33 | 1.00 | 0.50 | - | - | - | 4.8 | redo_invisible_loop |
| 10 | switch-delivery-post-holdout | on | 44 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 2.4 | switch_invisible_branch |
| 11 | skip-master-status-holdout | on | 44 | NEEDS_REVIEW | 0.50 | 0.50 | 0.50 | - | - | - | 2.8 | skip_invisible_bypass |
| 12 | nfc-ap-invoice-holdout | on | 44 | NEEDS_REVIEW | 0.40 | 1.00 | 0.57 | - | - | - | 11.4 | nfc_stored_route |

## Per case and mode

| Case | Mode | File F1 | File recall | Rubric | Minutes |
|---|---|---|---|---|---|
| nfc-ap-invoice-holdout | on | 0.548 ± 0.041 (n=3) | 1.000 ± 0.000 (n=3) | - | 11.437 ± 0.353 (n=3) |
| redo-po-issue-holdout | on | 0.300 ± 0.265 (n=3) | 0.667 ± 0.577 (n=3) | - | 4.307 ± 0.798 (n=3) |
| skip-master-status-holdout | on | 0.556 ± 0.096 (n=3) | 0.500 ± 0.000 (n=3) | - | 3.363 ± 0.718 (n=3) |
| switch-delivery-post-holdout | on | 0.889 ± 0.192 (n=3) | 0.833 ± 0.289 (n=3) | - | 2.301 ± 0.052 (n=3) |

## Pattern rules on vs off (Mann-Whitney U, exact two-sided)

| Scope | Metric | On | Off | U | p |
|---|---|---|---|---:|---:|
