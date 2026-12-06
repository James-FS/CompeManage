#!/usr/bin/env bash
set -euo pipefail

status_context=branch-automation/develop

prepare() {
  local source target source_sha target_sha candidate tree code candidate_ref previous
  local -a sources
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
  target_sha=$(git rev-parse "refs/remotes/origin/$target")
  for source in "${sources[@]}"; do
    source_sha=$(git rev-parse --verify "refs/remotes/origin/$source")
    if git merge-base --is-ancestor "$source_sha" "$target_sha"; then
      continue
    fi
    candidate_ref=
    if [[ "$MODE" == release ]]; then
      if ! git merge-base --is-ancestor "$target_sha" "$source_sha"; then
        echo '::error::main has commits outside develop. Sync main back into develop before release.'
        return 1
      fi
      candidate=$source_sha
    else
      if [[ -z "$SELECTED_BRANCH" ]]; then
        previous=$(gh api "repos/$GITHUB_REPOSITORY/commits/$source_sha/status" \
          --jq ".statuses[] | select(.context == \"$status_context\" and .state == \"failure\") | .description")
        if [[ "$previous" == "develop $target_sha" ]]; then
          echo "Skipping previously failed candidate $source against this develop commit."
          continue
        fi
      fi
      code=0
      tree=$(git merge-tree --write-tree "$target_sha" "$source_sha") || code=$?
      if [[ "$code" == 1 ]]; then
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
    {
      printf 'candidate=%s\ncandidate_ref=%s\n' "$candidate" "$candidate_ref"
      printf 'source=%s\nsource_sha=%s\n' "$source" "$source_sha"
      printf 'target=%s\ntarget_sha=%s\n' "$target" "$target_sha"
    } >> "$GITHUB_OUTPUT"
    echo "Selected $source ($source_sha) for $target. Verifying commit $candidate."
    return 0
  done
  echo "No eligible changes for $target."
}

promote() {
  if [[ "$CHECK_RESULT" != success ]]; then
    if [[ "$TARGET" == develop && "$CHECK_RESULT" == failure ]]; then
      gh api --method POST "repos/$GITHUB_REPOSITORY/statuses/$SOURCE_SHA" \
        -f state=failure -f "context=$status_context" -f "description=develop $TARGET_SHA" \
        -f "target_url=$GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID" --silent
    fi
    echo "::error::Verification of $CANDIDATE ended with $CHECK_RESULT."
    return 1
  fi

  git fetch --prune origin
  if [[ "$(git rev-parse "refs/remotes/origin/$SOURCE")" != "$SOURCE_SHA" ||
        "$(git rev-parse "refs/remotes/origin/$TARGET")" != "$TARGET_SHA" ]]; then
    echo "::notice::Branch tips changed during verification. The next run will use the new tips."
    return 0
  fi
  git push origin "$CANDIDATE:refs/heads/$TARGET"
  echo "Promoted $CANDIDATE to $TARGET."
}

"$1"
