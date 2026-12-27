# Project Guidelines

## Repository Layout

Turborepo manages this monorepo.

```
/apps
  /api        <-- Go backend API server
  /extension  <-- wxt.dev browser extension
  /web        <-- TanStack Start app
/packages
  /api-client     <-- TypeScript SDK for the API, generated with orval.dev
  /data-commons   <-- shared types and utilities
  /extensions-sdk <-- React slot/nav registry for building frontend extensions
...
```

## Tech Stack

| Area     | Tools                                                                                                                            |
| -------- | -------------------------------------------------------------------------------------------------------------------------------- |
| Monorepo | Turborepo                                                                                                                        |
| Frontend | pnpm, TanStack Start, React, TypeScript, Tailwind CSS, Shadcn UI, Zustand, TanStack Form, TanStack Query, Zod, Vitest, Storybook |
| Backend  | Go, Authula, PostgreSQL                                                                                                          |

## General Principles

- Respect existing patterns in the codebase.
- Prioritise readability and maintainability above all else.
- Avoid comments as they become outdated and need to be maintained alongside the code too. Make ALL code self-explanatory as much as possible. If comments are needed, only comment what cannot be explained by code.

## Agent Skills

Skills live in `.agents/skills/` and contain the playbooks to follow for each domain.

- `web` and `extension` projects → follow the **frontend** skills.
- `api` project → follow the **backend** skills.
- When in plan mode → follow the **productivity** skills.
- Always invoke and use the **don't waffle** skill by default when planning, summarising, writing documents, or writing pull request descriptions.

### Issue tracker

Issues and specs live as GitHub issues in `CliqRelay/cliqrelay`, accessed via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Domain docs

Single-context layout: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Frontend (TypeScript)

- Don't use `useMemo`, `useCallback` or similar memoisation hooks; the React compiler handles this.
- Place code by scope:
  - Shared across projects → `packages/data-commons/src/models/<domain>.ts` (e.g. `steps.ts`).
  - Project-specific → that project's `models` folder, in its own domain file (e.g. `apps/web/src/models/steps.ts`), exported from the folder's index.
  - This applies to types, Zod schemas, utilities — everything.
- Format every file you touch with `oxfmt`.
- Write component tests as Storybook stories run through Vitest, not plain React Testing Library.
- Reserve Playwright e2e tests (`apps/web/e2e`, run with `pnpm --filter web test:e2e`) for high-level critical journeys — auth, guide creation, publishing and similar. Everything below that belongs in component or unit tests.
- Always follow coding principles such as DRY (Don't Repeat Yourself) and KISS (Keep It Simple Stupid) to make sure the code stays clean and consistent. Instead of repeating logic such as handlers/events across components, move that logic into hooks instead and have components call them from there e.g. the logic within `handleStarToggle` can be moved into a hook and then the component that calls `handleStarToggle` will delegate the call to the hook whilst wrapping it with try/catch if needed.

`apps/extension`:

- Don't ever update `UserManifest.version` in the `wxt.config.ts` file. Leave it on v0.1.0

## Backend (Go)

- Use the existing `Makefile` targets rather than writing commands by hand.

## Pull Requests

When you raise or update a pull request, write the description in plain language for a human reviewer. Use the **don't waffle** skill.

Use this structure. Adapt the headings to the change:

```markdown
## What this does

<One or two short paragraphs. Say what the user or developer can now do. Say why these changes were made e.g. a bug fix, a task or a new feature was implemented.>

## Where to find it

- <The screen, page, command, or endpoint where the change appears.>

## Good to know

- <Defaults, warnings, and behaviour the reviewer should know. One point per bullet.>

## Not included yet

<What this change does not do. Write this only if this is a sub-PR of a bigger feature. Otherwise, omit this.>

## Checks

- <Tests and checks you ran, with the result. For example: "All 674 extension tests pass.">
```

## Engineering Workflow

For all non-trivial implementation tasks, follow this workflow.

### 1. Inspect Before Implementing

- Inspect the existing project structure and relevant source files.
- Understand existing business logic and architectural conventions.
- Identify existing functionality that can be reused.
- Do not assume a file, module, or abstraction needs to be created before checking whether it already exists.

### 2. Follow Relevant Agent Skills

- Identify and read all relevant installed skills before implementation.
- Treat applicable skill instructions as mandatory engineering standards.
- Follow the project's existing architecture and conventions.
- Do not introduce alternative patterns without explaining why they are necessary.

### 3. Produce an Implementation Plan

Before modifying code, provide:

- A summary of the proposed solution.
- The files to create, modify, and potentially remove.
- The responsibility of each affected file.
- The business logic and execution flow.
- Relevant domain rules and data contracts.
- Dependencies and integration points.
- Tests required.
- Potential regressions and risks.
- Acceptance criteria.

Do not begin significant implementation until the plan is approved.

### 4. Implement Within Scope

- Follow the approved plan.
- Keep changes focused and avoid unrelated refactoring.
- Respect separation of concerns and existing architectural boundaries.
- Reuse existing functionality where appropriate.
- If the implementation requires a significant deviation, explain the reason and update the plan first.

### 5. Verify the Implementation

- Run relevant unit and integration tests.
- Run type checking and applicable linting.
- Add tests for new business logic.
- Check existing behaviour for regressions.
- Review the complete Git diff.
- Verify that all applicable agent skills were followed.

Never claim tests passed unless they were actually executed successfully.

### 6. Final Report

Summarise:

- What was implemented.
- Files created, modified, or removed.
- Business logic introduced or changed.
- Tests and checks performed.
- Any known limitations or outstanding risks.
