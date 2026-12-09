"""Run, collect, score and blind the freeze-eval-v11 held-out runs (docs/EVALUATION-FREEZE-v11.md).

Each of the eight held-out cases runs once, from the web or through the same
API calls, on bin/mapper-server-v11.exe (a clean build of freeze-eval-v11)
started with --agent-seed 42 --pattern-rules on: Mapping of C:\\Simple-ERP
(Product, BPMN-context-aware hybrid, Top 10) with the case's before.bpmn and
after.bpmn, then Planning with Ultra Light, Fast, all changes.

run      the API path: checks that the binary is a clean build of the freeze
         commit, starts a copy of it on port 18080 with the flags above, runs
         the cases that have no row in runs.csv yet (eval_v5.cmd_run), stops
         the copy and unloads the model. A stop on the model connection is not
         recorded, so running again resumes.
collect  the web path: finds the runs in .data, that is every planning session
         whose provenance names the freeze commit and every analysis of the
         unchanged control stored after the freeze. Each is mapped to its
         case by the uploaded BPMN (content, line endings ignored). The plan of
         a session comes from the running server (GET
         /api/v1/analyses/<id>/agent-sessions) or, when the server is down,
         from the only v11 plan of the analysis. A case run more than once
         counts its first finished session, because a user runs the tool once;
         a session that stopped on the model connection
         (eval_v5.infrastructure_stop) or has not finished does not count.
         Writes experiments/eval-v11/test-v11/runs.csv, replacing the rows of
         run; run numbers follow the case order, so a later collect keeps
         them.
score    eval_v5 scoring (provenance, eval-plan file P/R/F1, control false
         edit) with the files behind each score: results.md, results.json.
blind    blind copies of every plan for the E3 rubric (key in .data).
check    the inputs: before.bpmn byte copies and existing reference files.

    python -B experiments/tools/eval_v11.py check
    python -B experiments/tools/eval_v11.py run [--cases a,b]
    python -B experiments/tools/eval_v11.py collect
    python -B experiments/tools/eval_v11.py score
    python -B experiments/tools/eval_v11.py blind
"""
import argparse
import csv
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import eval_v5 as ev  # noqa: E402
from build_holdout_v11 import CASES as V11_HOLDOUT, ROLES  # noqa: E402

ROOT = ev.ROOT
FREEZE_TAG = "freeze-eval-v11"
PROTOCOL = "focused-ultra-light-v17-fast"
BLOCK = "test-v11"
OUT = ROOT / "experiments" / "eval-v11" / BLOCK
MODE, SEED, TOP_K = "on", 42, 10
E = "experiments/simple-erp/poc-patterns-v11/"
ORDER = list(V11_HOLDOUT)
CASES = {name: ("control" if spec[1] is None else "held-out", E + name) for name, spec in V11_HOLDOUT.items()}
CANONICAL = {name: ROLES + spec[0] for name, spec in V11_HOLDOUT.items()}
FINISHED = {"COMPLETE", "NEEDS_REVIEW", "FAILED"}
DATA = ROOT / ".data"
BINARY = ROOT / "bin" / "mapper-server-v11.exe"
AGENT_URL, AGENT_MODEL = "http://127.0.0.1:11435", "qwen3.5:35b-a3b-q4_K_M"


def configure():
    ev.FREEZE_TAG = FREEZE_TAG
    ev.OUT = OUT
    ev.RUNS = OUT / "runs.csv"
    ev.RUBRIC = OUT / "rubric.csv"
    ev.BLIND = OUT / "blind"
    ev.KEY = DATA / f"eval-v11-{BLOCK}-blind-key.json"
    ev.TITLE = "# Evaluation v11 results, held-out block (seed 42, one run per case)"
    ev.CASES, ev.CANONICAL = dict(CASES), dict(CANONICAL)


# ---------------------------------------------------------------- run

def cmd_run(args):
    """The cases without a row in runs.csv, through the API the web uses, on a
    copy of the freeze binary (the server Haqi may have open is not touched)."""
    info = subprocess.run(["go", "version", "-m", str(BINARY)], capture_output=True, text=True).stdout
    if f"vcs.revision={ev.FREEZE_COMMIT}" not in info or "vcs.modified=false" not in info:
        raise SystemExit(f"{os.path.relpath(BINARY, ROOT)} is not a clean build of {FREEZE_TAG}")
    problems = ev.input_problems()
    if problems:
        raise SystemExit("inputs do not match the case study:\n" + "\n".join(problems))
    cases = [c.strip() for c in args.cases.split(",") if c.strip()] if args.cases else list(ORDER)
    unknown = [c for c in cases if c not in CASES]
    if unknown:
        raise SystemExit("unknown cases: " + ", ".join(unknown) + "; known: " + ", ".join(ORDER))
    done = {r["case"] for r in ev.read_runs()}
    todo = [c for c in cases if c not in done]
    if not todo:
        print(f"every case asked for has a run in {os.path.relpath(ev.RUNS, ROOT)}")
        return
    if not ev.model_ready(AGENT_URL, AGENT_MODEL):
        raise SystemExit(f"model not reachable at {AGENT_URL}; open the SSH tunnel to the lab model")
    server = Path(tempfile.gettempdir()) / f"eval-v11-{BLOCK}-server.exe"
    shutil.copy2(BINARY, server)
    logs = DATA / f"eval-v11-{BLOCK}-logs"
    logs.mkdir(parents=True, exist_ok=True)
    base = f"http://127.0.0.1:{args.port}"
    flags = ["--addr", f"127.0.0.1:{args.port}", "--agent-url", AGENT_URL, "--agent-model", AGENT_MODEL,
             "--agent-profile", "coding", "--agent-fold-retargets", "--agent-seed", str(SEED), "--pattern-rules", MODE]
    with (logs / f"server-{MODE}-{SEED}.log").open("a", encoding="utf-8") as log:
        proc = subprocess.Popen([str(server)] + flags, cwd=ROOT, stdout=log, stderr=subprocess.STDOUT)
        try:
            for _ in range(120):
                try:
                    ev.request(base, "GET", "/api/v1/health", timeout=5)
                    break
                except (urllib.error.URLError, ConnectionError, OSError, SystemExit):
                    if proc.poll() is not None:
                        raise SystemExit(f"the backend copy exited before it answered; see {log.name}")
                    time.sleep(2)
            ev.cmd_run(argparse.Namespace(base=base, mode=MODE, seed=SEED, cases=",".join(todo), repeat=1, poll=args.poll))
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=30)
            except subprocess.TimeoutExpired:
                proc.kill()
            ev.model_unload(AGENT_URL, AGENT_MODEL)
    print(f"{len(ev.read_runs())} runs recorded in {os.path.relpath(ev.RUNS, ROOT)}")


# ---------------------------------------------------------------- collect

def text_of(data):
    if isinstance(data, bytes):
        data = data.decode("utf-8", "replace")
    return (data or "").lstrip("\ufeff").replace("\r\n", "\n")


def case_inputs():
    """The (before, after) text of every case, to recognise an upload."""
    out = {}
    for case, (_, folder) in CASES.items():
        pair = (text_of((ROOT / folder / "before.bpmn").read_bytes()), text_of((ROOT / folder / "after.bpmn").read_bytes()))
        out[pair] = case
    return out


def analysis_facts(aid, inputs):
    """Case, retrieval method, largest number of impacts of one change and
    number of changes of a stored analysis (None when it is not stored)."""
    folder = DATA / "analyses" / aid
    try:
        bpmn = json.loads((folder / "bpmn-inputs.json").read_text(encoding="utf-8"))
        report = json.loads((folder / "impact-report.json").read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    changes = report.get("changes") or []
    return {
        "case": inputs.get((text_of(bpmn.get("before_xml")), text_of(bpmn.get("after_xml")))),
        "method": report.get("method", ""),
        "max_impacts": max((len(c.get("impacts") or []) for c in changes), default=0),
        "changes": len(changes),
        "stored_at": (folder / "impact-report.json").stat().st_mtime,
    }


def freeze_time():
    out = subprocess.run(["git", "log", "-1", "--format=%ct", ev.FREEZE_COMMIT], cwd=ROOT, capture_output=True, text=True, check=True)
    return int(out.stdout.strip())


def v11_sessions(since):
    """Parent sessions written after the freeze whose provenance names it."""
    out = []
    for path in (DATA / "agent-sessions").glob("*.json"):
        if "-" in path.stem or path.stat().st_mtime < since:
            continue  # child checkpoints carry a suffix after the parent id
        try:
            data = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        s = data.get("session", data)
        if (s.get("provenance") or {}).get("mapper_commit") != ev.FREEZE_COMMIT:
            continue
        out.append({"session_id": path.stem, "analysis_id": (s.get("bundle") or {}).get("analysis_id", ""),
                    "status": s.get("status", ""), "message": s.get("progress_message") or "",
                    "active_ms": s.get("active_ms") or "", "saved_at": path.stat().st_mtime})
    return sorted(out, key=lambda s: s["saved_at"])


def server_sessions(base, aid):
    """The server's sessions of one analysis with their plan ids, or None."""
    try:
        with urllib.request.urlopen(f"{base}/api/v1/analyses/{aid}/agent-sessions", timeout=20) as resp:
            return json.loads(resp.read() or b"{}").get("sessions") or []
    except (urllib.error.URLError, OSError, ValueError):
        return None


def stored_plans(since):
    """analysis id -> plan ids of the freeze binary stored after the freeze."""
    out = {}
    for path in ev.PLANS.glob("*/change-plan.json"):
        if path.stat().st_mtime < since:
            continue
        try:
            plan = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        if (plan.get("provenance") or {}).get("mapper_commit") == ev.FREEZE_COMMIT:
            out.setdefault(plan.get("analysis_id", ""), []).append(path.parent.name)
    return out


def stamp(t):
    return time.strftime("%Y-%m-%dT%H:%M:%S", time.localtime(t)) if t else ""


def cmd_collect(args):
    inputs = case_inputs()
    since = freeze_time()
    sessions = v11_sessions(since)
    facts = {}
    for s in sessions:
        if s["analysis_id"] and s["analysis_id"] not in facts:
            facts[s["analysis_id"]] = analysis_facts(s["analysis_id"], inputs)
    base = args.base.rstrip("/")
    plan_of, live_status = {}, {}
    online = True
    for aid in sorted(facts):
        listing = server_sessions(base, aid)
        if listing is None:
            online = False
            break
        for item in listing:
            plan_of[item.get("session_id", "")] = item.get("plan_id", "")
            live_status[item.get("session_id", "")] = item.get("status", "")
    if not online:
        plan_of, live_status = {}, {}
        plans = stored_plans(since)
        for aid in facts:
            done = [s for s in sessions if s["analysis_id"] == aid and s["status"] in ("COMPLETE", "NEEDS_REVIEW")]
            found = plans.get(aid, [])
            if len(done) > 1 or len(found) > 1:
                raise SystemExit(f"analysis {aid} has {len(done)} finished sessions and {len(found)} plans of the v11 binary; "
                                 "start bin/mapper-server-v11.exe so collect can ask it which plan belongs to which session")
            if done and found:
                plan_of[done[0]["session_id"]] = found[0]
        print("server not reachable: plans linked through their analysis (one session and one plan each)")
    for s in sessions:
        if live_status.get(s["session_id"]):
            s["status"] = live_status[s["session_id"]]
        f = facts.get(s["analysis_id"]) or {}
        s["case"] = f.get("case")

    rows, notes = [], []
    for run, case in enumerate(ORDER, 1):
        mine = [s for s in sessions if s["case"] == case]
        counted = next((s for s in mine if s["status"] in FINISHED and not ev.infrastructure_stop(s["status"], s["message"])), None)
        for s in mine:
            if s is not counted:
                why = "not counted: an earlier finished session counts" if counted and s["saved_at"] >= counted["saved_at"] else \
                      "not counted: not finished or stopped on the model connection"
                notes.append(f"{case}: session {s['session_id'][:8]} {s['status']} ({why})")
        if counted:
            f = facts.get(counted["analysis_id"]) or {}
            note = f"web run; analysis {f.get('method', '?')}, largest change {f.get('max_impacts', '?')} impacts"
            rows.append({"run": run, "case": case, "mode": MODE, "seed": SEED, "analysis_id": counted["analysis_id"],
                         "session_id": counted["session_id"], "plan_id": plan_of.get(counted["session_id"], ""),
                         "status": counted["status"], "active_ms": counted["active_ms"],
                         "started_at": stamp(f.get("stored_at")), "note": note})
            if f.get("method") != "hybrid" or f.get("max_impacts", 0) > TOP_K:
                notes.append(f"{case}: analysis method {f.get('method')} with up to {f.get('max_impacts')} impacts per change; the protocol asks for hybrid, top {TOP_K}")
            continue
        if CASES[case][0] != "control":
            continue
        # The control: an analysis after the freeze whose diff found no change.
        found = []
        for folder in (DATA / "analyses").iterdir():
            report = folder / "impact-report.json"
            if not report.exists() or report.stat().st_mtime < since:
                continue
            f = analysis_facts(folder.name, inputs)
            if f and f["case"] == case:
                found.append((f["stored_at"], folder.name, f))
        found.sort()
        if found:
            stored_at, aid, f = found[0]
            if f["changes"] == 0:
                rows.append({"run": run, "case": case, "mode": MODE, "seed": SEED, "analysis_id": aid, "session_id": "",
                             "plan_id": "", "status": "NO_CHANGE", "active_ms": "", "started_at": stamp(stored_at),
                             "note": "Diff reported no BPMN change; planning was not started."})
            else:
                notes.append(f"{case}: the diff of analysis {aid[:8]} found {f['changes']} changes and no v11 session ran on it")
    for s in sessions:
        if s["case"] is None:
            notes.append(f"session {s['session_id'][:8]} of analysis {s['analysis_id'][:8]} matches no v11 case (inputs differ from the case files)")

    ev.OUT.mkdir(parents=True, exist_ok=True)
    with ev.RUNS.open("w", encoding="utf-8", newline="") as fh:
        writer = csv.DictWriter(fh, fieldnames=ev.FIELDS)
        writer.writeheader()
        writer.writerows(rows)
    print(f"{len(sessions)} sessions of {FREEZE_TAG} found; {len(rows)} of {len(ORDER)} cases have a counted run")
    for r in rows:
        print(f"  [{r['run']}] {r['case']}: {r['status']} plan {r['plan_id'][:8] or '-'} "
              f"{int(r['active_ms'] or 0) / 60000:.1f} min")
    missing = [c for c in ORDER if c not in {r["case"] for r in rows}]
    if missing:
        print("  not run yet: " + ", ".join(missing))
    for n in notes:
        print("  note: " + n)
    print(f"written {os.path.relpath(ev.RUNS, ROOT)}")


# ---------------------------------------------------------------- score

_base_provenance = ev.provenance_problems


def provenance_problems(row, plan, session):
    """eval_v5's checks plus the Ultra Light mode and the v17 protocol."""
    problems, prov = _base_provenance(row, plan, session)
    if prov.get("review_mode") not in (None, "", "ultra-light"):
        problems.append(f"review mode {prov.get('review_mode')}")
    if prov.get("planning_protocol") not in (None, "", PROTOCOL):
        problems.append(f"protocol {prov.get('planning_protocol')}")
    return problems, prov


def file_lists(binary, plan_id, case):
    """The whole-plan TP, FP and FN files eval-plan counts (existing files only,
    as eval_v5.file_scores filters them)."""
    reference = ROOT / CASES[case][1] / "reference.json"
    plan = ev.load_plan(plan_id) or {}
    existing = [e for e in plan.get("plans") or [] if not e.get("file") or ev.existing_in_case_study(e["file"])]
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
    return {k: whole.get(k) or [] for k in ("true_positive_files", "false_positive_files", "false_negative_files")}


def cmd_score(args):
    ev.provenance_problems = provenance_problems
    ev.cmd_score(args)
    results = json.loads((ev.OUT / "results.json").read_text(encoding="utf-8"))
    binary = ev.eval_plan_binary()
    lines = ["", "## Files per run", "", "| Run | Case | True positive | False positive | False negative |", "|---:|---|---|---|---|"]
    pooled = [0, 0, 0]
    for run in results["runs"]:
        if run.get("problems") or not run.get("files") or not run.get("plan_id") or run["files"].get("control"):
            continue
        detail = file_lists(binary, run["plan_id"], run["case"])
        if detail is None:
            continue
        run["file_lists"] = detail
        tp, fp, fn = (detail[k] for k in ("true_positive_files", "false_positive_files", "false_negative_files"))
        pooled = [pooled[0] + len(tp), pooled[1] + len(fp), pooled[2] + len(fn)]
        lines.append(f"| {run['run']} | {run['case']} | {', '.join(tp) or '-'} | {', '.join(fp) or '-'} | {', '.join(fn) or '-'} |")
    scored = [r for r in results["runs"] if not r.get("problems") and r.get("files") and not r["files"].get("control")]
    f1s = [r["files"]["f1"] for r in scored if r["files"].get("f1") is not None]
    ps = [r["files"]["precision"] for r in scored if r["files"].get("precision") is not None]
    rs = [r["files"]["recall"] for r in scored if r["files"].get("recall") is not None]

    def mean(v):
        return f"{sum(v) / len(v):.3f}" if v else "-"
    tp, fp, fn = pooled
    lines += ["", f"Held-out cases scored: {len(scored)} of {len(ORDER) - 1}. Mean file precision {mean(ps)}, recall {mean(rs)}, "
                  f"F1 {mean(f1s)} (a case without a plan scores F1 0 and is left out of mean precision). "
                  f"Pooled: {tp} true positives, {fp} false positives, {fn} false negatives "
                  f"(precision {tp}/{tp + fp}, recall {tp}/{tp + fn}).", ""]
    with (ev.OUT / "results.md").open("a", encoding="utf-8") as fh:
        fh.write("\n".join(lines))
    (ev.OUT / "results.json").write_text(json.dumps(results, indent=1, ensure_ascii=False), encoding="utf-8")
    print("\n".join(lines))


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="cmd", required=True)
    run = sub.add_parser("run")
    run.add_argument("--cases", default="", help="comma-separated; default: every case, in order")
    run.add_argument("--port", type=int, default=18080)
    run.add_argument("--poll", type=float, default=15)
    col = sub.add_parser("collect")
    col.add_argument("--base", default="http://127.0.0.1:8080", help="the running v11 server, to link sessions to plans")
    sub.add_parser("score")
    sub.add_parser("blind")
    sub.add_parser("check")
    args = parser.parse_args()
    configure()
    if args.cmd in ("run", "collect", "score", "blind"):
        ev.FREEZE_COMMIT = ev._tag_commit(FREEZE_TAG)
    {"run": cmd_run, "collect": cmd_collect, "score": cmd_score, "blind": ev.cmd_blind,
     "check": ev.cmd_check}[args.cmd](args)


if __name__ == "__main__":
    main()
