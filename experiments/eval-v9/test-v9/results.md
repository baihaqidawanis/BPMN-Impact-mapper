# Evaluation v9 results, held-out block (seed 42, runs from the web)

Runs recorded: 7. Valid (provenance matches the freeze): 7, of which 0 ended without a plan and score as method failures (F1 0, rubric 0).

## Per run

File P/R/F1 count edits of existing files (METHODOLOGY.md); files the plan creates are listed as new files and judged by the Prerequisites rubric item.

| Run | Case | Mode | Seed | Status | File P | File R | File F1 | New files | Rubric | Critical | Minutes | Detectors |
|---:|---|---|---:|---|---:|---:|---:|---|---:|---|---:|---|
| 1 | skip-po-cancel-holdout | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 2.4 | skip_invisible_bypass |
| 2 | redo-ap-resolve-holdout | on | 42 | NEEDS_REVIEW | 0.50 | 0.50 | 0.50 | - | - | - | 3.1 | redo_invisible_loop |
| 3 | switch-adj-post-holdout | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 2.4 | switch_invisible_branch |
| 4 | nfc-adj-create-holdout | on | 42 | NEEDS_REVIEW | 0.67 | 1.00 | 0.80 | - | - | - | 7.2 | nfc_stored_route |
| 5 | add-task-pr-cancel-holdout | on | 42 | NEEDS_REVIEW | 0.33 | 0.50 | 0.40 | - | - | - | 3.3 | - |
| 6 | add-gateway-gr-reverse-holdout | on | 42 | NEEDS_REVIEW | 0.50 | 0.50 | 0.50 | - | - | - | 3.6 | - |
| 7 | unchanged-inv-balances-control | on | 42 | NO_CHANGE | - | - | - | - | - | - | 0.0 | - |

## No-change control

| Run | Seed | False edit | Files |
|---:|---:|---|---|
| 7 | 42 | no (diff found no change) | - |

## Per case and mode

| Case | Mode | File F1 | File recall | Rubric | Minutes |
|---|---|---|---|---|---|
| add-gateway-gr-reverse-holdout | on | 0.500 (n=1) | 0.500 (n=1) | - | 3.575 (n=1) |
| add-task-pr-cancel-holdout | on | 0.400 (n=1) | 0.500 (n=1) | - | 3.266 (n=1) |
| nfc-adj-create-holdout | on | 0.800 (n=1) | 1.000 (n=1) | - | 7.236 (n=1) |
| redo-ap-resolve-holdout | on | 0.500 (n=1) | 0.500 (n=1) | - | 3.066 (n=1) |
| skip-po-cancel-holdout | on | 1.000 (n=1) | 1.000 (n=1) | - | 2.372 (n=1) |
| switch-adj-post-holdout | on | 1.000 (n=1) | 1.000 (n=1) | - | 2.374 (n=1) |
| unchanged-inv-balances-control | on | - | - | - | - |

## Pattern rules on vs off (Mann-Whitney U, exact two-sided)

| Scope | Metric | On | Off | U | p |
|---|---|---|---|---:|---:|

## Files per run

| Run | Case | True positive | False positive | False negative |
|---:|---|---|---|---|
| 1 | skip-po-cancel-holdout | backend/internal/purchasing/adapter/postgres/store.go, backend/test/integration/operations_test.go | - | - |
| 2 | redo-ap-resolve-holdout | backend/internal/finance/adapter/postgres/store.go | frontend/features/sales/sales-order-panel.tsx | backend/test/integration/finance_test.go |
| 3 | switch-adj-post-holdout | backend/internal/inventory/adapter/postgres/store.go, backend/test/integration/operations_test.go | - | - |
| 4 | nfc-adj-create-holdout | backend/internal/inventory/adapter/postgres/store.go, backend/test/integration/operations_test.go | backend/internal/platform/authorization/super_admin.go | - |
| 5 | add-task-pr-cancel-holdout | frontend/features/purchasing/purchase-request-panel.tsx | backend/test/integration/operations_test.go, frontend/features/sales/sales-order-panel.tsx | frontend/tests/operations-workspaces.test.tsx |
| 6 | add-gateway-gr-reverse-holdout | backend/internal/purchasing/adapter/postgres/store.go | backend/test/integration/operations_test.go | backend/test/integration/finance_test.go |

Held-out cases scored: 6 of 6. Mean file precision 0.667, recall 0.750, F1 0.700 (a case without a plan scores F1 0 and is left out of mean precision). Pooled: 9 true positives, 5 false positives, 3 false negatives (precision 9/14, recall 9/12).
