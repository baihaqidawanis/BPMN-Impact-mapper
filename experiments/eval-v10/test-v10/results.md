# Evaluation v10 results, held-out block (seed 42, one run per case)

Runs recorded: 10. Valid (provenance matches the freeze): 10, of which 0 ended without a plan and score as method failures (F1 0, rubric 0).

## Per run

File P/R/F1 count edits of existing files (METHODOLOGY.md); files the plan creates are listed as new files and judged by the Prerequisites rubric item.

| Run | Case | Mode | Seed | Status | File P | File R | File F1 | New files | Rubric | Critical | Minutes | Detectors |
|---:|---|---|---:|---|---:|---:|---:|---|---:|---|---:|---|
| 1 | add-task-adj-review-note-holdout | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 1.8 | - |
| 2 | add-task-ap-invoice-void-confirm-holdout | on | 42 | NEEDS_REVIEW | 1.00 | 0.50 | 0.67 | - | - | - | 1.9 | - |
| 3 | add-task-master-create-audit-holdout | on | 42 | NEEDS_REVIEW | 1.00 | 1.00 | 1.00 | - | - | - | 1.7 | - |
| 4 | add-gateway-ap-payment-void-period-holdout | on | 42 | NEEDS_REVIEW | 1.00 | 0.50 | 0.67 | - | - | - | 3.0 | - |
| 5 | add-gateway-master-code-format-holdout | on | 42 | NEEDS_REVIEW | 0.33 | 1.00 | 0.50 | - | - | - | 6.6 | - |
| 6 | skip-delivery-reverse-holdout | on | 42 | COMPLETE | 1.00 | 1.00 | 1.00 | - | - | - | 2.6 | skip_invisible_bypass |
| 7 | redo-settings-timezone-holdout | on | 42 | NEEDS_REVIEW | 0.00 | 0.00 | 0.00 | - | - | - | 2.1 | redo_invisible_loop |
| 8 | switch-ap-match-rounding-holdout | on | 42 | NEEDS_REVIEW | 0.00 | 0.00 | 0.00 | - | - | - | 3.7 | switch_invisible_branch |
| 9 | nfc-ap-payment-post-void-route-holdout | on | 42 | NEEDS_REVIEW | 0.67 | 1.00 | 0.80 | - | - | - | 15.9 | nfc_stored_route |
| 10 | unchanged-inv-movements-control | on | 42 | NO_CHANGE | - | - | - | - | - | - | 0.0 | - |

## No-change control

| Run | Seed | False edit | Files |
|---:|---:|---|---|
| 10 | 42 | no (diff found no change) | - |

## Per case and mode

| Case | Mode | File F1 | File recall | Rubric | Minutes |
|---|---|---|---|---|---|
| add-gateway-ap-payment-void-period-holdout | on | 0.667 (n=1) | 0.500 (n=1) | - | 2.999 (n=1) |
| add-gateway-master-code-format-holdout | on | 0.500 (n=1) | 1.000 (n=1) | - | 6.650 (n=1) |
| add-task-adj-review-note-holdout | on | 1.000 (n=1) | 1.000 (n=1) | - | 1.773 (n=1) |
| add-task-ap-invoice-void-confirm-holdout | on | 0.667 (n=1) | 0.500 (n=1) | - | 1.871 (n=1) |
| add-task-master-create-audit-holdout | on | 1.000 (n=1) | 1.000 (n=1) | - | 1.696 (n=1) |
| nfc-ap-payment-post-void-route-holdout | on | 0.800 (n=1) | 1.000 (n=1) | - | 15.896 (n=1) |
| redo-settings-timezone-holdout | on | 0.000 (n=1) | 0.000 (n=1) | - | 2.098 (n=1) |
| skip-delivery-reverse-holdout | on | 1.000 (n=1) | 1.000 (n=1) | - | 2.567 (n=1) |
| switch-ap-match-rounding-holdout | on | 0.000 (n=1) | 0.000 (n=1) | - | 3.748 (n=1) |
| unchanged-inv-movements-control | on | - | - | - | - |

## Pattern rules on vs off (Mann-Whitney U, exact two-sided)

| Scope | Metric | On | Off | U | p |
|---|---|---|---|---:|---:|

## Files per run

| Run | Case | True positive | False positive | False negative |
|---:|---|---|---|---|
| 1 | add-task-adj-review-note-holdout | backend/internal/inventory/adapter/postgres/store.go, backend/test/integration/operations_test.go, frontend/features/inventory/inventory-adjustment-panel.tsx | - | - |
| 2 | add-task-ap-invoice-void-confirm-holdout | frontend/features/finance/finance-workspace.tsx | - | frontend/tests/finance-workspace.test.tsx |
| 3 | add-task-master-create-audit-holdout | backend/internal/masterdata/adapter/postgres/store.go, backend/test/integration/readiness_regression_test.go | - | - |
| 4 | add-gateway-ap-payment-void-period-holdout | backend/internal/finance/adapter/postgres/store.go | - | backend/test/integration/finance_test.go |
| 5 | add-gateway-master-code-format-holdout | backend/internal/masterdata/domain/entity.go, backend/internal/masterdata/domain/entity_test.go | backend/internal/masterdata/adapter/http/handler.go, backend/internal/masterdata/adapter/postgres/store.go, backend/test/integration/readiness_regression_test.go, frontend/features/master-data/master-data-panel.tsx | - |
| 6 | skip-delivery-reverse-holdout | backend/internal/sales/adapter/postgres/store.go, backend/test/integration/finance_test.go | - | - |
| 7 | redo-settings-timezone-holdout | - | backend/internal/masterdata/adapter/postgres/settings.go | backend/internal/masterdata/domain/settings.go, backend/internal/masterdata/domain/settings_test.go |
| 8 | switch-ap-match-rounding-holdout | - | backend/internal/finance/adapter/postgres/store.go, backend/test/integration/finance_test.go | backend/internal/finance/domain/finance.go, backend/internal/finance/domain/finance_test.go |
| 9 | nfc-ap-payment-post-void-route-holdout | backend/internal/finance/adapter/postgres/store.go, backend/test/integration/finance_test.go | backend/internal/purchasing/adapter/postgres/store.go | - |

Held-out cases scored: 9 of 9. Mean file precision 0.667, recall 0.667, F1 0.626 (a case without a plan scores F1 0 and is left out of mean precision). Pooled: 13 true positives, 8 false positives, 6 false negatives (precision 13/21, recall 13/19).
