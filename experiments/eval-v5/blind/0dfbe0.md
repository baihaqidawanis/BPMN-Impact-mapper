<!-- case: redo -->
# BPMN change plan

This draft is awaiting review. Resolve the open questions before implementing it.

## Process changes

1. **Modify sequence flow (Versi usang, masih DRAFT).** A file change is proposed.
2. **Modify gateway condition (Syarat terpenuhi?).** A file change is proposed.

## Proposed implementation

### 1. `backend/internal/purchasing/adapter/postgres/store.go` (MODIFY)

> **Review warning:** Plan 1: requirement: The proposal fails to address the core requirement of detecting stale versions in the backend service before committing state.; contracts: The proposal targets `frontend/features/purchasing/purchase-order-panel.tsx` but the gateway logic and conflict detection require backend implementation in `backend/internal/purchasing/adapter/postgres/store.go`. The frontend cannot enforce; scope: The edit scope is limited to the frontend file, but the BPMN change affects the gateway condition which relies on backend state verification.; failure_tests: The proposal requires backend version checks and audit logging which are absent in the frontend-only scope of this draft.

**Modify sequence flow (Versi usang, masih DRAFT).** `Store.TransitionRequest`. Modify `Store.TransitionRequest` to detect stale versions in DRAFT state, returning `ErrConflict` to prevent state change and trigger the retry flow defined in BPMN.

Today: The function `Store.TransitionRequest` in `backend/internal/purchasing/adapter/postgres/store.go` handles the 'submit' action by checking if `from != "DRAFT"`. If true, it returns `ErrConflict`. If false (status is DRAFT), it sets `d.Status = "SUBMITTED"` and proceeds to audit and commit. It does not currently check if the incoming version matches the stored version before allowing the transition.

Required: The system must distinguish between a valid DRAFT submission (same version) and a stale DRAFT submission (older version). Stale submissions must fail with a conflict error without modifying the PR status or version, allowing the user to reload and retry.

**Why this edit**

The BPMN requires a new branch 'Versi usang, masih DRAFT' to handle stale versions where the PR is still in DRAFT but the version is outdated. The current code treats all DRAFT submissions as valid (unless the status is already non-DRAFT). We must add a version check. If the incoming version is older than the stored version, we must return `ErrConflict` (matching the 'Konflik lain' outcome for conflict handling) to stop the commit, allowing the client to reload and retry. This aligns with the BPMN requirement to send a conflict response without changing state for stale versions.

1. In `Store.TransitionRequest`, before setting `d.Status = "SUBMITTED"`, add a check comparing `request.Version` with `d.Version`. If `request.Version < d.Version`, return `ErrConflict` to handle the 'Versi usang, masih DRAFT' case.
2. Ensure the audit log is recorded for the stale version conflict case by calling `audit` with the appropriate error context before returning `ErrConflict`.
3. Update the `audit` call to include the reason for the stale version conflict if the `reason` field is available in the request, or append a system reason.
4. Verify that the transaction is not committed in the stale version case by ensuring the `return` statement occurs before the `tx.Commit()` call.
5. Ensure the response mapper correctly interprets `ErrConflict` as a 409 status code for the client to trigger the reload/retry flow.
6. Add a comment or documentation in the code explaining the 'Versi usang, masih DRAFT' logic to match the BPMN documentation.
7. Update the test fixtures to include a scenario where `request.Version` is less than `d.Version` and verify the `ErrConflict` return.
8. Update the test fixtures to ensure that valid DRAFT submissions (same version) still succeed and increment the version.

**Acceptance checks**

- Given a PR in DRAFT status with a newer version exists, submitting the stale version returns ErrConflict without state change, matching the 'Versi usang, masih DRAFT' branch outcome.
- Given a PR in DRAFT status with the same version, submitting the request updates status to SUBMITTED and increments version, matching the 'Ya' branch outcome.
- Given a PR not in DRAFT status, submitting the request returns ErrConflict without state change, matching the 'Konflik lain' branch outcome.

Evidence: `CH01-C09-E01`, `CH01-C09-E05`, `421c0052bb346668a59887ad`, `a0b51a38d985679e56bcd8e8`, `8264ea0860ffb51637ca8a29`, `7aa4d3b23446a9ecad25a82e`, `8092578b235a788da226f4dc`

**Modify gateway condition (Syarat terpenuhi?).** Covered by the consolidated plan for this file (`backend/internal/purchasing/adapter/postgres/store.go`, listed under MODIFY_SEQUENCE_FLOW "Versi usang, masih DRAFT" (RetryStalePR)); no separate edit.

Today: The function `Store.TransitionRequest` in `backend/internal/purchasing/adapter/postgres/store.go` handles the 'submit' action by checking if `from != "DRAFT"`. If true, it returns `ErrConflict`. If false (status is DRAFT), it sets `d.Status = "SUBMITTED"` and proceeds to audit and commit. It does not currently check if the incoming version matches the stored version before allowing the transition.

Required: The system must distinguish between a valid DRAFT submission (same version) and a stale DRAFT submission (older version). Stale submissions must fail with a conflict error without modifying the PR status or version, allowing the user to reload and retry.

**Why this edit**

The target is `backend/internal/purchasing/adapter/postgres/store.go`. The source code contains the `TransitionRequest` logic (lines 147-151) which checks `if from != "DRAFT"` and returns `ErrConflict`. The new requirement introduces a specific condition for stale versions: `versi usang dan PR masih DRAFT` (version stale and PR still DRAFT). This requires a new guard or logic branch within this function to distinguish between a generic version conflict and a specific stale-draft scenario, potentially altering the retry loop behavior or the specific error returned. The current code treats non-D

1. Implemented by the consolidated MODIFY plan for `backend/internal/purchasing/adapter/postgres/store.go` (MODIFY_SEQUENCE_FLOW "Versi usang, masih DRAFT" (RetryStalePR)).

**Acceptance checks**

- Covered by the acceptance checks of the consolidated plan for `backend/internal/purchasing/adapter/postgres/store.go` (MODIFY_SEQUENCE_FLOW "Versi usang, masih DRAFT" (RetryStalePR)).

Evidence: `421c0052bb346668a59887ad`, `CH04-C03-E01`, `CH04-C03-E05`, `c3345f7219559038f85c7e02`, `a0b51a38d985679e56bcd8e8`, `8264ea0860ffb51637ca8a29`

## Open review items

- `frontend/features/purchasing/purchase-request-panel.tsx`. Modify sequence flow (Versi usang, masih DRAFT). The edit scope correctly targets the `PurchaseRequestPanel` to handle the new 'Versi usang, masih DRAFT' branch, but fails to address the backend contract change required to return the specific error status.
- `frontend/features/purchasing/purchase-order-panel.tsx`. Modify gateway condition (Syarat terpenuhi?). The edit scope is limited to the frontend file, but the BPMN change affects the gateway condition which relies on backend state verification.
- `frontend/features/purchasing/purchase-order-panel.tsx` (requirement). The proposal fails to address the core requirement of detecting stale versions in the backend service before committing state.
- `frontend/features/purchasing/purchase-order-panel.tsx` (contracts). The proposal targets `frontend/features/purchasing/purchase-order-panel.tsx` but the gateway logic and conflict detection require backend implementation in `backend/internal/purchasing/adapter/postgres/store.go`. The frontend cannot enforce
- `frontend/features/purchasing/purchase-order-panel.tsx` (scope). The edit scope is limited to the frontend file, but the BPMN change affects the gateway condition which relies on backend state verification.
- `frontend/features/purchasing/purchase-order-panel.tsx` (failure_tests). The proposal requires backend version checks and audit logging which are absent in the frontend-only scope of this draft.
- `frontend/features/purchasing/purchase-request-panel.tsx` (requirement). The proposed changes align with the BPMN 'RetryStalePR' path by distinguishing stale versions from generic failures, but the current implementation lacks the logic to detect the specific conflict signature.
- `frontend/features/purchasing/purchase-request-panel.tsx` (contracts). The proposal requires detecting a specific 'stale version' error (409) in the frontend to guide a retry, but the current code only logs a generic 'Aksi purchase request gagal.' without status inspection.
- `frontend/features/purchasing/purchase-request-panel.tsx` (scope). The edit scope correctly targets the `PurchaseRequestPanel` to handle the new 'Versi usang, masih DRAFT' branch, but fails to address the backend contract change required to return the specific error status.

Plan `4ba9f59fd7dcc7e7a3d378567f8f6c1d` from analysis `aab37562899ba1a3e5d1e93adc8a0aa6`. The JSON export contains all assessments, source references and reviewer checks.
