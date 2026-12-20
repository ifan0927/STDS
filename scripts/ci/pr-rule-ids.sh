#!/usr/bin/env bash
# Fail unless the PR description names the business rules it touches: its
# section 涉及的規則編號 holds either 無 or IDs of rules in docs/rules
# (docs/adr/0025), and nothing else. The description is untrusted input.
# Usage, from the repository root: PR_BODY=<description> pr-rule-ids.sh
set -euo pipefail
set -f # a description may hold *, which must not expand to file names

section='涉及的規則編號'
body=${PR_BODY?set PR_BODY to the pull request description}
fail() {
  echo "::error::PR description, section \"## $section\": $1 Write 無, or only rule IDs such as LEASE-001 (docs/adr/0025)."
  exit 1
}

# The web editor sends CRLF. Drop code blocks and HTML comments, but not a
# comment marker quoted as inline code.
body=$(perl -0777 -pe 's/\r//g;
  s/^ {0,3}(```|~~~).*?(?:^ {0,3}\1[^\n]*$|\z)|(`[^`\n]+`)|<!--.*?(?:-->|\z)/$2 \/\/ ""/gmse' <<<"$body")

heading="^##[[:space:]]+$section[[:space:]]*\$"
grep -qE "$heading" <<<"$body" || fail 'the section is missing.'
content=$(awk -v heading="$heading" '/^#+[ \t]/ { on = $0 ~ heading; next } on' <<<"$body")
for separator in '`' ',' '，' '、' '　'; do
  content=${content//"$separator"/ }
done

none=0
ids=()
for word in $content; do
  case $word in
    -|'*'|+) ;; # list markers
    無) none=1 ;;
    *)
      [[ $word =~ ^(PLAT|BILL|LEASE|SCRIV)-[0-9]{3}$ ]] || fail "\"$word\" is neither 無 nor a rule ID."
      ids+=("$word") ;;
  esac
done
(( none + ${#ids[@]} > 0 )) || fail 'the section is empty.'
(( none == 0 || ${#ids[@]} == 0 )) || fail '無 stands next to rule IDs.'
for id in ${ids[@]+"${ids[@]}"}; do
  grep -rqE --include='*.md' "^#{1,6}[[:space:]]+$id +[^[:space:]]" docs/rules || fail "docs/rules has no rule $id."
done
echo "pr-rule-ids: ok"
