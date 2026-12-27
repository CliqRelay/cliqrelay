# Domain Docs

How agents should consume this repo's domain documentation when exploring or reviewing the codebase.

## Before exploring, read these

- **`GLOSSARY.md`** at the repo root — definitions of domain terms. If instead a **`GLOSSARY-MAP.md`** exists at the root, the repo is multi-context: it points at one `GLOSSARY.md` per context, so read each one relevant to the topic.
- **`docs/adr/`** — ADRs that touch the area you are about to work in or review. In a multi-context repo, also check `src/<context>/docs/adr/` for context-scoped decisions.

If either doesn't exist, **proceed silently**. Don't flag the absence and don't suggest creating them upfront; they are created when a term or decision is actually resolved during planning or design work.

## Use the glossary's vocabulary

When your output names a domain concept (in an issue title, a review finding, a test name), use the term as defined in `GLOSSARY.md`. Don't drift to synonyms the glossary explicitly avoids.

If the concept you need isn't in the glossary yet, that's a signal: either you're inventing language the project doesn't use (reconsider) or there's a real gap (note it).

## Flag ADR conflicts

If the work or a diff contradicts an existing ADR, surface it explicitly rather than silently overriding:

> _Contradicts ADR-0007 (event-sourced orders), but worth reopening because…_
