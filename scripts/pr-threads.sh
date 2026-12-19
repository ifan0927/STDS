#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 || ! $1 =~ ^[1-9][0-9]*$ ]]; then
	echo "Usage: make pr-threads PR=<number>" >&2
	exit 2
fi

pull_request_number=$1
repository_name=$(gh repo view --json nameWithOwner --jq '.nameWithOwner')
owner=${repository_name%%/*}
repository=${repository_name#*/}

threads_query='
query($owner: String!, $name: String!, $number: Int!, $endCursor: String) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      reviewThreads(first: 100, after: $endCursor) {
        nodes {
          id
          isResolved
          path
          line
          originalLine
        }
        pageInfo { hasNextPage endCursor }
      }
    }
  }
}
'

comments_query='
query($threadId: ID!, $endCursor: String) {
  node(id: $threadId) {
    ... on PullRequestReviewThread {
      comments(first: 100, after: $endCursor) {
        nodes {
          databaseId
          author { login }
          body
        }
        pageInfo { hasNextPage endCursor }
      }
    }
  }
}
'

threads=$(gh api graphql --paginate \
	-F "owner=$owner" \
	-F "name=$repository" \
	-F "number=$pull_request_number" \
	-f "query=$threads_query" \
	--jq '.data.repository.pullRequest.reviewThreads.nodes[] | select(.isResolved == false) | [.id, .path, ((.line // .originalLine // "unknown") | tostring)] | @tsv')

if [[ -z $threads ]]; then
	printf 'No unresolved review threads on PR #%s.\n' "$pull_request_number"
	exit 0
fi

while IFS=$'\t' read -r thread_id path line; do
	[[ -n $thread_id ]] || continue
	printf '%s:%s\n' "$path" "$line"
	gh api graphql --paginate \
		-F "threadId=$thread_id" \
		-f "query=$comments_query" \
		--jq '[.data.node.comments.nodes[] | "  database id: \(.databaseId)\n  author: \(.author.login // "[deleted]")\n  body:\n" + (.body | split("\n") | map("    | " + .) | join("\n"))] | join("\n  ---\n")'
	printf '\n'
done <<< "$threads"
