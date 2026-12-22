#!/usr/bin/env bash
# Print a Markdown review guide for changes since the merge base.
# Usage: review-map.sh <base> [<head>]
set -euo pipefail
shopt -s extglob
export LC_ALL=C.UTF-8
trap 'echo "review-map failed at line $LINENO" >&2' ERR

root=$(git rev-parse --show-toplevel)
cd "$root"
base=$(git rev-parse --verify --end-of-options "${1:?base commit required}^{commit}")
head=$(git rev-parse --verify --end-of-options "${2-HEAD}^{commit}")
start=$(git merge-base "$base" "$head") || { echo "Cannot find merge base" >&2; exit 1; }
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Finish Git operations before printing anything. Never split paths on whitespace.
diff=(git diff --no-renames --ignore-submodules=none --no-ext-diff --no-textconv -z "$start" "$head")
"${diff[@]}" --name-status -- > "$tmp/status"
"${diff[@]}" --numstat -- > "$tmp/stats"
mod=0
pkg=0
while IFS= read -r -d '' status && IFS= read -r -d '' path; do
  printf '%s\0' "$path"
  case "$path" in
    backend/go.mod) mod=1 ;;
    frontend/package.json) pkg=1 ;;
  esac
done < "$tmp/status" > "$tmp/paths"
git check-attr --source="$base" -z --stdin linguist-generated < "$tmp/paths" > "$tmp/attrs"

# First match wins. Group indices follow the summary order.
groups=(細讀 看變更處 略讀 例行)
part='*([^/])' # A wildcard within one path component.
classify() {
  case "$path" in
    backend/migrations/*) group=0; category=migration; return ;;
    backend/internal/${part}/domain/*) group=0; category=domain; return ;;
    backend/internal/platform/application/usecase/permissions.go) group=0; category=權限矩陣; return ;;
    backend/internal/catalog/*) group=0; category=架構規則; return ;;
    docs/rules/*) group=0; category=業務規則; return ;;
    .github/*|scripts/ci/*|Makefile|mise.toml|.gitattributes|scripts/e2e.sh) group=0; category=CI; return ;;
    backend/.golangci.yml|frontend/eslint.config.js|frontend/scripts/*|api/vacuum.yaml|api/oasdiff-severity.txt)
      group=0; category='lint 與工具設定'; return ;;
    backend/sqlc.yaml|backend/internal/apigen/oapi-codegen.yaml|frontend/tsconfig${part}.json|frontend/angular.json|\
    frontend/playwright${part}.config.ts|frontend/orval.config.ts|frontend/.prettierrc)
      group=0; category='lint 與工具設定'; return ;;
    .claude/*|AGENTS.md|docs/agents/*) group=0; category='agent 設定'; return ;;
    backend/go.mod|frontend/package.json) group=0; category=相依套件清單; return ;;
    backend/go.sum|frontend/package-lock.json)
      group=0
      if [[ $path == backend/go.sum && $mod == 1 || $path == frontend/package-lock.json && $pkg == 1 ]]; then
        group=3
      fi
      category=鎖定檔; return ;;
    api/*) group=1; category=合約; return ;;
    __screenshots__/*|*/__screenshots__/*) group=1; category=截圖基準; return ;;
  esac
  if [[ $attr == true || $attr == set ]]; then
    group=3; category=產生檔; return
  fi
  case "$path" in
    *_test.go|*.spec.ts|*.test.ts|*.test.mjs|*.e2e.ts|*.shots.ts|testdata/*|*/testdata/*|frontend/e2e/*)
      case "$status" in
        A) group=3; category=新增的測試檔 ;;
        D) group=1; category=既有測試被刪除 ;;
        *) if [[ $del == 0 ]]; then
             group=2; category=既有測試，只有新增行
           else
             group=1; category=既有測試，有刪改行
           fi ;;
      esac ;;
    backend/internal/${part}/application/*) group=2; category=application ;;
    backend/internal/${part}/infrastructure/postgres/queries/${part}.sql) group=2; category='SQL 查詢' ;;
    docs/*|*.md) group=3; category=文件 ;;
    *) group=2; category=其餘 ;;
  esac
}

# Keep plain paths readable. Isolate Markdown syntax in a single inline code span.
display() {
  local name=$1 plain=/$1
  plain=${plain//\/__screenshots__\//\/shots/}
  if [[ $plain =~ ^[[:alnum:]./_-]+$ && ! $plain =~ [^[:alnum:]]_|_([^[:alnum:]]|$) &&
        ${plain,,} != *www.* && $name != ---* ]]; then
    printf '%s' "$name"
  else
    if [[ $name =~ [[:cntrl:]] ]]; then printf -v name '%q' "$name"; fi
    printf '` %s `' "${name//\`/%60}"
  fi
}

files=(0 0 0 0)
lines=(0 0 0 0)
generated=0
while IFS= read -r -d '' status && IFS= read -r -d '' path; do
  IFS= read -r -d '' stat <&3
  IFS= read -r -d '' source <&4
  IFS= read -r -d '' key <&4
  IFS= read -r -d '' attr <&4
  add=${stat%%$'\t'*}
  rest=${stat#*$'\t'}
  del=${rest%%$'\t'*}
  if [[ $source != "$path" || ${rest#*$'\t'} != "$path" || $key != linguist-generated ]]; then
    echo 'Inconsistent Git output' >&2
    exit 1
  fi
  classify
  if [[ $add == - ]]; then add=0; del=0; fi
  files[group]=$((files[group] + 1))
  lines[group]=$((lines[group] + add + del))
  if [[ $category == 產生檔 ]]; then
    generated=$((generated + 1))
  else
    printf -- '- %s %s +%d -%d\n' "$(display "$path")" "$category" "$add" "$del" >> "$tmp/$group"
  fi
done < "$tmp/status" 3< "$tmp/stats" 4< "$tmp/attrs"

if (( generated )); then printf -- '- 產生檔 %d 檔\n' "$generated" >> "$tmp/3"; fi
summary=()
for i in "${!groups[@]}"; do
  summary+=("${groups[i]} ${files[i]} 檔 ${lines[i]} 行")
done
printf '%s | %s | %s | %s\n' "${summary[@]}"
for i in "${!groups[@]}"; do
  (( files[i] )) || continue
  if (( i < 2 )); then
    printf '\n### %s\n\n' "${groups[i]}"
  else
    printf '\n<details><summary>%s</summary>\n\n' "${groups[i]}"
  fi
  cat "$tmp/$i"
  if (( i >= 2 )); then echo '</details>'; fi
done
