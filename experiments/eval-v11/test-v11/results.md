# Evaluation v11 results, held-out block (seed 42, one run per case)

Runs recorded: 8. Valid (provenance matches the freeze): 8, of which 0 ended without a plan and score as method failures (F1 0, rubric 0).

## Per run

File P/R/F1 count edits of existing files (METHODOLOGY.md); files the plan creates are listed as new files and judged by the Prerequisites rubric item.

| Run | Case | Mode | Seed | Status | File P | File R | File F1 | New files | Rubric | Critical | Minutes | Detectors |
|---:|---|---|---:|---|---:|---:|---:|---|---:|---|---:|---|
| 1 | skip-adj-cancel-repeat-holdout | on | 42 | NEEDS_REVIEW | 0.67 | 1.00 | 0.80 | - | - | - | 3.3 | skip_invisible_bypass |
| 2 | switch-adj-reverse-approver-holdout | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 2.1 | switch_invisible_branch |
| 3 | redo-pr-create-duplicate-product-holdout | on | 42 | NEEDS_REVIEW | 0.00 | 0.00 | 0.00 | - | - | - | 3.5 | redo_invisible_loop |
| 4 | redo-gr-cancel-reason-length-holdout | on | 42 | NEEDS_REVIEW | 0.00 | 0.00 | 0.00 | - | - | - | 3.0 | redo_invisible_loop |
| 5 | switch-pr-copy-active-lines-holdout | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 2.8 | switch_invisible_branch |
| 6 | nfc-po-convert-issue-route-holdout | on | 42 | NEEDS_REVIEW | 0.50 | 1.00 | 0.67 | - | - | - | 8.6 | nfc_stored_route |
| 7 | nfc-gr-post-reverse-route-holdout | on | 42 | NEEDS_REVIEW | 0.25 | 0.50 | 0.33 | - | - | - | 9.0 | nfc_stored_route |
| 8 | unchanged-master-list-control | on | 42 | NO_CHANGE | - | - | - | - | - | - | 0.0 | - |

## No-change control

| Run | Seed | False edit | Files |
|---:|---:|---|---|
| 8 | 42 | no (diff found no change) | - |

## Per case and mode

| Case | Mode | File F1 | File recall | Rubric | Minutes |
|---|---|---|---|---|---|
| nfc-gr-post-reverse-route-holdout | on | 0.333 (n=1) | 0.500 (n=1) | - | 9.022 (n=1) |
| nfc-po-convert-issue-route-holdout | on | 0.667 (n=1) | 1.000 (n=1) | - | 8.643 (n=1) |
| redo-gr-cancel-reason-length-holdout | on | 0.000 (n=1) | 0.000 (n=1) | - | 2.956 (n=1) |
| redo-pr-create-duplicate-product-holdout | on | 0.000 (n=1) | 0.000 (n=1) | - | 3.463 (n=1) |
| skip-adj-cancel-repeat-holdout | on | 0.800 (n=1) | 1.000 (n=1) | - | 3.269 (n=1) |
| switch-adj-reverse-approver-holdout | on | 1.000 (n=1) | 1.000 (n=1) | - | 2.054 (n=1) |
| switch-pr-copy-active-lines-holdout | on | 1.000 (n=1) | 1.000 (n=1) | - | 2.788 (n=1) |
| unchanged-master-list-control | on | - | - | - | - |

## Pattern rules on vs off (Mann-Whitney U, exact two-sided)

| Scope | Metric | On | Off | U | p |
|---|---|---|---|---:|---:|

## Files per run

| Run | Case | True positive | False positive | False negative |
|---:|---|---|---|---|
| 1 | skip-adj-cancel-repeat-holdout | backend/internal/inventory/adapter/postgres/store.go, backend/test/integration/operations_test.go | frontend/features/purchasing/purchase-order-panel.tsx | - |
| 2 | switch-adj-reverse-approver-holdout | backend/internal/inventory/adapter/postgres/store.go, backend/test/integration/operations_test.go | - | - |
| 3 | redo-pr-create-duplicate-product-holdout | - | frontend/features/sales/delivery-panel.tsx | backend/internal/purchasing/adapter/postgres/store.go, backend/test/integration/operations_test.go |
| 4 | redo-gr-cancel-reason-length-holdout | - | frontend/features/purchasing/purchase-request-panel.tsx | backend/internal/purchasing/adapter/postgres/store.go, backend/test/integration/operations_test.go |
| 5 | switch-pr-copy-active-lines-holdout | backend/internal/purchasing/adapter/postgres/store.go, backend/test/integration/operations_test.go | - | - |
| 6 | nfc-po-convert-issue-route-holdout | backend/internal/purchasing/adapter/postgres/store.go, backend/test/integration/operations_test.go | backend/internal/purchasing/adapter/http/handler.go, backend/internal/purchasing/adapter/http/handler_test.go | - |
| 7 | nfc-gr-post-reverse-route-holdout | backend/internal/purchasing/adapter/postgres/store.go | backend/internal/inventory/adapter/postgres/store.go, backend/internal/sales/adapter/postgres/store.go, backend/test/integration/operations_test.go | backend/test/integration/finance_test.go |

Held-out cases scored: 7 of 7. Mean file precision 0.488, recall 0.643, F1 0.543 (a case without a plan scores F1 0 and is left out of mean precision). Pooled: 9 true positives, 8 false positives, 5 false negatives (precision 9/17, recall 9/14).
