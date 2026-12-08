"""Reference-file funnel: where reference files are lost before a plan.

Stages, per run or per stored report:
  report  - in the Top 10 impacts of any change, or among its first three
            related files with evidence (the measure of the v7 quick test)
  bundle  - in the evidence bundle the planner receives, rebuilt with the
            server's own limits and grouping by cmd/agent-bundle
  seeded  - in the candidates an ultra-light Analyst reads first, simulated
            on the case study's source snapshot (planning.LightSeedPreview)
  seed+reserve - seeded or in the reserve one supplement may read; which
            reserve files are read depends on the Analyst's verdicts
  read    - seeded into a planner batch (child sessions *-ff-*)
  edited  - ADD, MODIFY or REMOVE in the final plan

Usage:
  python -B experiments/tools/funnel.py runs <results.json> [--block erp|cuti|v5|v5-cuti|<eval_v8 block>] [-- <agent-bundle flags>]
  python -B experiments/tools/funnel.py reports <outdir> <label> [<label> ...]

`runs` reads .data/analyses, .data/agent-sessions and .data/plans, checks
that the rebuilt bundle equals the bundle stored in the session and that the
simulated seeds agree with what the sessions read. Flags after `--` go to
agent-bundle: runs made before v8 rebuild with `-- -paired 0` (v8 admits
paired files). `reports` reads impact reports written by
retrieval_v7_compare.py (one folder per case).
"""
import json
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
TOOL = Path(tempfile.gettempdir()) / "agent-bundle-funnel.exe"
EDIT = {"ADD", "MODIFY", "REMOVE"}


def build_tool():
    subprocess.run(["go", "build", "-o", str(TOOL), "./cmd/agent-bundle"], cwd=ROOT, check=True)


def bundle_units(report, pair=None, before=None, after=None, mode="ultra-light", repo=None, rules="on", extra=()):
    args = [str(TOOL), "-report", str(report), "-mode", mode, "-pattern-rules", rules]
    args += ["-pair", str(pair)] if pair else ["-before", str(before), "-after", str(after)]
    if repo:
        args += ["-repo", str(repo)]
    args += list(extra)
    out = subprocess.run(args, capture_output=True, text=True, check=True).stdout
    return json.loads(out)["units"]


def seed_files(units, key):
    return {c["file"] for u in units for c in u.get(key) or []}


def unit_files(units):
    return {c["file"] for u in units for c in u["candidates"]}


def report_files(report):
    files = set()
    for change in report.get("changes", []):
        ranked = []
        for impact in change.get("impacts") or []:
            if impact["file"] not in ranked:
                ranked.append(impact["file"])
        files |= set(ranked[:10])
        added = 0
        for related in change.get("related_files") or []:
            if added >= 3:
                break
            if related["file"] in ranked or not related.get("evidence"):
                continue
            files.add(related["file"])
            added += 1
    return files


def reference_files(folder):
    truth = json.loads((Path(folder) / "reference.json").read_text(encoding="utf-8"))
    return {e["file"] for c in truth.get("cases") or [] for e in c.get("expected", [])}


def session_files(path):
    session = json.loads(Path(path).read_text(encoding="utf-8"))["session"]
    return session, {c["file"] for ch in session["bundle"]["changes"] for c in ch.get("candidates") or []}


def configure(block):
    sys.path.insert(0, str(ROOT / "experiments" / "tools"))
    import eval_v5 as ev
    if block in ("erp", "cuti"):
        import eval_v7
        eval_v7.configure(block)
    elif block.startswith(("test-", "dev-", "cuti-")):
        import eval_v8
        eval_v8.configure(block)
    elif block == "v5-cuti":
        import eval_v5_cuti  # noqa: F401  (sets the Simple-Cuti cases on eval_v5)
    return ev


def cmd_runs(results, block, extra=()):
    ev = configure(block)
    build_tool()
    data = json.loads(Path(results).read_text(encoding="utf-8"))
    totals = [0] * 7
    mismatches = 0
    seed_problems = []
    print("| Run | Case | Mode | Seed | Refs | Report | Bundle | Seeded | Seed+reserve | Read | Edited | Lost report→bundle | Lost bundle→seed | Lost seed→read | Lost read→edit |")
    print("|---:|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---|---|---|---|")
    for run in sorted(data["runs"], key=lambda r: int(r["run"])):
        if not run.get("plan_id") or not run.get("session_id") or not run.get("files"):
            continue
        refs = reference_files(ev.ROOT / ev.CASES[run["case"]][1])
        if not refs:
            continue
        analysis = ROOT / ".data" / "analyses" / run["analysis_id"]
        report = json.loads((analysis / "impact-report.json").read_text(encoding="utf-8"))
        rules = run.get("mode") if run.get("mode") in ("on", "off") else "on"
        units = bundle_units(analysis / "impact-report.json", pair=analysis / "bpmn-inputs.json", repo=ev.CASE_STUDY, rules=rules, extra=extra)
        sessions = sorted((ROOT / ".data" / "agent-sessions").glob(run["session_id"] + "*.json"), key=lambda p: len(p.name))
        main, stored = session_files(sessions[0])
        rebuilt = [(u["element_id"], [c["file"] for c in u["candidates"]]) for u in units]
        kept = [(c["element_id"], [x["file"] for x in c.get("candidates") or []]) for c in main["bundle"]["changes"]]
        if rebuilt != kept:
            mismatches += 1
        read = set()
        for child in sessions:
            if "-ff-" in child.name:
                read |= session_files(child)[1]
        seeded = seed_files(units, "initial")
        upper = seeded | seed_files(units, "reserve")
        if not extra and (seeded - read or read - upper):
            seed_problems.append(f"run {run['run']}: seeded but not read {sorted(Path(f).name for f in seeded - read)}, "
                                 f"read but not seedable {sorted(Path(f).name for f in read - upper)}")
        plan = json.loads((ev.PLANS / run["plan_id"] / "change-plan.json").read_text(encoding="utf-8"))
        edited = {e["file"] for e in plan.get("plans") or [] if e.get("action") in EDIT}
        stages = [refs, refs & report_files(report), refs & unit_files(units), refs & seeded, refs & upper, refs & read, refs & edited]
        for i, s in enumerate(stages):
            totals[i] += len(s)
        lost = lambda a, b: ", ".join(sorted(Path(f).name for f in a - b)) or "-"
        print(f"| {run['run']} | {run['case']} | {run['mode']} | {run['seed']} | " + " | ".join(str(len(s)) for s in stages)
              + f" | {lost(stages[1], stages[2])} | {lost(stages[2], stages[3])} | {lost(stages[3], stages[5])} | {lost(stages[5], stages[6])} |")
    print(f"| **Total** | | | | " + " | ".join(f"**{t}**" for t in totals) + " | | | | |")
    print(f"\nRebuilt bundles that differ from the stored session bundle: {mismatches}")
    if not extra:
        print(f"Runs whose simulated seeds disagree with the sessions: {len(seed_problems)}")
        for problem in seed_problems:
            print("  " + problem)


def cmd_reports(outdir, labels):
    sys.path.insert(0, str(ROOT / "experiments" / "tools"))
    from retrieval_v7_compare import CASES
    build_tool()
    print("| Case | Refs | " + " | ".join(f"{l} report | {l} bundle" for l in labels) + " |")
    print("|---|---:|" + "---:|---:|" * len(labels))
    totals = {l: {"erp": [0, 0, 0], "cuti": [0, 0, 0]} for l in labels}
    for key, (_, folder) in CASES.items():
        refs = reference_files(folder)
        cells = []
        for label in labels:
            path = Path(outdir) / label / key / "impact-report.json"
            if not path.exists():
                cells += ["-", "-"]
                continue
            report = json.loads(path.read_text(encoding="utf-8"))
            units = bundle_units(path, before=Path(folder) / "before.bpmn", after=Path(folder) / "after.bpmn")
            r, b = refs & report_files(report), refs & unit_files(units)
            group = "erp" if key.startswith("erp") else "cuti"
            totals[label][group][0] += len(r)
            totals[label][group][1] += len(b)
            totals[label][group][2] += len(refs)
            cells += [f"{len(r)}/{len(refs)}", f"{len(b)}/{len(refs)}"]
        print(f"| {key} | {len(refs)} | " + " | ".join(cells) + " |")
    for group in ("erp", "cuti"):
        print(f"| **{group} total** | | " + " | ".join(
            f"{totals[l][group][0]}/{totals[l][group][2]} | {totals[l][group][1]}/{totals[l][group][2]}" for l in labels) + " |")


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")
    if sys.argv[1] == "runs":
        block = sys.argv[sys.argv.index("--block") + 1] if "--block" in sys.argv else "v5"
        extra = sys.argv[sys.argv.index("--") + 1:] if "--" in sys.argv else []
        cmd_runs(sys.argv[2], block, extra)
    elif sys.argv[1] == "reports":
        cmd_reports(sys.argv[2], sys.argv[3:])
    else:
        raise SystemExit(__doc__)
