# Vessica Harness knowledge base

## What it is

Vessica Harness is a self-contained, open-source Go CLI for teaching and applying harness
engineering. The CLI is the engine. Codex and Claude Code plugins are thin operator layers that
call the CLI; they do not reimplement orchestration.

The engine runs locally and invokes the installed `codex` CLI for agent phases. It has no hosted
control plane, database, Railway integration, ticket system, or hidden harness source. Canonical
agents ship in this repository and are copied into `.agents/` during setup.

## Prerequisites

- A supported Go toolchain to build or install `harness`.
- Codex CLI installed and authenticated for inspection upgrades and pipeline runs.
- A Git repository is recommended but not required.
- Claude Code is required only to activate the Claude plugin wrapper.

Check the tools with:

```sh
harness version
codex --version
claude --version # Claude wrapper only
```

## Repository setup

Preview, initialize, and inspect:

```sh
harness init --dry-run
harness init
harness inspect
```

`harness init` creates `.harness/config.yaml` and missing files under `.agents/`. It does not
overwrite existing agent definitions or root documentation. Use `harness init --force-agents`
only to intentionally restore the canonical agents.

The initializer detects Go, Rust, Python, and Node.js manifests. Mixed repositories receive
combined commands rather than silently choosing the first stack. Review all detected commands
before the first real run.

## Configuration

`.harness/config.yaml` contains the runner and ordered pipeline. Every phase has:

- `name`: stable phase identifier;
- `agent`: repository-relative Markdown agent definition;
- `sandbox`: Codex sandbox mode;
- `command`: exact deterministic command the agent must run, when applicable;
- `skip`: whether the phase is intentionally disabled.

The default phases are `plan`, `code`, `lint`, `build`, `validate`, and `deploy`. Plan uses a
read-only sandbox. Mutating phases use workspace write access. Deploy is present but skipped until
the repository owner configures a local deployment command and sets `skip: false`.

Set `runner.model` only when the project needs a pinned model; otherwise Codex uses the user's
configured default. `runner.reasoning_effort` is also optional.

## Engineering guidance inspection and upgrade

`harness inspect` is deterministic and read-only. It reports stack manifests, suggested commands,
required agent files, and the state of `AGENTS.md`, `ARCHITECTURE.md`, `DESIGN.md`, `TESTING.md`,
and `DEPLOYMENT.md`.

`harness upgrade` uses Codex in the current directory to inspect the real code and improve only
those five root documents. Always preview first:

```sh
harness upgrade --dry-run
harness upgrade --yes
git diff -- AGENTS.md ARCHITECTURE.md DESIGN.md TESTING.md DEPLOYMENT.md
```

The upgrade prompt requires exact, evidenced stack, design, test, and deployment guidance and
forbids changes to code, manifests, `.agents/`, and `.harness/`.

## Running the pipeline

Preview the selected phases, then run:

```sh
harness run --dry-run "Add request validation to the API"
harness run "Add request validation to the API"
```

For long goals, use `harness run --file goal.md`. To run only part of the ordered pipeline:

```sh
harness run --from lint "Verify and repair the current implementation"
harness run --from lint --through validate "Verify the current implementation"
```

Each phase starts a separate non-interactive Codex invocation with its checked-in agent definition.
The code agent receives the plan. Later phases receive the goal, plan, current repository, and exact
configured command. The Go engine independently reruns lint, build, and validation gates. Deploy
uses an agent preflight and one engine-owned command execution. A failed phase stops the pipeline.

## Run evidence

Every real run is stored under `.harness/runs/<run-id>/`:

- `run.json`: authoritative status and phase records;
- `<phase>.md`: final agent message;
- `<phase>.log`: complete local Codex CLI output.

Read state with `harness run list` and `harness run status <run-id>`. Run records may contain
repository details, so teams should choose deliberately whether to commit or share them. The
default `.gitignore` excludes them.

## Plugin wrappers

`harness plugin install codex` copies the plugin into the personal plugin location and updates the
personal marketplace. It prints the exact Codex activation command when activation is needed.

`harness plugin install claude` renders a local Claude marketplace and prints the exact
marketplace-add and plugin-install commands. Both clients receive this same skill and knowledge base.

## Common problems

### `harness is not initialized`

Run `harness init --dry-run`, review the files, then run `harness init`.

### `find Codex CLI: executable file not found`

Install and authenticate the Codex CLI and ensure `codex` is on `PATH`. If an organization uses a
wrapper command, set `runner.command` to that executable name.

### A detected command is wrong

Detection supplies initial defaults, not immutable truth. Edit `.harness/config.yaml` to use the
repository's authoritative package manager and scripts, then capture the convention in `TESTING.md`
or `DEPLOYMENT.md`.

### A phase failed despite a positive-looking agent summary

Trust `run.json`. The process exit status and persisted phase state are authoritative. Read the
phase log and rerun from the failed phase after repairing the cause.

### Deploy is skipped

That is the safe default. Add an explicit repository-owned local command under the deploy phase
and set `skip: false`. Vessica Harness intentionally provides no Railway deployment option.

### Reinitialization would overwrite team-customized agents

Ordinary `harness init` preserves them. Do not use `--force-agents`. Recover canonical content from
this repository and merge changes manually when upstream improvements and local customizations both
matter.
