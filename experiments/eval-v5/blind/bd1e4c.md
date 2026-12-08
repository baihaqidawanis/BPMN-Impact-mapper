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

**Modify sequence flow (Ya; semua selisih nol).** `Store.PostAdjustment`. Implement conditional logic in Store.PostAdjustment to skip stock movement insertion when all deltas are zero, updating the status to NO_ADJUSTMENT, while preserving existing behavior for non-zero deltas.

Today: The Store.PostAdjustment method unconditionally inserts into stock_movements when called, regardless of whether the adjustment lines have zero or non-zero deltas, and does not distinguish the NO_ADJUSTMENT case within this method.

Required: The system must skip the 'Post selisih' stage and not record any stock movement when all adjustment deltas are zero, updating the adjustment status to NO_ADJUSTMENT instead.

**Why this edit**

The BPMN requires skipping the 'Post selisih' stage when all deltas are zero to avoid unnecessary stock movements. The existing code executes the insert unconditionally, violating the requirement. The code must check if all deltas are zero before proceeding to the insert, and update the status/audit accordingly.

1. Modify Store.PostAdjustment to calculate the sum of deltas for all lines; if the sum is zero (all deltas zero), set the adjustment status to NO_ADJUSTMENT, increment the version, and return without inserting into stock_movements.
2. If the sum of deltas is non-zero, proceed with the existing logic to insert into stock_movements, update the audit log with status APPROVED, and increment the version.
3. Ensure the audit log message explicitly distinguishes between NO_ADJUSTMENT (zero deltas) and APPROVED (non-zero deltas) to match the BPMN outcome requirements.
4. Add a validation step at the start of PostAdjustment to verify that the adjustment lines exist and are not nil, returning an error if invalid.

**Acceptance checks**

- When an adjustment has zero delta on all lines, the system updates the adjustment status to NO_ADJUSTMENT and version without inserting any rows into stock_movements.
- When an adjustment has non-zero delta on any line, the system proceeds to the review stage and inserts stock movements only after approval.
- The audit log records POST_ADJUSTMENT_MOVEMENT with status APPROVED only when the adjustment is approved and deltas are non-zero; it records NO_ADJUSTMENT when deltas are zero.

Evidence: `CH01-C02-E01`, `CH01-C02-E04`, `b60d11995eee45860ca39cdc`, `bbfc8d67de429ebe9a7b8382`, `9ffb5528ce42f6d6d6f55920`, `8ab392bafe8a2119ec5a72d3`, `CH03-C01-E01`, `CH03-C01-E02`

**Modify gateway condition (Adjustment SUBMITTED?).** Covered by the consolidated plan for this file (`backend/internal/inventory/adapter/postgres/store.go`, listed under MODIFY_SEQUENCE_FLOW "Ya; semua selisih nol" (SkipReviewAndPost)); no separate edit.

Today: The Store.PostAdjustment method unconditionally inserts into stock_movements when called, regardless of whether the adjustment lines have zero or non-zero deltas, and does not distinguish the NO_ADJUSTMENT case within this method.

Required: The system must skip the 'Post selisih' stage and not record any stock movement when all adjustment deltas are zero, updating the adjustment status to NO_ADJUSTMENT instead.

**Why this edit**

The BPMN change introduces a new condition 'Ya; semua baris berselisih nol' at gateway 'Adjustment SUBMITTED?' (role_staff_l2_inv_adjustment_gate1) that bypasses the review and post stages, routing directly to the result merge. The source code in store.go (lines 76-119) implements the 'Submit adjustment' logic (CreateAdjustment). The new route implies a specific business rule where zero-difference adjustments are handled differently (skipping review/post) and likely result in a 'NO_ADJUSTMENT' status or specific audit behavior as described in the BPMN warning. The Store.CreateAdjustment method

1. Implemented by the consolidated MODIFY plan for `backend/internal/inventory/adapter/postgres/store.go` (MODIFY_SEQUENCE_FLOW "Ya; semua selisih nol" (SkipReviewAndPost)).

**Acceptance checks**

- Covered by the acceptance checks of the consolidated plan for `backend/internal/inventory/adapter/postgres/store.go` (MODIFY_SEQUENCE_FLOW "Ya; semua selisih nol" (SkipReviewAndPost)).

Evidence: `b60d11995eee45860ca39cdc`, `bbfc8d67de429ebe9a7b8382`, `9ffb5528ce42f6d6d6f55920`, `8ab392bafe8a2119ec5a72d3`

## Open review items

- `backend/test/integration/operations_test.go`. Modify gateway condition (Adjustment SUBMITTED?). The edit scope targets the gateway condition change, but the proposed implementation for the logic resides in the wrong file (test vs production).
- `backend/internal/inventory/adapter/postgres/store.go` (failure_tests). The proposal requires a schema migration to allow the 'NO_ADJUSTMENT' status in the inventory_adjustments table, which is currently missing from the provided source excerpts.
- `backend/test/integration/operations_test.go` (requirement). The proposed behavior satisfies the requirement to skip review for zero-delta adjustments, but the implementation of this skip logic is assigned to a test file instead of the production store.
- `backend/test/integration/operations_test.go` (contracts). The proposed logic in Store.PostAdjustment correctly implements the branching for zero-delta adjustments, but the draft file is a test file that cannot contain the production implementation logic.
- `backend/test/integration/operations_test.go` (scope). The edit scope targets the gateway condition change, but the proposed implementation for the logic resides in the wrong file (test vs production).
- `backend/test/integration/operations_test.go` (failure_tests). The acceptance checks describe valid outcomes for zero-delta adjustments, but the proposed changes for this file (tests) do not implement the backend behavior they describe in the code itself.

Plan `98735de438f08316cdf2853866086d06` from analysis `57cb57a8d312c9442800c16b309417b5`. The JSON export contains all assessments, source references and reviewer checks.
