#!/usr/bin/env bash
# Fail if the PR adds skipped tests (Go t.Skip*, Vitest/Jasmine/Playwright skip forms).
# Usage: no-new-skips.sh <base-commit>
set -euo pipefail

base="${1:?base commit required}"
pattern='(\bt\.Skip(f|Now)?\(|\b(it|test|describe)\.skip\b|\b(xit|xdescribe|xtest)\(|\.skip\()'

added=$(git diff -U0 "$base"...HEAD -- '*_test.go' '*.spec.ts' '*.test.ts' '*.e2e.ts' '*.test.mjs' \
  | grep -E '^\+[^+]' | grep -E "$pattern" || true)
if [[ -n "$added" ]]; then
  echo "::error::Do not add skipped tests. Fix the test or the implementation instead."
  echo "$added"
  exit 1
fi
echo "no-new-skips: ok"
