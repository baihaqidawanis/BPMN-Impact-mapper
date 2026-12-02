#!/usr/bin/env bash
# Publish a clean snapshot of a branch to the lab GitLab remote.
#
# The full repository (agent notes, experiments, evaluation references) stays
# on GitHub. GitLab receives one "release" commit per run whose tree is the
# committed source branch minus the paths below. Local branches, the working
# tree and GitHub are never touched.
#
# Usage: scripts/publish-lab.sh [--dry-run] [--fresh] [remote] [source-branch]
#   --dry-run  show what would be removed and the commit, push nothing
#   --fresh    start a new history (no parent); needs an empty or unprotected
#              remote branch because it force-pushes
set -euo pipefail

excludes=(
  "CLAUDE.md"
  "web/CLAUDE.md"
  "web/AGENTS.md"
  "collab"
  "experiments"
  "outputs"
  "saran-gemini.md"
  "TA-DIRECTION-CONCLUSION.md"
  "Planinng - Answer"
  "PLAN.md"
)

dry=0 fresh=0 args=()
for a in "$@"; do
  case "$a" in
    --dry-run) dry=1 ;;
    --fresh) fresh=1 ;;
    *) args+=("$a") ;;
  esac
done
remote=${args[0]:-gitlab}
src=${args[1]:-main}
target=refs/heads/main

git rev-parse -q --verify "$src^{commit}" >/dev/null || { echo "unknown branch $src" >&2; exit 1; }
if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
  echo "note: uncommitted changes are NOT published; only committed $src is used." >&2
fi

idx=$(mktemp)
trap 'rm -f "$idx"' EXIT
export GIT_INDEX_FILE=$idx
git read-tree "$src"
removed=$(git ls-files -- "${excludes[@]}" | wc -l)
git rm -r --cached --quiet --ignore-unmatch -- "${excludes[@]}" >/dev/null
tree=$(git write-tree)
unset GIT_INDEX_FILE

# Parent = what GitLab has now (asked live, so a recreated project starts clean).
parent=""
if [ "$fresh" -eq 0 ]; then
  parent=$(git ls-remote "$remote" "$target" | cut -f1)
  if [ -n "$parent" ]; then
    git fetch -q "$remote" "$target"
    if [ "$(git rev-parse "$parent^{tree}")" = "$tree" ]; then
      echo "GitLab already has this snapshot ($parent); nothing to publish."
      exit 0
    fi
    if git cat-file -e "$parent:experiments" 2>/dev/null || git cat-file -e "$parent:collab" 2>/dev/null; then
      echo "GitLab main still carries excluded paths in its history; recreate the project or rerun with --fresh." >&2
      exit 1
    fi
  fi
fi

msg="release: $src @ $(git rev-parse --short "$src")

$(git log -1 --format=%s "$src")"
commit=$(git commit-tree "$tree" ${parent:+-p "$parent"} -m "$msg")

echo "source  : $src $(git rev-parse --short "$src")"
echo "removed : $removed tracked files under excluded paths"
echo "files   : $(git ls-tree -r --name-only "$commit" | wc -l) in snapshot"
echo "commit  : $commit (parent: ${parent:-none})"
if [ "$dry" -eq 1 ]; then
  echo "dry run: nothing pushed."
  exit 0
fi
if [ "$fresh" -eq 1 ]; then
  git push --force "$remote" "$commit:$target"
else
  git push "$remote" "$commit:$target"
fi
