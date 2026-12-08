"""Run, check and score the freeze-eval-v5 evaluation.

The run list is in docs/EVALUATION-FREEZE.md. Every run is a fresh analysis
(Hybrid, Top 10) of one case on the frozen backend, then one Fast planning
session. The backend is started per (mode, seed) with
    bin/mapper-server.exe --agent-seed <seed> --pattern-rules <on|off> ...
and this script checks that the plan's provenance matches what the run claims.

Commands (run from the repository root, Python 3.10+, standard library only):

    python -B experiments/tools/eval_v5.py campaign
    python -B experiments/tools/eval_v5.py run   --mode on --seed 42 --cases skip,redo,switch,nfc
    python -B experiments/tools/eval_v5.py score
    python -B experiments/tools/eval_v5.py blind

`run` appends to experiments/eval-v5/runs.csv. `score` runs eval-plan on every
recorded plan, checks provenance, reads the rubric scores in
experiments/eval-v5/rubric.csv when present, and writes
experiments/eval-v5/results.md and results.json with means, standard
deviations and an exact two-sided Mann-Whitney U test (pattern rules on vs
off). `blind` copies every plan's Markdown to experiments/eval-v5/blind/ under
a random code and writes the code-to-run key to .data/eval-v5-blind-key.json,
outside the folder the graders read; the rubric template lists codes and cases
only, never the mode.
"""

import argparse
import csv
import itertools
import json
import math
import mimetypes
import os
import secrets
import shutil
import statistics
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
import uuid
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "experiments" / "eval-v5"
RUNS = OUT / "runs.csv"
RUBRIC = OUT / "rubric.csv"
BLIND = OUT / "blind"
KEY = ROOT / ".data" / "eval-v5-blind-key.json"
PLANS = ROOT / ".data" / "plans"
SESSIONS = ROOT / ".data" / "agent-sessions"
FREEZE_TAG = "freeze-eval-v5"
TITLE = "# Evaluation v5 results"


def _tag_commit(tag):
    """The commit a freeze tag names; the binary and every plan must match it."""
    out = subprocess.run(["git", "rev-parse", tag + "^{commit}"], cwd=ROOT, capture_output=True, text=True)
    if out.returncode != 0:
        raise SystemExit(f"git tag {tag} is missing; create it on the frozen commit first")
    return out.stdout.strip()


FREEZE_COMMIT = _tag_commit(FREEZE_TAG)
CASE_STUDY = "C:\\Simple-ERP"
CASE_STUDY_REVISION = "c9344971a573d5c44d9d4e58f23657eda4d18a86"

E = "experiments/simple-erp/"
# Every before.bpmn is the canonical Simple-ERP file, byte for byte.
CASES = {
    # key: (group, fixture folder)
    "skip": ("pattern", E + "poc-patterns-tau/skip-l2-canonical"),
    "redo": ("pattern", E + "poc-patterns-tau/redo-pr-submit"),
    "switch": ("pattern", E + "poc-patterns-tau/switch-canonical"),
    "nfc": ("pattern", E + "poc-patterns/non-free-choice"),
    "redo-holdout": ("held-out", E + "poc-patterns/redo-gr-create-holdout"),
    "switch-holdout": ("held-out", E + "poc-patterns/switch-ap-payment-holdout"),
    "add-task": ("generic", E + "current-staff-v3/add-task"),
    "add-xor": ("generic", E + "current-staff-v3/add-xor"),
    "combined": ("generic", E + "current-staff-v3/combined"),
    "unchanged": ("generic", E + "current-staff-v3/unchanged-control"),
}
# The canonical file each before.bpmn copies (checked by `check`).
CANONICAL = {
    "skip": "docs/bpm-haqi/roles/staff/inventory/level-2/role-staff-l2-inv-adjustment.bpmn",
    "redo": "docs/bpm-haqi/roles/staff/p2p/level-3/role-staff-l3-pr-submit.bpmn",
    "switch": "docs/bpm-haqi/roles/supervisor/p2p/level-3/role-supervisor-l3-pr-review.bpmn",
    "nfc": "docs/bpm-haqi/roles/staff/p2p/level-3/role-staff-l3-pr-submit.bpmn",
    "redo-holdout": "docs/bpm-haqi/roles/staff/p2p/level-3/role-staff-l3-gr-create.bpmn",
    "switch-holdout": "docs/bpm-haqi/roles/staff/p2p/level-3/role-staff-l3-ap-payment.bpmn",
    "add-task": "docs/bpm-haqi/roles/staff/inventory/level-3/role-staff-l3-adj-submit.bpmn",
    "add-xor": "docs/bpm-haqi/roles/staff/inventory/level-3/role-staff-l3-adj-submit.bpmn",
    "combined": "docs/bpm-haqi/roles/staff/inventory/level-3/role-staff-l3-adj-submit.bpmn",
    "unchanged": "docs/bpm-haqi/roles/staff/inventory/level-3/role-staff-l3-adj-submit.bpmn",
}
FIELDS = ["run", "case", "mode", "seed", "analysis_id", "session_id", "plan_id", "status", "active_ms", "started_at", "note"]
TERMINAL = {"COMPLETE", "NEEDS_REVIEW", "FAILED", "PAUSED"}


# ---------------------------------------------------------------- HTTP

def request(base, method, path, body=None, headers=None, timeout=900):
    req = urllib.request.Request(base + path, data=body, method=method, headers=headers or {})
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            return resp.status, json.loads(resp.read() or b"null")
    except urllib.error.HTTPError as err:
        text = err.read().decode("utf-8", "replace")
        raise SystemExit(f"{method} {path} -> {err.code}: {text[:400]}")


def multipart(fields, files):
    boundary = uuid.uuid4().hex
    parts = []
    for name, value in fields.items():
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{name}"\r\n\r\n{value}\r\n'.encode())
    for name, path in files.items():
        ctype = mimetypes.guess_type(path.name)[0] or "application/xml"
        head = f'--{boundary}\r\nContent-Disposition: form-data; name="{name}"; filename="{path.name}"\r\nContent-Type: {ctype}\r\n\r\n'
        parts.append(head.encode() + path.read_bytes() + b"\r\n")
    parts.append(f"--{boundary}--\r\n".encode())
    return b"".join(parts), {"Content-Type": f"multipart/form-data; boundary={boundary}"}


def read_runs():
    if not RUNS.exists():
        return []
    with RUNS.open(encoding="utf-8", newline="") as fh:
        return list(csv.DictReader(fh))


def append_run(row):
    OUT.mkdir(parents=True, exist_ok=True)
    new = not RUNS.exists()
    with RUNS.open("a", encoding="utf-8", newline="") as fh:
        writer = csv.DictWriter(fh, fieldnames=FIELDS)
        if new:
            writer.writeheader()
        writer.writerow(row)


def infrastructure_stop(status, message):
    """True when the model endpoint, not the method, ended the run.

    The backend reports a missing model as FAILED "Local model unavailable"
    and a dropped connection mid-run (modelTransportError) as PAUSED "A model
    request was interrupted". Invalid model output, context or output limits,
    timeouts and cancellations carry their own messages and stay recorded."""
    text = (message or "").lower()
    if status == "FAILED" and "model unavailable" in text:
        return True
    return status == "PAUSED" and text.startswith("a model request was interrupted")


def cmd_run(args):
    base = args.base.rstrip("/")
    request(base, "GET", "/api/v1/health", timeout=10)
    cases = [c.strip() for c in args.cases.split(",") if c.strip()]
    for case in cases:
        if case not in CASES:
            raise SystemExit(f"unknown case {case}; known: {', '.join(CASES)}")
    for case in cases:
        for rep in range(args.repeat):
            existing = read_runs()
            run_no = len(existing) + 1
            folder = ROOT / CASES[case][1]
            started = time.strftime("%Y-%m-%dT%H:%M:%S")
            print(f"[{run_no}] {case} mode={args.mode} seed={args.seed} rep={rep + 1}: analysis ...", flush=True)
            body, headers = multipart(
                {"repo_path": CASE_STUDY, "method": "hybrid", "top_k": "10"},
                {"old_bpmn": folder / "before.bpmn", "new_bpmn": folder / "after.bpmn"},
            )
            _, analysis = request(base, "POST", "/api/v1/analyses", body, headers)
            analysis_id = analysis.get("analysis_id") or analysis.get("id")
            if isinstance(analysis.get("changes"), list) and not analysis["changes"]:
                # The diff found no BPMN change, so the backend refuses to start a
                # session (agentjobs.Start). That is the system's answer: no plan.
                row = {"run": run_no, "case": case, "mode": args.mode, "seed": args.seed,
                       "analysis_id": analysis_id, "session_id": "", "plan_id": "", "status": "NO_CHANGE",
                       "active_ms": "", "started_at": started,
                       "note": "Diff reported no BPMN change; planning was not started."}
                append_run(row)
                print(f"    -> NO_CHANGE (diff found no BPMN change; no session)", flush=True)
                continue
            payload =json.dumps({"repository_path": CASE_STUDY, "change_index": -1, "mode": "ultra-light", "strategy": "fast"}).encode()
            _, view = request(base, "POST", f"/api/v1/analyses/{analysis_id}/agent-sessions", payload, {"Content-Type": "application/json"})
            session_id = view["session_id"]
            print(f"    analysis {analysis_id[:8]} session {session_id[:8]} running ...", flush=True)
            while view.get("status") not in TERMINAL:
                time.sleep(args.poll)
                _, view = request(base, "GET", f"/api/v1/agent-sessions/{session_id}", timeout=60)
            plan = view.get("plan") or {}
            message = view.get("message") or ""
            if infrastructure_stop(view.get("status"), message):
                # Infrastructure, not the method: do not record; the run is repeated on resume.
                raise SystemExit(f"model became unreachable during run {run_no} ({case}); open the tunnel and resume")
            row = {
                "run": run_no, "case": case, "mode": args.mode, "seed": args.seed,
                "analysis_id": analysis_id, "session_id": session_id, "plan_id": plan.get("plan_id", ""),
                "status": view.get("status"), "active_ms": view.get("active_ms") or "", "started_at": started,
                "note": (view.get("message") or "")[:200],
            }
            append_run(row)
            print(f"    -> {row['status']} plan {row['plan_id'][:8]} {int(row['active_ms'] or 0) / 60000:.1f} min", flush=True)


# ---------------------------------------------------------------- campaign

PATTERN = ["skip", "redo", "switch", "nfc"]
OTHERS = ["redo-holdout", "switch-holdout", "add-task", "add-xor", "combined", "unchanged"]


def planned_blocks():
    """The run list of docs/EVALUATION-FREEZE.md as (mode, seed, cases).

    The pattern cases come first, on and off seed by seed, so a partial
    campaign already holds paired data for the ablation test."""
    blocks = []
    # Reduced on 2026-12-08 by Haqi (time, unstable tunnel) before the seed 43
    # scores were computed: three seeds for the pattern cases, one for the rest.
    for seed in range(42, 45):
        blocks.append(("on", seed, list(PATTERN)))
        blocks.append(("off", seed, list(PATTERN)))
    blocks.append(("on", 42, list(OTHERS)))
    return blocks


def model_ready(agent_url, model):
    try:
        with urllib.request.urlopen(agent_url.rstrip("/") + "/api/tags", timeout=10) as resp:
            names = {m.get("name") for m in json.loads(resp.read()).get("models", [])}
    except (urllib.error.URLError, OSError, ValueError):
        return False
    return model in names


def model_unload(agent_url, model):
    """Free the model's GPU memory through the Ollama API (keep_alive 0).

    Stopping the backend with terminate() skips its own shutdown unload on
    Windows, so the campaign frees the model itself. No process is stopped,
    and a model that is not loaded is not loaded by this request."""
    body = json.dumps({"model": model, "keep_alive": 0, "stream": False}).encode("utf-8")
    req = urllib.request.Request(agent_url.rstrip("/") + "/api/generate", data=body,
                                 headers={"Content-Type": "application/json"}, method="POST")
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            resp.read()
        print(f"model memory: {model} unloaded", flush=True)
    except (urllib.error.URLError, OSError, ValueError) as exc:
        print(f"model memory: unload of {model} failed ({exc}); it frees itself after the keep-alive", flush=True)


def cmd_campaign(args):
    binary = ROOT / "bin" / "mapper-server.exe"
    if not binary.exists():
        raise SystemExit("bin/mapper-server.exe is missing; build it from the freeze tag")
    info = subprocess.run(["go", "version", "-m", str(binary)], capture_output=True, text=True).stdout
    if f"vcs.revision={FREEZE_COMMIT}" not in info or "vcs.modified=false" not in info:
        raise SystemExit("bin/mapper-server.exe is not a clean build of the freeze commit")
    # A copy under another name, so stopping it never touches a running mapper-server.exe.
    server = Path(tempfile.gettempdir()) / "eval-v5-server.exe"
    shutil.copy2(binary, server)
    logs = ROOT / ".data" / "eval-v5-logs"
    logs.mkdir(parents=True, exist_ok=True)
    base = f"http://127.0.0.1:{args.port}"
    for mode, seed, cases in planned_blocks():
        done = [r for r in read_runs() if r["mode"] == mode and str(r["seed"]) == str(seed)]
        todo = [c for c in cases if c not in {r["case"] for r in done}]
        if not todo:
            continue
        if args.max_runs is not None and args.max_runs <= 0:
            break
        if args.max_runs is not None:
            todo = todo[: args.max_runs]
            args.max_runs -= len(todo)
        if not model_ready(args.agent_url, args.agent_model):
            raise SystemExit(f"model {args.agent_model} is not reachable at {args.agent_url}; open the SSH tunnel and resume")
        flags = ["--addr", f"127.0.0.1:{args.port}", "--agent-url", args.agent_url, "--agent-model", args.agent_model,
                 "--agent-profile", "coding", "--agent-fold-retargets", "--agent-seed", str(seed), "--pattern-rules", mode]
        print(f"== mode={mode} seed={seed}: {', '.join(todo)}", flush=True)
        log = (logs / f"server-{mode}-{seed}.log").open("a", encoding="utf-8")
        proc = subprocess.Popen([str(server)] + flags, cwd=ROOT, stdout=log, stderr=subprocess.STDOUT)
        try:
            for _ in range(120):
                try:
                    request(base, "GET", "/api/v1/health", timeout=5)
                    break
                except (urllib.error.URLError, ConnectionError, OSError, SystemExit):
                    if proc.poll() is not None:
                        raise SystemExit(f"backend exited early; see {log.name}")
                    time.sleep(2)
            cmd_run(argparse.Namespace(base=base, mode=mode, seed=seed, cases=",".join(todo), repeat=1, poll=args.poll))
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=30)
            except subprocess.TimeoutExpired:
                proc.kill()
            log.close()
            model_unload(args.agent_url, args.agent_model)
    left = sum(len(c) for _, _, c in planned_blocks()) - len(read_runs())
    print(f"campaign stop: {len(read_runs())} runs recorded, {max(left, 0)} left in the run list")


# ---------------------------------------------------------------- scoring

def load_plan(plan_id):
    path = PLANS / plan_id / "change-plan.json"
    return json.loads(path.read_text(encoding="utf-8")) if path.exists() else None


def load_session(session_id):
    path = SESSIONS / f"{session_id}.json"
    if not path.exists():
        return None
    data = json.loads(path.read_text(encoding="utf-8"))
    return data.get("session", data)


def provenance_problems(row, plan, session):
    prov = (plan or {}).get("provenance") or (session or {}).get("provenance") or {}
    problems = []
    if prov.get("mapper_commit") != FREEZE_COMMIT:
        problems.append(f"commit {prov.get('mapper_commit', '?')[:8]} != freeze {FREEZE_COMMIT[:8]}")
    if prov.get("mapper_dirty") != "false":
        problems.append(f"dirty={prov.get('mapper_dirty')}")
    if prov.get("repository_revision") not in (None, "", CASE_STUDY_REVISION):
        problems.append(f"case study at {prov.get('repository_revision', '')[:8]}")
    if prov.get("strategy") not in (None, "", "fast"):
        problems.append(f"strategy {prov.get('strategy')}")
    if str(prov.get("seed")) != str(row["seed"]):
        problems.append(f"seed {prov.get('seed')} != {row['seed']}")
    rules = prov.get("pattern_rules") or "on"
    if rules != row["mode"]:
        problems.append(f"pattern_rules {rules} != {row['mode']}")
    return problems, prov


def eval_plan_binary():
    out = Path(tempfile.gettempdir()) / "bpmn-eval-plan-v5.exe"
    subprocess.run(["go", "build", "-o", str(out), "./cmd/eval-plan"], cwd=ROOT, check=True)
    return out


EDIT_ACTIONS = {"ADD", "MODIFY", "REMOVE"}


def existing_in_case_study(file):
    rel = file.strip().lstrip("./").replace("\\", "/")
    return bool(rel) and (Path(CASE_STUDY) / rel).is_file()


def file_scores(binary, plan_id, case):
    """File selection as METHODOLOGY.md defines it.

    Precision and recall count edits of existing files only; a file the plan
    creates (for example a new forward migration) is listed under new_files
    and judged by the Prerequisites rubric item. The unchanged control has no
    reference case: it is scored by whether the plan proposes any edit."""
    reference = ROOT / CASES[case][1] / "reference.json"
    truth = json.loads(reference.read_text(encoding="utf-8"))
    plan = json.loads((PLANS / plan_id / "change-plan.json").read_text(encoding="utf-8"))
    entries = plan.get("plans") or []
    new_files = sorted({e.get("file", "") for e in entries
                        if e.get("file") and e.get("action") in EDIT_ACTIONS and not existing_in_case_study(e["file"])})
    existing = [e for e in entries if not e.get("file") or existing_in_case_study(e["file"])]
    if not truth.get("cases"):
        edits = sorted({e["file"] for e in existing if e.get("file") and e.get("action") in EDIT_ACTIONS})
        return {"control": True, "false_edit": bool(edits or new_files), "false_positive_files": edits + new_files,
                "precision": None, "recall": None, "f1": None, "mandatory_found": not (edits or new_files),
                "true_positives": 0, "false_positives": len(edits) + len(new_files), "false_negatives": 0, "new_files": new_files}
    with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False, encoding="utf-8") as fh:
        json.dump({"plans": existing}, fh)
        filtered = fh.name
    try:
        result = subprocess.run([str(binary), "-plan", filtered, "-truth", str(reference), "-json"], cwd=ROOT, capture_output=True, text=True)
    finally:
        os.unlink(filtered)
    if result.returncode != 0:
        return None
    whole = json.loads(result.stdout).get("whole_plan") or {}
    out = {k: whole.get(k) for k in ("precision", "recall", "f1", "mandatory_found", "true_positives", "false_positives", "false_negatives")}
    out["new_files"] = new_files
    return out


def method_failure_scores(case):
    """A run that ended without a plan for a reason other than infrastructure
    failed as a method: it scores recall and F1 0 (rubric 0, critical) so a
    mode that fails more often cannot look better by dropping out of the
    test. The control has nothing to find and is reported as "no plan"."""
    truth = json.loads((ROOT / CASES[case][1] / "reference.json").read_text(encoding="utf-8"))
    if not truth.get("cases"):
        return {"control": True, "no_plan": True, "false_edit": False, "false_positive_files": [],
                "precision": None, "recall": None, "f1": None, "mandatory_found": False,
                "true_positives": 0, "false_positives": 0, "false_negatives": 0, "new_files": []}
    return {"no_plan": True, "precision": None, "recall": 0.0, "f1": 0.0, "mandatory_found": False,
            "true_positives": 0, "false_positives": 0, "false_negatives": None, "new_files": []}


def read_rubric():
    if not RUBRIC.exists() or not KEY.exists():
        return {}
    key = json.loads(KEY.read_text(encoding="utf-8"))
    out = {}
    with RUBRIC.open(encoding="utf-8", newline="") as fh:
        for row in csv.DictReader(fh):
            if row.get("score", "").strip() == "":
                continue
            run = key.get(row["code"])
            if run is not None:
                out[str(run)] = {"rubric": float(row["score"]), "critical": row.get("critical", "").strip().lower() in ("1", "yes", "true", "ya")}
    return out


def mann_whitney(a, b):
    """Two-sided Mann-Whitney U with an exact permutation p value (mid-ranks for ties)."""
    if not a or not b:
        return None, None
    values = sorted(a + b)
    def rank(v):
        lo = values.index(v)
        hi = len(values) - 1 - values[::-1].index(v)
        return (lo + hi) / 2 + 1
    ranks = [rank(v) for v in a + b]
    n1 = len(a)
    u1 = sum(ranks[:n1]) - n1 * (n1 + 1) / 2
    mean_u = n1 * len(b) / 2
    observed = abs(u1 - mean_u)
    total = 0
    extreme = 0
    for combo in itertools.combinations(range(len(ranks)), n1):
        u = sum(ranks[i] for i in combo) - n1 * (n1 + 1) / 2
        total += 1
        if abs(u - mean_u) >= observed - 1e-9:
            extreme += 1
        if total > 200000:
            # Too many permutations: normal approximation.
            sd = math.sqrt(n1 * len(b) * (len(ranks) + 1) / 12)
            z = observed / sd if sd else 0
            return u1, math.erfc(z / math.sqrt(2))
    return u1, extreme / total


def summary(values):
    values = [v for v in values if v is not None]
    if not values:
        return "-"
    if len(values) == 1:
        return f"{values[0]:.3f} (n=1)"
    return f"{statistics.mean(values):.3f} ± {statistics.stdev(values):.3f} (n={len(values)})"


def cmd_score(args):
    runs = read_runs()
    if not runs:
        raise SystemExit("no runs recorded yet")
    binary = eval_plan_binary()
    rubric = read_rubric()
    scored = []
    for row in runs:
        plan = load_plan(row["plan_id"]) if row["plan_id"] else None
        session = load_session(row["session_id"])
        problems, prov = provenance_problems(row, plan, session)
        if row["status"] == "NO_CHANGE":
            # No session exists to carry provenance; the campaign checked the
            # binary before the run. Control: correct answer; otherwise a miss.
            problems, prov = [], {}
        item = dict(row)
        item["problems"] = problems
        item["detectors"] = prov.get("active_detectors") or []
        item["files"] = file_scores(binary, row["plan_id"], row["case"]) if plan else None
        item.update(rubric.get(str(row["run"]), {}))
        if row["status"] == "NO_CHANGE":
            item["files"] = method_failure_scores(row["case"])
            if item["files"].get("control"):
                item["files"].update({"no_plan": False, "no_change": True, "mandatory_found": True})
            else:
                item.setdefault("rubric", 0.0)
                item.setdefault("critical", True)
        elif not plan and not row["plan_id"] and session is not None and not problems:
            item["files"] = method_failure_scores(row["case"])
            item.setdefault("rubric", 0.0)
            item.setdefault("critical", True)
        scored.append(item)
    valid = [s for s in scored if not s["problems"] and s["files"]]
    failures = [s for s in valid if s["files"].get("no_plan")]
    lines = [TITLE, "",
             f"Runs recorded: {len(scored)}. Valid (provenance matches the freeze): {len(valid)}, "
             f"of which {len(failures)} ended without a plan and score as method failures (F1 0, rubric 0).", ""]
    bad = [s for s in scored if s["problems"] or not s["files"]]
    if bad:
        lines += ["## Excluded runs", "", "| Run | Case | Mode | Seed | Status | Reason |", "|---:|---|---|---:|---|---|"]
        for s in bad:
            reason = "; ".join(s["problems"]) or ("eval-plan could not score the plan" if s["plan_id"] else "no plan and no session checkpoint")
            lines.append(f"| {s['run']} | {s['case']} | {s['mode']} | {s['seed']} | {s['status']} | {reason} |")
        lines.append("")
    def num(v):
        return "-" if v is None else f"{v:.2f}"

    lines += ["## Per run", "",
              "File P/R/F1 count edits of existing files (METHODOLOGY.md); files the plan creates are listed as new files and judged by the Prerequisites rubric item.", "",
              "| Run | Case | Mode | Seed | Status | File P | File R | File F1 | New files | Rubric | Critical | Minutes | Detectors |",
              "|---:|---|---|---:|---|---:|---:|---:|---|---:|---|---:|---|"]
    for s in valid:
        f = s["files"]
        minutes = int(s["active_ms"]) / 60000 if s["active_ms"] else 0
        lines.append(f"| {s['run']} | {s['case']} | {s['mode']} | {s['seed']} | {s['status']} | {num(f['precision'])} | {num(f['recall'])} | {num(f['f1'])} | "
                     f"{', '.join(f.get('new_files') or []) or '-'} | "
                     f"{s.get('rubric', '-')} | {'yes' if s.get('critical') else ('no' if 'rubric' in s else '-')} | {minutes:.1f} | {', '.join(s['detectors']) or '-'} |")
    controls = [s for s in valid if s["files"].get("control")]
    if controls:
        lines += ["", "## No-change control", "", "| Run | Seed | False edit | Files |", "|---:|---:|---|---|"]
        for s in controls:
            f = s["files"]
            verdict = "no (diff found no change)" if f.get("no_change") else ("no plan" if f.get("no_plan") else ("yes" if f["false_edit"] else "no"))
            lines.append(f"| {s['run']} | {s['seed']} | {verdict} | {', '.join(f['false_positive_files']) or '-'} |")
    lines += ["", "## Per case and mode", "", "| Case | Mode | File F1 | File recall | Rubric | Minutes |", "|---|---|---|---|---|---|"]
    groups = {}
    for s in valid:
        groups.setdefault((s["case"], s["mode"]), []).append(s)
    for (case, mode), items in sorted(groups.items()):
        lines.append(f"| {case} | {mode} | {summary([i['files']['f1'] for i in items])} | {summary([i['files']['recall'] for i in items])} | "
                     f"{summary([i.get('rubric') for i in items])} | {summary([int(i['active_ms']) / 60000 for i in items if i['active_ms']])} |")
    lines += ["", "## Pattern rules on vs off (Mann-Whitney U, exact two-sided)", "", "| Scope | Metric | On | Off | U | p |", "|---|---|---|---|---:|---:|"]
    tests = {}
    pattern_cases = [c for c, (g, _) in CASES.items() if g == "pattern"]
    for scope in pattern_cases + ["all pattern cases"]:
        members = pattern_cases if scope == "all pattern cases" else [scope]
        for metric in ("f1", "rubric"):
            def values(mode):
                out = []
                for s in valid:
                    if s["case"] in members and s["mode"] == mode:
                        v = s["files"]["f1"] if metric == "f1" else s.get("rubric")
                        if v is not None:
                            out.append(v)
                return out
            on, off = values("on"), values("off")
            if not on or not off:
                continue
            u, p = mann_whitney(on, off)
            tests[f"{scope}/{metric}"] = {"on": on, "off": off, "u": u, "p": p}
            lines.append(f"| {scope} | {'file F1' if metric == 'f1' else 'rubric'} | {summary(on)} | {summary(off)} | {u:.1f} | {p:.4f} |")
    lines.append("")
    (OUT / "results.md").write_text("\n".join(lines), encoding="utf-8")
    (OUT / "results.json").write_text(json.dumps({"runs": scored, "tests": tests}, indent=1, ensure_ascii=False), encoding="utf-8")
    print("\n".join(lines))


def cmd_blind(args):
    runs = [r for r in read_runs() if r["plan_id"]]
    key = json.loads(KEY.read_text(encoding="utf-8")) if KEY.exists() else {}
    known = {str(v) for v in key.values()}
    BLIND.mkdir(parents=True, exist_ok=True)
    added = 0
    for row in runs:
        if str(row["run"]) in known:
            continue
        md = PLANS / row["plan_id"] / "change-plan.md"
        if not md.exists():
            continue
        code = secrets.token_hex(3)
        while code in key:
            code = secrets.token_hex(3)
        text = md.read_text(encoding="utf-8")
        # Drop provenance lines that name the mode or the detectors.
        kept = [ln for ln in text.splitlines() if not any(w in ln.lower() for w in ("pattern_rules", "pattern rules", "active_detectors", "detectors:", "provenance", "seed"))]
        (BLIND / f"{code}.md").write_text(f"<!-- case: {row['case']} -->\n" + "\n".join(kept) + "\n", encoding="utf-8")
        key[code] = int(row["run"])
        added += 1
    KEY.parent.mkdir(parents=True, exist_ok=True)
    KEY.write_text(json.dumps(key, indent=1), encoding="utf-8")
    case_of = {str(r["run"]): r["case"] for r in read_runs()}
    existing = {}
    if RUBRIC.exists():
        with RUBRIC.open(encoding="utf-8", newline="") as fh:
            existing = {r["code"]: r for r in csv.DictReader(fh)}
    codes = sorted(key, key=lambda c: (case_of.get(str(key[c]), ""), c))
    with RUBRIC.open("w", encoding="utf-8", newline="") as fh:
        writer = csv.DictWriter(fh, fieldnames=["code", "case", "score", "critical", "notes"])
        writer.writeheader()
        for code in codes:
            old = existing.get(code, {})
            writer.writerow({"code": code, "case": case_of.get(str(key[code]), ""), "score": old.get("score", ""), "critical": old.get("critical", ""), "notes": old.get("notes", "")})
    print(f"{added} plans added to {BLIND.relative_to(ROOT)}; rubric template {RUBRIC.relative_to(ROOT)} lists {len(codes)} codes (key kept in {KEY.relative_to(ROOT)}).")


def input_problems():
    """Every before.bpmn must be the canonical case-study file, byte for byte,
    and every reference file must exist in the case study."""
    problems = []
    for case, (_, folder) in CASES.items():
        before = (ROOT / folder / "before.bpmn").read_bytes()
        canonical = Path(CASE_STUDY) / CANONICAL[case]
        if not canonical.is_file() or canonical.read_bytes() != before:
            problems.append(f"{case}: before.bpmn is not a byte copy of {CANONICAL[case]}")
        truth = json.loads((ROOT / folder / "reference.json").read_text(encoding="utf-8"))
        for item in truth.get("cases") or []:
            for expected in item.get("expected") or []:
                if not existing_in_case_study(expected["file"]):
                    problems.append(f"{case}: reference file {expected['file']} is missing from the case study")
    return problems


def cmd_check(args):
    problems = input_problems()
    for p in problems:
        print("FAIL", p)
    if problems:
        raise SystemExit(1)
    print(f"{len(CASES)} cases: every before.bpmn is the canonical file and every reference file exists")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="cmd", required=True)
    run = sub.add_parser("run")
    run.add_argument("--mode", choices=["on", "off"], required=True, help="must match the backend's --pattern-rules")
    run.add_argument("--seed", type=int, required=True, help="must match the backend's --agent-seed")
    run.add_argument("--cases", required=True, help="comma-separated: " + ",".join(CASES))
    run.add_argument("--repeat", type=int, default=1)
    run.add_argument("--base", default="http://127.0.0.1:8080")
    run.add_argument("--poll", type=float, default=15)
    camp = sub.add_parser("campaign", help="run the whole run list, one backend copy per mode and seed; resumes")
    camp.add_argument("--port", type=int, default=18080)
    camp.add_argument("--agent-url", default="http://127.0.0.1:11435")
    camp.add_argument("--agent-model", default="qwen3.5:35b-a3b-q4_K_M")
    camp.add_argument("--max-runs", type=int, default=None, help="stop after this many new runs")
    camp.add_argument("--poll", type=float, default=15)
    sub.add_parser("score")
    sub.add_parser("blind")
    sub.add_parser("check", help="verify the inputs: canonical before.bpmn and existing reference files")
    args = parser.parse_args()
    if args.cmd in ("run", "campaign"):
        problems = input_problems()
        if problems:
            raise SystemExit("inputs do not match the case study:\n" + "\n".join(problems))
    {"run": cmd_run, "campaign": cmd_campaign, "score": cmd_score, "blind": cmd_blind, "check": cmd_check}[args.cmd](args)


if __name__ == "__main__":
    main()
