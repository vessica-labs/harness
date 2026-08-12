# Architecture

Vessica Harness is a local modular Go CLI. It separates deterministic orchestration from editable
repository policy and from model execution.

## Package boundaries

- `cmd/harness` is the composition root.
- `internal/cli` parses commands, flags, confirmation boundaries, and output format.
- `internal/inspect` performs deterministic repository discovery.
- `internal/config` owns `.harness/config.yaml` and its validation contract.
- `internal/harness` installs canonical agents and composes the documentation-upgrade request.
- `internal/pipeline` owns phase selection, ordering, state transitions, prompts, and evidence paths.
- `internal/runner` is the subprocess boundary for non-interactive Codex execution.
- `internal/plugin` embeds and installs the shared skill for Codex and Claude Code.
- `internal/version` exposes the release version injected at build time.

Transport code in `internal/cli` may depend on these packages. Inner packages must not import the
CLI. The runner knows nothing about pipeline semantics, and the pipeline knows nothing about
plugin installation.

## Repository contract

An initialized target repository contains two user-visible control surfaces:

```text
.agents/*.md           phase instructions, owned and editable by the repository
.harness/config.yaml   runner, phase order, sandbox, commands, skip behavior
```

The CLI ships canonical agent definitions through Go embedding. `harness init` copies only
missing definitions unless the caller explicitly uses `--force-agents`. This makes the installed
files durable team policy instead of an opaque runtime asset.

## Execution flow

```mermaid
flowchart LR
    U["User or plugin"] --> C["Go CLI"]
    C --> I["Inspect repository"]
    C --> P["Pipeline engine"]
    P --> A["Read .agents phase"]
    P --> X["Invoke codex exec"]
    X --> R["Repository files and commands"]
    X --> E["Phase output and log"]
    P --> S["Atomic run.json state"]
```

For every selected phase, the engine persists `running`, invokes Codex with the configured
sandbox, captures the last message and full process log, and then persists `completed` or
`failed`. A failure stops later phases. A skipped phase is represented explicitly.

Plan is read-only. The planning response is injected into subsequent phase prompts. Lint, build,
and validation commands are displayed verbatim to the phase agent so it can diagnose and repair
failures; the Go engine then reruns each command and treats that process exit as authoritative.
The deploy agent performs a preflight and emits an explicit readiness marker, after which the
engine executes the deploy command exactly once.

## Persisted state

`.harness/runs/<run-id>/run.json` is authoritative. Writes use a temporary file and atomic rename.
Each phase also stores `<phase>.md` and `<phase>.log`. No database or daemon is involved.

The engine does not currently resume an existing run ID. A targeted retry starts a new run with
`--from` and can stop with `--through`; the prior run remains immutable evidence.

## Plugin architecture

The canonical plugin bundle lives at `internal/plugin/assets/vessica-harness`. It contains both
client manifests plus one `engineering-harness` skill and knowledge base. The installer:

- copies the Codex form to the personal plugin directory and updates the personal marketplace;
- copies the Claude form to a self-contained local marketplace;
- adds a build-metadata cachebuster to the installed manifest;
- returns, but does not silently execute, the client activation command.

Plugins drive the CLI. They never call Codex phases directly or maintain parallel run state.

## Trust boundaries

The host process can read and write the target repository. Codex phase permissions are narrowed
with its supported sandbox modes. Repository instructions and source are untrusted input to the
model and subprocess. Configured commands are also repository-controlled and must be reviewed
before a real run.

The engine does not forward secrets deliberately, but the Codex process inherits the environment
according to Codex's own configuration. Operators remain responsible for local credential and
repository policy.
