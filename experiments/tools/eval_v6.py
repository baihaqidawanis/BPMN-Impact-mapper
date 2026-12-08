"""Run, check and score the freeze-eval-v6 evaluation (docs/EVALUATION-FREEZE.md).

Uses eval_v5.py for the run, score, blind and rubric logic with the freeze
tag, cases, run list and output folders swapped. Two blocks share one frozen
build and one model, and run one after the other:

- erp (experiments/eval-v6/): the two v6 held-out cases built before any v6
  code change, pattern rules on and off for seeds 42-44; the weak development
  case redo with rules on for seeds 42-44; one run with rules on for each
  other pattern case as a regression guard;
- cuti (experiments/eval-v6-cuti/): the same eight Simple-Cuti runs as
  freeze-eval-v5, a descriptive cross-repository check.

Pattern rules off is unchanged in v6 (the v6 changes are pattern rules), so
the development cases are not run off again: their v5 off runs stay the
comparison. The binary is bin/mapper-server-v6.exe, a clean build of the
freeze-eval-v6 commit, run under another name so a running mapper-server.exe
is never touched.

    python -B experiments/tools/eval_v6.py --block erp check
    python -B -u experiments/tools/eval_v6.py --block erp campaign >> .data/eval-v6-logs-campaign.txt 2>&1
    python -B experiments/tools/eval_v6.py --block erp score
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

ROOT = ev.ROOT
FREEZE_TAG = "freeze-eval-v6"
BINARY = ROOT / "bin" / "mapper-server-v6.exe"
SEEDS = (42, 43, 44)

E = "experiments/simple-erp/"
ERP_CASES = {
    "redo-po-issue-holdout": ("pattern", E + "poc-patterns-v6/redo-po-issue-holdout"),
    "switch-delivery-post-holdout": ("pattern", E + "poc-patterns-v6/switch-delivery-post-holdout"),
    "redo": ("development", E + "poc-patterns-tau/redo-pr-submit"),
    "skip": ("development", E + "poc-patterns-tau/skip-l2-canonical"),
    "switch": ("development", E + "poc-patterns-tau/switch-canonical"),
    "nfc": ("development", E + "poc-patterns/non-free-choice"),
}
ERP_CANONICAL = {
    "redo-po-issue-holdout": "docs/bpm-haqi/roles/supervisor/p2p/level-3/role-supervisor-l3-po-issue.bpmn",
    "switch-delivery-post-holdout": "docs/bpm-haqi/roles/staff/inventory/level-3/role-staff-l3-delivery-post.bpmn",
    "redo": ev.CANONICAL["redo"],
    "skip": ev.CANONICAL["skip"],
    "switch": ev.CANONICAL["switch"],
    "nfc": ev.CANONICAL["nfc"],
}
HELD_OUT = ["redo-po-issue-holdout", "switch-delivery-post-holdout"]


def erp_blocks():
    """Held-out cases first, on and off seed by seed, so a partial campaign
    already holds paired data for the held-out ablation."""
    blocks = []
    for seed in SEEDS:
        blocks.append(("on", seed, HELD_OUT + ["redo"]))
        blocks.append(("off", seed, list(HELD_OUT)))
    blocks.append(("on", 42, ["skip", "switch", "nfc"]))
    return blocks


def configure(block):
    """Point eval_v5 at the v6 block. Returns the run list and the problems check."""
    ev.FREEZE_TAG = FREEZE_TAG
    if block == "erp":
        ev.OUT = ROOT / "experiments" / "eval-v6"
        ev.KEY = ROOT / ".data" / "eval-v6-blind-key.json"
        ev.TITLE = "# Evaluation v6 results (Simple-ERP)"
        ev.CASES = ERP_CASES
        ev.CANONICAL = ERP_CANONICAL
        return erp_blocks, ev.input_problems
    import eval_v5_cuti as cuti  # sets the Simple-Cuti case study, cases and snapshot check on ev
    ev.OUT = ROOT / "experiments" / "eval-v6-cuti"
    ev.KEY = ROOT / ".data" / "eval-v6-cuti-blind-key.json"
    ev.TITLE = "# Evaluation v6 results (Simple-Cuti)"
    return cuti.planned_blocks, cuti.input_problems


def finish_paths():
    ev.RUNS = ev.OUT / "runs.csv"
    ev.RUBRIC = ev.OUT / "rubric.csv"
    ev.BLIND = ev.OUT / "blind"


def cmd_campaign(args, blocks, input_problems):
    info = subprocess.run(["go", "version", "-m", str(BINARY)], capture_output=True, text=True).stdout
    if f"vcs.revision={ev.FREEZE_COMMIT}" not in info or "vcs.modified=false" not in info:
        raise SystemExit(f"{BINARY.name} is not a clean build of {FREEZE_TAG}")
    server = Path(tempfile.gettempdir()) / f"eval-v6-{args.block}-server.exe"
    shutil.copy2(BINARY, server)
    logs = ROOT / ".data" / f"eval-v6-{args.block}-logs"
    logs.mkdir(parents=True, exist_ok=True)
    base = f"http://127.0.0.1:{args.port}"
    for mode, seed, cases in blocks():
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
        print(f"== {args.block} mode={mode} seed={seed}: {', '.join(todo)}", flush=True)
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
    left = sum(len(c) for _, _, c in blocks()) - len(ev.read_runs())
    print(f"campaign stop: {len(ev.read_runs())} runs recorded, {max(left, 0)} left in the run list")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--block", choices=["erp", "cuti"], required=True)
    sub = parser.add_subparsers(dest="cmd", required=True)
    camp = sub.add_parser("campaign")
    camp.add_argument("--port", type=int, default=18080)
    camp.add_argument("--agent-url", default="http://127.0.0.1:11435")
    camp.add_argument("--agent-model", default="qwen3.5:35b-a3b-q4_K_M")
    camp.add_argument("--poll", type=float, default=15)
    sub.add_parser("score")
    sub.add_parser("blind")
    sub.add_parser("check")
    sub.add_parser("list", help="print the run list")
    args = parser.parse_args()
    blocks, input_problems = configure(args.block)
    finish_paths()
    if args.cmd in ("campaign", "score", "blind"):
        ev.FREEZE_COMMIT = ev._tag_commit(FREEZE_TAG)
    if args.cmd == "list":
        n = 0
        for mode, seed, cases in blocks():
            n += len(cases)
            print(mode, seed, ", ".join(cases))
        print(f"{n} runs")
    elif args.cmd == "campaign":
        cmd_campaign(args, blocks, input_problems)
    elif args.cmd == "score":
        ev.cmd_score(args)
    elif args.cmd == "blind":
        ev.cmd_blind(args)
    else:
        problems = input_problems()
        for p in problems:
            print("FAIL", p)
        if problems:
            raise SystemExit(1)
        print(f"{args.block}: {len(ev.CASES)} cases, every before.bpmn is the case-study file and every reference file exists")


if __name__ == "__main__":
    main()
