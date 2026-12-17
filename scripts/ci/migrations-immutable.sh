#!/usr/bin/env bash
# Fail if any migration that exists in BASE was modified, renamed, or deleted.
# Usage: migrations-immutable.sh <base-commit>
set -euo pipefail

base="${1:?base commit required}"
if [[ "$base" =~ ^0+$ ]] || ! git cat-file -e "$base^{commit}" 2>/dev/null; then
  echo "migrations-immutable: no usable base commit ($base), skipping"
  exit 0
fi

changed=$(git diff --name-status --diff-filter=MDR "$base" HEAD -- backend/migrations/ \
  | grep -v '\.gitkeep$' || true)
if [[ -n "$changed" ]]; then
  echo "::error::Merged migrations must not be modified, renamed, or deleted. Add a new migration instead."
  echo "$changed"
  exit 1
fi
echo "migrations-immutable: ok"
