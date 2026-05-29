# comb — AI Agent Guardrails

> Manually maintained for the comb Go stack. This file is the source of truth — do **not** regenerate it with SpecForge (`specforge ua`), which would overwrite these edits.

## Project Context

- **Project**: comb — a 100% open-source, Docker-compatible container daemon
- **Stack**: go-containerd-daemon (Go 1.26 · containerd · BuildKit · Hive cluster · Docker Engine API v1.41)
- **Methodology**: Spec-Driven Development (SDD) via SpecForge
- **Constitution**: `constitution.md` (project root) — the supreme authority for all principles

## Spec-Driven Development Workflow

This project follows a strict specification-first workflow. Every feature goes through:

1. **Specify** → `spec.md` (business requirements, user stories, acceptance criteria)
2. **Plan** → `plan.md` + `data-model.md` + `contracts/` (technical design)
3. **Tasks** → `tasks.md` (implementation breakdown)
4. **Implement** → Code (guided by tasks.md)

All artifacts live under `specs/NNN-feature-name/` on dedicated feature branches.

## Mandatory Rules

### Read Before You Write

- **ALWAYS** read the constitution (`constitution.md`) before making architectural decisions.
- **ALWAYS** read the relevant spec artifacts (`spec.md`, `plan.md`, `tasks.md`) before implementing a feature.
- **NEVER** start coding a feature without an approved `tasks.md`.

### Code Quality

- Follow the coding standards defined in `constitution.md` — they are non-negotiable.
- All code MUST pass `gofmt`, `go vet`, `golangci-lint`, `go build ./...`, and `go test ./...`.
- Write tests for new functionality (prefer table-driven; use `-tags integration` for integration tests). Test expectations come from `spec.md` acceptance scenarios.
- Do not add Go module dependencies without justification. Check `plan.md` for approved libraries and run `go mod tidy`.

### Architecture

- Respect the project structure defined in `plan.md` and the existing layout (`cmd/`, `internal/`, `pkg/`). Do not invent new directories or patterns. Keep `internal/` private; only `pkg/` is for external consumers.
- Runtime/domain logic belongs behind the `runtime.Runtime` interface (in `internal/runtime` and the relevant `internal/*` package), never in API handlers — handlers only translate between the Docker HTTP API and the runtime.
- The **Docker Engine API v1.41** is the external contract: preserve wire compatibility. Follow `data-model.md` for internal types; changes to persisted state (Raft FSM / on-disk stores) require a documented migration.
- API contracts in `contracts/` and the Docker Engine API spec are the source of truth for request/response shapes.

### Git Workflow

- Each feature lives on its own branch: `NNN-feature-name` (e.g., `001-user-auth`).
- Commit messages follow conventional commits: `feat(<scope>)`, `fix(<scope>)`, `docs(<scope>)`.
- Do not commit directly to `main` or `master`.

### What NOT to Do

- Do not bypass the spec workflow — no cowboy coding.
- Do not add infrastructure (caching, queues, streaming) unless explicitly approved in `spec.md` → Architectural Considerations.
- Do not modify shared templates in `.specforge/templates/` or `.specforge/shared/`.
- Do not hardcode secrets, credentials, or environment-specific values.
- Do not ignore failing tests or linter errors.

## Task Execution

When implementing tasks from `tasks.md`:

- Work through tasks in phase order (Phase 1 → Phase 2 → Phase 3+).
- Respect dependencies — do not start a task before its prerequisites are complete.
- Tasks marked `[P]` can run in parallel if they touch different files.
- Each task has a **What / Why / Acceptance** block — use **Acceptance** to verify completion.
- Commit after each task or logical group of parallel tasks.
- Stop at phase checkpoints to validate before proceeding.

## Role agents, handoff, and coordinator

- Run **`specforge setup-ai claude`** or **`specforge setup-ai cursor`** (or **`all`**) to deploy slash commands plus **role agent** files under `.claude/agents/` and `.cursor/agents/` (SpecForge SDD, Implement, Review, Test, Coordinator).
- Use **`/specforge.prime`** before a coding session to load constitution, AD, best practices, optional **`specs/NNN-feature/handoff.md`**, and feature artifacts.
- Use **`/specforge.coordinate`** for artifact-driven “what’s next” loops (implement/review/test), with human gates on the SDD spine.
- Use **`/specforge.autopilot`** when you want one agent to **orchestrate** concept → delivery (SDD through analyze, then implement / review / test, optionally with subagents or Claude Code agent teams via `use-teams`). It does **not** run estimate, taskstoissues, or taskstoazure—higher risk; see the command template for stop conditions and modifiers.
- **`handoff.md`** in a feature folder is **non-authoritative** coordination only—it must not replace `spec.md` / `plan.md` / `tasks.md`.

For the full model (parallelism, hooks, OMC-style mapping), see the SpecForge doc **specforge-ai-orchestration** in the template library `docs/` or your organization’s mirrored documentation.
