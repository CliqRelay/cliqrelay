# Issue tracker: Local markdown

Issues and specs for this repo live as markdown files under `.scratch/<feature>/`. There is no forge CLI — read and write files directly.

## Conventions

- **Layout**: one folder per feature, `.scratch/<feature>/`, holding a `spec.md` (the originating spec, if any) and an `issues/` folder with one file per ticket: `.scratch/<feature>/issues/<NN>-<slug>.md` (`NN` zero-padded, sequential within the feature).
- **Ticket shape**: H1 title, a `Status:` line (`open` / `closed`), the body describing the work, and acceptance criteria where the spec has them. Append discussion under a `## Comments` heading instead of rewriting history.
- **Read a ticket**: open its file by path. Tickets are referenced by path or by their `<feature>/issues/<NN>-<slug>` id, never by a global number.
- **Create a ticket**: pick the next `NN` in the feature's `issues/` folder and write the file with `Status: open`.
- **Close a ticket**: set `Status: closed` and append a `## Comments` entry explaining why.
- **Find tickets**: list `.scratch/<feature>/issues/` and grep `Status:` lines; commit/PR references to tickets use the path or `<NN>-<slug>` id.

## When a skill says "publish to the issue tracker"

Create the ticket file under the relevant feature's `issues/` folder (creating the feature folder and `spec.md` first if needed).

## When a skill says "fetch the relevant ticket"

Read the ticket file named in the spec, plan, or commit reference.
