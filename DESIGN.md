# Design principles

## Plugin-first, CLI-authoritative

Users begin in Codex, not at a Go installation prompt. The plugin provides conversation and the CLI provides typed, recoverable execution. The two share one operational contract rather than parallel implementations.

## Interview before generation

Setup first describes repository evidence, then asks only for missing or preference-driven decisions. Empty repositories accept incomplete knowledge through explicit `TBD`. Existing human guidance is evidence to merge, never disposable boilerplate.

## Approved diff as write boundary

Setup may write only a fixed allowlist and only after the complete diff is approved. The resulting scoped commit excludes unrelated dirty or staged work. All later writing occurs in isolated worktrees.

## Planning artifacts are executable contracts

PRD, ADR, Validation Plan, and Ticket Plan have fixed formats. Tickets include stable keys, acceptance criteria, size, owned paths, focused checks, split rationale, and dependencies. The model proposes dependencies; deterministic code validates the graph and computes waves.

## Parallelism through isolation

Concurrency is bounded by the current wave and configured worker count. Every ticket has a branch, worktree, claim, lease, and ownership boundary. Integration happens in stable order so outcomes and recovery remain legible.

## TDD and scoped commits

The coder's unit of work is one ticket. Red-green-refactor is the default behavior, focused checks are explicit, and a clean local commit is required. Commits are engine-verified and never pushed by ticket agents.

## Process truth over model narrative

Agent output is useful evidence, not authority. SQLite transitions, Git state, commit ancestry and scope, and direct command exit status decide lifecycle outcomes. Gate repair is useful but bounded.

## Explicit irreversible boundaries

Planning stops for coding approval. Only the engine pushes, and only after lint, build, and validation pass. Integration worktrees remain recoverable until explicit cleanup. Deployment is outside this lifecycle.

## Local infrastructure only

SQLite and Git are sufficient coordination infrastructure. No hosted control plane, Railway service, remote database, remote ticketing system, or deployment provider belongs in this project.
