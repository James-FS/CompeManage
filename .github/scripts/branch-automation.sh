#!/usr/bin/env bash
set -euo pipefail

status_context=branch-automation/develop

summary() {
  printf '%s\n' "$@" >> "$GITHUB_STEP_SUMMARY"
}

verified_run() {
  local sha=$1 ids run checked_by result
  ids=$(gh api "repos/$GITHUB_REPOSITORY/actions/artifacts?name=verified-$sha" \
    --jq '.artifacts[] | select(.expired == false) | .workflow_run.id')
  for run in $ids; do
    checked_by=$(gh api "repos/$GITHUB_REPOSITORY/actions/runs/$run" \
      --jq 'select(.path == ".github/workflows/branch-automation.yml" and .head_branch == "main" and .conclusion == "success") | .head_sha')
    [[ -n "$checked_by" ]] || continue
    git cat-file -e "$checked_by^{commit}" || continue
    git merge-base --is-ancestor "$checked_by" "$GITHUB_SHA" || continue
    result=0
    git diff --quiet "$checked_by" "$GITHUB_SHA" -- \
      .github/workflows/branch-automation.yml .github/workflows/ci.yml .github/scripts/branch-automation.sh || result=$?
    if [[ "$result" == 0 ]]; then
      printf '%s\n' "$run"
      return 0
    fi
    if [[ "$result" != 1 ]]; then
      return "$result"
    fi
  done
}

sync_release_history() {
  local -n develop=$1
  local main=$2 unique tree sync
  local -a parents
  unique=$(git rev-list --max-count=2 "$develop..$main")
  read -ra parents <<< "$(git show -s --format=%P "$main")"
  # A release PR adds a two-parent merge whose tree is exactly its PR head.
  if [[ "$unique" != "$main" || ${#parents[@]} != 2 ]] ||
     ! git diff --quiet "$main^2" "$main"; then
    summary "- develop: blocked because main has independent changes or unexpected history"
    echo '::error::Review and merge main into develop before release.' >&2
    return 1
  fi
  tree=$(git merge-tree --write-tree "$develop" "$main")
  if [[ "$tree" != "$(git rev-parse "$develop^{tree}")" ]]; then
    echo '::error::Merging main would change develop. Resolve manually.' >&2
    return 1
  fi
  sync=$(git -c user.name='github-actions[bot]' \
    -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
    commit-tree "$tree" -p "$develop" -p "$main" -m "Merge main release history into develop")
  git push origin "$sync:refs/heads/develop"
  summary "- Synced main into develop at $sync without changing files."
  develop=$sync
}

prepare() {
  local source target source_sha target_sha candidate tree code candidate_ref previous verification receipt
  local -a sources
  printf 'mode=%s\n' "$MODE" >> "$GITHUB_OUTPUT"
  if [[ "$MODE" == release ]]; then
    sources=(develop)
    target=main
  else
    target=develop
    if [[ -n "$SELECTED_BRANCH" ]]; then
      [[ "$SELECTED_BRANCH" == develop-* ]] || { echo 'Select a develop-* branch.'; return 1; }
      sources=("$SELECTED_BRANCH")
    else
      mapfile -t sources < <(git for-each-ref --sort=committerdate \
        --format='%(refname:lstrip=3)' 'refs/remotes/origin/develop-*')
    fi
  fi
  summary "## Branch scan for $target"
  target_sha=$(git rev-parse "refs/remotes/origin/$target")
  for source in "${sources[@]}"; do
    source_sha=$(git rev-parse --verify "refs/remotes/origin/$source")
    if git merge-base --is-ancestor "$source_sha" "$target_sha"; then
      summary "- $source: already integrated"
      continue
    fi
    candidate_ref=
    if [[ "$MODE" == release ]]; then
      if ! git merge-base --is-ancestor "$target_sha" "$source_sha"; then
        sync_release_history source_sha "$target_sha"
      fi
      candidate=$source_sha
    else
      if [[ -z "$SELECTED_BRANCH" ]]; then
        previous=$(gh api "repos/$GITHUB_REPOSITORY/commits/$source_sha/status" \
          --jq ".statuses[] | select(.context == \"$status_context\" and .state == \"failure\") | .description")
        if [[ "$previous" == "develop $target_sha" ]]; then
          summary "- $source: verification previously failed against this develop"
          echo "Skipping previously failed candidate $source against this develop commit."
          continue
        fi
      fi
      code=0
      tree=$(git merge-tree --write-tree "$target_sha" "$source_sha") || code=$?
      if [[ "$code" == 1 ]]; then
        summary "- $source: merge conflict"
        echo "::warning::Merge conflict in $source. Resolve it against develop and push again."
        continue
      fi
      if [[ "$code" != 0 ]]; then
        return "$code"
      fi
      candidate=$(git -c user.name='github-actions[bot]' \
        -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
        commit-tree "$tree" -p "$target_sha" -p "$source_sha" -m "Merge $source into develop")
      candidate_ref="refs/heads/ci-candidate/$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT"
      git push origin "$candidate:$candidate_ref"
    fi
    verification=full
    if [[ -z "$(git diff --name-only "$target_sha" "$candidate" -- . ':(exclude,glob)**/*.md' ':(exclude,glob)*.md')" ]]; then
      verification=docs
    elif [[ "$MODE" == release ]]; then
      receipt=$(verified_run "$candidate")
      if [[ -n "$receipt" ]]; then
        verification=reuse
        summary "- Reusing [verified run $receipt]($GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$receipt) for $candidate."
      fi
    fi
    {
      printf 'candidate=%s\ncandidate_ref=%s\n' "$candidate" "$candidate_ref"
      printf 'source=%s\nsource_sha=%s\n' "$source" "$source_sha"
      printf 'target=%s\ntarget_sha=%s\n' "$target" "$target_sha"
      printf 'verification=%s\n' "$verification"
    } >> "$GITHUB_OUTPUT"
    summary "- $source: selected for $target with $verification verification"
    local queued after_selected=false
    for queued in "${sources[@]}"; do
      if [[ "$queued" == "$source" ]]; then
        after_selected=true
        continue
      fi
      [[ "$after_selected" == true ]] || continue
      if ! git merge-base --is-ancestor "refs/remotes/origin/$queued" "$target_sha"; then
        summary "- $queued: remains pending"
      fi
    done
    echo "Selected $source ($source_sha) for $target. Verifying commit $candidate."
    return 0
  done
  summary "- No eligible changes for $target."
  echo "No eligible changes for $target."
}

promote() {
  if [[ "$CHECK_RESULT" != success ]]; then
    if [[ "$TARGET" == develop && "$CHECK_RESULT" == failure ]]; then
      gh api --method POST "repos/$GITHUB_REPOSITORY/statuses/$SOURCE_SHA" \
        -f state=failure -f "context=$status_context" -f "description=develop $TARGET_SHA" \
        -f "target_url=$GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID" --silent
      printf 'continue_queue=true\n' >> "$GITHUB_OUTPUT"
    fi
    summary "- $SOURCE → $TARGET: verification $CHECK_RESULT. The source branch was preserved."
    echo "::error::Verification of $CANDIDATE ended with $CHECK_RESULT."
    return 1
  fi

  git fetch --prune origin
  if [[ "$(git rev-parse "refs/remotes/origin/$SOURCE")" != "$SOURCE_SHA" ||
        "$(git rev-parse "refs/remotes/origin/$TARGET")" != "$TARGET_SHA" ]]; then
    summary "- $SOURCE → $TARGET: refs changed during verification. No branch was updated."
    echo "::notice::Branch tips changed during verification. The next run will use the new tips."
    if [[ "$TARGET" == main ]]; then
      printf 'deferred=true\n' >> "$GITHUB_OUTPUT"
    fi
    return 0
  fi
  git push origin "$CANDIDATE:refs/heads/$TARGET"
  printf 'promoted=true\n' >> "$GITHUB_OUTPUT"
  if [[ "$TARGET" == develop ]]; then
    printf 'continue_queue=true\n' >> "$GITHUB_OUTPUT"
  fi
  summary "- $SOURCE → $TARGET: promoted $CANDIDATE."
  echo "Promoted $CANDIDATE to $TARGET."
}

queue_next() {
  local source
  git fetch --prune origin
  while IFS= read -r source; do
    if ! git merge-base --is-ancestor "$source" refs/remotes/origin/develop; then
      gh workflow run branch-automation.yml --repo "$GITHUB_REPOSITORY" --ref main -f mode=integrate
      summary "- Queued another scan for remaining module branches."
      return 0
    fi
  done < <(git for-each-ref --format='%(refname)' 'refs/remotes/origin/develop-*')
}

cleanup_merged() {
  local branch tip ref merged open_refs
  local -a leases=() deletions=() removed=()
  git fetch --prune origin
  merged=$(git for-each-ref --merged refs/remotes/origin/develop \
    --format='%(refname:lstrip=3) %(objectname)' 'refs/remotes/origin/develop-*')

  summary '## Merged branch cleanup'
  if [[ -z "$merged" ]]; then
    summary '- No merged remote module branches to clean.'
    return 0
  fi

  open_refs=$(gh api --paginate "repos/$GITHUB_REPOSITORY/pulls?state=open&per_page=100" \
    --jq ".[] | .base.ref, (.head | select(.repo.full_name == \"$GITHUB_REPOSITORY\") | .ref)")
  while read -r branch tip; do
    if grep -Fxq -- "$branch" <<< "$open_refs"; then
      summary "- $branch: preserved because an open pull request uses it."
      continue
    fi
    ref="refs/heads/$branch"
    leases+=("--force-with-lease=$ref:$tip")
    deletions+=(":$ref")
    removed+=("$branch")
  done <<< "$merged"
  if [[ "${#deletions[@]}" != 0 ]]; then
    git push --atomic "${leases[@]}" origin "${deletions[@]}"
    for branch in "${removed[@]}"; do
      summary "- $branch: deleted after verifying its tip is in develop."
    done
  fi
}

"$1"
