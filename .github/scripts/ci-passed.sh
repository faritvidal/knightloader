#!/usr/bin/env bash
# Waits for ci.yml to finish on the tagged commit and fails unless it passed.
#
#   ci-passed.sh
#
# ci.yml runs on branch pushes only, so a tag pushed together with its commit
# finds the run still going, or not registered yet for a moment. A commit that
# was never pushed to a branch has no run at all and cannot be released.
set -euo pipefail

repo=$GITHUB_REPOSITORY
sha=$GITHUB_SHA
start=$SECONDS

while :; do
  runs=$(gh api "repos/$repo/actions/workflows/ci.yml/runs?head_sha=$sha&event=push&per_page=100" \
    -q '.workflow_runs[] | "\(.status) \(.conclusion) \(.html_url)"')
  if grep -q '^completed success ' <<<"$runs"; then
    echo "ci passed on $sha"
    exit 0
  fi
  waited=$((SECONDS - start))
  if [ -z "$runs" ]; then
    if [ "$waited" -ge 180 ]; then
      echo "::error::ci has not run on $sha. Push the commit to a branch and tag it once ci passes." >&2
      exit 1
    fi
  elif ! grep -qv '^completed ' <<<"$runs"; then
    echo "::error::ci did not pass on $sha:" >&2
    printf '%s\n' "$runs" >&2
    exit 1
  fi
  if [ "$waited" -ge 2400 ]; then
    echo "::error::ci on $sha has not finished after 40 minutes." >&2
    exit 1
  fi
  sleep 30
done
