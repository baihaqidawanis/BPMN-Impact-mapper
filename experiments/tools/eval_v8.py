"""Run, check, score and compare the freeze-eval-v8 campaign (docs/EVALUATION-FREEZE-v8.md).

Two arms on the same cases and seeds, pattern rules on:

- v7: bin/mapper-server-v7.exe, a clean build of freeze-eval-v7;
- v8: bin/mapper-server-v8.exe, a clean build of freeze-eval-v8.

Blocks, run in this order (28 runs after Haqi's cut of 8 December 2026):

- test-v8, test-v7: the four Simple-ERP held-out cases, seeds 42-44 (12 runs each);
- dev-v8: the four Simple-ERP E3 pattern cases, seed 42 (4 runs), compared
  with the stored E3 v5 runs of experiments/eval-v5/results.json;
- dev-v7 and cuti-v8: defined but dropped from the run list.

Each block runs its arm's binary under another name, so a running
mapper-server.exe is never touched, and frees the model's GPU memory when its
server stops. Results go to experiments/eval-v8/<block>/.

    python -B experiments/tools/eval_v8.py --block test-v8 check
    python -B -u experiments/tools/eval_v8.py --block test-v8 campaign >> .data/eval-v8-logs-campaign.txt 2>&1
    python -B experiments/tools/eval_v8.py --block test-v8 score
    python -B experiments/tools/eval_v8.py compare
"""
import argparse
import itertools
import json
import shutil
import statistics
import subprocess
import sys
import tempfile
import time
import urllib.error
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import eval_v5 as ev  # noqa: E402
from build_holdout_v6 import CASES as V6_HOLDOUT, ROLES  # noqa: E402
from build_holdout_v8 import CASES as V8_HOLDOUT  # noqa: E402

ROOT = ev.ROOT
OUT = ROOT / "experiments" / "eval-v8"
ARMS = {
    "v7": ("freeze-eval-v7", ROOT / "bin" / "mapper-server-v7.exe"),
    "v8": ("freeze-eval-v8", ROOT / "bin" / "mapper-server-v8.exe"),
}
BLOCKS = {  # block: (arm, case set), in campaign order
    "test-v8": ("v8", "test"),
    "test-v7": ("v7", "test"),
    "dev-v8": ("v8", "dev"),
    "dev-v7": ("v7", "dev"),
    "cuti-v8": ("v8", "cuti"),
}

E = "experiments/simple-erp/"
TEST_CASES = {}
TEST_CANONICAL = {}
for folder, holdouts in (("poc-patterns-v6", V6_HOLDOUT), ("poc-patterns-v8", V8_HOLDOUT)):
    for name, spec in holdouts.items():
        TEST_CASES[name] = ("held-out", f"{E}{folder}/{name}")
        TEST_CANONICAL[name] = ROLES + spec[0]
TEST_SEEDS = (42, 43, 44)

# The ten E3 cases of eval_v5, copied before any Simple-Cuti import can swap
# them. Skip keeps the canonical Level 2 diagram of E3, so dev-v8 runs the
# same inputs as the stored E3 v5 runs it is compared with.
DEV_CASES = dict(ev.CASES)
DEV_CANONICAL = dict(ev.CANONICAL)
SIMPLIFIED = set()
# Cut by Haqi on 8 December 2026, after run 1 of test-v8 and before any result
# was read: the two held-out blocks, and dev-v8 on the four E3 pattern cases
# (28 runs). The development guard compares dev-v8 with the stored E3 v5 runs
# (seed 42, rules on) instead of a dev-v7 block. A dropped block keeps its
# definition but ends at once.
# test-v7 was dropped by Haqi on 9 December 2026 after test-v8 was read: the
# next version is judged on new held-out cases, not against v7.
DROPPED = {"cuti-v8", "dev-v7", "test-v7"}
DEV_RUN = ["skip", "redo", "switch", "nfc"]
DEV_BASELINE = ROOT / "experiments" / "eval-v5" / "results.json"  # E3, freeze-eval-v5
CUTI_CASES = ["skip", "redo", "switch", "add-task"]
CUTI_V7 = ROOT / "experiments" / "eval-v7-cuti" / "results.json"


def configure(block):
    """Point eval_v5 at one block. Returns (arm, run list, input check)."""
    if block not in BLOCKS:
        raise SystemExit(f"unknown block {block}; known: {', '.join(BLOCKS)}")
    arm, cases = BLOCKS[block]
    ev.FREEZE_TAG = ARMS[arm][0]
    ev.OUT = OUT / block
    ev.KEY = ROOT / ".data" / f"eval-v8-{block}-blind-key.json"
    ev.RUNS = ev.OUT / "runs.csv"
    ev.RUBRIC = ev.OUT / "rubric.csv"
    ev.BLIND = ev.OUT / "blind"
    if cases == "test":
        ev.TITLE = f"# Evaluation v8 results, held-out block, arm {arm}"
        ev.CASES, ev.CANONICAL = dict(TEST_CASES), dict(TEST_CANONICAL)
        return arm, [("on", seed, list(TEST_CASES)) for seed in TEST_SEEDS], ev.input_problems
    if cases == "dev":
        ev.TITLE = f"# Evaluation v8 results, Simple-ERP development block, arm {arm}"
        ev.CASES, ev.CANONICAL = dict(DEV_CASES), dict(DEV_CANONICAL)

        def dev_problems():
            return [p for p in ev.input_problems()
                    if not any(p.startswith(f"{c}: before.bpmn is not a byte copy") for c in SIMPLIFIED)]
        return arm, [("on", 42, list(DEV_RUN))], dev_problems
    import eval_v5_cuti as cuti  # sets the Simple-Cuti case study, cases and snapshot check on ev
    ev.OUT = OUT / block  # eval_v5_cuti set its own folder on import
    ev.RUNS, ev.RUBRIC, ev.BLIND = ev.OUT / "runs.csv", ev.OUT / "rubric.csv", ev.OUT / "blind"
    ev.KEY = ROOT / ".data" / f"eval-v8-{block}-blind-key.json"
    ev.TITLE = f"# Evaluation v8 results, Simple-Cuti block, arm {arm}"
    return arm, [("on", 42, list(CUTI_CASES))], cuti.input_problems


def cmd_campaign(args, block, arm, blocks, input_problems):
    if block in DROPPED:
        print(f"{block} was dropped from the run list (docs/EVALUATION-FREEZE-v8.md)")
        print(f"campaign stop: {len(ev.read_runs())} runs recorded, 0 left in {block}")
        return
    tag, binary = ARMS[arm]
    info = subprocess.run(["go", "version", "-m", str(binary)], capture_output=True, text=True).stdout
    if f"vcs.revision={ev.FREEZE_COMMIT}" not in info or "vcs.modified=false" not in info:
        raise SystemExit(f"{binary.name} is not a clean build of {tag}")
    server = Path(tempfile.gettempdir()) / f"eval-v8-{block}-server.exe"
    shutil.copy2(binary, server)
    logs = ROOT / ".data" / f"eval-v8-{block}-logs"
    logs.mkdir(parents=True, exist_ok=True)
    base = f"http://127.0.0.1:{args.port}"
    for mode, seed, cases in blocks:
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
        print(f"== {block} ({tag}) mode={mode} seed={seed}: {', '.join(todo)}", flush=True)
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
    left = sum(len(c) for _, _, c in blocks) - len(ev.read_runs())
    print(f"campaign stop: {len(ev.read_runs())} runs recorded, {max(left, 0)} left in {block}")


# ---------------------------------------------------------------- compare

def wilcoxon_signed_rank(differences):
    """Exact two-sided Wilcoxon signed-rank test. Zero differences are
    dropped and tied absolute values get mid-ranks; the p value enumerates
    every sign assignment of those ranks. Returns (W+, n, p)."""
    d = [x for x in differences if abs(x) > 1e-12]
    if not d:
        return 0.0, 0, 1.0
    magnitudes = sorted(abs(x) for x in d)

    def rank(v):
        lo = next(i for i, m in enumerate(magnitudes) if abs(m - v) <= 1e-12)
        hi = max(i for i, m in enumerate(magnitudes) if abs(m - v) <= 1e-12)
        return (lo + hi) / 2 + 1
    ranks = [rank(abs(x)) for x in d]
    w_plus = sum(r for r, x in zip(ranks, d) if x > 0)
    centre = sum(ranks) / 2
    observed = abs(w_plus - centre)
    extreme = total = 0
    for signs in itertools.product((0, 1), repeat=len(ranks)):
        w = sum(r for r, s in zip(ranks, signs) if s)
        total += 1
        if abs(w - centre) >= observed - 1e-9:
            extreme += 1
    return w_plus, len(d), extreme / total


def scored_runs(path, mode="on"):
    """Valid runs of a scored block in one rules mode, keyed by (case, seed)."""
    if not path.exists():
        return None
    out = {}
    for run in json.loads(path.read_text(encoding="utf-8"))["runs"]:
        if run.get("problems") or not run.get("files") or run.get("mode", mode) != mode:
            continue
        out[(run["case"], str(run["seed"]))] = run["files"]
    return out


def mean(values):
    return statistics.mean(values) if values else None


def fmt(v):
    return "-" if v is None else f"{v:.3f}"


def cmd_compare(args):
    lines = ["# Evaluation v8: v8 against v7", "",
             "Decision rule and outcome as in docs/EVALUATION-FREEZE-v8.md: whole-plan file F1 per run.", ""]
    test8, test7 = scored_runs(OUT / "test-v8" / "results.json"), scored_runs(OUT / "test-v7" / "results.json")
    dev8, dev5 = scored_runs(OUT / "dev-v8" / "results.json"), scored_runs(DEV_BASELINE)
    verdicts = []

    lines += ["## Test: held-out cases (pairs of the same case and seed)", ""]
    if test8 is None or test7 is None:
        lines.append("Not scored yet: run `score` for test-v8 and test-v7.")
        verdicts.append(None)
    else:
        pairs = sorted(set(test8) & set(test7))
        unpaired = sorted(set(test8) ^ set(test7))
        lines += ["| Case | Seed | F1 v7 | F1 v8 | v8 minus v7 |", "|---|---:|---:|---:|---:|"]
        for key in pairs:
            a, b = test7[key]["f1"], test8[key]["f1"]
            lines.append(f"| {key[0]} | {key[1]} | {fmt(a)} | {fmt(b)} | {b - a:+.3f} |")
        diffs = [test8[k]["f1"] - test7[k]["f1"] for k in pairs]
        m7, m8 = mean([test7[k]["f1"] for k in test7]), mean([test8[k]["f1"] for k in test8])
        w, n, p = wilcoxon_signed_rank(diffs)
        wins, ties, losses = sum(x > 1e-12 for x in diffs), sum(abs(x) <= 1e-12 for x in diffs), sum(x < -1e-12 for x in diffs)
        lines += ["", f"Mean F1: v7 {fmt(m7)} (n={len(test7)}), v8 {fmt(m8)} (n={len(test8)}). "
                      f"Pairs {len(pairs)}: v8 better {wins}, equal {ties}, worse {losses}. "
                      f"Wilcoxon signed-rank W+ = {w:.1f} over {n} nonzero pairs, exact two-sided p = {p:.4f}."]
        if unpaired:
            lines.append(f"Runs without a partner (not in the test): {', '.join(f'{c}/{s}' for c, s in unpaired)}.")
        lines += ["", "| Case | F1 v7 | F1 v8 | Direction |", "|---|---:|---:|---|"]
        for case in TEST_CASES:
            a = mean([test7[k]["f1"] for k in test7 if k[0] == case])
            b = mean([test8[k]["f1"] for k in test8 if k[0] == case])
            direction = "-" if a is None or b is None else ("v8" if b > a + 1e-12 else "v7" if a > b + 1e-12 else "equal")
            lines.append(f"| {case} | {fmt(a)} | {fmt(b)} | {direction} |")
        complete = len(test8) == len(test7) == len(TEST_CASES) * len(TEST_SEEDS)
        verdicts.append(None if not complete or m7 is None or m8 is None else m8 > m7)
        if not complete:
            lines.append("\nThe test blocks are incomplete, so rule 1 is not decided.")

    lines += ["", "## Development guard: the four Simple-ERP E3 pattern cases, seed 42, against E3 v5", ""]
    if dev8 is None or dev5 is None:
        lines.append("Not scored yet: run `score` for dev-v8 (the v5 runs are experiments/eval-v5/results.json).")
        verdicts.append(None)
    else:
        lines += ["| Case | F1 v5 (E3) | F1 v8 |", "|---|---:|---:|"]
        f5, f8 = [], []
        for case in DEV_RUN:
            a, b = dev5.get((case, "42")), dev8.get((case, "42"))
            lines.append(f"| {case} | {fmt(a and a['f1'])} | {fmt(b and b['f1'])} |")
            if a is not None and b is not None:
                f5.append(a["f1"])
                f8.append(b["f1"])
        m5, m8 = mean(f5), mean(f8)
        complete = len(f5) == len(f8) == len(DEV_RUN)
        lines += ["", f"Mean F1 over the {len(f5)} cases scored in both: v5 {fmt(m5)}, v8 {fmt(m8)}; "
                      f"the guard needs v8 at least {fmt(None if m5 is None else m5 - 0.05)}."]
        if complete:
            verdicts.append(m8 >= m5 - 0.05 - 1e-12)
        else:
            lines.append("The development blocks are incomplete, so rule 2 is not decided.")
            verdicts.append(None)

    lines += ["", "## Simple-Cuti (descriptive, development)", ""]
    cuti8, cuti7 = scored_runs(OUT / "cuti-v8" / "results.json"), scored_runs(CUTI_V7)
    if cuti8 is None or cuti7 is None:
        lines.append("Not scored yet: run `score` for cuti-v8.")
    else:
        lines += ["| Case | F1 v7 | F1 v8 |", "|---|---:|---:|"]
        for case in CUTI_CASES:
            a, b = cuti7.get((case, "42")), cuti8.get((case, "42"))
            lines.append(f"| {case} | {fmt(a and a['f1'])} | {fmt(b and b['f1'])} |")

    lines += ["", "## Decision", ""]
    if None in verdicts:
        lines.append("Not decided: a block is missing or incomplete.")
    elif all(verdicts):
        lines.append("Both rules hold: **v8 replaces v7** as the reported system.")
    else:
        failed = [name for name, ok in zip(("test", "development guard"), verdicts) if not ok]
        lines.append(f"Rule not met ({', '.join(failed)}): **v7 stays** the reported system; v8 is a negative result.")
    lines.append("")
    OUT.mkdir(parents=True, exist_ok=True)
    (OUT / "comparison.md").write_text("\n".join(lines), encoding="utf-8")
    print("\n".join(lines))


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--block", choices=list(BLOCKS))
    sub = parser.add_subparsers(dest="cmd", required=True)
    camp = sub.add_parser("campaign")
    camp.add_argument("--port", type=int, default=18080)
    camp.add_argument("--agent-url", default="http://127.0.0.1:11435")
    camp.add_argument("--agent-model", default="qwen3.5:35b-a3b-q4_K_M")
    camp.add_argument("--poll", type=float, default=15)
    sub.add_parser("score")
    sub.add_parser("blind")
    sub.add_parser("check")
    sub.add_parser("list", help="print the run list of the block")
    sub.add_parser("compare", help="v8 against v7 and the decision rule (no --block)")
    args = parser.parse_args()
    if args.cmd == "compare":
        cmd_compare(args)
        return
    if not args.block:
        raise SystemExit("--block is required for " + args.cmd)
    arm, blocks, input_problems = configure(args.block)
    if args.cmd in ("campaign", "score", "blind"):
        ev.FREEZE_COMMIT = ev._tag_commit(ev.FREEZE_TAG)
    if args.cmd == "list":
        n = 0
        for mode, seed, cases in blocks:
            n += len(cases)
            print(mode, seed, ", ".join(cases))
        print(f"{n} runs ({ARMS[arm][0]})")
    elif args.cmd == "campaign":
        cmd_campaign(args, args.block, arm, blocks, input_problems)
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
