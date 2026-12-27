# Issue tracker: GitHub

Issues and specs for this repo live as GitHub issues. Use the `gh` CLI for all operations, run from inside the clone so it infers the repo from `git remote -v`. If there is any doubt about which repo `gh` resolved (forks), check `gh repo view --json nameWithOwner` before reading or writing.

## Conventions

- **Read an issue**: `gh issue view <number> --json number,title,body,labels,comments`
- **Read a PR**: `gh pr view <number> --json number,title,body` (linked issues are referenced in the body/commits), and `gh pr diff <number>` for the diff.
- **List issues**: `gh issue list --state open --json number,title,body,labels --jq '[.[] | {number, title, body, labels: [.labels[].name]}]'` with `--label` / `--state` filters as needed.
- **Create an issue**: `gh issue create --title "..." --body "..."` — use a heredoc for multi-line bodies.
- **Comment on an issue**: `gh issue comment <number> --body "..."`
- **Apply / remove labels**: `gh issue edit <number> --add-label "..."` / `--remove-label "..."`
- **Close**: post the explanation with `gh issue comment <number> --body "..."`, then `gh issue close <number>`.

GitHub shares one number space across issues and PRs, so a bare `#42` may be either: resolve with `gh pr view 42` and fall back to `gh issue view 42`.

## When a skill says "publish to the issue tracker"

Create a GitHub issue.

## When a skill says "fetch the relevant ticket"

Read it as in **Read an issue** above.
