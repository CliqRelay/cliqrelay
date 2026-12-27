# Issue tracker: GitLab

Issues and specs for this repo live as GitLab issues. Use the `glab` CLI for all operations, run from inside the clone so it infers the project from `git remote -v`. If there is any doubt about which project `glab` resolved, check `glab repo view` before reading or writing.

## Conventions

- **Read an issue**: `glab issue view <iid> --output json` (fields: `iid`, `title`, `description`, `labels`, `state`).
- **Read a merge request**: `glab mr view <iid> --output json`, and `glab mr diff <iid>` for the diff.
- **List issues**: `glab issue list --output json` with `--label` / `--state` filters as needed.
- **Create an issue**: `glab issue create --title "..." --description "..."` — use a heredoc for multi-line descriptions.
- **Comment on an issue**: `glab issue note <iid> --message "..."`
- **Apply / remove labels**: `glab issue update <iid> --label "..."` / `--unlabel "..."`
- **Close**: `glab issue close <iid>` (comment first if an explanation is warranted).

GitLab keeps separate number spaces for issues (`#42`) and merge requests (`!42`). Resolve each from its own namespace, not by trial and error across both.

## When a skill says "publish to the issue tracker"

Create a GitLab issue.

## When a skill says "fetch the relevant ticket"

Read it as in **Read an issue** above.
