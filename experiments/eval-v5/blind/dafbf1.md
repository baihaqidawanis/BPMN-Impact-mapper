<!-- case: skip -->
# BPMN change plan

This draft is awaiting review. Resolve the open questions before implementing it.

## Process changes

1. **Modify sequence flow (Ya; semua selisih nol).** A file change is proposed.
2. **Modify gateway condition (Adjustment SUBMITTED?).** A file change is proposed.

## Prerequisites

- Prerequisite (from the schema facts): create a new forward migration backend/migrations/000013_allow_no_adjustment_in_inventory_adjustments.up.sql that replaces the CHECK constraint on table inventory_adjustments, column status, defined in backend/migrations/000005_operations.up.sql, so it also allows 'NO_ADJUSTMENT'; keep backend/migrations/000005_operations.up.sql unchanged. Add the matching .down.sql: it blocks the rollback while existing rows still hold status = 'NO_ADJUSTMENT', and restores the previous CHECK constraint only when none remain.

## Proposed implementation

### 1. `backend/internal/inventory/adapter/postgres/store.go` (MODIFY)

**Modify sequence flow (Ya; semua selisih nol).** `Store.PostAdjustment`. Modify Store.PostAdjustment to detect zero-delta adjustments, set status to 'NO_ADJUSTMENT', skip stock movement writes, and log 'NO_ADJUSTMENT' in the audit table. Non-zero delta adjustments retain existing behavior.

Today: The function Store.PostAdjustment (lines 196-268 in store.go) currently inserts into stock_movements for every approved adjustment and logs 'APPROVED' in the audit table (lines 247, 256). It does not distinguish between zero-delta and non-zero-delta adjustments; all approved adjustments trigger a stock movement write and a status change to 'APPROVED'. The BPMN indicates that adjustments with zero delta should skip the 'Review' and 'Post' stages and result in 'NO_ADJUSTMENT' without stock movement writes.

Required: The function must support the 'Ya; semua selisih nol' path where 'Submit adjustment' transitions directly to 'result_merge' with 'NO_ADJUSTMENT' status, skipping 'Review' and 'Post' stages, and ensuring no stock movements are created.

**Why this edit**

The BPMN requires a new branch 'Ya; semua selisih nol' from the 'Adjustment SUBMITTED?' gateway to bypass the review and post stages, resulting in a 'NO_ADJUSTMENT' status with no stock movement. The current implementation treats all approved adjustments as requiring a stock movement. We must introduce a check for zero delta across all lines. If zero delta is detected, the function must commit the document with 'NO_ADJUSTMENT' status and skip the stock movement insertion and 'APPROVED' audit logging, instead logging 'NO_ADJUSTMENT'. Non-zero delta adjustments must retain the existing behavior.

1. In Store.PostAdjustment, calculate the delta for each line (counted_quantity - snapshot_quantity). If all deltas are zero, set the adjustment status to 'NO_ADJUSTMENT' and log an audit record with status 'NO_ADJUSTMENT' instead of 'APPROVED'.
2. In Store.PostAdjustment, skip the INSERT into stock_movements when the status is 'NO_ADJUSTMENT' (all deltas zero).
3. In Store.PostAdjustment, retain the existing INSERT into stock_movements and 'APPROVED' audit logging when at least one delta is non-zero.
4. Ensure the audit log entry for 'NO_ADJUSTMENT' includes the adjustment ID and the actor, matching the format of existing audit entries but with the new status code.
5. Update the transaction commit logic to finalize the 'NO_ADJUSTMENT' state immediately without proceeding to the review or post subprocesses.
6. Add validation to ensure that the 'NO_ADJUSTMENT' path does not trigger any downstream notifications or side effects intended for stock movements.
7. Verify that the status 'NO_ADJUSTMENT' is stored in the inventory_adjustments table and visible to the UI for the 'Hasil proses diperiksa' step.
8. Confirm that the 'Ya; ada selisih nonnol' path continues to trigger the review stage and subsequent stock movement logic as before.

**Acceptance checks**

- When all adjustment lines have zero delta (counted_quantity equals snapshot_quantity), the function returns status 'NO_ADJUSTMENT' and the audit log records 'NO_ADJUSTMENT' without creating any stock_movements.
- When at least one adjustment line has a non-zero delta, the function proceeds to the review flow and does not return 'NO_ADJUSTMENT' immediately.
- When no adjustment lines exist or input is invalid, the function returns an error and does not create an adjustment document or audit entry.

Evidence: `CH01-C02-E01`, `CH01-C02-E04`, `bbfc8d67de429ebe9a7b8382`, `9ffb5528ce42f6d6d6f55920`, `8ab392bafe8a2119ec5a72d3`, `CH03-C01-E01`, `CH03-C01-E02`

**Modify gateway condition (Adjustment SUBMITTED?).** Covered by the consolidated plan for this file (`backend/internal/inventory/adapter/postgres/store.go`, listed under MODIFY_SEQUENCE_FLOW "Ya; semua selisih nol" (SkipReviewAndPost)); no separate edit.

Today: The function Store.PostAdjustment (lines 196-268 in store.go) currently inserts into stock_movements for every approved adjustment and logs 'APPROVED' in the audit table (lines 247, 256). It does not distinguish between zero-delta and non-zero-delta adjustments; all approved adjustments trigger a stock movement write and a status change to 'APPROVED'. The BPMN indicates that adjustments with zero delta should skip the 'Review' and 'Post' stages and result in 'NO_ADJUSTMENT' without stock movement writes.

Required: The function must support the 'Ya; semua selisih nol' path where 'Submit adjustment' transitions directly to 'result_merge' with 'NO_ADJUSTMENT' status, skipping 'Review' and 'Post' stages, and ensuring no stock movements are created.

**Why this edit**

The BPMN change adds a new condition 'Ya; semua baris berselisih nol' to gateway 'Adjustment SUBMITTED?' (role_staff_l2_inv_adjustment_gate1), routing execution directly to the result merge and skipping the review/post stages. The source code at backend/internal/inventory/adapter/postgres/store.go contains the logic for 'Submit adjustment' (lines 76-119). Specifically, line 107 inserts into inventory_adjustment_lines. The new requirement implies that when the difference is zero, the system must handle this specific 'NO_ADJUSTMENT' case (likely by setting a status or flag and skipping further '

1. Implemented by the consolidated MODIFY plan for `backend/internal/inventory/adapter/postgres/store.go` (MODIFY_SEQUENCE_FLOW "Ya; semua selisih nol" (SkipReviewAndPost)).

**Acceptance checks**

- Covered by the acceptance checks of the consolidated plan for `backend/internal/inventory/adapter/postgres/store.go` (MODIFY_SEQUENCE_FLOW "Ya; semua selisih nol" (SkipReviewAndPost)).

Evidence: `b60d11995eee45860ca39cdc`, `bbfc8d67de429ebe9a7b8382`, `9ffb5528ce42f6d6d6f55920`, `8ab392bafe8a2119ec5a72d3`

### 2. `backend/test/integration/operations_test.go` (MODIFY)

**Modify sequence flow (Ya; semua selisih nol).** `TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot`. Update the test 'TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot' to cover the new 'NO_ADJUSTMENT' path introduced by the BPMN change, ensuring that zero-delta adjustments skip the 'Post' step and result in 'NO_ADJUSTMENT' status without creating stock movements. Add a new test case for zero-delta scenarios and a negative test case for invalid input.

Today: The existing test 'TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot' (lines 274-324) creates an adjustment, submits it, approves it, and then attempts to post it. It validates recovery from stale snapshots after approval and posting. The current behavior assumes a path where 'Post' is always executed after approval, and it does not cover the new 'NO_ADJUSTMENT' path where 'Post' is skipped.

Required: The test must verify that when all adjustment lines have zero delta, the function returns status 'NO_ADJUSTMENT' and skips the 'Post' step, resulting in no stock movements being created. The test must also verify that non-zero delta adjustments still trigger the 'Post' step and result in 'APPROVED' status with stock movements.

**Why this edit**

The BPMN change introduces a new branch ('Ya; semua selisih nol') that bypasses the 'Review' and 'Post' stages, resulting in a 'NO_ADJUSTMENT' status. The existing test focuses on the 'Post' path and must be updated to reflect this new behavior. A new test case is required to verify the zero-delta path, ensuring that no stock movements are created and the status is correctly set to 'NO_ADJUSTMENT'.

1. Update 'TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot' to include a scenario where all adjustment lines have zero delta, verifying that the status becomes 'NO_ADJUSTMENT' and no stock movements are created.
2. Add a new test case 'TestInventoryAdjustmentZeroDeltaSkipsPost' that creates an adjustment with zero delta, submits it, and verifies that the 'Post' step is skipped and the status is 'NO_ADJUSTMENT'.
3. Modify the assertion logic in 'TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot' to check for 'NO_ADJUSTMENT' status when the delta is zero, instead of expecting 'APPROVED' and stock movements.
4. Ensure that the test setup for zero-delta scenarios uses valid input (e.g., counted_quantity equals snapshot_quantity) to pass validation and trigger the 'NO_ADJUSTMENT' path.
5. Add a negative test case 'TestInventoryAdjustmentInvalidInput' that attempts to create an adjustment with invalid input (e.g., negative quantity) and verifies that an error is returned.
6. Update the test to verify that the audit log entry for 'NO_ADJUSTMENT' includes the adjustment ID and actor, matching the format of existing audit entries.
7. Ensure that the test verifies that no stock movement records are created for zero-delta adjustments by querying the stock_movements table.
8. Verify that the adjustment status is updated to 'NO_ADJUSTMENT' in the inventory_adjustments table for zero-delta scenarios.

**Acceptance checks**

- When all adjustment lines have zero delta (counted_quantity equals snapshot_quantity), the function returns status 'NO_ADJUSTMENT' without creating stock movements.
- When at least one adjustment line has a non-zero delta, the function proceeds to the review flow and does not return 'NO_ADJUSTMENT' immediately.
- When no adjustment lines exist or input is invalid, the function returns an error and does not create an adjustment document or audit entry.
- The test 'TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot' must be updated to verify that a zero-delta adjustment skips the 'Post' step and results in 'NO_ADJUSTMENT' status.
- A new test case must be added to verify that a non-zero delta adjustment still triggers the 'Post' step and results in 'APPROVED' status with stock movements.
- The audit log must record 'NO_ADJUSTMENT' for zero-delta adjustments, including the adjustment ID and actor.
- The test must verify that no stock movement records are created for zero-delta adjustments.
- The test must verify that the adjustment status is updated to 'NO_ADJUSTMENT' in the database.

Evidence: `ea042153dcbb899a70860ee1`, `facbc1685005a8bd46cfa978`, `3198c8f158ceba1f766219ce`, `8c1e7610b2f98f5e14980afa`, `6efaec1fdd9faa78f0bd8676`, `4a509fae426f513e6a1b995f`, `79091459729026b52cd765dd`, `e47d6c6a790bbe8d393d8915`

**Modify gateway condition (Adjustment SUBMITTED?).** Covered by the consolidated plan for this file (`backend/test/integration/operations_test.go`, listed under MODIFY_SEQUENCE_FLOW "Ya; semua selisih nol" (SkipReviewAndPost)); no separate edit.

Today: The existing test 'TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot' (lines 274-324) creates an adjustment, submits it, approves it, and then attempts to post it. It validates recovery from stale snapshots after approval and posting. The current behavior assumes a path where 'Post' is always executed after approval, and it does not cover the new 'NO_ADJUSTMENT' path where 'Post' is skipped.

Required: The test must verify that when all adjustment lines have zero delta, the function returns status 'NO_ADJUSTMENT' and skips the 'Post' step, resulting in no stock movements being created. The test must also verify that non-zero delta adjustments still trigger the 'Post' step and result in 'APPROVED' status with stock movements.

**Why this edit**

The test file backend/test/integration/operations_test.go contains tests for 'Submit adjustment' and 'Transition' (lines 253-324). The change introduces a new execution path where 'Submit adjustment' results in a zero-difference state, bypassing review. The existing test 'TestInventoryApprovalRejectsChangedSnapshot' (lines 253-272) and 'TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot' (lines 274-324) exercise the transition logic. If the new 'zero diff' case is not explicitly tested or if the existing logic for 'Submit' does not account for the 'NO_ADJUSTMENT' status change, the gap

1. Implemented by the consolidated MODIFY plan for `backend/test/integration/operations_test.go` (MODIFY_SEQUENCE_FLOW "Ya; semua selisih nol" (SkipReviewAndPost)).

**Acceptance checks**

- Covered by the acceptance checks of the consolidated plan for `backend/test/integration/operations_test.go` (MODIFY_SEQUENCE_FLOW "Ya; semua selisih nol" (SkipReviewAndPost)).

Evidence: `fc7fc3f974e3fcb4e059c474`, `3198c8f158ceba1f766219ce`, `6efaec1fdd9faa78f0bd8676`, `4a509fae426f513e6a1b995f`, `79091459729026b52cd765dd`

## Open review items

No developer-blocking open issues remain.

Plan `d697e7b4302728761c633ffbd306668f` from analysis `57cb57a8d312c9442800c16b309417b5`. The JSON export contains all assessments, source references and reviewer checks.
