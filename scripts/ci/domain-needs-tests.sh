#!/usr/bin/env bash
# Fail if non-test Go files under a module's domain/ layer change without any
# test change under the same domain/ directory.
# Usage: domain-needs-tests.sh <base-commit>
set -euo pipefail

base="${1:?base commit required}"
files=$(git diff --name-only --diff-filter=AMR "$base"...HEAD -- 'backend/internal/*/domain/*')

missing=()
for dir in $(grep -E '\.go$' <<<"$files" | grep -v '_test\.go$' | sed -E 's#(backend/internal/[^/]+/domain)/.*#\1#' | sort -u); do
  grep -qE "^$dir/.*_test\.go$" <<<"$files" || missing+=("$dir")
done

if (( ${#missing[@]} > 0 )); then
  echo "::error::Domain code changed without test changes in: ${missing[*]}"
  exit 1
fi
echo "domain-needs-tests: ok"
