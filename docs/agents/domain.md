# Domain Docs

How agents should consume this repo's domain documentation when exploring or reviewing the codebase. This repo is single-context: one glossary and one ADR folder at the root.

## Before exploring, read these

- **`GLOSSARY.md`** at the repo root — definitions of domain terms.
- **`docs/adr/`** — ADRs that touch the area you are about to work in or review.

If either doesn't exist, **proceed silently**. Don't flag the absence and don't suggest creating them upfront; they are created when a term or decision is actually resolved during planning or design work.

## Use the glossary's vocabulary

When your output names a domain concept (in an issue title, a review finding, a test name), use the term as defined in `GLOSSARY.md`. Don't drift to synonyms the glossary explicitly avoids.

If the concept you need isn't in the glossary yet, that's a signal: either you're inventing language the project doesn't use (reconsider) or there's a real gap (note it).

## Flag ADR conflicts

If the work or a diff contradicts an existing ADR, surface it explicitly rather than silently overriding:

> _Contradicts ADR-0007 (event-sourced orders), but worth reopening because…_
