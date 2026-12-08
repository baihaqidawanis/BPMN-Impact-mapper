# Rubric grading protocol (E3 v5)

You grade blinded BPMN change plans with the Change Plan Markdown rubric of
`docs/METHODOLOGY.md` (section "Change Plan Markdown rubric"). Read that
section first; it is the rubric. This file only fixes how to apply it.

## What you may read

- The blinded plans: `experiments/eval-v5/blind/<code>.md`. The first line
  names the case. Grade only the codes you are given.
- The case materials of each case (folder listed in your task):
  `before.bpmn`, `after.bpmn` (the BPMN change the plan must implement),
  `reference-notes.md` (the requirement checklist: expected files, source
  evidence and acceptance checks) and `reference.json`.
- The case-study source `C:\Simple-ERP` (read-only; never modify it) to check
  what a plan claims about current code: functions, line numbers, SQL,
  statuses, tests.
- `docs/METHODOLOGY.md`.

Do **not** open anything under `.data/`, `collab/`, `experiments/eval-v5/`
other than `blind/` and this folder, or any `runs.csv`, `results.*` or
`rubric*.csv` file. They would tell you how the plan was produced. Do not
guess how a plan was produced; grade what it says.

## How to score

For each plan and each of the 11 checks, give full points when the check is
supported and complete, half points when the direction is correct but
incomplete, and zero for missing, unsupported or contradictory content
(so a 10-point check scores 0, 5 or 10; a 5-point check 0, 2.5 or 5). The
total is the sum (0 to 100).

- Judge against the BPMN change and the requirement checklist in
  `reference-notes.md`. A design that differs from the reference notes but
  correctly implements the BPMN and the acceptance checks can still earn full
  points; say so in the note.
- "Current behavior" and "Implementation ownership" require that the plan's
  claims about the code are true. Check them in `C:\Simple-ERP`. A wrong line
  number with the right function is a half; a function that does not exist or
  behaves differently is a zero.
- Edits to files that are not needed count against "Enforcement", "Existing
  behavior" or "Implementation ownership" only when they would change
  behavior wrongly or misplace the logic; file selection itself is scored
  separately and is not part of this rubric.
- Critical error (yes/no), as METHODOLOGY.md defines it: reversing a required
  business outcome, allowing an unauthorized mutation, reporting success
  before a required write or commit, omitting a prerequisite that prevents the
  specified result from being stored or reached, or contradictory
  instructions that allow any of those. Give the reason in one sentence.
- Grade each plan on its own. Do not compare plans to rank them.

## Output

Write one JSON file (the path is in your task), UTF-8, shaped as:

```json
{
  "grader": "<your grader id>",
  "plans": [
    {
      "code": "0133cb",
      "case": "redo",
      "scores": {"1": 10, "2": 5, "3": 10, "4": 10, "5": 5, "6": 10, "7": 5, "8": 10, "9": 5, "10": 10, "11": 5},
      "total": 75,
      "critical": false,
      "critical_reason": "",
      "notes": {"1": "one short sentence with the plan section and the source or requirement that justifies the score", "...": "..."}
    }
  ]
}
```

Check numbers follow the METHODOLOGY.md table order: 1 Business predicate,
2 Branch outcomes, 3 Enforcement, 4 Existing behavior, 5 Current behavior,
6 Implementation ownership, 7 Prerequisites (5 points), 8 Success checks,
9 Failure and regression checks, 10 Implementation steps, 11 Internal
consistency (5 points). Write nothing else to disk.
