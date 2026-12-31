#!/usr/bin/env bash
# Fail if the PR adds more than CODE_LIMIT lines outside tests, or more than
# TEST_LIMIT lines of tests. Only added lines count, so moved code counts once.
# Files marked linguist-generated in .gitattributes are excluded.
# Usage: pr-diff-size.sh <base-commit> [code-limit] [test-limit]
set -euo pipefail

base="${1:?base commit required}"
code_limit="${2:-450}"
test_limit="${3:-700}"
code=0
tests=0

while IFS=$'\t' read -r -d '' added _ path; do
  if [[ -z "$path" ]]; then # a rename: the old and new paths follow
    IFS= read -r -d '' _
    IFS= read -r -d '' path
  fi
  [[ "$added" == "-" ]] && continue # binary
  if [[ "$(git check-attr linguist-generated -- "$path" | awk '{print $NF}')" == "true" ]]; then
    continue
  fi
  case "$path" in
    # The test files of review-map.sh, plus the frontend test helpers.
    *_test.go|*.spec.ts|*.test.ts|*.test.mjs|*.e2e.ts|*.shots.ts|testdata/*|*/testdata/*|frontend/e2e/*|frontend/src/testing/*)
      tests=$((tests + added)) ;;
    *) code=$((code + added)) ;;
  esac
done < <(git diff --numstat -z "$base"...HEAD)

echo "pr-diff-size: added $code code lines (limit $code_limit) and $tests test lines (limit $test_limit), generated files excluded"
failed=0
if (( code > code_limit )); then
  echo "::error::PR adds $code lines outside tests, over the $code_limit-line limit. Split it into smaller PRs."
  failed=1
fi
if (( tests > test_limit )); then
  echo "::error::PR adds $tests lines of tests, over the $test_limit-line limit. Split it into smaller PRs."
  failed=1
fi
exit "$failed"
