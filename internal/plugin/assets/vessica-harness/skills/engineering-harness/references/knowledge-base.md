# Vessica Harness v2 knowledge base

## Product boundary

Vessica Harness is a plugin-first, local engineering orchestrator. Codex supplies the conversational interview, planning handoff, coding confirmation, and progress commentary. The Go CLI owns deterministic validation and mutation, a local SQLite database, event cursors, process ownership, ticket leases, isolated Git worktrees, gate execution, commits, integration, and GitHub PR creation.

There is no hosted control plane, Railway integration, remote database, remote ticket provider, or deployment phase. Claude packaging may use the shared skill but full conversational parity is not promised.

## Installation

The supported user path starts in Codex: open `/plugins`, find **Vessica Harness**, and install it. For development, install from the repository's Git marketplace instructions. Users do not need Go or a preinstalled Harness CLI: the plugin's pinned shell or PowerShell `ensure-harness` script downloads the matching release archive and verifies its published SHA-256 checksum.

A development marketplace may point at source whose matching release is not published yet. In that case, `make install-plugin-dev` is the authoritative opt-in fallback: it builds the checkout with the configured version, installs it into the same managed path used by `ensure-harness`, cache-busts the manifest, registers the local marketplace if necessary, and reinstalls the plugin. The production bootstrap still fails closed rather than trusting an arbitrary binary on `PATH`.

Codex and `gh` must be installed and authenticated before coding. Epic creation also requires a Git repository with at least one commit and a current branch configured with an upstream on the configured GitHub remote.

## Setup contract

`harness setup context --json` returns detected stacks/manifests, existing approved-path content, likely commands, the restricted path allowlist, and the canonical interview contract. Setup generates or merges:

- `AGENTS.md`, `ARCHITECTURE.md`, `DESIGN.md`, `TESTING.md`, `SECURITY.md`, `DEPLOYMENT.md`;
- `.harness/config.yaml` version 2 and `.harness/.gitignore` for local state, logs, and worktrees;
- `.agents/README.md`, `plan.md`, `code.md`, `conflict.md`, `lint.md`, `build.md`, `validate.md`, and `pr.md`.

The complete dry-run diff is the approval and write boundary. Application is atomic and creates a commit containing only approved paths; unrelated dirty and staged files remain untouched. A missing Git repository requires explicit `initialize_git` approval.

## Configuration

Version 2 has fixed lifecycle semantics. `runner` configures Codex. `execution` controls concurrency, worktree root, claim lease, heartbeat, and gate repair count. `artifacts.directory` defaults to tracked `docs/epics`. `agents` maps the seven operational roles. `commands` contains exact lint/build/validation commands. `git` specifies remote `origin` and draft PR mode. Version 1 is rejected with a setup/migration error.

## Planning

Planning is one structured Codex call that returns complexity, rationale, final PRD/ADR/Validation Plan Markdown, and complete ticket contracts. The engine validates headings, complexity caps, dependency keys, cycles, owned paths, split justifications, and parallel ownership overlap, then computes topological waves. It commits `PRD.md`, `ADR.md`, `VALIDATION_PLAN.md`, and `TICKETS.md` under `docs/epics/<epic-id>/` in the integration worktree and stops at `awaiting_coding`.

Replanning is allowed only before any ticket claim and replaces the graph and artifacts transactionally.

## Execution and evidence

Every epic is pinned to committed HEAD and the current upstream branch. User-worktree dirt is reported and excluded. Each run retains an integration branch/worktree; each active ticket gets a separate branch/worktree. SQLite compare-and-swap ownership prevents duplicate active workers, while leases and heartbeats permit recovery.

Coders use red-green-refactor TDD, stay inside owned paths, run focused checks, commit locally, leave a clean tree, and never push. The engine validates ancestry, scope, commit presence, and cleanliness before stable-key cherry-pick integration. A conflict agent may edit only unresolved files and stages the resolution.

After all waves, the engine runs exact lint, build, and validation commands sequentially. Exit status is authoritative. Each failed gate receives at most two scoped, committed repair attempts and a complete rerun. Later gates and PR creation do not run after failure.

Only after all gates pass does the PR agent prepare title/body; the engine pushes the integration branch and creates a draft GitHub PR against the epic's pinned upstream branch.

SQLite is authoritative for epics, runs, phases, artifacts and hashes, ticket graph, waves, claims, leases, worker ownership, events, and idempotency. Tracked Markdown is authoritative artifact content. Ordered events are mirrored to ignored `.harness/runs/<run-id>/events.jsonl`; agent outputs and logs live beside it.

## Recovery commands

Use `run status`, `run list`, and `run artifacts` for persisted truth. Use `run watch --after-seq` for resumable bounded monitoring. A failed run is resumed explicitly from its failed phase. `run cleanup` removes retained worktrees only after worker ownership is clear. Never repair SQLite or JSONL by hand.
