# Repository guidance for agents

Read `ARCHITECTURE.md`, `DESIGN.md`, `TESTING.md`, and `SECURITY.md` before changing runtime
behavior.

Keep `cmd/harness` as a composition root. CLI parsing belongs in `internal/cli`; repository
detection in `internal/inspect`; restricted setup behavior in `internal/harness`; local SQLite
state in `internal/state`; run orchestration in `internal/pipeline`; process invocation in
`internal/runner`; and plugin packaging in `internal/plugin`. Dependencies must not point back
from these inner packages to `internal/cli`.

Preserve the repository-owned `.agents/` files and `.harness/config.yaml` contract. Canonical
agent changes belong under `internal/harness/agents/`; update the dogfooded `.agents/` copies in
the same change. Ordinary setup must never silently overwrite customized installed agents.

The shared plugin skill and knowledge base under
`internal/plugin/assets/vessica-harness/skills/engineering-harness/` are authoritative for both
Codex and Claude Code. Do not fork their operational guidance by client.

Use standard library code unless a dependency materially improves legibility. Wrap subprocess and
filesystem errors with operation context. Persist run-state transitions atomically. Never treat a
positive-looking agent response as stronger evidence than a failed process or persisted phase.

Do not add Railway, a hosted control plane, a remote database, external ticketing, or remote
harness-pack behavior. SQLite and Git are the only coordination infrastructure. Deployment is not
part of the lifecycle and remains a separately approved repository-owned workflow.

Run focused package tests while editing, then `make verify`. Do not invoke the real Codex service
from automated tests; use a fake runner or temporary executable.
