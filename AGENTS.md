# AGENTS.md

For agents working in this repository. Only what cannot be read from the code or CI; for commands see `README.md` and `make help`.

## How to work

- Talk to the reviewer and write documents in Traditional Chinese. Identifiers, code comments and commit messages are in English.
- Do not cite work item numbers such as 6.3 in commit messages.
- Do only the item you were given. No refactoring on the side, no wider scope.
- Ask when unsure, above all about business rules. Do not guess.
- Work that is out of scope, or that must wait for a design or business decision, goes in `docs/deferred.md`: add a line with its trigger. The diff shows it, so do not repeat it in the pull request description. Do not do it on the side.
- When a pull request resolves an entry in `docs/deferred.md`, delete that line in the same pull request.
- Write the pull request description with the sections of `.github/pull_request_template.md`; `gh pr create --body` does not fill them in. CI checks the rule IDs.
- If the same problem is still unsolved after three attempts, stop and explain.
- The de-identified sample in the private repository `stds_old` may be read. If you come across personal data left in it, do not copy it into an issue, pull request or commit; tell the reviewer.
- Build new business features the way parties are built: backend in `backend/internal/leasing/` (one method per use case, as in `application/parties.go`), frontend forms in `frontend/src/app/pages/properties/property-form/`.
- Before changing a screen, read `.claude/skills/stds-ui-layout/SKILL.md`.
- Architecture decisions are in `docs/adr/`. To change one, add a new ADR; do not rewrite an old one. Read an ADR from the top through 「決定」; read the rest only when you need the reason or the checks.

## Tests first for hard backend issues

Use this process only when the issue's tier is `hard`, it lists rule IDs, and it is a backend issue. Do every other issue in one go.

1. Commit only the tests. Run the checks required under Commands before pushing. Only failures caused by the missing implementation are expected on this tests-only push.
2. Push and open a draft PR. List the checks you expect to fail under CI 未涵蓋的驗證, and any that were skipped because an earlier step failed.
3. Stop and wait for the human reviewer (the repository owner) to review the tests. Only the owner can approve them. Start implementation only after approval.
4. If an approved test needs to change, follow the stop-and-report rule under Protected paths.
5. All checks must pass before you mark the PR ready for review.

Reconsider this process at the retrospective at the end of each feature block.

## Prototype walkthrough

For frontend issues marked 「原型走查」, follow [ADR 0005](docs/adr/0005-HTTP-與-OpenAPI-工具鏈.md) in stages as an exception to "in one go" above.

1. Build the prototype with real pages and fixed data. The owner must see that data when opening the app started by `make dev`; data only in test fixtures is not enough. List the address of each case in the pull request description. Run the checks required under Commands before pushing. During the walkthrough you may push to the draft PR even if checks fail.
2. Push and open a draft PR. List the checks you expect to fail under CI 未涵蓋的驗證, and any that were skipped because an earlier step failed.
3. Stop and wait for the human reviewer (the repository owner) to walk through the prototype. Only the owner can declare the walkthrough passed. Do not write the OpenAPI contract before then.
4. Once it passes, stop and wait for the same story's backend PR to merge with the contract and implementation.
5. Resume the same draft PR, connect the generated client and remove the walkthrough data. All checks must pass before you mark the PR ready for review.

## Commands

- Run `make check` and `make pr-check` before pushing.
- `make check` and `make ui-shots` run only the frontend tests and screenshots your change can affect; CI runs all of them. Add `FULL=1` only to reproduce a CI failure.
- When the change touches backend/ or backend/migrations/, also run `make test` before pushing. Do not run it at the same time as `make check`: tests can time out under the load.
- After changing `api/openapi.yaml`, SQL queries or migrations, run `make generate` and commit the generated files with the change.
- Run `make ui-shots` from the repository root as a command on its own. Details: the skill's `references/screenshot-loop.md`.
- `make test`, `make e2e`, `make db-reset` and `make generate` share one local database. Never run them in two worktrees at once.

## Protected paths

`.github/CODEOWNERS` is the list: business rules, test files, domain layers, migrations, OpenAPI, the permission matrix, CI and lint settings, dependency manifests, and agent settings (`.claude/`, `docs/agents/`, this file). The reviewer must approve any pull request that touches one.

- Change one only when the item needs it. In the pull request description, give the reason for every file CI lists under 細讀.
- If implementation turns out to need a change to a test the reviewer already approved, a business rule or a merged migration, stop and report it first.
- Never edit a merged migration. Add a new one.

## Never

- Push to `dev`, merge a PR, or deploy to production.
- Read `.env`, credentials or real data files; connect to the production database.
- Delete a test, loosen an assertion or add a skip to make CI pass.
- Put a secret in code, settings or a commit.

## Working with other agents

- One work item or story at a time.
- When a coordinator delegates to you, do not start other agents.
- When a coordinator delegates to you, nobody can answer a question while you work. On a routine point, take the narrower option. If the answer would change a business rule or the scope, do not guess: stop there. In both cases, list your open questions and assumptions in your final reply, for the coordinator to settle.
- A coordinator started by the dispatcher follows `docs/agents/coordinator.md`.
- Either Claude Code or Codex may implement. The reviewer is always the other vendor's model, in a new session. It works in the same checkout, only while the implementer is idle; it reports findings and changes nothing.
- Review checks the change against the rule IDs and the API contract; look for missed edge cases, tests that do not verify what they claim, and business logic in the frontend. No style comments.
- Read unresolved review comments with `make pr-threads PR=<number>`. Reply in the same thread with `gh api repos/ifan0927/STDS/pulls/<number>/comments/<comment id>/replies -f body='...'`; do not post a new top-level comment. Do not resolve review threads yourself; leave resolution to the reviewer.
- This file sets no sandbox: each machine decides its own isolation. Nothing here is a permission to read secrets or to work outside the repository.
- After each work item, stop. Do not pick up the next one yourself: the dispatcher or the owner decides what runs next.
