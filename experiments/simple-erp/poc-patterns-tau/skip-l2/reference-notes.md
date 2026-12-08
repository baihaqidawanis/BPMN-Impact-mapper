# Skip τ Level 2 ground truth

Before is `docs/bpm-haqi/roles/staff/inventory/level-2/role-staff-l2-inv-adjustment.bpmn` from Simple-ERP `c934497`, simplified: the six `Siapkan hasil cabang` tasks are replaced by one result join followed by a single `Siapkan hasil cabang` task, and the `Adjustment DRAFT?` and `Adjustment COMPLETED?` checks are left out (the full diagram is in `skip-l2-canonical`). Branches that reach the join without a task exist in both before and after, so they are not part of the change. After adds one sequence flow, `SkipReviewAndPost`, from gateway `Adjustment SUBMITTED?` straight to the result merge. An adjustment whose lines all have zero difference skips the `Review dan cek snapshot` and `Post selisih` stages. No activity sits on that branch, so the activity-graph reduction inserts a skip τ between the two gateways. The existing `Ya` flow becomes `Ya; ada selisih nonnol`, and the `Submit adjustment` stage documentation states the new submit outcome.

The business rule matches the named-task Skip fixture in `poc-patterns/skip`. There it is drawn on the Level 3 submit diagram with the named task `CloseWithoutAdjustment`. Here it is drawn as an invisible task on the Level 2 stage flow, which is where a business user would draw "skip approval".

| File | Source-backed reason |
|---|---|
| `backend/internal/inventory/adapter/postgres/store.go` | `Store.TransitionAdjustment` (lines 120–187) locks the adjustment, validates version and DRAFT, and writes SUBMITTED for the submit action. The submit must compare every line and write NO_ADJUSTMENT when all differences are zero. |
| `backend/test/integration/operations_test.go` | The integration tests at lines 253 and 274 exercise the inventory transition through the runtime store. Add cases for an all-zero adjustment, opposing nonzero deltas, and stale submission. |

The status constraint in `backend/migrations/000005_operations.up.sql:36` excludes `NO_ADJUSTMENT`, so a forward migration is required. It is a new file and is scored under the prerequisites rubric item, not as a file reference.

## Acceptance checks

- An all-zero adjustment becomes NO_ADJUSTMENT on submit, with a new version and audit, and never appears in the review queue. Stock balances and stock movements do not change.
- One nonzero line, including opposing nonzero lines, becomes SUBMITTED as before.
- A stale version or a non-DRAFT adjustment fails without mutation.
- Review and Post keep rejecting anything that is not SUBMITTED or APPROVED.
