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

**Modify sequence flow (Ya; semua selisih nol).** `Store.PostAdjustment`. The Store.PostAdjustment function is modified to check if all adjustment line deltas are zero. If so, it skips the stock movement insertion and review step, sets status to NO_ADJUSTMENT, and records an audit log. If deltas are non-zero, it proceeds with the standard review and posting flow.

Today: The function Store.PostAdjustment (lines 196-268 in store.go) executes an INSERT into stock_movements for every adjustment that passes the initial submit check, regardless of whether the quantity differences are zero. The function also writes to inventory_adjustment_lines and triggers an audit log. There is currently no conditional logic to skip the stock movement insertion when all deltas are zero.

Required: When all adjustment lines have zero difference, the system sets status to NO_ADJUSTMENT, skips the Review and Post steps, and inserts no rows into stock_movements. When at least one line has a non-zero difference, the system proceeds to the Review step and performs stock movement insertion upon approval.

**Why this edit**

The BPMN requirement 'Ya; semua selisih nol' (All lines have zero difference) mandates skipping the Review and Post stages entirely if the delta is zero. The current code unconditionally performs the stock movement insertion. To comply, we must add a guard before the stock movement insertion to check if all line differences are zero. If true, the code must set the status to NO_ADJUSTMENT, skip the movement insertion, and proceed directly to the result merge logic while still recording the audit event.

1. In Store.PostAdjustment, calculate the total delta across all adjustment lines before attempting to insert stock movements.
2. Add a conditional branch: if the total delta is zero (all lines have zero difference), set the adjustment status to NO_ADJUSTMENT and skip the stock movement INSERT statement.
3. In the zero-delta branch, perform the audit log insertion with status APPROVED and an empty reason field to record the successful skip.
4. In the non-zero delta branch, proceed with the existing logic: insert stock movements and update inventory balances.
5. Ensure the transaction commit happens after the conditional logic and audit logging, regardless of the path taken.
6. Update the caller or upstream logic to recognize that a zero-delta adjustment bypasses the review step and does not require supervisor approval.
7. Add a test case for a zero-delta adjustment verifying that no rows are inserted into stock_movements and the status is NO_ADJUSTMENT.
8. Add a test case for a non-zero-delta adjustment verifying that the review step is triggered and stock movements are inserted upon approval.

**Acceptance checks**

- When all adjustment lines have zero difference (delta = 0), the system sets status to NO_ADJUSTMENT, skips the Review and Post steps, and inserts no rows into stock_movements.
- When at least one adjustment line has a non-zero difference, the system proceeds to the Review step and does not skip to the result merge immediately.
- When the delta is zero, the audit log records POST_ADJUSTMENT_MOVEMENT with status APPROVED and reason empty, confirming the skip path was taken.
- When the delta is non-zero, the audit log records POST_ADJUSTMENT_MOVEMENT with status APPROVED only after the review step completes successfully, confirming the review path was taken.

Evidence: `CH01-C02-E01`, `CH01-C02-E04`, `bbfc8d67de429ebe9a7b8382`, `9ffb5528ce42f6d6d6f55920`, `e20087826b8beb152c345b73`, `65418c7db1d131b4343c0615`

**Modify gateway condition (Adjustment SUBMITTED?).** Covered by the consolidated plan for this file (`backend/internal/inventory/adapter/postgres/store.go`, listed under MODIFY_SEQUENCE_FLOW "Ya; semua selisih nol" (SkipReviewAndPost)); no separate edit.

Today: The function Store.PostAdjustment (lines 196-268 in store.go) executes an INSERT into stock_movements for every adjustment that passes the initial submit check, regardless of whether the quantity differences are zero. The function also writes to inventory_adjustment_lines and triggers an audit log. There is currently no conditional logic to skip the stock movement insertion when all deltas are zero.

Required: When all adjustment lines have zero difference, the system sets status to NO_ADJUSTMENT, skips the Review and Post steps, and inserts no rows into stock_movements. When at least one line has a non-zero difference, the system proceeds to the Review step and performs stock movement insertion upon approval.

**Why this edit**

The BPMN change introduces a new branch condition 'Ya; semua baris berselisih nol' (All lines have zero difference) that bypasses the review and posting stages. The source file `backend/internal/inventory/adapter/postgres/store.go` contains the `CreateAdjustment` function (lines 76-119) which implements the logic for handling adjustment lines. Specifically, the code queries `inventory_adjustment_lines` and `stock_balances` (evidences 0, 5, 7) and inserts into `stock_movements` (evidence 6). The current implementation logic in the source code must be examined to determine if it explicitly skips

1. Implemented by the consolidated MODIFY plan for `backend/internal/inventory/adapter/postgres/store.go` (MODIFY_SEQUENCE_FLOW "Ya; semua selisih nol" (SkipReviewAndPost)).

**Acceptance checks**

- Covered by the acceptance checks of the consolidated plan for `backend/internal/inventory/adapter/postgres/store.go` (MODIFY_SEQUENCE_FLOW "Ya; semua selisih nol" (SkipReviewAndPost)).

Evidence: `b60d11995eee45860ca39cdc`, `bbfc8d67de429ebe9a7b8382`, `9ffb5528ce42f6d6d6f55920`, `8ab392bafe8a2119ec5a72d3`, `e20087826b8beb152c345b73`, `65418c7db1d131b4343c0615`

### 2. `backend/test/integration/operations_test.go` (MODIFY)

**Modify gateway condition (Adjustment SUBMITTED?).** Update `backend/test/integration/operations_test.go` to validate the new 'zero-difference' skip-review path and the existing 'non-zero-difference' review path for inventory adjustments.

Today: The test file `backend/test/integration/operations_test.go` contains integration tests for inventory adjustments. Specifically, `TestInventoryApprovalRejectsChangedSnapshot` (lines 253-272) and `TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot` (lines 274-324) create adjustments and call `s.Transition` to submit them. The tests verify the resulting state, but the current test logic does not explicitly differentiate between zero-difference and non-zero-difference scenarios for the skip-review path; it likely relies on the production code to handle the logic.

Required: The test suite validates that adjustments with zero difference skip the review stage (status NO_ADJUSTMENT, no stock movement) and adjustments with non-zero difference proceed to review (status SUBMITTED, stock movement pending).

**Why this edit**

The BPMN process requires a new condition at gateway `role_staff_l2_inv_adjustment_gate1` to distinguish between adjustments with zero difference (skip review) and non-zero difference (proceed to review). The test file `backend/test/integration/operations_test.go` must be updated to validate this new branching logic. Existing tests need their inputs adjusted to cover the new zero-difference path, and new test cases must be added to verify that the skip-review path (status NO_ADJUSTMENT, no stock movement) and the review path (status SUBMITTED, stock movement pending) are correctly executed.

1. Update the existing test `TestInventoryApprovalRejectsChangedSnapshot` or `TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot` to include a test case where the adjustment lines have zero difference (e.g., CountedQuantity equals original Quantity for all lines).
2. Assert in the zero-difference test case that the `Transition` call returns an adjustment with status 'NO_ADJUSTMENT' and that no stock movement records are created.
3. Update the existing test case (or add a companion test) for non-zero difference adjustments to assert that the status becomes 'SUBMITTED' (or equivalent pending state) and that the flow proceeds to the review stage.
4. Ensure the test assertions explicitly check the `AdjustmentLine` delta calculation logic used by the production code to determine the gateway condition.

**Acceptance checks**

- When all adjustment lines have zero difference, the test creates an adjustment, transitions it to 'submit', and asserts the returned adjustment has status 'NO_ADJUSTMENT' and no error.
- When at least one adjustment line has a non-zero difference, the test creates an adjustment, transitions it to 'submit', and asserts the returned adjustment has status 'SUBMITTED' (or pending review) and no error, confirming the review path is taken.
- The test verifies that for the zero-difference case, no rows are inserted into the stock_movements table and no stock movement audit entry is created.

Evidence: `fc7fc3f974e3fcb4e059c474`, `3198c8f158ceba1f766219ce`, `ef86856148d436c65c72b9db`, `f635c2b310597b1c16b31a82`, `6efaec1fdd9faa78f0bd8676`, `4a509fae426f513e6a1b995f`, `79091459729026b52cd765dd`, `6fc871ab479acc14eed236a3`

## Open review items

No developer-blocking open issues remain.

Plan `fea47ca30beba9814d0aec27a272b8cd` from analysis `57cb57a8d312c9442800c16b309417b5`. The JSON export contains all assessments, source references and reviewer checks.
