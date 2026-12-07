# Skip τ Level 2 ground truth (canonical diagram)

Before is `docs/bpm-haqi/roles/staff/inventory/level-2/role-staff-l2-inv-adjustment.bpmn` from the Simple-ERP working tree, byte for byte (the file is untracked at `c934497`; Simple-ERP's `scripts/bpm-haqi/build.py` last wrote it on 2026-11-25). `experiments/tools/build_tau_canonical.py` copies it and applies the edits below to the same bytes, so the rest of the diagram, including the six `Siapkan hasil cabang` tasks and the `Adjustment DRAFT?` and `Adjustment COMPLETED?` checks, stays as in Simple-ERP.

After adds one sequence flow, `SkipReviewAndPost`, from gateway `Adjustment SUBMITTED?` straight to the result join `result_merge`. An adjustment whose lines all have zero difference skips the `Review dan cek snapshot` and `Post selisih` stages. No activity sits on that branch, so the activity-graph reduction inserts a skip τ between the two gateways (rule R1). Every other branch into the join passes its own `Siapkan hasil cabang` task, so the new flow is the only τ in the pair. The existing `Ya` flow becomes `Ya; ada selisih nonnol`, and the `Submit adjustment` stage documentation states the new submit outcome.

The decision and the reference are those of `skip-l2`, which drew the same rule on a simplified copy of this diagram (one result task instead of six, without the two stage checks). The business rule matches the named-task Skip fixture in `poc-patterns/skip`, where it is drawn on the Level 3 submit diagram with the named task `CloseWithoutAdjustment`.

| File | Source-backed reason |
|---|---|
| `backend/internal/inventory/adapter/postgres/store.go` | `Store.TransitionAdjustment` (lines 120–187) locks the adjustment, validates version and DRAFT, and writes SUBMITTED for the submit action. The submit must compare every line and write NO_ADJUSTMENT when all differences are zero. |
| `backend/test/integration/operations_test.go` | The integration tests at lines 253 and 274 exercise the inventory transition through the runtime store. Add cases for an all-zero adjustment, opposing nonzero deltas, and stale submission. |

The status constraint in `backend/migrations/000005_operations.up.sql:36` excludes `NO_ADJUSTMENT`, so a forward migration is required. It is a new file and is scored under the Prerequisites rubric item, not as a file reference (`eval_v5.py score` lists it under new files).

## Acceptance checks

- An all-zero adjustment becomes NO_ADJUSTMENT on submit, with a new version and audit, and never appears in the review queue. Stock balances and stock movements do not change.
- One nonzero line, including opposing nonzero lines, becomes SUBMITTED as before.
- A stale version or a non-DRAFT adjustment fails without mutation.
- Review and Post keep rejecting anything that is not SUBMITTED or APPROVED.
