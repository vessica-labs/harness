# Architecture

Vessica Harness v2 separates conversational Codex operation from deterministic local execution.

## Package boundaries

- `cmd/harness` is the composition root.
- `internal/cli` owns typed commands, flags, confirmation boundaries, JSON/JSONL output, and detached worker launch.
- `internal/inspect` detects repository stacks, manifests, guidance, and likely commands.
- `internal/config` validates the fixed version-2 configuration contract.
- `internal/harness` owns restricted setup specifications, canonical agent embedding, atomic application, and scoped setup commits.
- `internal/state` owns SQLite schema, transactions, claims, leases, phase state, events, and idempotency.
- `internal/pipeline` owns planning validation, waves, worktrees, agent prompts, integration, gates, and PR orchestration.
- `internal/repo` is the Git and process command boundary.
- `internal/runner` is the non-interactive Codex boundary.
- `internal/plugin` packages the shared Codex-first skill and retained Claude manifest.

Inner packages never import `internal/cli`. `cmd/harness` remains wiring only.

## Repository contract

Setup is the sole intentional direct write to the user's worktree. Its approved specification may contain only six root documents, `.harness/config.yaml`, and canonical `.agents/` files. Application uses atomic file replacement and one path-scoped Git commit. Ordinary setup never silently overwrites unapproved content.

After setup, repository-owned control surfaces are:

```text
.agents/*.md              explicit role contracts
.harness/config.yaml      v2 execution settings and exact gates
docs/epics/<epic-id>/     tracked authoritative planning artifacts
```

## Lifecycle

```mermaid
flowchart TD
    P["Codex plugin"] --> S["Interviewed setup and approved diff"]
    P --> E["Epic pinned to HEAD and upstream"]
    E --> W["Integration branch and worktree"]
    W --> L["One structured planning call"]
    L --> A["Commit PRD, ADR, Validation Plan, Ticket Plan"]
    A --> C{"User approves coding?"}
    C -->|Yes| T["SQLite ticket waves and leases"]
    T --> X["Parallel ticket worktrees and TDD commits"]
    X --> I["Stable-key cherry-pick integration"]
    I --> G["Lint then build then validate"]
    G --> R["Push integration branch and draft PR"]
```

The engine verifies coder commit ancestry, clean worktrees, and owned paths. It retains ticket commit legibility through cherry-pick. A conflict agent edits only unresolved files, stages them, and leaves cherry-pick continuation to the engine.

## State and concurrency

`.harness/state.db` stores epics, runs, phases, artifact metadata and hashes, tickets, dependencies, computed waves, claims, leases, worker ownership, events, and idempotency records. Transitions and claims use SQLite transactions or compare-and-swap updates. A detached process must claim run ownership and heartbeat; ticket workers separately renew ten-minute leases.

Markdown files, not database copies, are authoritative artifact content. Events are ordered in SQLite and mirrored to `.harness/runs/<run-id>/events.jsonl` for inspection. Logs and last agent messages are evidence, but cannot override state or exit codes.

## Worktree topology

An epic pins committed `HEAD`, the current branch, and its configured upstream. Uncommitted primary-worktree changes are reported and excluded.

```text
.harness/worktrees/<run-id>/
  integration/          retained through PR review or recovery
  tickets/<ticket-key>/ removed after successful integration
```

Multiple runs and ticket workers can operate concurrently without writing the user's worktree. Before coding, the engine verifies `gh` authentication and that the pinned base is reachable from the configured remote upstream.

## Gates and GitHub

Lint, build, and validation run sequentially as direct configured commands. A failure invokes the matching repair agent for at most two scoped committed repairs, rerunning the full command after each. The process exit is authoritative; later phases stop on failure.

After all gates pass, the read-only PR agent returns structured title/body content. The engine alone pushes the integration branch and invokes `gh pr create --draft` against the pinned upstream branch. Ticket and repair agents never push.

## Plugin boundary

The plugin contributes skills only. Its pinned bootstrap supplies and verifies the matching CLI release. Codex performs interviews, approval handoffs, links, and resumable event monitoring but does not duplicate state or orchestration. Claude may consume the shared skill where compatible; Codex is the supported primary experience.
