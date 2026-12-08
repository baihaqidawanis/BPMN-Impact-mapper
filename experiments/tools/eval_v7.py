"""Run, check and score the quick freeze-eval-v7 pass (docs/EVALUATION-FREEZE-v7.md).

v7 adds the query bridge and paired files to retrieval; the planning rules
are those of v6. One quick pass with pattern rules on and seed 42:

- erp (experiments/eval-v7/): the two v6 held-out cases, redo, skip, switch
  and nfc (6 runs);
- cuti (experiments/eval-v7-cuti/): skip, redo, switch and add-task (4 runs).

The server runs with its defaults, so the query bridge (using the agent
model) and paired files are on. The binary is bin/mapper-server-v7.exe, a
clean build of the freeze-eval-v7 commit, run under another name so a running
mapper-server.exe is never touched.

    python -B experiments/tools/eval_v7.py --block erp check
    python -B -u experiments/tools/eval_v7.py --block erp campaign >> .data/eval-v7-logs-campaign.txt 2>&1
    python -B experiments/tools/eval_v7.py --block erp score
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
FREEZE_TAG = "freeze-eval-v7"
BINARY = ROOT / "bin" / "mapper-server-v7.exe"
SEEDS = (42, 43, 44)

E = "experiments/simple-erp/"
ERP_CASES = {
    "redo-po-issue-holdout": ("pattern", E + "poc-patterns-v6/redo-po-issue-holdout"),
    "switch-delivery-post-holdout": ("pattern", E + "poc-patterns-v6/switch-delivery-post-holdout"),
    "redo": ("development", E + "poc-patterns-tau/redo-pr-submit"),
    # Simplified Level 2 diagram (one result join and one result task) at Haqi's
    # request, 8 Dec 2026; same change and reference as skip-l2-canonical.
    "skip": ("development", E + "poc-patterns-tau/skip-l2"),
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
    """One quick pass: every case with pattern rules on, seed 42."""
    return [("on", 42, HELD_OUT + ["redo", "skip", "switch", "nfc"])]


def configure(block):
    """Point eval_v5 at the v7 block. Returns the run list and the problems check."""
    ev.FREEZE_TAG = FREEZE_TAG
    if block == "erp":
        ev.OUT = ROOT / "experiments" / "eval-v7"
        ev.KEY = ROOT / ".data" / "eval-v7-blind-key.json"
        ev.TITLE = "# Evaluation v7 results (Simple-ERP)"
        ev.CASES = ERP_CASES
        ev.CANONICAL = ERP_CANONICAL
        return erp_blocks, erp_input_problems
    import eval_v5_cuti as cuti  # sets the Simple-Cuti case study, cases and snapshot check on ev
    ev.OUT = ROOT / "experiments" / "eval-v7-cuti"
    ev.KEY = ROOT / ".data" / "eval-v7-cuti-blind-key.json"
    ev.TITLE = "# Evaluation v7 results (Simple-Cuti)"

    def cuti_blocks():
        """The four Simple-Cuti cases with pattern rules on, seed 42."""
        return [(m, s, [c for c in cases if c != "unchanged"]) for m, s, cases in cuti.planned_blocks() if m == "on" and s == 42]

    return cuti_blocks, cuti.input_problems


# Cases whose before.bpmn is a documented simplification of the case-study
# diagram, so the byte-copy check does not apply to them.
SIMPLIFIED = {"skip"}


def erp_input_problems():
    return [p for p in ev.input_problems() if not any(p.startswith(f"{c}: before.bpmn is not a byte copy") for c in SIMPLIFIED)]


def finish_paths():
    ev.RUNS = ev.OUT / "runs.csv"
    ev.RUBRIC = ev.OUT / "rubric.csv"
    ev.BLIND = ev.OUT / "blind"


def cmd_campaign(args, blocks, input_problems):
    info = subprocess.run(["go", "version", "-m", str(BINARY)], capture_output=True, text=True).stdout
    if f"vcs.revision={ev.FREEZE_COMMIT}" not in info or "vcs.modified=false" not in info:
        raise SystemExit(f"{BINARY.name} is not a clean build of {FREEZE_TAG}")
    server = Path(tempfile.gettempdir()) / f"eval-v7-{args.block}-server.exe"
    shutil.copy2(BINARY, server)
    logs = ROOT / ".data" / f"eval-v7-{args.block}-logs"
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
            ev.model_unload(args.agent_url, args.agent_model)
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
