# Evaluation freeze v6

The system is frozen at git tag `freeze-eval-v6`. Everything not listed here
is as in `docs/EVALUATION-FREEZE.md` (freeze v5): model, retrieval settings,
Planning protocol and profile, rule policy, scoring, harness rules and change
control. v5 results stay in `experiments/eval-v5/` and
`experiments/eval-v5-cuti/` and are never mixed with v6 results in one table.

## Why v6

E3 v5 (30 runs, 2026-12-08) left redo as the weakest pattern case (file F1
0.44 with rules on) and the Simple-Cuti block weak (skip 0, redo 0.33, switch
0.50 with rules on). Reading the plans and the guidance the rules gave the
planner showed three defects in the pattern rules and one gap in the case set:

1. **Switch into a failure route.** The switch rule always told the planner
   that the switched branch is a completed route that stores its outcome and
   never fails, and its validator rejected any plan in which that branch
   returns an error. When the switch enters the failure route the process
   already has ("Tidak; Ditolak / gagal; tidak commit"), that guidance is
   wrong and the validator rejects the correct plan. Found while drawing the
   new held-out switch (below), before any v6 code or run.
2. **Redo behind a new check.** The redo rule always said "the redo adds no
   activity" and placed the route back in the client. When the BPMN change
   draws the decision or a repeated system step new (Simple-Cuti
   `redo-overlap`: a new overlap check), the new check needs server code where
   the existing checks of the request run, and the client only shows the
   failure. The planner chose the form and the HTTP handler (F1 0.33).
3. **Redo after a stale version.** The redo rule kept the repeated system
   steps unchanged "unless source shows they cannot tell the client that this
   branch was taken". With one conflict answer for every failure the planner
   concluded they cannot, and added a new server error code in
   `store.go` (the false positive of runs 2 and 18). The rule now says how the
   client tells the branch apart: it reads the record again after the conflict;
   still in the open status with a newer version marks the stale version.
4. **No held-out case for the pattern rules.** The E3 held-out cases
   (`redo-holdout`, `switch-holdout`) draw their routes as named tasks, so no
   detector fires on them (`active_detectors` is empty in runs 25 and 26).
   They test generic Planning, not the pattern rules.

## Held-out cases (built before any v6 code change)

`experiments/tools/build_holdout_v6.py`, commit `d78112c`, written on
2026-12-08 before any v6 code change and before any run of these cases. Both
start from canonical Simple-ERP diagrams that no earlier case used (the
`before.bpmn` is a byte copy) and are τ variants, so the detectors fire
(checked: redo/R2 and switch/R3).

| Case | Diagram | Pattern | Reference |
|---|---|---|---|
| `redo-po-issue-holdout` | Supervisor P2P L3 PO issue | redo, stale version, loop to a user task | `purchase-order-panel.tsx` |
| `switch-delivery-post-holdout` | Staff inventory L3 delivery post | switch into the failure route (inactive customer) | sales `store.go` `Store.PostDelivery`, `operations_test.go` |

The two cases point in opposite layer directions (client only; backend store
and integration test only), so a rule that pushes every pattern to one layer
cannot score well on both.

Limit: defect 1 was found while drawing `switch-delivery-post-holdout`. The
case therefore tests the fix on processes and code the rules were not tuned
on, but not on a structure nobody had looked at. Defect 3 was found on the
development redo case, whose structure the PO issue case shares. Simple-Cuti
results motivated defect 2, so v6 Simple-Cuti numbers are descriptive
"after the fix" numbers, not held-out evidence.

## Changes from v5

Only the pattern rules changed (`internal/planning/redo_scope.go`,
`switch_scope.go`, `tau_scope.go`, `focused_light.go`). With pattern rules
off v6 behaves as v5.

- **Switch.** A switch whose target branch is labelled as a failure (gagal,
  fail, error, tidak commit, rollback; a stored rejection such as `Set PR
  REJECTED` is an outcome, not a failure) is a failure-route switch: the
  guidance says the request fails like the existing failures before the first
  write, the reviewer checks that, and the stored-outcome validator and polish
  checks do not apply.
- **Redo.** A redo whose decision or repeated system step is new in this
  change is a redo behind a new check: the guidance places the check with the
  existing checks of the request on the server, and changes the client only
  when source shows it cannot show the failure or loses the input. The
  focused reader no longer reads the client first for it, and stops once a
  backend and a test plan exist.
- **Redo after a stale version** (decision and steps unchanged): the guidance
  says the client reads the record again after the conflict, so the server
  keeps its single conflict answer unless source shows the record cannot be
  read again.
- **New steps get an anchor.** When the step before a decision is new in this
  change (it has no code yet), switch and redo name the closest step the
  before diagram already has as the place for the new code.
- The protocol is `focused-ultra-light-v13-fast` (v5: `v12`), so provenance
  tells v6 plans from v5 plans.

Retrieval: see "Encoder" below.

## Encoder

Decision rule, written before the E5 numbers were read: run the Hybrid
analysis (Top 10, τ context on, as the server does) for every Simple-ERP E3
case and the four Simple-Cuti cases with a reference, once with
`all-MiniLM-L6-v2` and once with `intfloat/multilingual-e5-small`
(`BPMN_IMPACT_SEMANTIC_MODEL`). Count the reference files in the union of the
Top 10 lists. Switch the default to E5 only if Simple-Cuti finds more
reference files **and** no Simple-ERP case loses one; otherwise keep MiniLM
and report the cross-language gap as a limitation. Retrieval is deterministic,
so one pass per encoder decides.

Result (8 December 2026): **keep MiniLM**. The default encoder, and so the
encoder of every v6 run, is unchanged from v5.

| Case | Ref files | MiniLM found (ranks) | E5 found (ranks) |
|---|---:|---|---|
| Simple-ERP, 9 E3 cases | 19 | 19 | 19 |
| Simple-Cuti skip | 2 | 0 | 1 (7) |
| Simple-Cuti redo | 3 | 2 (5, 1) | 2 (10, 6) |
| Simple-Cuti switch | 2 | 2 (8, 7) | 0 |
| Simple-Cuti add-task | 3 | 1 (4) | 1 (10) |
| Simple-Cuti total | 10 | 5 | 4 |

E5 finds no Simple-ERP file that MiniLM misses and ranks three of them lower
(skip, nfc, switch-holdout). On Simple-Cuti it gains `service_test.go` in skip
and loses both files of switch, so it finds fewer, and the rule keeps MiniLM.
The Simple-Cuti gap (5 of 10 reference files in the Top 10) is a retrieval
limitation of the cross-repository check, reported as such.

With MiniLM the two v6 held-out cases find their reference files:
`redo-po-issue-holdout` 1/1 at rank 10, `switch-delivery-post-holdout` 2/2 at
ranks 1 and 2. The PO-issue file sits at the edge of the Top 10, so a miss in
that case may be retrieval rather than planning; the run report shows which.

Because the encoder is unchanged, the v5 `redo` off runs remain a valid
comparison for the v6 `redo` on runs, and no extra off runs are added.

## Run list

`python -B experiments/tools/eval_v6.py --block erp list` and `--block cuti list`.

| Block | Runs | Mode | Seeds | Cases |
|---|---:|---|---|---|
| Simple-ERP held-out | 6 | on | 42–44 | `redo-po-issue-holdout`, `switch-delivery-post-holdout` |
| Simple-ERP held-out | 6 | off | 42–44 | same |
| Simple-ERP development | 3 | on | 42–44 | `redo` (weak in v5) |
| Simple-ERP regression guard | 3 | on | 42 | `skip`, `switch`, `nfc` |
| Simple-Cuti (descriptive) | 8 | on/off | 42 | as in v5 |

26 runs. The primary test is the held-out ablation: rules on vs off, pooled
over both held-out cases (6 vs 6), exact two-sided Mann-Whitney U. The
development `redo` on runs are compared with the v5 `redo` off runs, which v6
does not change. The guards check that v6 did not break the cases that were
good in v5; one run each cannot show an improvement.

The harness rules of v5 apply unchanged: an interrupted model connection is
not recorded and the run is repeated; a run without a plan scores F1 0 and
rubric 0; a diff without a BPMN change is recorded as NO_CHANGE.
