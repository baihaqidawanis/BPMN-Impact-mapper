"""Offline plan-level file metrics. Never call this from inference.

Compares the files a change plan proposes to edit (MODIFY, ADD, DELETE) with
the union of expected files in a reference.json, and prints precision, recall
and F1 per plan.

    python -B experiments/tools/plan_file_metrics.py \
        --reference experiments/simple-erp/poc-patterns-tau/switch/reference.json \
        --plan .data/plans/<plan-id>/change-plan.json [--plan ...]
"""
import argparse
import json
from pathlib import Path

EDIT_ACTIONS = {"MODIFY", "ADD", "DELETE"}


def read(path):
    return json.loads(Path(path).read_text(encoding="utf-8-sig"))


def score(plan, expected):
    proposed = {p["file"] for p in plan.get("plans") or [] if p.get("action") in EDIT_ACTIONS}
    tp = len(proposed & expected)
    precision = tp / len(proposed) if proposed else 0.0
    recall = tp / len(expected) if expected else 0.0
    f1 = 2 * precision * recall / (precision + recall) if precision + recall else 0.0
    return {
        "plan_id": plan.get("plan_id"),
        "analysis_id": plan.get("analysis_id"),
        "status": plan.get("status"),
        "proposed": sorted(proposed),
        "false_positive": sorted(proposed - expected),
        "false_negative": sorted(expected - proposed),
        "precision": round(precision, 3),
        "recall": round(recall, 3),
        "f1": round(f1, 3),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--reference", required=True)
    parser.add_argument("--plan", action="append", required=True)
    args = parser.parse_args()
    reference = read(args.reference)
    expected = {e["file"] for case in reference["cases"] for e in case["expected"]}
    print(json.dumps([score(read(p), expected) for p in args.plan], indent=1))


if __name__ == "__main__":
    main()
