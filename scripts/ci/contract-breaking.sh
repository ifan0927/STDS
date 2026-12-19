#!/usr/bin/env bash
# Fail if HEAD breaks the contract at its merge base with BASE. To accept a change,
# add the exact line this script prints to api/acknowledged-breaking-changes.txt.
# Usage: contract-breaking.sh <base-commit>
set -euo pipefail

base="${1:?base commit required}"
if [[ "$base" =~ ^0+$ ]] || ! git cat-file -e "$base^{commit}" 2>/dev/null; then
  echo "contract-breaking: no usable base commit ($base), skipping"
  exit 0
fi

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
# An explicit empty config overrides .oasdiff.* in the working directory and OASDIFF_CONFIG.
touch "$work/config.yaml" "$work/report.txt"

fail() {
  cat "$work/report.txt"
  echo "::error::Could not compare the contracts: $1"
  exit 1
}

oasdiff() {
  (cd "$root/backend" && go tool oasdiff "$@" --config "$work/config.yaml")
}

from="$(git merge-base "$base" HEAD)" || fail "no merge base with $base"
git show "$from:api/openapi.yaml" >"$work/base.yaml" || fail "no contract at $from"
git show HEAD:api/openapi.yaml >"$work/head.yaml" || fail "no contract at HEAD"
git show HEAD:api/acknowledged-breaking-changes.txt >"$work/acknowledged.txt" || fail "no acknowledged list at HEAD"

# oasdiff reads an empty or non-OpenAPI base as a contract without endpoints.
for side in base head; do
  oasdiff validate "$work/$side.yaml" >"$work/report.txt" 2>&1 || fail "the $side contract did not pass oasdiff validate"
done

status=0
oasdiff breaking "$work/base.yaml" "$work/head.yaml" --fail-on WARN --stability-level draft \
  --severity-levels "$root/api/oasdiff-severity.txt" --format singleline --color never >"$work/report.txt" || status=$?
((status <= 1)) || fail "oasdiff exited with $status"
if ((status == 1)); then
  # Reduce "error at <file>, in API <change> [<id>]. " to <change>. Every line
  # after the summary must be one of the changes that the summary counts.
  sed -nE 's/^(error|warning)( at [^,]*)?, in (API )?(.*) \[[a-z0-9-]+\]\. .*$/\4/p' "$work/report.txt" >"$work/changes.txt"
  count="$(grep -c . "$work/changes.txt")" || true
  [[ "$(head -n 1 "$work/report.txt")" == "$count changes: "* ]] && ((count > 0 && $(grep -c . "$work/report.txt") == count + 1)) ||
    fail "the oasdiff report does not have one line for each change"
  # Only an identical line accepts a change. The ignore files of oasdiff would
  # also match part of a line, in any case. grep exits with 1 when nothing is left.
  unlisted="$(grep -Fxv -f "$work/acknowledged.txt" "$work/changes.txt" || (($? == 1)))" || fail "grep could not compare the list"
  if [[ -n "$unlisted" ]]; then
    printf '%s\n' "::error::Breaking contract changes. To accept them, add these lines to api/acknowledged-breaking-changes.txt:" "$unlisted"
    exit 1
  fi
fi
echo "contract-breaking: ok"
