#!/usr/bin/env python3
"""Print unresolved review threads for a pull request."""

from __future__ import annotations

import json
import subprocess
import sys
from typing import Any


THREADS_QUERY = """
query($owner: String!, $name: String!, $number: Int!, $cursor: String) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      reviewThreads(first: 100, after: $cursor) {
        nodes {
          id
          isResolved
          path
          line
          originalLine
          comments(first: 100) {
            nodes {
              databaseId
              author { login }
              body
            }
            pageInfo { hasNextPage endCursor }
          }
        }
        pageInfo { hasNextPage endCursor }
      }
    }
  }
}
"""

COMMENTS_QUERY = """
query($threadId: ID!, $cursor: String) {
  node(id: $threadId) {
    ... on PullRequestReviewThread {
      comments(first: 100, after: $cursor) {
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
"""


def graphql(query: str, variables: dict[str, str | int]) -> dict[str, Any]:
    command = ["gh", "api", "graphql", "-f", f"query={query}"]
    for name, value in variables.items():
        flag = "-F" if isinstance(value, int) else "-f"
        command.extend([flag, f"{name}={value}"])

    result = subprocess.run(command, check=True, capture_output=True, text=True)
    response = json.loads(result.stdout)
    if response.get("errors"):
        details = "; ".join(error.get("message", "GraphQL request failed") for error in response["errors"])
        raise RuntimeError(details)
    return response["data"]


def all_comments(thread: dict[str, Any]) -> list[dict[str, Any]]:
    comments = list(thread["comments"]["nodes"])
    page_info = thread["comments"]["pageInfo"]
    cursor = page_info["endCursor"]

    while page_info["hasNextPage"]:
        data = graphql(COMMENTS_QUERY, {"threadId": thread["id"], "cursor": cursor})
        connection = data["node"]["comments"]
        comments.extend(connection["nodes"])
        page_info = connection["pageInfo"]
        cursor = page_info["endCursor"]

    return comments


def unresolved_threads(owner: str, repository: str, number: int) -> list[dict[str, Any]]:
    threads: list[dict[str, Any]] = []
    cursor: str | None = None

    while True:
        variables: dict[str, str | int] = {
            "owner": owner,
            "name": repository,
            "number": number,
        }
        if cursor is not None:
            variables["cursor"] = cursor
        data = graphql(THREADS_QUERY, variables)
        pull_request = data["repository"]["pullRequest"]
        if pull_request is None:
            raise RuntimeError(f"Pull request #{number} was not found in {owner}/{repository}.")

        connection = pull_request["reviewThreads"]
        threads.extend(thread for thread in connection["nodes"] if not thread["isResolved"])
        page_info = connection["pageInfo"]
        if not page_info["hasNextPage"]:
            break
        cursor = page_info["endCursor"]

    return threads


def print_threads(threads: list[dict[str, Any]], number: int) -> None:
    if not threads:
        print(f"No unresolved review threads on PR #{number}.")
        return

    for thread_index, thread in enumerate(threads):
        if thread_index:
            print()
        line = thread["line"] if thread["line"] is not None else thread["originalLine"]
        line_text = str(line) if line is not None else "unknown"
        print(f"{thread['path']}:{line_text}")

        for comment_index, comment in enumerate(all_comments(thread)):
            if comment_index:
                print("  ---")
            author = comment["author"]["login"] if comment["author"] else "[deleted]"
            print(f"  database id: {comment['databaseId']}")
            print(f"  author: {author}")
            print("  body:")
            for body_line in comment["body"].split("\n"):
                print(f"    | {body_line}")


def main() -> int:
    if len(sys.argv) != 2 or not sys.argv[1].isdecimal() or int(sys.argv[1]) < 1:
        print("Usage: make pr-threads PR=<number>", file=sys.stderr)
        return 2

    number = int(sys.argv[1])
    try:
        repository_name = subprocess.run(
            ["gh", "repo", "view", "--json", "nameWithOwner", "--jq", ".nameWithOwner"],
            check=True,
            capture_output=True,
            text=True,
        ).stdout.strip()
        owner, repository = repository_name.split("/", 1)
        threads = unresolved_threads(owner, repository, number)
        print_threads(threads, number)
    except (subprocess.CalledProcessError, RuntimeError, KeyError, TypeError, ValueError) as error:
        detail = error.stderr.strip() if isinstance(error, subprocess.CalledProcessError) else str(error)
        print(f"pr-threads: {detail}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
