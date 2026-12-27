---
name: code-review
description: 'Review the changes since a fixed point (commit, branch, tag, PR/MR, or merge-base) along two axes: Standards (does the change follow the repo''s documented coding standards?) and Spec (does it implement what the originating issue, PR/MR, or plan asked for?). Runs both reviews in parallel sub-agents and reports them side by side. Use when the user wants a branch, PR/MR, or work-in-progress changes reviewed, or asks to "review since X".'
---

Two-axis review of the changes since a fixed point the user supplies:

- **Standards**: does the change conform to this repo's documented coding standards?
- **Spec**: does it faithfully implement the originating issue, PR/MR, or plan?

Both axes run as **parallel sub-agents** so they don't pollute each other's context, then this skill aggregates their findings. Start every sub-agent with a fresh context window. Sub-agents are read-only: they report findings, they do not edit code or post comments on the forge unless the user explicitly asked for that.

## Repo config (once per repo, inline)

The Spec axis fetches issues via `docs/agents/issue-tracker.md`. If that file exists, skip this section.

If it doesn't, scaffold it now. This is prompt-driven, not a script: explore, present what you found, confirm with the user, then write.

**Explore** — read whatever exists, don't assume: `git remote -v` (which forge and repo?), the repo's agent instruction file (`AGENTS.md` or `CLAUDE.md` at the root — does either exist, and is there already an `## Agent skills` section?), `GLOSSARY.md` / `GLOSSARY-MAP.md`, `docs/adr/`, `.scratch/` (a local-markdown tracker already in use?), and any skills folder (e.g. `.agents/skills/`) whose conventions the review should later treat as standards.

**Present findings, then ask** where issues live for this repo, leading with the recommended answer based on the remote: GitHub issues via `gh`, GitLab issues via `glab`, local markdown files under `.scratch/<feature>/`, or Other (ask the user to describe the workflow in a paragraph). If the user picks a forge with no matching remote, get the repo URL, wire it up (`git remote add origin <url>`), and confirm the CLI resolves the repo (`gh repo view` / `glab repo view`) before going further; if it can't, stop and say what's missing.

**Confirm, then write.** Show a draft of the `### Issue tracker` / `### Domain docs` pointers and the `docs/agents/` file contents; let the user edit before writing. Add the pointers under `## Agent Skills` in the existing agent file (`AGENTS.md` if it exists, else `CLAUDE.md`; if neither exists, ask which to create — never create one when the other exists, and update an existing block in place rather than duplicating it). Write the docs from the seed templates in this skill folder: [issue-tracker-github.md](./issue-tracker-github.md), [issue-tracker-gitlab.md](./issue-tracker-gitlab.md), [issue-tracker-local.md](./issue-tracker-local.md), [domain.md](./domain.md). For an Other tracker, write `docs/agents/issue-tracker.md` from scratch from the user's description.

When done, tell the user setup is complete and that `docs/agents/*.md` can be edited directly later; re-running this section is only needed to switch trackers or restart.

## Process

### 1. Pin the fixed point

Whatever the user said is the fixed point: a commit SHA, branch name, tag, `main`, `HEAD~5`, or a PR/MR number or URL. If they didn't specify one, ask for it.

For a branch/commit fixed point: the diff is `git diff --merge-base <fixed-point>` plus untracked files (`git ls-files --others --exclude-standard`); list commits with `git log <fixed-point>..HEAD --oneline`. For a PR/MR: use the forge CLI from `docs/agents/issue-tracker.md` (`gh pr view/diff`, `glab mr view/diff`, or the local files) instead.

Before going further, confirm the fixed point resolves (`git rev-parse <fixed-point>`) and the diff is non-empty. A bad ref or empty diff should fail here, not inside two parallel sub-agents.

### 2. Identify the spec source

Look for what the change was supposed to do, in this order:

1. The issue linked from the PR/MR, or issue references in commit messages (`#123`, `Closes #45`, GitLab `!67`), fetched via the workflow in `docs/agents/issue-tracker.md`.
2. A plan or handoff the user points to, or a path passed as an argument.
3. A spec file under `docs/`, `specs/`, or `.scratch/` matching the branch name or feature.

If nothing is found, ask the user where the spec is. If they say there isn't one, the Spec sub-agent is skipped and the report says "no spec available".

### 3. Identify the standards sources

Search the repo for every file that documents how code should be written, and read the ones that exist:

- Agent/convention files at the root: `AGENTS.md`, `CLAUDE.md`, `CONTRIBUTING.md`, `CODING_STANDARDS.md`, and equivalents.
- Skill folders (e.g. `.agents/skills/**`), if present: load the skills relevant to the areas the diff touches (match by folder, name, and description) and treat them as standards sources alongside the files above.
- `docs/agents/domain.md`, when present, plus the glossary and ADR files it points to for the area under review — documented decisions there are standards a diff must not silently contradict.

Extract concrete rules from those sources and check the diff against them; do not apply invented style preferences. If the diff touches files the repo marks as generated (header comments, generator config), flag hand edits to generated output — the fix belongs in the source or regeneration step.

On top of the documented sources, the Standards axis carries a smell baseline: a fixed set of Fowler code smells (_Refactoring_, ch. 3) that applies even when a repo documents nothing. Two rules bind it: a documented repo standard always wins over the baseline, and every smell is a judgement call ("possible Feature Envy"), never a hard violation. Skip anything tooling already enforces (formatters, linters, type checkers).

- **Mysterious Name**: a name that doesn't reveal what it does or holds → rename it; if no honest name comes, the design's murky.
- **Duplicated Code**: the same logic shape in more than one hunk or file → extract the shared shape, call it from both.
- **Feature Envy**: a method reaching into another object's data more than its own → move the method onto the data it envies.
- **Data Clumps**: the same few fields or params always travelling together → bundle them into one type.
- **Primitive Obsession**: a primitive or string standing in for a domain concept → give the concept its own small type.
- **Repeated Switches**: the same switch/if-cascade on the same type recurs → replace with polymorphism or one shared map.
- **Shotgun Surgery**: one logical change forcing scattered edits across many files → gather what changes together into one module.
- **Divergent Change**: one file edited for several unrelated reasons → split so each module changes for one reason.
- **Speculative Generality**: abstraction, parameters, or hooks added for needs the spec doesn't have → delete it; inline back until a real need shows.
- **Message Chains**: long `a.b().c().d()` navigation the caller shouldn't depend on → hide the walk behind one method on the first object.
- **Middle Man**: a class or function that mostly just delegates onward → cut it, call the real target direct.
- **Refused Bequest**: a subclass or implementer ignoring most of what it inherits → drop the inheritance, use composition.

### 4. Spawn both sub-agents in parallel

Issue both sub-agent calls together, in the foreground, with fresh context windows, and aggregate the reports they return. If parallel sub-agents aren't available, run the two passes separately and keep the reports apart.

**Standards sub-agent prompt** should include:

- Both diff commands and the commit list (or the forge equivalent for a PR/MR).
- The standards-source files from step 3, **plus the smell baseline from step 3 pasted in full** (the sub-agent has no other access to it).
- The brief: "Report, per file/hunk where relevant, with file:line references: (a) every place the diff violates a documented standard — cite the standard (file + the rule); (b) any baseline smell you spot — name it and quote the hunk; (c) missing or misplaced tests, judged against the testing conventions in the standards sources. Distinguish hard violations from judgement calls: documented-standard breaches can be hard, baseline smells are always judgement calls, and a documented repo standard overrides the baseline. Skip anything tooling enforces. Read-only: do not edit files or post comments."

**Spec sub-agent prompt** should include:

- Both diff commands and the commit list (or the forge equivalent for a PR/MR).
- The path or fetched contents of the spec.
- The brief: "Report, with file:line references: (a) requirements the spec asked for that are missing or partial; (b) behaviour in the diff that wasn't asked for (scope creep); (c) requirements that look implemented but where the implementation looks wrong. Quote the spec line for each finding. Read-only: do not edit files or post comments."

If the spec is missing, skip the Spec sub-agent and note this in the final report.

### 5. Aggregate

Present the two reports under `## Standards` and `## Spec` headings, verbatim or lightly cleaned. Do **not** merge or rerank findings, because the two axes are deliberately separate (see _Why two axes_). If an axis has no findings, say so. Keep it concise: file:line, the problem, the fix.

End with a one-line summary: total findings per axis, and the worst issue _within each axis_ (if any). Don't pick a single winner across axes: that's the reranking the separation exists to prevent.

## Why two axes

A change can pass one axis and fail the other:

- Code that follows every standard but implements the wrong thing → **Standards pass, Spec fail.**
- Code that does exactly what the issue asked but breaks the project's conventions → **Spec pass, Standards fail.**

Reporting them separately stops one axis from masking the other.
