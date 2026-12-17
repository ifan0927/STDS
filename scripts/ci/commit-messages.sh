#!/usr/bin/env bash
# Fail if any non-merge commit in BASE..HEAD breaks the commit message rules:
#   - subject is "<type>(<scope>): <subject>", at most 72 characters
#   - the whole message is ASCII (English only)
# Usage: commit-messages.sh <base-commit>
set -euo pipefail

base="${1:?base commit required}"
types='feat|fix|refactor|test|docs|chore|ci|build|perf'
subject_re="^($types)\([a-z0-9][a-z0-9/-]*\)!?: [^ ].*$"
failed=0

for sha in $(git rev-list --no-merges "$base"..HEAD); do
  subject=$(git log -1 --format=%s "$sha")
  problems=()
  [[ "$subject" =~ $subject_re ]] || problems+=("subject must match <type>(<scope>): <subject>, type one of: ${types//|/, }")
  (( ${#subject} <= 72 )) || problems+=("subject is ${#subject} characters (max 72)")
  if git log -1 --format=%B "$sha" | LC_ALL=C grep -q '[^[:print:][:space:]]'; then
    problems+=("message must be English (ASCII only)")
  fi
  if (( ${#problems[@]} > 0 )); then
    failed=1
    echo "::error::${sha:0:7} \"$subject\""
    printf '  - %s\n' "${problems[@]}"
  fi
done

(( failed == 0 )) && echo "commit-messages: ok"
exit "$failed"
