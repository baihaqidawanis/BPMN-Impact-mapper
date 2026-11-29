# Redo Adjustment Submit ground truth draft

This preliminary reference covers existing production files for `ADD_TASK / RefreshDraftAdjustment`. The task and its two connected sequence flows describe one user-facing recovery. The reference scores edits for the task. The acceptance checks cover the complete retry path.

| Expected edit | Source evidence |
|---|---|
| `frontend/features/inventory/inventory-adjustment-panel.tsx` | `InventoryAdjustmentPanel` loads adjustment summaries at line 13. `run` and `action` at lines 14–16 post the selected ID and version and currently show an error notice on failure. The list selection at line 21 can populate the same record's current version. Add submit-specific recovery to reload the same adjustment and gate manual resubmission on its refreshed status and version. |

The reference assumes client-side recovery using the document summary already available in the ERP. The API client exposes HTTP status through `APIError` in `frontend/lib/api.ts:1` and `:26`. The adjustment list supplies ID, status, and version in `backend/internal/inventory/adapter/postgres/store.go:60`. The action handler returns HTTP 409 on transition failure at `backend/internal/inventory/adapter/http/handler.go:107`. The submit transaction verifies version and DRAFT at `backend/internal/inventory/adapter/postgres/store.go:120`. These files are evidence for reusing the current API. A richer review screen requiring line details or a dedicated conflict code needs its own adjudicated scope.

## Acceptance checks

- A successful first submission uses the current submit path and enters `SUBMITTED` for approval.
- After a submit HTTP 409, show the refreshed adjustment if the same ID is still `DRAFT` and has a newer version. A second POST requires explicit Staff submission and sends the refreshed version and same ID.
- If the refreshed record is missing, has the same version, or is no longer `DRAFT`, report the conflict and stop recovery. A failed reload or 403 also offers no retry.
- A repeated conflict produces no automatic POST. The failed submit has no new stock movements or persisted changes.

Exercise the user interaction in a frontend regression test. An existing test can be extended or a dedicated test can be added, so test paths are assessed in the plan rubric.

## Reference binding

- Before SHA-256 `a8d6855ad84cb25f22b284b66b06e4b7e4a697aae47be9bcd468907d2f6038b3`
- After SHA-256 `fc4a8b72194cdd5250355a566618f217138e3381f7f1ffce7863a6510dc3c4c3`
- Simple-ERP local main reference `c9344971a573d5c44d9d4e58f23657eda4d18a86`. Evidence was read from the working tree. Freeze and verify the source revision, archive the predictions, and independently adjudicate the reference before formal evaluation. Keep the reference out of the mapper inputs.
