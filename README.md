# BPMN Impact Mapper

BPMN Impact Mapper is an offline, third-party analysis tool that maps semantic BPMN changes to evidence-bearing software impact candidates. It is designed for applications that use BPMN as a specification and traceability source, not necessarily as a runtime workflow engine.

The implemented deterministic core uses the Go standard library. It inventories source without executing it, parses old/new BPMN, computes a conservative graph diff, indexes text plus native Go symbols, exposes four automatic mapping methods, and evaluates completed reports against separately supplied hidden ground truth. Semantic, Fusion, and BPMN-Context-Aware Hybrid Retrieval use a local Python embedding runtime; BM25-only remains Go-only.

## Mulai di sini

Jalankan dua terminal PowerShell:

```powershell
cd C:\BPMN-Impact-Mapper; $env:GOCACHE='C:\BPMN-Impact-Mapper\.gocache'; go run .\cmd\bpmn-impact-mapper-server
```

```powershell
cd C:\BPMN-Impact-Mapper\web; npm run dev
```

Buka http://localhost:3000. Untuk server bersama atau web lab, pakai Docker: lihat [Deploy di lab](docs/DEPLOY.md).

Panduan:

- [Deploy di lab (Docker, upload ZIP, integrasi web induk)](docs/DEPLOY.md)
- [Peta dokumentasi](docs/README.md)
- [Alur Workspace: Mapping dan Planning](docs/WORKSPACE-UX-2026-11-02.md)
- [Kesiapan sebelum model lab dan source connections](docs/PRE-LLM-READINESS.md)
- [Metode](docs/METHODOLOGY.md) dan [alur review aktif](docs/FOCUSED-COMBINED-REVIEW.md)

Catatan eksperimen TA (`experiments/`), catatan kolaborasi (`collab/`), dan
arah TA hanya ada di repositori pengembangan lengkap, bukan di salinan deploy
lab.

Panduan struktur: [architecture](docs/ARCHITECTURE.md). Tes diagnostik model memakai build tag `labdiagnostics` dan opt-in eksplisit; tes normal tidak menghubungi model lab.

Source backend: `cmd/` dan `internal/`. Frontend: `web/`. Fixture sintetis:
`testdata/`. Data analisis lokal: `.data/`. Hasil eksperimen: `outputs/`.
Upload/gambar/report/executable lama dari root disimpan di
`outputs/manual-inputs/`, dengan manifest lokasi dan hash. Tidak dihapus.

## Scope boundary

### Edit BPMN in the web

The web has **Workspace**, **BPMN Canvas**, **Saved analyses**, and **Guide**.
**Research** is available when RND is enabled. Workspace contains Mapping and
Planning stages, sharing the selected analysis and a device-local repository
path. Upload a baseline from Mapping or Canvas,
then edit its independent copy with the bpmn-js palette (task/gateway/flows;
wrench for task type). Select **Use edited BPMN** to return the current version
to Mapping, then run impact analysis. Uploading a separate new BPMN remains
supported. Switching views preserves editor state and undo/redo history. The
Mapping view warns when the canvas contains edits that have not been applied.
Drafts live in browser memory: download before refreshing.
Completed reports are stored under `.data/analyses` by the backend. Opening or
creating one adds `?analysis=<id>` to the URL; refreshing that URL reopens the
saved report with a GET, without rerunning mapping. Saved analyses also lists
previous reports. Keep the same backend data directory across restarts.
Uploaded BPMN files, canvas drafts, comparison tabs and reviewer/evaluation
inputs are not restored by this report-selection link.
See [scoring audit and editor limitations](docs/SCORING-AUDIT.md).

The mapper recommends artifacts for human review. It does not modify source, generate code, run the analyzed repository, migrate a database, deploy software, or prove that a candidate must change. Unsupported or ambiguous cases are reported as unresolved.

Implemented language support:

- Go: native syntax indexing through `go/parser`;
- other safe text files: generic textual indexing only.

No AST support is claimed for JavaScript, TypeScript, Java, Python, C#, or other languages in Phase 1.

The indexing registry supports ordered `SourceAdapter` and `RelationExtractor` extensions (`internal/index/registry.go`). Add native adapters through the registry without changing retrieval. JSON, Markdown and the web report include per-file source analysis coverage: `TEXT_ONLY`, `AST_SYMBOLS`, limited `STATIC_CALLS`, and `TYPE_RELATIONS`. The Go extractor resolves repository-local free functions, statically typed receiver methods, receiver struct fields, and uniquely implemented interfaces. Parse failures explicitly fall back to text. These labels describe implemented capability, not measured accuracy or a complete call graph. New adapter behavior uses a versioned name so analysis identity remains reproducible.

## Requirements

- Go 1.26.0 (pinned in `go.mod`)
- no database or API key; Docker is optional and only used for shared deployments ([docs/DEPLOY.md](docs/DEPLOY.md))
- Semantic, Fusion, and Hybrid methods: Python 3, `sentence-transformers`, and a locally cached
  `all-MiniLM-L6-v2` model; the analyzer forces offline model loading

## Build and test

Unit tests do not require Python or a downloaded embedding model. The frozen
benchmark CLI unit test uses explicitly labelled fixture vectors to verify
orchestration and artifacts, not model quality. Its real-model integration test
is opt-in and requires the existing offline Python/MiniLM runtime and enough
free memory:

```powershell
$env:BPMN_IMPACT_RUN_MODEL_TESTS='1'; go test ./cmd/bpmn-impact-mapper -run '^TestRunFrozenBenchmarkWithLocalModel$' -count=1
```

Unset `BPMN_IMPACT_RUN_MODEL_TESTS` afterward to return to the normal unit suite.

```powershell
go test ./...
go vet ./...
go build -o bin/bpmn-impact-mapper.exe ./cmd/bpmn-impact-mapper
```

```sh
go test ./...
go vet ./...
go build -o bin/bpmn-impact-mapper ./cmd/bpmn-impact-mapper
```

## Analyze

PowerShell:

```powershell
go run ./cmd/bpmn-impact-mapper analyze `
  --repo C:\path\to\repository `
  --old-bpmn C:\path\to\old.bpmn `
  --new-bpmn C:\path\to\new.bpmn `
  --output C:\path\to\output `
  --repository-name example `
  --revision snapshot-1 `
  --method hybrid
```

Unix shell:

```sh
go run ./cmd/bpmn-impact-mapper analyze \
  --repo /path/to/repository \
  --old-bpmn /path/to/old.bpmn \
  --new-bpmn /path/to/new.bpmn \
  --output /path/to/output \
  --repository-name example \
  --revision snapshot-1 \
  --method hybrid
```

Methods:

All public methods select their highest-ranked candidate per file before applying `--top-k`; one file cannot consume several slots through multiple functions. Fusion still combines the complete function-level rankings internally. The displayed scores remain retrieval signals, not probabilities.

For an opt-in, score-free source-link experiment on an existing report, run `go run ./cmd/bpmn-impact-mapper probe-relations --repo <repository> --report <impact-report.json> --top-seeds 5`. It prints linked route/handler/service evidence and a proposed file order; it does not change the report or production Hybrid. See [source-relation probe](docs/RELATION_PROBE.md).

- `hybrid`: BPMN-context-aware BM25 and Semantic rankings combined using RRF (`k=60`). Direct IDs, paths, function names, and code patterns are displayed as optional evidence; they have no separate ranking weights. Retrieved candidates remain `VERIFY`;
- `fusion`: BM25 + Semantic rank fusion using deterministic RRF (`k=60`); every candidate action is `VERIFY`;
- `bm25`: deterministic lexical baseline using changed-element words without neighbouring BPMN labels; every candidate action is `VERIFY`;
- `semantic`: offline embedding/cosine baseline; every candidate action is
  `VERIFY`, and semantic similarity is not a probability;

Semantic can be run directly with `--method semantic`. It intentionally excludes
stable BPMN IDs from its embedding query so it measures vocabulary-based
retrieval rather than duplicating exact trace matching. A missing local model is
reported as an error; it never silently falls back to BM25 or downloads a model.

Fusion can be run with `--method fusion`. It combines ranks rather than adding
raw BM25 and cosine values, because those scores are not on a common scale.
Its normalized RRF value is rank consensus, not an accuracy probability.

Hybrid treats even an exact task-ID trace conservatively: the trace explains a possible connection but does not prove that code must change. A new task ID missing from old source is expected and does not penalize either ranking.

Topology edits may also carry optional composite context: `INSERT_TASK`, `REMOVE_TASK_WITH_REWIRE`, `ADD_GATEWAY_BRANCH`, `MOVE_TASK`, or `REMOVE_GATEWAY_BRANCH`. Atomic changes remain canonical, while predecessor/successor context informs the retrieval query. A composite label explains related BPMN edits; it is not proof that a source change is required.

Required output:

- `impact-report.json` — authoritative canonical artifact;
- `impact-report.md` — view rendered from the same report object.

Useful limits and controls:

- `--ignore pattern` (repeatable, slash-normalized glob);
- `--max-file-bytes`, `--max-total-bytes`, and `--max-files`;
- `--top-k`;
- `--timeout`.

The default source corpus omits conventional BPMN specification trees under
`docs/bpm`, `docs/bpm-*`, `docs/bpmn`, `docs/bpmn-*`, or
`docs/process-model*`; audit/review/test-plan and ground-truth write-ups; build/test
outputs, and dependency lockfiles. The old/new BPMN files are read separately
as comparison inputs. For other repository conventions, add `--ignore` patterns.
These exclusions reduce leakage/noise, but cannot replace a frozen source
snapshot and independently prepared ground truth.

The analyzer never invokes Git in the target repository. Supply `--revision` as frozen experiment metadata.

## Local web application

The presentation MVP uses a Go HTTP server and a Next.js frontend. It has no authentication, database, queue, external API, or source-execution capability.

Start the Go API from the repository root:

```powershell
$env:GOCACHE = Join-Path (Get-Location) '.gocache'
go run .\cmd\bpmn-impact-mapper-server
```

The API defaults to `127.0.0.1:8080`, `.data`, and a 10-minute analysis
deadline. The Next.js rewrite proxy allows 11 minutes so the API can return
its timeout response. Both terminals must be restarted after changing these
settings. The server labels invisible prime tasks (τ: a direct flow that skips,
repeats or switches without a named task) in the change context by default;
`--tau-context off` reproduces analyses made without these labels. A measured cold Hybrid CLI analysis of the local Simple-ERP P2P
gateway/task scenario completed in about 2 minutes 48 seconds on 2026-10-20;
this is one machine/input measurement, not a performance guarantee. Do not
remove timeouts: CPU embedding must remain cancellable. Lowering Top-K changes
displayed results, not the number of source passages embedded.

If Hybrid/semantic analysis reports `local embedding worker stopped unexpectedly`
with Windows exit `0xc0000005`, the Python native runtime crashed before a
report was produced. A repeat of one staff inventory scenario succeeded twice
after two such failures with identical output hashes; the cause was not proven.
Check available memory/commit headroom, close unneeded applications yourself,
restart the backend, and retry the same inputs. Do not interpret a failed run
as an unresolved mapping, or substitute BM25 output while calling it Hybrid.
The mapper does not close other applications or change repository source.

In another terminal, start Next.js:

```powershell
Set-Location web
npm install
npm run dev
```

Open `http://127.0.0.1:3000`. The repository is either a server-local read-only path or a ZIP snapshot uploaded in the form ("Upload repository ZIP"); shared deployments accept uploads only (`--allow-local-repos=false`, see [docs/DEPLOY.md](docs/DEPLOY.md)). The backend writes canonical reports below `.data/analyses/<analysis-id>/` and deletes temporary BPMN uploads after every request.

The **Saved analyses** panel lists deterministic summaries from local immutable reports and can reopen a report after browser refresh without rerunning inference. It intentionally shows no unreliable creation timestamp.

Mapping uses a repository path and two BPMN uploads; the demo loader has been removed from the product form. For a synthetic check, use `testdata/repository` and upload `web/public/demo/old.bpmn` and `web/public/demo/new.bpmn`. These are neutral fixtures, not a benchmark result or ground truth. Start the Go server from the repository root so the relative repository path resolves correctly.

The demo selector also provides focused insert-task, add/remove gateway branch, move-task, and ambiguous-match scenarios. These are deterministic functionality demonstrations, not accuracy evidence.

In **Research**, the batch panel can run up to 10 uploaded BPMN variants against
one baseline or load eight synthetic scenarios (add/remove task, add/remove
branch, move task, change role/label, and no change). Select one or more methods;
the UI runs them sequentially, keeps each report or failure, supports stopping
the queue, and exports a local run summary. Use a frozen, server-local repository
snapshot throughout the batch. Opening a scenario with multiple successful
methods shows files shared across methods and files found by only one method
at the selected Top-K. This is retrieval comparison, **not accuracy**: accuracy
requires an independent hidden ground truth in the separate evaluation flow.

The default **Product** mode runs only BPMN-Context-Aware Hybrid Retrieval. Switch to **Research** mode to select BM25, Semantic, or Fusion, or select **Compare mapping methods** to run the same input sequentially through all four configurations. The comparison verifies one shared input fingerprint and shows retrieval counts, unresolved cases, overlap, and per-change top candidates. These are research controls, not user-facing accuracy claims. On the current machine a cold Semantic run can take tens of seconds because the local model starts in a separate process; identical embeddings are reused in memory by the following Fusion and Hybrid runs.

Semantic, Fusion, and Hybrid display a local runtime check before analysis. The
check never downloads a model or calls a network service. If it is unavailable,
select BM25 or configure `BPMN_IMPACT_PYTHON` and a locally cached
`BPMN_IMPACT_SEMANTIC_MODEL`.

After any report, open **Reviewer annotation** to select expected impacts, correct their expected action, and add missed files manually. The browser downloads a version-1 reviewer JSON compatible with `bpmn-impact-mapper reconcile`. Candidate selections are not automatic ground truth; independently inspect the frozen implementation evidence before export.

Open **Evaluation dashboard** below the report, upload Reviewer A/B JSON, and select **Reconcile reviewers**. Resolve each conflict explicitly by choosing one reviewer, entering corrected expected impacts, or confirming an empty negative case. Confirm the annotations apply to the selected snapshot, then **Evaluate stored reports**. The Go evaluation API loads the already completed reports, requires complete change coverage and matching fingerprints, and computes file-level metrics. Download the evaluation bundle (including reviewers and adjudication decisions), Markdown, and final ground truth. Uploaded reviews are processed only by evaluation, never inference; no review/evaluation files are persisted on the server.

See [the ground-truth protocol](docs/GROUND-TRUTH-PROTOCOL.md) before interpreting Recall/Precision. In particular, a new BPMN task has no objectively known affected implementation until a closed reference implementation exists or independent reviewers make a documented architecture judgment.

Production verification:

```powershell
Set-Location web
npm run typecheck
npm run build
npm run test:e2e
```

The Playwright suite uses the installed Chrome browser, starts isolated local Go/Next servers, and covers manual synthetic-fixture and BPMN uploads, composite context, same-input method comparison, reviewer annotation export, and reconciliation/adjudication/evaluation downloads.

API routes:

- `GET /api/v1/health`;
- `POST /api/v1/capabilities/semantic/check` (offline runtime readiness; no repository input);
- `GET /api/v1/analyses` (deterministic stored-report summaries);
- `POST /api/v1/analyses` using bounded multipart form data;
- `GET /api/v1/analyses/{analysis-id}`;
- `GET /api/v1/analyses/{analysis-id}/report.json`;
- `GET /api/v1/analyses/{analysis-id}/report.md`.
- `GET /api/v1/analyses/{analysis-id}/planning-context.json` (bounded,
  inspectable pre-LLM evidence only; no model call);
- `POST /api/v1/analyses/{analysis-id}/plans` (creates an immutable planning
  record; returns `DISABLED` while `NoLLMProvider` is configured);
- `GET /api/v1/analyses/{analysis-id}/plans`;
- `GET /api/v1/plans/{plan-id}/change-plan.json`;
- `GET /api/v1/plans/{plan-id}/change-plan.md`;
- `POST /api/v1/reviews/reconcile` (bounded JSON annotations);
- `POST /api/v1/review-packs` (stored report IDs and reviewer identifiers; no ground truth);
- `POST /api/v1/evaluations` (stored report IDs, annotations, explicit conflict decisions).

## Generate a controlled BPMN scenario

The experiment-only mutator creates a new BPMN from a versioned specification. It verifies the frozen baseline SHA-256, requires every operation to match exactly once, validates the result with the production parser, and refuses to overwrite an existing file:

```powershell
go run ./cmd/bpmn-impact-mapper mutate `
  --spec experiments\simple-erp\specs\p2p-task-label.json `
  --baseline C:\Simple-ERP\docs\bpmn\l2-procure-to-pay.bpmn `
  --output outputs\pilots\generated\p2p-task-label.bpmn
```

Supported operations are `set_attribute`, `set_child_text`, and `remove_element`. This command changes BPMN experiment input only; it never changes source code or the analyzed repository.

## Evaluate

Evaluation is a separate post-inference command. Ground truth is never passed to `analyze`:

```powershell
go run ./cmd/bpmn-impact-mapper evaluate `
  --report outputs\hybrid\impact-report.json `
  --ground-truth experiment\ground-truth.json `
  --output outputs\hybrid\evaluation
```

It writes `evaluation-report.json` and `evaluation-report.md` with Recall@1/@3/@5, Precision@1/@3/@5, MRR, MAP, file precision/recall/F1, module/layer/action accuracy, required-action macro-F1, an action confusion matrix, unresolved rate, false discovery proportion, counts, and reproducibility hashes. A missed expected file is represented as predicted `UNRESOLVED` in the action confusion matrix; action accuracy remains limited to retrieved expected files.

## Frozen benchmark

Run every method repeatedly against the same locked scenario manifest:

```powershell
go run ./cmd/bpmn-impact-mapper benchmark `
  --manifest testdata\benchmark\manifest.json `
  --output outputs\benchmark
```

The manifest pins SHA-256 for old/new BPMN and hidden ground truth. It runs BM25, Semantic, BM25 + Semantic RRF, and BPMN-Context-Aware Hybrid Retrieval on the same input. Configuration-driven mapping can be added as an optional legacy comparator, but then its mapping JSON path and SHA-256 are mandatory. The runner additionally requires a shared method-independent repository/BPMN input fingerprint and byte-identical predictions across repetitions. Deterministic metrics are written to `benchmark-report.json`, `.md`, and spreadsheet-ready `.csv`; `benchmark-ablation.md/.csv` reports each configuration's paired aggregate delta against Hybrid without claiming causality. Raw volatile wall-clock measurements remain in `benchmark-timing.json`, while `benchmark-comparison.md/.csv` place labeled latency summaries beside deterministic metrics without adding latency to the benchmark identity.

The tracked benchmark includes a vocabulary-mismatch control whose BPMN task
has no stable ID or exact label token in the expected source symbol. This is a
synthetic method control, not case-study accuracy evidence.
Its older request-change fixture intentionally labels only 2 of 12 changes and
now declares `truth_scope: "subset"`. The runner shows those diagnostic metrics
per scenario but excludes them from method aggregates; a complete scenario is
required for every aggregate. New manifests use complete coverage by default.

A smaller [synthetic control pack](testdata/benchmark-controls/README.md)
freezes task-add, task-remove, gateway-add, and label-only comparisons for
deterministic cross-method regression tests. Its separate one-case benchmark
checks that a label-only negative control abstains across all four methods;
it does not establish Simple-ERP accuracy.

The [positive/negative synthetic benchmark](testdata/benchmark-impact/README.md)
adds authored file-level truth for one task insertion and one gateway branch,
plus the label-only abstention case. Its manifest locks input fingerprints and
executes all four methods twice. The batch evaluator requires truth for every
BPMN change, including supporting sequence flows. These controls expose
ranking and action-classification errors but are not independently reviewed
Simple-ERP accuracy results.

A separate [Staff source-review diagnostic](experiments/history/simple-erp/notes/STAFF-SOURCE-REVIEW-DIAGNOSTIC-2026-10-28.md)
compares the same four methods on one stock-rule change and one label-only
control. Its source-inspected labels were frozen before this run's ranking,
but come from a single assistant reviewer and are explicitly marked
`single-source-review` in the benchmark exports. Treat its metrics as
diagnostics, not independently adjudicated accuracy.

The [gateway retrieval follow-up](experiments/history/simple-erp/notes/GATEWAY-RETRIEVAL-FIX-2026-10-28.md)
documents corrected branch queries, duplicate-flow grouping, and before/after
diagnostics with unchanged reference labels.

The [consolidated Staff benchmark](experiments/history/simple-erp/notes/STAFF-CONSOLIDATED-2026-10-29.md)
combines five existing Staff cases and documents a separate positive-change
summary alongside the canonical atomic-change metrics.

The [file-level fusion follow-up](experiments/history/simple-erp/notes/FILE-FUSION-2026-10-29.md)
records the Hybrid ranking correction, unchanged references, before/after
metrics and the fixed-denominator precision ceiling.

The [positive-ranking and passage audit](experiments/history/simple-erp/notes/ADJACENT-PASSAGES-2026-10-29.md)
documents R-precision, positive-case MAP, the updated Research dashboard,
and an unsuccessful passage experiment kept out of production.

Latency output is shared-process and sequential. The first embedding method
includes cold model startup while later methods may reuse the embedding cache;
do not interpret it as a fair speed ranking without an isolated cold/warm run
protocol.

## Reviewer reconciliation

For a method-blind review, prepare a new immutable pack from completed reports for the same input snapshot:

```powershell
go run ./cmd/bpmn-impact-mapper prepare-review `
  --report outputs\bm25\impact-report.json `
  --report outputs\hybrid\impact-report.json `
  --output outputs\review-pack `
  --reviewer-a reviewer-a `
  --reviewer-b reviewer-b
```

Give each reviewer only their JSON template plus `review-guide.md`; keep `coordinator-manifest.json` with the researcher. The guide contains BPMN changes and repository revision but no method, candidate, evidence, ranking, or score. Each template starts with an intentionally invalid `REVIEW_REQUIRED` sentinel. Replace it with reviewed expected impacts, or remove it and use `[]` only for an explicit negative judgment. An untouched template fails reconciliation. The output directory must not already exist, preventing accidental replacement of a frozen pack.

```powershell
go run ./cmd/bpmn-impact-mapper reconcile `
  --reviewer-a outputs\review-pack\reviewer-a.json `
  --reviewer-b outputs\review-pack\reviewer-b.json `
  --manifest outputs\review-pack\coordinator-manifest.json `
  --output outputs\reconciliation
```

With `--manifest`, reconciliation verifies the pack ID, case digest, canonical report metadata, and exact completed-case coverage before writing snapshot provenance into JSON/Markdown. The flag remains optional for compatibility with legacy annotations. Only exact agreements enter `agreed_ground_truth`; differing files, metadata, or actions remain explicit disagreements requiring human adjudication.

## Repository layout

- `cmd/bpmn-impact-mapper`: CLI boundary;
- `internal/app`: analysis orchestration and artifact writing;
- `internal/api`: bounded `net/http`-compatible handler;
- `internal/bpmn`: bounded BPMN XML parser;
- `internal/diff`: semantic graph matching and taxonomy;
- `internal/ingest`: secure local repository inventory;
- `internal/index`: generic text and native Go adapters;
- `internal/retrieval`: deterministic BM25, evidence, scoring, abstention;
- `internal/planning`: bounded post-inference verifier/planner/reviewer contracts,
  deterministic context identity, timed orchestration, validation, and canonical
  change-plan rendering;
- `internal/planstore`: immutable change-plan persistence port;
- `internal/report`: canonical JSON and Markdown renderer;
- `internal/reportstore`: completed-analysis persistence port;
- `internal/filestore`: atomic local JSON/Markdown report adapter;
- `internal/llm`: offline `NoLLMProvider` plus a bounded, typed
  `OpenAICompatibleProvider` adapter; production composition remains offline by
  default and no API key is stored in source;
- `internal/mapping`: inward strategy/resolver ports and shared method options;
- `internal/configmapping`, `internal/retrieval`: outward method adapters;
- `internal/evaluation`: pure post-inference evaluation use case;
- `internal/benchmark`: injected-port benchmark orchestration and deterministic aggregation;

The planning HTTP adapter is tested with local mock servers. It rejects
redirects (including with a caller-supplied HTTP client), credentials/query
parameters in endpoint URLs, oversized serialized requests/responses, null or
missing required response fields, trailing JSON, and explicitly incomplete
model completions. Evidence text is marked as untrusted data in the prompt;
the orchestrator separately validates referenced files, evidence, and actions.
These checks establish the integration contract, not the quality of a real
model's reasoning. The server still uses `NoLLMProvider`; lab-model activation
and real-model evaluation remain pending.
- `internal/review`: pure two-reviewer reconciliation;
- `internal/reviewpack`: pure blind-review pack validation and rendering;
- `internal/scenario`: case-agnostic, deterministic BPMN mutation use case;
- `internal/experiment`: evaluation, review-pack, benchmark, reconciliation, and mutation filesystem adapters;
- `internal/wiring`: composition root binding ports to adapters;
- `web`: Next.js/TypeScript presentation adapter;
- `experiments`: tracked case-study protocols and frozen inputs, never product rules or ground truth;
- `testdata`: original synthetic BPMN/source/golden fixtures.

Detailed decisions are in [PLAN.md](PLAN.md), [architecture](docs/ARCHITECTURE.md), [methodology](docs/METHODOLOGY.md), [semantic retrieval research proposal](docs/SEMANTIC_RETRIEVAL.md), [security](docs/SECURITY.md), and [evaluation](docs/EVALUATION.md).

The concise four-method research baseline and its primary literature are in
[methodology](docs/METHODOLOGY.md).

## Current limitations

- structural element matching is deliberately conservative and can abstain;
- confidence is an explainable heuristic score, not a probability;
- generic layer/framework inference is path/content-based and may return `unknown`;
- Go type relations abstain on multiple interface implementations, embedded interfaces, generic dispatch, promoted methods, unsupported type expressions, and values whose static type cannot be derived locally;
- BPMN choreography, conversation, full event semantics, and executable expressions are not interpreted;
- local files can change during analysis (TOCTOU); use a frozen snapshot for experiments;
- Current synthetic evaluation verifies mechanics, not research performance or generalization.
- ZIP/Git URL ingestion, additional native language adapters, external LLM providers, and large-scale experiment orchestration are deferred.

### Local BPMN library

Open **BPMN Library** to save a versioned diagram and reuse it as the baseline
or changed BPMN. Entries persist in the backend data directory, including after
refresh/restart. See [library guide](docs/BPMN-LIBRARY.md). It works without VPN
and does not run Qwen or change repository source. Restart the backend after
updating to enable its new library endpoints.

### Workspace navigation

The start page is Overview. Use Analysis for inputs, Canvas, mapping and Planning;
Library stores process diagrams and History reopens saved reports. The sidebar
collapses on desktop and opens/closes as a mobile menu. Direct input link:
`/?view=analysis`. See [UI workflow notes](docs/WORKSPACE-REDESIGN-2026-11-02.md).

### Next connected test

Use [current Focused review guide](docs/FOCUSED-COMBINED-REVIEW.md) and the active Staff v2 scenario
pack for the current ERP baseline. Historical experiment pairs/reports remain
frozen. The handoff separates offline checks from actual lab-model validation.
