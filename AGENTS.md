# AGENTS.md

This GitHub Action, written in Go, shows the state of pull requests in Asana.

Before you change what the action writes to Asana, read [docs/design.md](docs/design.md). It explains how the sync works and which limits are accepted.

## Checks

- `make test` runs all tests. Some of them create tasks in the maintainer's Asana workspace and fail without its `ASANA_TOKEN`.
- `SKIP_INTEGRATION_TEST=true make test` runs the rest without a token.
- `SKIP_INTEGRATION_TEST=true go test -run TestName ./...` runs a single test.
- `make lint` needs `golangci-lint`.

## Pitfalls

- `go.mod` replaces `asana-go` with a fork. Read the source of the fork, not of the original.
- `asana-go` leaves empty fields out of a request. An empty assignee does not unassign a task, and `IsPinned: false` does not unpin a comment.
- GitHub writes a review state in lower case in webhooks (`approved`) and in upper case in the reviews API (`APPROVED`).
- After you change the actions that a workflow uses, run `gh actions-lock` to update `.github/workflows/actions.lock`.

## Commits and releases

- Pull requests are squash-merged with the title as the commit message. Write the title as a Conventional Commit. Its type decides the next version: `fix:` is a patch, `feat:` is a minor, and `!` (as in `feat!:`) is a major version.
- release-please writes the changelog and the version. Do not edit `CHANGELOG.md`, `.release-please-manifest.json`, or the image version in `action.yml` by hand.
- Merging the release pull request publishes the Docker image and moves the major version tag that users follow.

## No internal information

This repository is public. Never put private information from your company or its customers in code, tests, docs, commit messages, pull requests, or issues. That includes the names of private repositories, internal URLs, and customer names. Describe a real case in general terms instead. Check before you commit or post, because removed text stays in the Git history and in the edit history on GitHub.
