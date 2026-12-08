#!/usr/bin/env bash
# Refuse a production deploy unless CI on master has proven the commit:
#   check-ci-green.sh <sha>
#
# For each path-filtered workflow (API CI, Web CI) it finds the nearest
# ancestor of <sha> that has a master run, requires that run to have
# succeeded, and rejects any later commit that touches a path the workflow
# watches, since CI never ran on it. The watched paths are read from the
# workflow's on.push.paths so the two cannot drift. Security is not
# path-filtered; its latest master run must be green.
#
# Read-only: uses `gh run list` and local git history, so a pull-only gh
# login is enough. Run `git fetch origin` first so origin/master is current.
set -euo pipefail

usage() { echo "usage: check-ci-green.sh <sha>" >&2; exit 2; }
[ $# -eq 1 ] || usage

repo_root="$(git rev-parse --show-toplevel)"
cd "$repo_root"

sha="$(git rev-parse --verify --quiet "$1^{commit}")" || {
  echo "ci-gate: '$1' is not a commit in this checkout" >&2
  exit 2
}
short="$(git rev-parse --short "$sha")"

command -v gh >/dev/null || { echo "ci-gate: gh CLI is required" >&2; exit 2; }

failures=0
fail() { echo "FAIL  $1: $2" >&2; failures=$((failures + 1)); }
pass() { echo "ok    $1: $2"; }

echo "ci-gate: checking $short"

# Only deploy what master already carries; CI never runs on anything else.
if ! git merge-base --is-ancestor "$sha" origin/master 2>/dev/null; then
  fail "master" "$short is not on origin/master (push it, or git fetch origin if it is)"
fi

# push_paths <workflow file>: one on.push.paths entry per line. Expects the
# block-list form the workflows use today; an empty result is an error.
push_paths() {
  awk '
    /^on:/ { in_on = 1; next }
    in_on && /^[^ #]/ { in_on = 0 }
    in_on && /^  push:/ { in_push = 1; next }
    in_push && /^  [^ #]/ { in_push = 0 }
    in_push && /^    paths:/ { in_paths = 1; next }
    in_paths && /^ *#/ { next }
    in_paths && /^      - / {
      p = $0
      sub(/^      - */, "", p); sub(/ *#.*$/, "", p); gsub(/^["\047]|["\047]$/, "", p)
      print p
      next
    }
    in_paths { in_paths = 0 }
  ' "$1"
}

# run_for <sha> <runs tsv>: the first (newest) run recorded for that commit.
run_for() { awk -F'\t' -v s="$1" '$1 == s { print; exit }' <<<"$2"; }

check_path_filtered() {
  local name="$1" file=".github/workflows/$2"
  local paths=() p runs run commit status conclusion untested

  while IFS= read -r p; do [ -n "$p" ] && paths+=(":(glob)$p"); done < <(push_paths "$file")
  if [ ${#paths[@]} -eq 0 ]; then
    fail "$name" "could not read on.push.paths from $file"
    return
  fi

  runs="$(gh run list --branch master --workflow "$2" --limit 200 \
    --json headSha,status,conclusion \
    --jq '.[] | [.headSha, .status, (.conclusion // "")] | @tsv')" || {
    fail "$name" "gh run list failed"
    return
  }

  # Walk back from the deploy commit to the nearest commit CI ran on.
  run=""
  while IFS= read -r commit; do
    run="$(run_for "$commit" "$runs")"
    [ -n "$run" ] && break
  done < <(git rev-list "$sha")
  if [ -z "$run" ]; then
    fail "$name" "no master run found for $short or any ancestor"
    return
  fi

  IFS=$'\t' read -r commit status conclusion <<<"$run"
  local at; at="$(git rev-parse --short "$commit")"
  if [ "$status" != "completed" ]; then
    fail "$name" "run on $at is still $status; wait for it to finish"
    return
  fi
  if [ "$conclusion" != "success" ]; then
    fail "$name" "run on $at concluded $conclusion"
    return
  fi

  untested="$(git rev-list --abbrev-commit "$commit..$sha" -- "${paths[@]}" | tr '\n' ' ')"
  if [ -n "$untested" ]; then
    fail "$name" "commits after $at touch watched paths but have no run: $untested"
    return
  fi
  pass "$name" "green on $at, nothing untested up to $short"
}

check_latest() {
  local name="$1" run status conclusion
  run="$(gh run list --branch master --workflow "$2" --limit 1 \
    --json status,conclusion --jq '.[] | [.status, (.conclusion // "")] | @tsv')" || {
    fail "$name" "gh run list failed"
    return
  }
  if [ -z "$run" ]; then
    fail "$name" "no master run yet; trigger it with workflow_dispatch"
    return
  fi
  IFS=$'\t' read -r status conclusion <<<"$run"
  if [ "$status" != "completed" ]; then
    fail "$name" "latest master run is still $status; wait for it to finish"
  elif [ "$conclusion" != "success" ]; then
    fail "$name" "latest master run concluded $conclusion"
  else
    pass "$name" "latest master run is green"
  fi
}

check_path_filtered "API CI" api-ci.yml
check_path_filtered "Web CI" web-ci.yml
check_latest "Security" security.yml

if [ "$failures" -gt 0 ]; then
  echo "ci-gate: $failures check(s) failed; do not deploy $short" >&2
  exit 1
fi
echo "ci-gate: $short may be deployed"
