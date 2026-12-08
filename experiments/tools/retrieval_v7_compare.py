"""v7 quick retrieval test: files the planner receives per case.

Usage: python -B v7_compare.py <cli.exe> <outdir> <label> [bridge-model] [--only=a,b]
       python -B v7_compare.py --table <outdir> label1 label2 ...

Planner-visible files = the Top 10 impacts of every change plus, per change,
the first 3 related files with evidence that are not ranked already (the
planning bundle's RelatedPerChange). Reference files come from reference.json.
"""
import json, os, subprocess, sys
from pathlib import Path

MAPPER = Path(r"C:/BPMN-Impact-Mapper")
ERP = r"C:/Simple-ERP"
CUTI = r"C:/simple-cuti/Simple-Cuti"
E = MAPPER / "experiments" / "simple-erp"
C = MAPPER / "experiments" / "simple-cuti"
CASES = {
    "erp-skip": (ERP, E / "poc-patterns-tau/skip-l2-canonical"),
    "erp-redo": (ERP, E / "poc-patterns-tau/redo-pr-submit"),
    "erp-switch": (ERP, E / "poc-patterns-tau/switch-canonical"),
    "erp-nfc": (ERP, E / "poc-patterns/non-free-choice"),
    "erp-redo-po-issue-v6": (ERP, E / "poc-patterns-v6/redo-po-issue-holdout"),
    "erp-switch-delivery-v6": (ERP, E / "poc-patterns-v6/switch-delivery-post-holdout"),
    "cuti-skip": (CUTI, C / "skip-approve-repeat"),
    "cuti-redo": (CUTI, C / "redo-overlap"),
    "cuti-switch": (CUTI, C / "switch-late-start"),
    "cuti-add-task": (CUTI, C / "add-task-workdays"),
}


def refs(folder):
    ref = json.loads((folder / "reference.json").read_text(encoding="utf-8"))
    out = []
    for case in ref.get("cases", []):
        for exp in case.get("expected", []):
            f = exp.get("file")
            if f and f not in out:
                out.append(f)
    return out


def visible(report):
    ranked, related = {}, {}
    for ch in report.get("changes", []):
        seen = set()
        for i, imp in enumerate(ch.get("impacts", [])[:10], 1):
            f = imp.get("file")
            seen.add(f)
            ranked[f] = min(i, ranked.get(f, 99))
        added = 0
        for rel in ch.get("related_files") or []:
            if added >= 3:
                break
            f = rel.get("file")
            if f in seen or not rel.get("evidence"):
                continue
            seen.add(f)
            added += 1
            related.setdefault(f, rel.get("origin") or "source-caller")
    return ranked, related


def run(cli, outdir, label, model, only):
    env = dict(os.environ)
    env["BPMN_IMPACT_TAU_CONTEXT"] = "1"
    env.pop("BPMN_IMPACT_SEMANTIC_MODEL", None)
    if model:
        env["BPMN_IMPACT_QUERY_BRIDGE_MODEL"] = model
    else:
        env.pop("BPMN_IMPACT_QUERY_BRIDGE_MODEL", None)
    for key, (repo, folder) in CASES.items():
        if only and key not in only:
            continue
        out = Path(outdir) / label / key
        if (out / "impact-report.json").exists():
            continue
        out.mkdir(parents=True, exist_ok=True)
        proc = subprocess.run([cli, "analyze", "--repo", repo, "--old-bpmn", str(folder / "before.bpmn"),
                               "--new-bpmn", str(folder / "after.bpmn"), "--output", str(out),
                               "--method", "hybrid", "--top-k", "10"], env=env, capture_output=True, text=True)
        if proc.returncode != 0:
            print(f"{label} {key}: FAILED {proc.stderr[-400:]}", flush=True)
            continue
        print(f"{label} {key}: done", flush=True)


def table(outdir, labels):
    totals = {l: {"erp": [0, 0], "cuti": [0, 0]} for l in labels}
    print("| Case | Refs | " + " | ".join(labels) + " |")
    print("|---|---:|" + "---|" * len(labels))
    notes = []
    for key, (_, folder) in CASES.items():
        rs = refs(folder)
        cells = []
        for l in labels:
            p = Path(outdir) / l / key / "impact-report.json"
            if not p.exists():
                cells.append("-")
                continue
            rep = json.loads(p.read_text(encoding="utf-8"))
            ranked, related = visible(rep)
            found = [f for f in rs if f in ranked or f in related]
            how = [str(ranked[f]) if f in ranked else ("P" if related.get(f) == "paired-file" else "C") if f in related else "-" for f in rs]
            cells.append(f"{len(found)}/{len(rs)} ({', '.join(how)})")
            grp = "erp" if key.startswith("erp") else "cuti"
            totals[l][grp][0] += len(found)
            totals[l][grp][1] += len(rs)
            terms = [c.get("bridge_terms") for c in rep.get("changes", []) if c.get("bridge_terms")]
            if terms:
                notes.append(f"{l} {key} bridge terms: {terms[:3]}")
            warn = [w["code"] for w in rep.get("warnings", []) if w["code"].startswith("QUERY_BRIDGE")]
            if warn:
                notes.append(f"{l} {key} warnings: {sorted(set(warn))}")
        print(f"| {key} | {len(rs)} | " + " | ".join(cells) + " |")
    for grp in ("erp", "cuti"):
        print(f"| **{grp} total** | | " + " | ".join(f"{totals[l][grp][0]}/{totals[l][grp][1]}" for l in labels) + " |")
    print("\nRanks: number = Top 10 rank, P = paired file, C = source caller, - = not received.")
    for n in notes:
        print(n)


if __name__ == "__main__":
    if sys.argv[1] == "--table":
        table(sys.argv[2], sys.argv[3:])
    else:
        args = [a for a in sys.argv[1:] if not a.startswith("--only=")]
        only = next((set(a[7:].split(",")) for a in sys.argv[1:] if a.startswith("--only=")), None)
        cli, outdir, label = args[0], args[1], args[2]
        model = args[3] if len(args) > 3 else ""
        run(cli, outdir, label, model, only)
