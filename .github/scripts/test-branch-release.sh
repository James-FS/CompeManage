#!/usr/bin/env bash
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/branch-automation.sh"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
cd "$tmp"
git init -q --bare remote.git
git init -q -b develop work
cd work
git remote add origin ../remote.git
git config user.name Test
git config user.email test@example.org
export MODE=release GITHUB_OUTPUT="$PWD/output" GITHUB_STEP_SUMMARY="$PWD/summary"

git commit -qm base --allow-empty
base=$(git rev-parse HEAD)
echo old > page.md
git add page.md
git commit -qm old
old=$(git rev-parse HEAD)
merge=$(git commit-tree "$old^{tree}" -p "$base" -p "$old" -m release)
echo new > page.md
git commit -qam new
dev=$(git rev-parse HEAD)
git push -q origin develop "$old:refs/heads/main"

# Normal fast-forward selects the existing tip.
bash "$script" prepare
grep -qx "candidate=$dev" output

# A release PR merge can be incorporated without changing any file.
git push -q origin "$merge:refs/heads/main"
> output
bash "$script" prepare
sync=$(git rev-parse origin/develop)
git diff --exit-code "$dev" "$sync"
[[ $(git show -s --format=%P "$sync") == "$dev $merge" ]]
grep -qx "source_sha=$sync" output
grep -qx "candidate=$sync" output
grep -qx verification=docs output
[[ $(git rev-parse origin/main) == "$merge" ]]

# A concurrent develop update must defer promotion.
next=$(git commit-tree "$sync^{tree}" -p "$sync" -m next)
git push -q origin "$next:refs/heads/develop"
CHECK_RESULT=success SOURCE=develop SOURCE_SHA="$sync" TARGET=main TARGET_SHA="$merge" \
  CANDIDATE="$sync" bash "$script" promote
grep -qx deferred=true output
[[ $(git rev-parse origin/main) == "$merge" ]]

blocked() {
  > summary
  git push -q origin "$1:refs/heads/main"
  if bash "$script" prepare; then
    echo "Unexpectedly accepted $1" >&2
    exit 1
  fi
  grep -q 'blocked because main' summary
  [[ $(git rev-parse origin/develop) == "$next" ]]
  [[ $(git rev-parse origin/main) == "$1" ]]
}

# Even a merge that restores an older file must not be auto-synced.
changed=$(git commit-tree "$old^{tree}" -p "$merge" -p "$dev" -m changed)
blocked "$changed"
blocked "$(git commit-tree "$dev^{tree}" -p "$changed" -p "$dev" -m another)"
echo 'Release checks passed.'
