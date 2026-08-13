# Vessica Harness

[![CI](https://github.com/vessica-labs/harness/actions/workflows/ci.yml/badge.svg)](https://github.com/vessica-labs/harness/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Vessica Harness is a plugin-first, local engineering orchestrator for Codex:

```text
Install Codex plugin
  -> interviewed repository setup
  -> create epic
  -> plan PRD + ADR + Validation Plan + ticket waves
  -> explicit coding approval
  -> parallel isolated ticket workers
  -> lint -> build -> validate
  -> draft GitHub PR
```

Codex owns the conversation. The Go CLI owns validation, SQLite state, worktrees, concurrency, commands, Git integration, and recovery. All write work after setup happens outside the user's worktree.

## Install the Codex plugin

In Codex, open `/plugins`, find **Vessica Harness** in the public plugin directory, and install it. Then open the repository you want to use and ask:

> Set up Harness in this repository.

The plugin includes pinned shell and PowerShell `ensure-harness` bootstraps. They download the matching CLI release for macOS, Linux, or Windows and verify the published SHA-256 checksum, so users do not need Go or a preinstalled `harness` executable.

For development from a source checkout, build the matching managed CLI and install the local plugin together:

```sh
git clone https://github.com/vessica-labs/harness.git
cd harness
make install-plugin-dev
```

This avoids depending on an unpublished development release. It installs the CLI under the same versioned managed path used by the production checksum bootstrap, registers the repository marketplace, cache-busts the plugin, and installs it in Codex. The distributable plugin source is under `internal/plugin/assets/vessica-harness/`.

## Interviewed setup

The plugin inspects the current folder, describes detected technology and existing engineering guidance, then asks only about gaps and preferences. In an empty folder it asks for intended languages, frameworks, package management, architecture, commands, conventions, security, and deployment; `TBD` is valid.

It previews a complete restricted diff before writing. After approval it generates or merges:

```text
AGENTS.md                 ARCHITECTURE.md
DESIGN.md                 TESTING.md
SECURITY.md               DEPLOYMENT.md
.harness/config.yaml      .harness/.gitignore
.agents/*.md
```

The applied setup becomes one scoped commit containing only approved paths. Existing decisions are preserved in the merged specification, and unrelated dirty or staged work is not included. If Git is absent, initialization is offered explicitly. Epic execution requires at least one commit and a configured branch upstream.

The CLI mirror is `harness setup`; plugin automation uses:

```sh
harness setup context --json
harness setup apply --spec-file setup.json --dry-run --json
harness setup apply --spec-file setup.json --yes --json
```

## Create and plan an epic

Ask the plugin to start an epic and describe the functionality. It calls the typed CLI:

```sh
harness epic create --spec-file epic.json --yes --idempotency-key <key> --json
harness run start <epic-id> --through plan --detach --yes --json
```

One planning call produces final PRD, ADR, Validation Plan, and ticket contracts. The CLI validates complexity (`xs`, `s`, `m`, `l`, `xl`), ticket caps, dependencies, cycles, path ownership, and split quality, then computes topological waves. Artifacts are committed under `docs/epics/<epic-id>/` in the run's integration worktree. Planning stops at `awaiting_coding`; the plugin links all four artifacts and asks before coding.

Planning feedback can replace the graph only before any ticket is claimed:

```sh
harness run replan <run-id> --feedback-file feedback.md --yes --json
```

## Approve and monitor coding

After explicit approval, the plugin runs:

```sh
harness run continue <run-id> --detach --yes --json
harness run watch <run-id> --after-seq 0 --timeout 30s --jsonl
```

Each wave runs up to three ready tickets in parallel by default. Every coder gets a separate branch and worktree, follows red-green-refactor TDD, stays within owned paths, runs focused checks, creates a local scoped commit, leaves a clean worktree, and never pushes. The engine integrates ticket commits in stable key order and invokes the conflict agent only for unresolved files.

After all tickets, the engine runs exact lint, build, and validation commands. A failure may receive two scoped committed repair attempts; the full command is rerun each time and its exit status is authoritative. Only after every gate passes does the engine push the integration branch and create a draft PR with `gh`.

The plugin reconnects monitoring with the greatest event sequence and reports ticket, wave, phase, failure, and one-minute heartbeat milestones in Codex.

## Status and recovery

```sh
harness epic list --json
harness epic view <epic-id> --json
harness run list --json
harness run status <run-id> --json
harness run artifacts <run-id> --json
harness run resume <run-id> --from <phase> --detach --yes --json
harness run cleanup <run-id> --yes --json
```

SQLite at `.harness/state.db` is authoritative for lifecycle state. Ordered events are mirrored to ignored `.harness/runs/<run-id>/events.jsonl`; agent outputs and logs are stored beside them. Tracked Markdown remains authoritative artifact content. Integration worktrees and branches are retained for review or recovery until explicit cleanup.

## Configuration and agent policy

`.harness/config.yaml` version 2 has fixed lifecycle semantics and configures the Codex runner, concurrency and leases, worktree root, tracked artifact directory, agent paths, exact gates, and GitHub draft-PR behavior. Version 1 is intentionally rejected and must be migrated through setup.

Every `.agents/*.md` definition contains a mission, ordered work method, boundaries, and exact JSON output schema. Teams own these checked-in files. The planning, coder, conflict, lint, build, validation, and PR roles are explicit; deployment is not a lifecycle phase.

## Development

```sh
make verify
```

Automated tests use fake runners and temporary executables. They never invoke the real Codex service, push a real branch, or create a real PR. See [ARCHITECTURE.md](ARCHITECTURE.md), [DESIGN.md](DESIGN.md), [TESTING.md](TESTING.md), [SECURITY.md](SECURITY.md), and [DEPLOYMENT.md](DEPLOYMENT.md).

## License

MIT. See [LICENSE](LICENSE).
