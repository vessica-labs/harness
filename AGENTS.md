# Repository guidance for agents

Read `ARCHITECTURE.md`, `DESIGN.md`, `TESTING.md`, and `SECURITY.md` before changing runtime
behavior.

Keep `cmd/harness` as a composition root. CLI parsing belongs in `internal/cli`; repository
detection in `internal/inspect`; setup and documentation upgrade behavior in `internal/harness`;
run orchestration and persisted state in `internal/pipeline`; process invocation in
`internal/runner`; and plugin packaging in `internal/plugin`. Dependencies must not point back
from these inner packages to `internal/cli`.

Preserve the repository-owned `.agents/` files and `.harness/config.yaml` contract. Canonical
agent changes belong under `internal/harness/agents/`; update the dogfooded `.agents/` copies in
the same change. Ordinary initialization must never overwrite customized installed agents.

The shared plugin skill and knowledge base under
`internal/plugin/assets/vessica-harness/skills/engineering-harness/` are authoritative for both
Codex and Claude Code. Do not fork their operational guidance by client.

Use standard library code unless a dependency materially improves legibility. Wrap subprocess and
filesystem errors with operation context. Persist run-state transitions atomically. Never treat a
positive-looking agent response as stronger evidence than a failed process or persisted phase.

Do not add Railway, hosted control-plane, database, ticketing, or remote harness-pack behavior to
this project. Deployment remains an explicit repository-owned local command and is skipped by
default.

Run focused package tests while editing, then `make verify`. Do not invoke the real Codex service
from automated tests; use a fake runner or temporary executable.
