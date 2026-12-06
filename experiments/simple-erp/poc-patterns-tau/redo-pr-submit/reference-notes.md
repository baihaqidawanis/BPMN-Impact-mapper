# Redo PR Submit ground truth draft

**Tau variant.** The named task `RefreshDraftPR` is removed: the redo is drawn as the sequence flow `RetryStalePR` from gateway `Syarat terpenuhi?` straight back to `Kirim PR untuk review`, so the activity-graph reduction inserts an invisible redo task there. The reference scores `MODIFY_SEQUENCE_FLOW / RetryStalePR`; the expected file and acceptance checks are unchanged from the named-task fixture. The acceptance checks cover the complete retry path.

| Expected edit | Source evidence |
|---|---|
| `frontend/features/purchasing/purchase-request-panel.tsx` | `PurchaseRequestPanel` loads the list at line 22 and submits the row's ID and version in `action` at lines 36–41. A failure currently displays a notice. This panel should reload the same PR after a submit conflict and expose the existing Submit action with the refreshed version only after Staff can review the updated draft. |

The reference assumes client-side recovery using the document summary already available in the ERP. The existing API client exposes HTTP status through `APIError` in `frontend/lib/api.ts:1` and `:26`. The PR list supplies ID, status, purpose, and version in `backend/internal/purchasing/adapter/postgres/store.go:70`. The POST handler returns HTTP 409 when a transition fails at `backend/internal/purchasing/adapter/http/handler.go:134`. The store validates version and `DRAFT` on every submit at `backend/internal/purchasing/adapter/postgres/store.go:141`. These files are evidence for reusing the current API. A richer review screen requiring line details or a dedicated conflict code needs its own adjudicated scope.

## Acceptance checks

- A successful first submission follows the current path to `SUBMITTED`.
- A submit receives HTTP 409 and a reload finds the same PR still `DRAFT` with a newer version. Show the refreshed record and wait for explicit Staff submission. The next POST uses the refreshed version and the same PR ID.
- If the refreshed record is missing, still has the submitted version, or has left `DRAFT`, stop recovery and report the conflict. A failed reload also stops recovery. A 403 never offers a retry.
- A second submit repeats the normal server checks. If it conflicts again, no automatic POST follows. An existing success or conflict retains its original persistence and audit behavior.

Exercise the user interaction in a frontend regression test. `frontend/tests/operations-workspaces.test.tsx` is an existing test location at lines 6–9. A dedicated new test is also valid, so test paths are assessed in the plan rubric.

## Reference binding

- Before SHA-256 `69f85a5a4db7be390af6e12559a7bd11e8060e74f992562b311aeabe2240a40f`
- After SHA-256 `aa353c39344950920544f76f990fe19f877aa38d3c7bfdbe532cd7c437add436`
- Simple-ERP local main reference `c9344971a573d5c44d9d4e58f23657eda4d18a86`. Evidence was read from the working tree. Freeze and verify the source revision, archive the predictions, and independently adjudicate the reference before formal evaluation. Keep the reference out of the mapper inputs.
