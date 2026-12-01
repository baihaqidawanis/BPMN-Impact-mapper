"use client";

import { useState } from "react";
import styles from "./PlanRubricView.module.css";

type ScenarioKey = "skip" | "redo" | "switch" | "nfc";

interface RubricCriterion {
  id: number;
  name: string;
  points: number;
  summary: string;
}

interface ScenarioScore {
  score: string;
  note: string;
}

interface ScenarioRun {
  run: string;
  planId: string;
  score: string;
  precision: string;
  recall: string;
  f1: string;
  status: string;
}

interface ScenarioData {
  key: ScenarioKey;
  label: string;
  latestPlan?: string;
  latestTotal?: string;
  fileSelection?: string;
  precision?: string;
  recall?: string;
  f1?: string;
  criticalErrors?: string;
  summaryNote: string;
  scores?: Record<number, ScenarioScore>;
  runs?: ScenarioRun[];
}

const CRITERIA: RubricCriterion[] = [
  { id: 1, name: "Business predicate", points: 10, summary: "Matches the BPMN guard and evaluates data at the right granularity (e.g., per line, not an aggregate sum)." },
  { id: 2, name: "Branch outcomes", points: 10, summary: "Names the exact result and side effects for every changed path." },
  { id: 3, name: "Enforcement", points: 10, summary: "Preserves authorization, validation, persistence, and transaction boundaries." },
  { id: 4, name: "Existing behavior", points: 10, summary: "Keeps unaffected paths intact and explains which legacy behavior still applies." },
  { id: 5, name: "Current behavior", points: 10, summary: "Describes actual code behavior backed by verifiable source evidence." },
  { id: 6, name: "Implementation ownership", points: 10, summary: "Identifies the real runtime code path and owning function or component." },
  { id: 7, name: "Prerequisites", points: 5, summary: "Accounts for required schema migrations, API contracts, or config dependencies." },
  { id: 8, name: "Success checks", points: 10, summary: "Defines runnable acceptance cases with concrete inputs and observable outputs." },
  { id: 9, name: "Failure & regression checks", points: 10, summary: "Covers invalid inputs, edge cases (+delta/-delta), and existing regression tests." },
  { id: 10, name: "Implementation steps", points: 10, summary: "Orders concrete edits and dependencies so a developer can implement directly." },
  { id: 11, name: "Internal consistency", points: 5, summary: "Uses the same predicates, outcomes, and assumptions across all sections." },
];

const SCENARIOS: ScenarioData[] = [
  {
    key: "skip",
    label: "Skip",
    latestPlan: "0ead087d",
    latestTotal: "77.5 / 100",
    fileSelection: "100% P · 100% R · 100% F1 (2/2 doc)",
    precision: "100% (2/2 doc · 1/1 gw)",
    recall: "100% (2/2 doc · 1/2 gw)",
    f1: "100% doc · 66.7% gw",
    criticalErrors: "0",
    summaryNote: "Independent LLM-as-a-Judge (GPT strict 3-level rubric) for Skip 0ead087d: 77.5/100 (0 critical errors; doc-wide 100% P / 100% R / 100% F1 on store.go + operations_test.go; ZeroDeltaDecision 100% P / 50% R; Prerequisites 5/5). CloseWithoutAdjustment and ZeroDeltaDecision query inventory_adjustment_lines per line; CheckZeroDelta still mentions stock movements.",
    scores: {
      1: { score: "5 / 10", note: "CloseWithoutAdjustment & ZeroDeltaDecision query inventory_adjustment_lines per line; CheckZeroDelta still mentions stock movements." },
      2: { score: "10 / 10", note: "All-zero -> NO_ADJUSTMENT (skip approval); +2/-2 -> SUBMITTED; stale/invalid precondition -> 409." },
      3: { score: "5 / 10", note: "DRAFT + version guard, audit & commit in one transaction; half credit because CheckZeroDelta still references stock movements." },
      4: { score: "10 / 10", note: "Submit -> approval -> deferred stock posting sequence preserved cleanly across all sections." },
      5: { score: "5 / 10", note: "CloseWithoutAdjustment & ZeroDeltaDecision accurately describe TransitionAdjustment (120-138); CheckZeroDelta still claims it queries stock movements." },
      6: { score: "10 / 10", note: "Exact 2 runtime files only (store.go + operations_test.go); ZeroDeltaDecision approved & visible." },
      7: { score: "5 / 5", note: "Single deduplicated bullet: 000013_inventory_adjustment_status.up.sql + rollback handling existing NO_ADJUSTMENT rows (remap or block)." },
      8: { score: "10 / 10", note: "Concrete runnable test function TestInventoryApprovalZeroDeltaBypass and observable outputs across all branches." },
      9: { score: "10 / 10", note: "Adds separate zero-delta & +2/-2 cases and explicitly keeps TestInventoryApprovalRejectsChangedSnapshot assertions unchanged." },
      10: { score: "5 / 10", note: "CloseWithoutAdjustment & ZeroDeltaDecision directly implementable; CheckZeroDelta step still mentions stock movements." },
      11: { score: "2.5 / 5", note: "Prerequisites, CloseWithoutAdjustment, ZeroDeltaDecision, and tests align; CheckZeroDelta query source differs." },
    },
    runs: [
      { run: "Run 1", planId: "481a2859", score: "20 / 100", precision: "66.7% (2/3)", recall: "100% (2/2)", f1: "80.0%", status: "Critical error" },
      { run: "Run 2", planId: "96bdb04a", score: "25 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "Critical error" },
      { run: "Run 3", planId: "e2d734bd", score: "65 / 100", precision: "100% (1/1)", recall: "50% (1/2)", f1: "66.7%", status: "Critical error (store withheld)" },
      { run: "Run 4", planId: "637b4c44", score: "60 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "Needs table + migration fix" },
      { run: "Run 5", planId: "9ca98b59", score: "55 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "ZeroDeltaDecision 100% P/R; missing migration" },
      { run: "Run 6", planId: "27d7b37e", score: "52.5 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "Doc 100% P/R; +2/-2 inverted & stock_balances" },
      { run: "Run 7", planId: "9a3ee1f2", score: "65 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 65; 000013 migration; clean MD" },
      { run: "Run 8", planId: "8379adab", score: "70 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 70; deferred posting fixed" },
      { run: "Run 9", planId: "7059db9f", score: "75 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 75; 0 domain literals; regression tests preserved" },
      { run: "Run 10", planId: "6e1d2fc3", score: "77.5 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 77.5; rollback 5/5 & CloseWithoutAdjustment polished" },
      { run: "Run 11 (Best)", planId: "0ead087d", score: "77.5 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 77.5; Prerequisites 5/5 & both CloseWithoutAdjustment + ZeroDeltaDecision use inventory_adjustment_lines" },
      { run: "Run 12", planId: "60580652", score: "75 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 75 (MD clean; held JSON item had delete/DRAFT rollback)" },
    ],
  },
  {
    key: "redo",
    label: "Redo",
    latestPlan: "8f0cde46",
    latestTotal: "82.5 / 100",
    fileSelection: "100% P · 100% R · 100% F1 (1/1)",
    precision: "100% (1/1)",
    recall: "100% (1/1)",
    f1: "100%",
    criticalErrors: "0",
    summaryNote: "Independent LLM-as-a-Judge (GPT strict 3-level rubric) for Redo 8f0cde46: 82.5/100 (0 critical errors; 100% Precision, 100% Recall, 100% F1 on purchase-request-panel.tsx). Enforces name==='submit', refreshed.version > submittedVersion && status==='DRAFT', manual second POST, 403 non-retry, and stop on reload fail/missing record.",
    scores: {
      1: { score: "10 / 10", note: "Both RefreshDraftPR and gateway sections consistently require refreshed.version > submittedVersion AND status === 'DRAFT'." },
      2: { score: "10 / 10", note: "409 + DRAFT + newer version -> manual Submit enabled; non-DRAFT / unchanged version / reload fail / missing -> stop recovery; 403 -> no retry." },
      3: { score: "10 / 10", note: "409 reload guard explicitly scoped to name === 'submit'; no automatic POST on first or repeated conflict; 403 never retries." },
      4: { score: "10 / 10", note: "Normal first valid submit -> SUBMITTED without reload, and non-submit actions (cancel, approve, reject, copy) remain unchanged." },
      5: { score: "10 / 10", note: "Accurately describes action() in purchase-request-panel.tsx handling errors generically without distinguishing HTTP 409." },
      6: { score: "10 / 10", note: "100% Precision (1/1), 100% Recall (1/1), 100% F1: frontend/features/purchasing/purchase-request-panel.tsx (action)." },
      7: { score: "0 / 5", note: "Cites GET /purchase-requests/{id} instead of existing collection endpoint GET /purchase-requests + matching document.id." },
      8: { score: "5 / 10", note: "Verifies normal first submit -> SUBMITTED and manual second POST with same ID + refreshed newer version (depends on collection GET path)." },
      9: { score: "10 / 10", note: "Covers reload failure, missing record, non-DRAFT, unchanged version, HTTP 403 Forbidden, and unaffected non-submit actions." },
      10: { score: "5 / 10", note: "Action guard and UI states are concrete; reload step needs existing GET /purchase-requests list lookup instead of /{id}." },
      11: { score: "2.5 / 5", note: "Both sections align on submit scope, version > submittedVersion, DRAFT, and 403; example GET path format differs slightly." },
    },
    runs: [
      { run: "Run 1 (Light)", planId: "d7f471f6", score: "40 / 100", precision: "14.3% (1/7)", recall: "100% (1/1)", f1: "25.0%", status: "GPT 40; critical error (auto-resubmit) & 1/7 precision" },
      { run: "Run 2 (Ultra Light)", planId: "f5be1d6b", score: "55 / 100", precision: "25.0% (1/4)", recall: "100% (1/1)", f1: "40.0%", status: "GPT 55; manual submit fixed; over-scoped backend" },
      { run: "Run 3 (Ultra Light)", planId: "ef7b28e7", score: "65 / 100", precision: "100% (1/1)", recall: "100% (1/1)", f1: "100%", status: "GPT 65; 100% P/R/F1 (1/1); needed stricter submit/version/fail-reload checks" },
      { run: "Run 4 (Best)", planId: "8f0cde46", score: "82.5 / 100", precision: "100% (1/1)", recall: "100% (1/1)", f1: "100%", status: "GPT 82.5; 100% P/R/F1 (1/1); 0 critical errors" },
      { run: "Run 5", planId: "5cbedf99", score: "70 / 100", precision: "100% (1/1)", recall: "100% (1/1)", f1: "100%", status: "GPT 70; collection GET fixed in Add task, gateway section less detailed" },
    ],
  },
  {
    key: "switch",
    label: "Switch",
    latestPlan: "07cc64c5",
    latestTotal: "82.5 / 100",
    fileSelection: "100% P · 100% R · 100% F1 (2/2)",
    precision: "100% (2/2)",
    recall: "100% (2/2)",
    f1: "100%",
    criticalErrors: "0",
    summaryNote: "Independent LLM-as-a-Judge (GPT strict 3-level rubric) for Switch 07cc64c5 (Locked): 82.5/100 (0 critical errors; 0 withheld proposals; 100% Precision, 100% Recall, 100% F1 on both ApprovalProductDecision and doc-wide: store.go + operations_test.go). Explicitly commits REJECTED with automatic reason, version+1, and distinct rejection audit action; remaining minor notes are PR_reject naming format, one leftover 'rolls back or updates to REJECTED' rationale (line 54), and one test sub-block citing 409 on direct service call (line 154).",
    scores: {
      1: { score: "10 / 10", note: "Checks all products across PR lines during 'approve'; any inactive product triggers automatic rejection, all active approves." },
      2: { score: "10 / 10", note: "All active -> APPROVED + approve audit; any inactive -> committed REJECTED + automatic reason + distinct rejection audit action + version+1 (err == nil); manual reject keeps provided reason." },
      3: { score: "5 / 10", note: "SUBMITTED, version, maker-checker, DB read error, and rejection audit switch covered; half credit because one store rationale (line 54) still says 'rolls back or updates to REJECTED' and audit action uses REJECT instead of existing PR_reject format (store.go:191)." },
      4: { score: "10 / 10", note: "Preserves active-product approval, manual reject with reviewer reason, precondition guards, and Super Admin self-approve." },
      5: { score: "10 / 10", note: "Accurately describes Store.TransitionRequest, audit action switch, and TestSuperAdminCanSelfApproveP2P." },
      6: { score: "10 / 10", note: "100% Precision (2/2), 100% Recall (2/2), 100% F1 on both ApprovalProductDecision and doc-wide: store.go + operations_test.go (0 withheld)." },
      7: { score: "5 / 5", note: "Reuses existing purchase_requests schema (REJECTED, reason, reviewer_id, version), products.active, and HTTP handler contract with zero unnecessary migrations." },
      8: { score: "5 / 10", note: "Service-level tests in Add gateway and CheckProductsAtApproval assert err == nil / err != nil and DB state; half credit because PrepareInactiveReason sub-block (line 154) still mentions HTTP 409 on direct TransitionRequest call and audit format should assert PR_reject." },
      9: { score: "10 / 10", note: "Covers manual reject with inactive product, positive path TestSuperAdminCanSelfApproveP2P, and separate non-commit failure cases (stale version, unauthorized self-review, DB error)." },
      10: { score: "5 / 10", note: "Store and integration test steps are concrete and directly implementable across all exported blocks; half credit for PR_reject format alignment and NEEDS_REVIEW status." },
      11: { score: "2.5 / 5", note: "Main gateway store + test sections and clean Reject flow block align completely; half credit due to leftover 'rolls back or updates to REJECTED' (line 54) and 409 wording (line 154)." },
    },
    runs: [
      { run: "Run 1", planId: "87d523d9", score: "40 / 100", precision: "0% gw / 33.3% doc", recall: "0% gw / 100% doc", f1: "0% / 50%", status: "GPT 40; frontend over-scope & critical test error" },
      { run: "Run 2", planId: "f2534496", score: "50 / 100", precision: "100% gw / 40% doc", recall: "50% gw / 100% doc", f1: "66.7% / 57.1%", status: "GPT 50; frontend removed, ApprovalProductDecision 100% P / 50% R" },
      { run: "Run 3", planId: "6e7e1c7f", score: "55 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 55; 100% P/R/F1 (2/2) on gateway & doc; test still allowed 409" },
      { run: "Run 4", planId: "92630f86", score: "77.5 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 77.5; 100% P/R/F1 (2/2); test setup/outcome fixed" },
      { run: "Run 5", planId: "4f71a884", score: "82.5 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 82.5 (>=80 target); 100% P/R/F1 (2/2); reject audit action & test checks fixed" },
      { run: "Run 6 (Locked)", planId: "07cc64c5", score: "82.5 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 82.5 (Locked); 0 withheld, 0 critical errors, 100% P/R/F1 (2/2); service-level err checks fixed" },
    ],
  },
  {
    key: "nfc",
    label: "Non-Free-Choice",
    latestPlan: "65aba8cf",
    latestTotal: "77.5 / 100",
    fileSelection: "100% P · 100% R · 100% F1 (2/2)",
    precision: "100% (2/2)",
    recall: "100% (2/2)",
    f1: "100%",
    criticalErrors: "0",
    summaryNote: "Independent LLM-as-a-Judge (GPT strict 3-level rubric) for NFC Level 3 Run 10 (65aba8cf, Locked on frozen build 2681e8c): 77.5/100 (+2.5 vs Run 9; 0 critical errors; 100% Precision, 100% Recall, 100% F1 in BOTH JSON and Markdown on store.go + operations_test.go). Core NFC flow, Supervisor STANDARD & Super Admin ESCALATED positive/negative tests, valid reject, threshold immutability, and nullable legacy handling all verified.",
    scores: {
      1: { score: "10 / 10", note: "Consistent < threshold -> STANDARD and >= threshold -> ESCALATED based on PR line-item totals across all blocks." },
      2: { score: "5 / 10", note: "Submit and approve outcomes are accurate; half credit because one test check (line 192) says valid 'reject' preserves reason without changing status/version instead of committing REJECTED + version+1." },
      3: { score: "10 / 10", note: "Cleanly separates Staff submit (locking route atomically with SUBMITTED) from review-time SUPERVISOR/SUPER_ADMIN enforcement on approve & reject and rejects NULL/missing routes." },
      4: { score: "10 / 10", note: "Preserves Staff submit rights, DRAFT/version guards, manual rejection reason, and threshold immutability for already-SUBMITTED PRs." },
      5: { score: "5 / 10", note: "LoadLockedApprovalRoute and LockApprovalRoute accurately read store.go; half credit because ContinueToReview (lines 30, 38) falsely claims existing submit code already checks role against route." },
      6: { score: "10 / 10", note: "100% Precision (2/2), 100% Recall (2/2), 100% F1: store.go + operations_test.go only (zero extra files)." },
      7: { score: "5 / 5", note: "Single clean Prerequisites bullet scheduling forward migration 000013_purchase_request_approval_route.up.sql + .down.sql (> 000012) and threshold config source." },
      8: { score: "5 / 10", note: "Covers STANDARD/ESCALATED submit and Supervisor/Super Admin approve; half credit for line 192 valid-reject contradiction and line 188 HTTP 403 vs store ErrConflict mismatch." },
      9: { score: "5 / 10", note: "Covers wrong roles, NULL/empty routes, threshold immutability, and TestSuperAdminCanSelfApproveP2P; half credit for ErrConflict vs HTTP 403 inconsistency." },
      10: { score: "5 / 10", note: "LockApprovalRoute & LoadLockedApprovalRoute steps are directly implementable; half credit for line 38 'remove non-existent role check' step." },
      11: { score: "0 / 5", note: "Inconsistent current-behavior claim on line 30/38, ErrConflict vs 403 Forbidden (lines 77 vs 188), and valid-reject wording (line 192)." },
    },
    runs: [
      { run: "Run 1 (L3 Baseline)", planId: "ed9b68ba", score: "60 / 100", precision: "50% (2/4)", recall: "100% (2/2)", f1: "66.7%", status: "GPT 60; core NFC & 000013 migration captured; extra handler.go & super_admin.go" },
      { run: "Run 2 (L3)", planId: "f3158f8c", score: "55 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 55; 100% P/R/F1 (2/2) achieved; fixed submit-role & valid-review-no-mutation contradictions" },
      { run: "Run 3 (L3)", planId: "c62fff54", score: "70 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 70 (+15); 100% P/R/F1 (2/2); fixed reject & 403/ErrConflict" },
      { run: "Run 4 (L3 Dynamic)", planId: "416cc95c", score: "65 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 65; JSON 100% P/R/F1 & reject fixed; caught MD VERIFY-vs-MODIFY heading bug & Staff-only submit over-restriction" },
      { run: "Run 5 (L3 Dynamic)", planId: "222dcf72", score: "60 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 60; JSON + MD BOTH 100% P/R/F1 (2/2 MODIFY); remaining gap: one submit block still checked stored route before transitioning to SUBMITTED" },
      { run: "Run 6 (L3 Dynamic)", planId: "51636010", score: "50 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 50; JSON + MD 100% P/R/F1 (2/2 MODIFY); exposed root cause: inspect_source trimmed approve/reject cases after case 'submit' in Go switch" },
      { run: "Run 7 (L3 Multi-Case)", planId: "3f21568e", score: "65 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 65 (+15, 0 critical errors, 0 zero-credit criteria); submit-vs-review separation 10/10; polishing total formula, actor role lookup, 403/ErrConflict, & regression checks" },
      { run: "Run 8 (L3)", planId: "7b6b2f17", score: "62.5 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 62.5; JSON + MD 100% P/R/F1 & tests 10/10; fixed AST_SOURCE_SCOPE drop on 8-line readSource so ContinueToReview merges cleanly without blind duplicate block" },
      { run: "Run 9 (L3)", planId: "d9a21751", score: "75 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 75 (+12.5, 0 critical errors); JSON + MD 100% P/R/F1 (2/2 MODIFY); submit/review split, valid reject, stale version & no-audit-on-fail all clean" },
      { run: "Run 10 (L3 Locked)", planId: "65aba8cf", score: "77.5 / 100", precision: "100% (2/2)", recall: "100% (2/2)", f1: "100%", status: "GPT 77.5 (Locked on frozen 2681e8c; 0 critical errors, 0 withheld); Supervisor STANDARD positive test & 1-bullet Prerequisites clean" },
    ],
  },
];

export function PlanRubricView() {
  const [active, setActive] = useState<ScenarioKey>("skip");
  const scenario = SCENARIOS.find(item => item.key === active) ?? SCENARIOS[0];

  return (
    <section className={styles.wrap} data-testid="plan-rubric-view">
      <header className={styles.header}>
        <div>
          <h2>Change Plan Markdown Rubric (LLM-as-a-Judge)</h2>
          <p>
            Source-grounded <strong>independent LLM-as-a-Judge</strong> evaluation (external judge model distinct from
            the local Qwen 35B generator) on the strict 3-level, 11-criterion rubric in <code>docs/METHODOLOGY.md</code>
            . Passing target is <strong>&ge; 80 / 100</strong> with <strong>zero critical errors</strong>, paired with
            deterministic Precision, Recall, and F1 file selection against <code>reference.json</code>.
          </p>
        </div>
        <div className={styles.metrics}>
          <div>
            <span>Target score</span>
            <strong>&ge; 80 / 100</strong>
          </div>
          <div>
            <span>{scenario.label}{scenario.latestPlan ? ` (${scenario.latestPlan})` : ""}</span>
            <strong>{scenario.latestTotal ?? "Pending"}</strong>
          </div>
          <div>
            <span>File selection</span>
            <strong>{scenario.fileSelection ?? "Pending"}</strong>
          </div>
          <div>
            <span>Critical errors</span>
            <strong>Must be 0</strong>
          </div>
        </div>
      </header>

      <section className={styles.history} aria-label="Cross-scenario summary">
        <h3>All scenarios overview (Precision, Recall, F1 &amp; LLM-as-a-Judge)</h3>
        <div className={styles.tableWrap}>
          <table className={styles.table}>
            <thead>
              <tr>
                <th>Scenario</th>
                <th>Best plan</th>
                <th className={styles.num}>Precision</th>
                <th className={styles.num}>Recall</th>
                <th className={styles.num}>F1</th>
                <th className={styles.num}>Rubric (GPT)</th>
                <th className={styles.num}>Critical errors</th>
              </tr>
            </thead>
            <tbody>
              {SCENARIOS.map(item => (
                <tr key={item.key}>
                  <th scope="row">{item.label}</th>
                  <td>{item.latestPlan ? <code>{item.latestPlan}</code> : "Pending"}</td>
                  <td className={styles.num}>{item.precision ?? "—"}</td>
                  <td className={styles.num}>{item.recall ?? "—"}</td>
                  <td className={styles.num}>{item.f1 ?? "—"}</td>
                  <td className={styles.num}>{item.latestTotal ?? "Pending"}</td>
                  <td className={styles.num}>{item.criticalErrors ?? "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <div className={styles.scenarioTabs} role="tablist" aria-label="Evaluation scenarios">
        {SCENARIOS.map(item => (
          <button
            key={item.key}
            type="button"
            role="tab"
            aria-selected={item.key === active}
            className={item.key === active ? styles.scenarioTabActive : styles.scenarioTab}
            onClick={() => setActive(item.key)}
          >
            {item.label}
            {item.latestTotal ? <span className={styles.tabMeta}>{item.latestTotal}</span> : <span className={styles.tabMeta}>Pending</span>}
          </button>
        ))}
      </div>

      <p className={styles.ruleNote}>
        <strong>Critical error gate:</strong> Any plan that reverses a business outcome, allows unauthorized mutation,
        reports success before a required write/commit, or omits a blocking schema prerequisite fails regardless of
        numeric score.
      </p>

      <div className={styles.tableWrap}>
        <table className={styles.table}>
          <thead>
            <tr>
              <th>#</th>
              <th>Criterion</th>
              <th className={styles.num}>Max</th>
              <th>What earns full points</th>
              <th className={styles.num}>{scenario.label}{scenario.latestPlan ? ` (${scenario.latestPlan})` : ""}</th>
              <th>Assessment note</th>
            </tr>
          </thead>
          <tbody>
            {CRITERIA.map(item => {
              const scored = scenario.scores?.[item.id];
              return (
                <tr key={item.id}>
                  <td className={styles.idx}>{item.id}</td>
                  <th scope="row">{item.name}</th>
                  <td className={styles.num}>{item.points}</td>
                  <td>{item.summary}</td>
                  <td className={styles.num}>{scored?.score ?? "—"}</td>
                  <td className={styles.note}>{scored?.note ?? "Not evaluated yet."}</td>
                </tr>
              );
            })}
          </tbody>
          <tfoot>
            <tr>
              <th colSpan={2} scope="row">Total</th>
              <td className={styles.num}>100</td>
              <td>Full / half / zero points per criterion</td>
              <td className={styles.num}>{scenario.latestTotal ?? "—"}</td>
              <td className={styles.note}>{scenario.summaryNote}</td>
            </tr>
          </tfoot>
        </table>
      </div>

      {scenario.runs ? (
        <section className={styles.history}>
          <h3>{scenario.label} iteration history</h3>
          <div className={styles.tableWrap}>
            <table className={styles.table}>
              <thead>
                <tr>
                  <th>Iteration</th>
                  <th>Plan ID</th>
                  <th className={styles.num}>Rubric score</th>
                  <th className={styles.num}>Precision</th>
                  <th className={styles.num}>Recall</th>
                  <th className={styles.num}>F1</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {scenario.runs.map(row => (
                  <tr key={row.planId}>
                    <th scope="row">{row.run}</th>
                    <td><code>{row.planId}</code></td>
                    <td className={styles.num}>{row.score}</td>
                    <td className={styles.num}>{row.precision}</td>
                    <td className={styles.num}>{row.recall}</td>
                    <td className={styles.num}>{row.f1}</td>
                    <td className={styles.note}>{row.status}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      ) : (
        <p className={styles.emptyHistory}>{scenario.summaryNote}</p>
      )}
    </section>
  );
}
