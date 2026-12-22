#!/usr/bin/env bash
# Fail if the PR changes more than LIMIT lines, excluding files marked
# linguist-generated in .gitattributes.
# Usage: pr-diff-size.sh <base-commit> [limit]
set -euo pipefail

base="${1:?base commit required}"
limit="${2:-500}"
total=0

while IFS=$'\t' read -r added deleted path; do
  [[ "$added" == "-" ]] && continue # binary
  if [[ "$(git check-attr linguist-generated -- "$path" | awk '{print $NF}')" == "true" ]]; then
    continue
  fi
  total=$((total + added + deleted))
done < <(git diff --numstat "$base"...HEAD)

echo "pr-diff-size: $total changed lines (limit $limit, generated files excluded)"
if (( total > limit )); then
  echo "::error::PR changes $total lines, over the $limit-line limit. Split it into smaller PRs."
  exit 1
fi
