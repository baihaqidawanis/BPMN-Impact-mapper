"""Combine two blinded rubric graders into rubric.csv and report agreement.

Reads <folder>/rubric-graders/A-*.json and B-*.json (format in GRADING.md).
The final score of a plan is the mean of the two totals. A critical error
counts when both graders mark it; a plan only one grader marks is listed as
disputed and needs adjudication (adjudicated.json: {"<code>": true|false}).
Agreement: mean absolute difference of totals, Pearson r, ICC(2,1) absolute
agreement, and exact agreement per check.

    python -B experiments/tools/rubric_reconcile.py experiments/eval-v5
"""
import csv
import json
import math
import statistics
import sys
from pathlib import Path

CHECKS = [str(i) for i in range(1, 12)]
NAMES = ["Business predicate", "Branch outcomes", "Enforcement", "Existing behavior", "Current behavior",
         "Implementation ownership", "Prerequisites", "Success checks", "Failure and regression checks",
         "Implementation steps", "Internal consistency"]


def load(folder, grader):
    out = {}
    for path in sorted((folder / "rubric-graders").glob(f"{grader}-*.json")):
        for plan in json.loads(path.read_text(encoding="utf-8"))["plans"]:
            scores = {k: float(plan["scores"][k]) for k in CHECKS}
            plan["total"] = sum(scores.values())  # recomputed: the sum is the score
            plan["scores"] = scores
            out[plan["code"]] = plan
    return out


def pearson(x, y):
    mx, my = statistics.mean(x), statistics.mean(y)
    sx = math.sqrt(sum((a - mx) ** 2 for a in x))
    sy = math.sqrt(sum((b - my) ** 2 for b in y))
    return sum((a - mx) * (b - my) for a, b in zip(x, y)) / (sx * sy) if sx and sy else float("nan")


def icc_a1(x, y):
    """ICC(2,1), two-way random, absolute agreement, single rater (Shrout & Fleiss)."""
    n, k = len(x), 2
    rows = list(zip(x, y))
    grand = statistics.mean(x + y)
    row_means = [statistics.mean(r) for r in rows]
    col_means = [statistics.mean(x), statistics.mean(y)]
    ssr = k * sum((m - grand) ** 2 for m in row_means)
    ssc = n * sum((m - grand) ** 2 for m in col_means)
    sst = sum((v - grand) ** 2 for r in rows for v in r)
    sse = sst - ssr - ssc
    msr, msc, mse = ssr / (n - 1), ssc / (k - 1), sse / ((n - 1) * (k - 1))
    denom = msr + (k - 1) * mse + k * (msc - mse) / n
    return (msr - mse) / denom if denom else float("nan")


def main():
    folder = Path(sys.argv[1])
    a, b = load(folder, "A"), load(folder, "B")
    codes = sorted(set(a) & set(b))
    missing = sorted(set(a) ^ set(b))
    adjudicated_path = folder / "rubric-graders" / "adjudicated.json"
    adjudicated = json.loads(adjudicated_path.read_text(encoding="utf-8")) if adjudicated_path.exists() else {}
    rubric = folder / "rubric.csv"
    template = {}
    with rubric.open(encoding="utf-8", newline="") as fh:
        for row in csv.DictReader(fh):
            template[row["code"]] = row
    disputed = []
    for code in codes:
        pa, pb = a[code], b[code]
        if bool(pa["critical"]) != bool(pb["critical"]):
            if code in adjudicated:
                critical = bool(adjudicated[code])
            else:
                critical = None
                disputed.append(code)
        else:
            critical = bool(pa["critical"])
        row = template.setdefault(code, {"code": code, "case": pa.get("case", "")})
        row["score"] = f"{(pa['total'] + pb['total']) / 2:.1f}"
        row["critical"] = "" if critical is None else ("yes" if critical else "no")
        reasons = [r for r in (pa.get("critical_reason"), pb.get("critical_reason")) if r]
        row["notes"] = f"A {pa['total']:.1f} / B {pb['total']:.1f}" + (f"; critical: {' | '.join(reasons)}" if reasons else "")
    with rubric.open("w", encoding="utf-8", newline="") as fh:
        writer = csv.DictWriter(fh, fieldnames=["code", "case", "score", "critical", "notes"])
        writer.writeheader()
        for code in sorted(template, key=lambda c: (template[c].get("case", ""), c)):
            writer.writerow({k: template[code].get(k, "") for k in ["code", "case", "score", "critical", "notes"]})
    ta = [a[c]["total"] for c in codes]
    tb = [b[c]["total"] for c in codes]
    lines = ["# Rubric agreement", "", f"Plans graded by both: {len(codes)}. Missing in one grader: {', '.join(missing) or 'none'}.", "",
             f"- Mean total: A {statistics.mean(ta):.1f}, B {statistics.mean(tb):.1f}",
             f"- Mean absolute difference of totals: {statistics.mean(abs(x - y) for x, y in zip(ta, tb)):.1f} points",
             f"- Pearson r: {pearson(ta, tb):.2f}; ICC(2,1) absolute agreement: {icc_a1(ta, tb):.2f}",
             f"- Critical error: both yes {sum(1 for c in codes if a[c]['critical'] and b[c]['critical'])}, "
             f"both no {sum(1 for c in codes if not a[c]['critical'] and not b[c]['critical'])}, disputed {len([c for c in codes if bool(a[c]['critical']) != bool(b[c]['critical'])])}"
             f" (unresolved: {', '.join(disputed) or 'none'})", "",
             "| Check | Exact agreement | Mean A | Mean B |", "|---|---:|---:|---:|"]
    for k, name in zip(CHECKS, NAMES):
        same = sum(1 for c in codes if a[c]["scores"][k] == b[c]["scores"][k])
        lines.append(f"| {k} {name} | {same}/{len(codes)} | {statistics.mean(a[c]['scores'][k] for c in codes):.1f} | {statistics.mean(b[c]['scores'][k] for c in codes):.1f} |")
    lines += ["", "| Code | Case | A | B | Final | Critical A/B |", "|---|---|---:|---:|---:|---|"]
    for code in sorted(codes, key=lambda c: (a[c].get("case", ""), c)):
        lines.append(f"| {code} | {a[code].get('case', '')} | {a[code]['total']:.1f} | {b[code]['total']:.1f} | {(a[code]['total'] + b[code]['total']) / 2:.1f} | "
                     f"{'yes' if a[code]['critical'] else 'no'}/{'yes' if b[code]['critical'] else 'no'} |")
    (folder / "rubric-graders" / "agreement.md").write_text("\n".join(lines) + "\n", encoding="utf-8")
    print("\n".join(lines))


if __name__ == "__main__":
    main()
