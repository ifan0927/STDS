#!/usr/bin/env bash
# Fail if HEAD makes a breaking change to api/openapi.yaml that is not listed in
# api/acknowledged-breaking-changes.txt. The comparison starts at the merge base,
# so changes made only on the base branch do not count. To accept a change, add
# the line this script prints for it.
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

fail() {
  echo "::error::Could not compare the contracts: $1"
  exit 1
}

# Without an explicit config, oasdiff takes settings that can hide changes from
# .oasdiff.* in its working directory or from OASDIFF_CONFIG.
: >"$work/config.yaml"
oasdiff() {
  (cd "$root/backend" && go tool oasdiff "$@" --config "$work/config.yaml")
}

from="$(git merge-base "$base" HEAD)" || fail "no merge base with $base"
git show "$from:api/openapi.yaml" >"$work/base.yaml" || fail "no contract at $from"
git show HEAD:api/openapi.yaml >"$work/head.yaml" || fail "no contract at HEAD"
git show HEAD:api/acknowledged-breaking-changes.txt >"$work/acknowledged.txt" || fail "no acknowledged list at HEAD"

# oasdiff reads an empty or non-OpenAPI base as a contract without endpoints.
for side in base head; do
  oasdiff validate "$work/$side.yaml" >"$work/report.txt" 2>&1 || {
    cat "$work/report.txt"
    fail "the $side contract did not pass oasdiff validate"
  }
done

status=0
oasdiff breaking "$work/base.yaml" "$work/head.yaml" --fail-on WARN --stability-level draft \
  --severity-levels "$root/api/oasdiff-severity.txt" \
  --err-ignore "$work/acknowledged.txt" --warn-ignore "$work/acknowledged.txt" \
  --format singleline --color never >"$work/report.txt" || status=$?
if ((status == 1)) && [[ -s "$work/report.txt" ]]; then
  echo "::error::Breaking contract changes. To accept them, add these lines to api/acknowledged-breaking-changes.txt:"
  # Drop the summary and reduce "error at <file>, in API <change> [<id>]. " to <change>.
  sed -E '1d; /^$/d; s/^(error|warning)( at [^,]*)?, in (API )?(.*) \[[a-z0-9-]+\]\. .*$/\4/' "$work/report.txt"
  exit 1
fi
((status == 0)) || fail "oasdiff exited with $status"
echo "contract-breaking: ok"
