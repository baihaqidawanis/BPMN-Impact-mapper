"""Cross-repository held-out block on Simple-Cuti, same frozen build as E3.

Uses eval_v5.py unchanged (same freeze tag, binary check, run, score, blind
and rubric logic) with the case study, cases and output folder swapped:

- case study C:/simple-cuti/Simple-Cuti, which has no commit yet: every run
  first checks that the tree still matches experiments/simple-cuti/snapshot.json;
- cases from experiments/tools/build_simple_cuti_cases.py, written before
  any Mapper run on this repository;
- run list: the three tau cases with pattern rules on and off for seeds
  42-44 (18 runs), then add-task and the unchanged control with rules on for
  seeds 42-44 (6 runs);
- results in experiments/eval-v5-cuti/, server log in .data/eval-v5-cuti-logs/,
  blind key in .data/eval-v5-cuti-blind-key.json.

Run after the E3 campaign, never beside it (one model, one port):

    python -B experiments/tools/eval_v5_cuti.py check
    python -B -u experiments/tools/eval_v5_cuti.py campaign >> .data/eval-v5-cuti-logs-campaign.txt 2>&1
    python -B experiments/tools/eval_v5_cuti.py score
"""
import argparse
import json
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.error
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import eval_v5 as ev  # noqa: E402
import build_simple_cuti_cases as cuti  # noqa: E402

ROOT = ev.ROOT
ev.OUT = ROOT / "experiments" / "eval-v5-cuti"
ev.RUNS = ev.OUT / "runs.csv"
ev.RUBRIC = ev.OUT / "rubric.csv"
ev.BLIND = ev.OUT / "blind"
ev.KEY = ROOT / ".data" / "eval-v5-cuti-blind-key.json"
ev.CASE_STUDY = str(cuti.CUTI).replace("/", "\\")
ev.CASE_STUDY_REVISION = "unspecified"  # no commit: Mapper records "unspecified"; snapshot.json pins the tree

C = "experiments/simple-cuti/"
ev.CASES = {
    "skip": ("pattern", C + "skip-approve-repeat"),
    "redo": ("pattern", C + "redo-overlap"),
    "switch": ("pattern", C + "switch-late-start"),
    "add-task": ("generic", C + "add-task-workdays"),
    "unchanged": ("generic", C + "unchanged-control"),
}
ev.CANONICAL = {key: cuti.CASES[Path(folder).name]["source"] for key, (_, folder) in ev.CASES.items()}

PATTERN = ["skip", "redo", "switch"]
GENERIC = ["add-task", "unchanged"]


def planned_blocks():
    # Cut from 24 to 8 runs on 2026-12-08 by Haqi before any Simple-Cuti run:
    # the block is a descriptive cross-repository check, seed 42 only.
    return [("on", 42, list(PATTERN)), ("off", 42, list(PATTERN)), ("on", 42, list(GENERIC))]


def input_problems():
    problems = ev.input_problems()
    recorded = json.loads((ROOT / C / "snapshot.json").read_text(encoding="utf-8"))
    current = cuti.snapshot()
    if current["tree_sha256"] != recorded["tree_sha256"]:
        changed = sorted(k for k in set(current["files"]) | set(recorded["files"])
                         if current["files"].get(k) != recorded["files"].get(k))
        problems.append(f"Simple-Cuti changed since the cases were written: {', '.join(changed[:8])}")
    return problems


def cmd_campaign(args):
    binary = ROOT / "bin" / "mapper-server.exe"
    info = subprocess.run(["go", "version", "-m", str(binary)], capture_output=True, text=True).stdout
    if f"vcs.revision={ev.FREEZE_COMMIT}" not in info or "vcs.modified=false" not in info:
        raise SystemExit("bin/mapper-server.exe is not a clean build of the freeze commit")
    server = Path(tempfile.gettempdir()) / "eval-v5-cuti-server.exe"
    shutil.copy2(binary, server)
    logs = ROOT / ".data" / "eval-v5-cuti-logs"
    logs.mkdir(parents=True, exist_ok=True)
    base = f"http://127.0.0.1:{args.port}"
    for mode, seed, cases in planned_blocks():
        done = [r for r in ev.read_runs() if r["mode"] == mode and str(r["seed"]) == str(seed)]
        todo = [c for c in cases if c not in {r["case"] for r in done}]
        if not todo:
            continue
        problems = input_problems()
        if problems:
            raise SystemExit("; ".join(problems))
        if not ev.model_ready(args.agent_url, args.agent_model):
            raise SystemExit(f"model {args.agent_model} is not reachable at {args.agent_url}; open the SSH tunnel and resume")
        flags = ["--addr", f"127.0.0.1:{args.port}", "--agent-url", args.agent_url, "--agent-model", args.agent_model,
                 "--agent-profile", "coding", "--agent-fold-retargets", "--agent-seed", str(seed), "--pattern-rules", mode]
        print(f"== mode={mode} seed={seed}: {', '.join(todo)}", flush=True)
        log = (logs / f"server-{mode}-{seed}.log").open("a", encoding="utf-8")
        proc = subprocess.Popen([str(server)] + flags, cwd=ROOT, stdout=log, stderr=subprocess.STDOUT)
        try:
            for _ in range(120):
                try:
                    ev.request(base, "GET", "/api/v1/health", timeout=5)
                    break
                except (urllib.error.URLError, ConnectionError, OSError, SystemExit):
                    if proc.poll() is not None:
                        raise SystemExit(f"backend exited early; see {log.name}")
                    time.sleep(2)
            ev.cmd_run(argparse.Namespace(base=base, mode=mode, seed=seed, cases=",".join(todo), repeat=1, poll=args.poll))
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=30)
            except subprocess.TimeoutExpired:
                proc.kill()
            log.close()
            ev.model_unload(args.agent_url, args.agent_model)
    left = sum(len(c) for _, _, c in planned_blocks()) - len(ev.read_runs())
    print(f"campaign stop: {len(ev.read_runs())} runs recorded, {max(left, 0)} left in the run list")


def cmd_check(args):
    problems = input_problems()
    for p in problems:
        print("FAIL", p)
    if problems:
        raise SystemExit(1)
    print(f"{len(ev.CASES)} cases: every before.bpmn is the Simple-Cuti file, every reference file exists, tree unchanged")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="cmd", required=True)
    camp = sub.add_parser("campaign")
    camp.add_argument("--port", type=int, default=18080)
    camp.add_argument("--agent-url", default="http://127.0.0.1:11435")
    camp.add_argument("--agent-model", default="qwen3.5:35b-a3b-q4_K_M")
    camp.add_argument("--poll", type=float, default=15)
    sub.add_parser("score")
    sub.add_parser("blind")
    sub.add_parser("check")
    args = parser.parse_args()
    if args.cmd == "campaign":
        cmd_campaign(args)
    elif args.cmd == "score":
        ev.cmd_score(args)
    elif args.cmd == "blind":
        ev.cmd_blind(args)
    else:
        cmd_check(args)


if __name__ == "__main__":
    main()
