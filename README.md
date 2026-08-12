# Vessica Harness

[![CI](https://github.com/vessica-labs/vessica-harness/actions/workflows/ci.yml/badge.svg)](https://github.com/vessica-labs/vessica-harness/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.25%2B-00ADD8?logo=go)](go.mod)

A small, legible engineering harness for coding agents.

Vessica Harness turns the engineering contract already present in a repository into an editable,
local pipeline:

```text
plan -> code -> lint -> build -> validate -> deploy (optional)
```

The Go CLI is the engine. It detects the repository, installs visible agent definitions under
`.agents/`, invokes the local Codex CLI for each phase, and persists plain-file evidence under
`.harness/runs/`. Codex and Claude Code plugins are intentionally thin wrappers around the same
CLI and knowledge base.

This project extracts the local, inspectable parts of the approach developed in
[`vessica-cli`](https://github.com/vessica-labs/vessica-cli). It deliberately leaves out the
hosted control plane, Railway deployment, remote harness packs, ticketing, databases, and hidden
agent definitions.

## Why this harness

Most agent harnesses become difficult to teach because the important behavior is spread across
prompts, orchestration code, remote state, and product-specific infrastructure. This repository
uses four simple boundaries:

1. **The CLI owns execution.** Agent plugins call `harness`; they do not duplicate pipeline logic.
2. **The repository owns policy.** Teams can read and edit `.agents/*.md` and
   `.harness/config.yaml`.
3. **Commands remain deterministic.** Lint, build, validation, and deployment commands are
   explicit in configuration and handed to a dedicated agent phase.
4. **Evidence is local and inspectable.** Every phase has a status, final response, and log.

That makes the project suitable for large-scale training: participants can see every important
moving part, change one layer at a time, and inspect the consequence.

## Prerequisites

- Go 1.25 or newer
- [Codex CLI](https://learn.chatgpt.com/docs/codex-cli), installed and authenticated
- Git, recommended for reviewing changes
- Claude Code, only if you want the Claude Code plugin wrapper

Verify the local tools:

```sh
go version
codex --version
claude --version # optional
```

## Install

Install the latest source version:

```sh
go install github.com/vessica-labs/vessica-harness/cmd/harness@latest
harness version
```

Or build this checkout:

```sh
git clone https://github.com/vessica-labs/vessica-harness.git
cd vessica-harness
make install
```

`make install` writes the binary to `$(go env GOPATH)/bin`. Make sure that directory is on
`PATH`.

## Quick start

Run these commands from the repository you want to use for training or engineering work.

### 1. Preview setup

```sh
cd /path/to/your/repository
harness init --dry-run
```

The preview lists the files it would create and the files it will preserve.

### 2. Initialize the repository

```sh
harness init
```

Setup detects Go, Rust, Python, and Node.js manifests and creates:

```text
.agents/
  plan.md
  code.md
  lint.md
  build.md
  validate.md
  deploy.md
  harness-upgrade.md
.harness/
  config.yaml
```

Existing `.agents` files and an existing config are preserved. This is important: the installed
copies are repository-owned teaching and policy artifacts, not generated files that silently
change underneath the team.

### 3. Inspect the repository contract

```sh
harness inspect
```

Inspection is deterministic and read-only. It reports:

- detected stacks and manifests;
- suggested lint, build, validation, and local deployment commands;
- the presence and basic completeness of `AGENTS.md`, `ARCHITECTURE.md`, `DESIGN.md`,
  `TESTING.md`, and `DEPLOYMENT.md`;
- missing harness configuration or agent definitions.

Use `--json` when an agent or script is consuming the result.

### 4. Improve engineering guidance

Preview the Codex request first:

```sh
harness upgrade --dry-run
```

Then allow Codex to inspect the real repository and improve the five root engineering documents:

```sh
harness upgrade --yes
git diff -- AGENTS.md ARCHITECTURE.md DESIGN.md TESTING.md DEPLOYMENT.md
```

The upgrade agent may edit only those documents. It is instructed to preserve useful human
decisions, document the code that actually exists, and avoid invented commands or deployment
targets.

### 5. Preview and run the pipeline

```sh
harness run --dry-run "Add request validation to the API"
harness run "Add request validation to the API"
```

For a longer brief:

```sh
harness run --file goal.md
```

To run only a portion of the pipeline:

```sh
harness run --from lint --through validate "Verify and repair the current change"
```

The pipeline stops on the first failed phase. The local deployment phase is present but skipped
until the repository owner configures it explicitly.

### 6. Inspect run evidence

```sh
harness run list
harness run status <run-id>
```

Each run is stored at `.harness/runs/<run-id>/`:

```text
run.json        # authoritative run and phase status
plan.md         # final planning response
plan.log        # complete Codex CLI output for the phase
code.md
code.log
...
```

The default `.gitignore` excludes run evidence because logs may contain repository details. Copy
or commit selected evidence only when that matches your team's policy.

## Configure the pipeline

`.harness/config.yaml` is deliberately small:

```yaml
version: 1
runner:
  command: codex
  # model: optional-model-name
  # reasoning_effort: high
pipeline:
  - name: plan
    agent: .agents/plan.md
    sandbox: read-only
  - name: code
    agent: .agents/code.md
    sandbox: workspace-write
  - name: lint
    agent: .agents/lint.md
    sandbox: workspace-write
    command: go vet ./...
  - name: build
    agent: .agents/build.md
    sandbox: workspace-write
    command: go build ./...
  - name: validate
    agent: .agents/validate.md
    sandbox: workspace-write
    command: go test ./...
  - name: deploy
    agent: .agents/deploy.md
    sandbox: workspace-write
    command: make deploy-local
    skip: true
```

Every phase starts a separate non-interactive Codex invocation. Plan is read-only. The code agent
receives the plan. Lint, build, and validation agents receive the exact configured command and can
make bounded repairs; the Go engine reruns the command and owns its terminal result. The deploy
agent performs a preflight, then the engine executes the deployment command exactly once.

To enable deployment, use a repository-owned **local** command, review its target, and set
`skip: false`. There is no Railway or implicit cloud deployment path.

## Edit the agents

The Markdown files under `.agents/` are the most important training surface. Change them to teach
participants how agent instructions alter outcomes:

- tighten path ownership in `code.md`;
- add architecture constraints in `lint.md`;
- require a specific browser or integration check in `validate.md`;
- encode local preconditions and target checks in `deploy.md`.

Ordinary `harness init` preserves these edits. `harness init --force-agents` intentionally
replaces them with the canonical versions shipped by the installed CLI, so use it only when you
want that reset.

## Codex plugin

Prepare the bundled Codex plugin and personal marketplace entry:

```sh
harness plugin install codex
```

The command prints the activation command:

```sh
codex plugin add vessica-harness@personal
```

The plugin contributes the `engineering-harness` skill. It teaches Codex the preview and
confirmation boundaries, JSON commands, run evidence model, and common troubleshooting paths.
The official Codex non-interactive and plugin interfaces are documented in
[OpenAI's Codex documentation](https://learn.chatgpt.com/docs/noninteractive) and
[plugin documentation](https://learn.chatgpt.com/docs/plugins).

## Claude Code plugin

Prepare a self-contained local Claude marketplace:

```sh
harness plugin install claude
```

Run the exact activation command printed by the CLI. It has this shape:

```sh
claude plugin marketplace add "$HOME/.vessica-harness/claude-marketplace" --scope user
claude plugin install vessica-harness@vessica-harness --scope user
```

Claude receives the same `engineering-harness` skill and knowledge base as Codex. Claude drives
the Go CLI; the pipeline itself still uses the Codex CLI as its local execution runner.

## Safety model

- Read-only inspection needs no confirmation.
- Setup and documentation upgrades support preview-first workflows.
- `harness upgrade` requires `--yes` because it can edit repository documentation.
- A real pipeline can edit code and run configured commands. Preview it and review the config.
- Plan runs with Codex's read-only sandbox; mutating phases use workspace-write.
- No phase receives a hidden deploy target. Deploy is skipped until explicitly configured.
- The engine does not commit, push, merge, create cloud resources, or manage credentials.

See [SECURITY.md](SECURITY.md) for reporting and the detailed trust boundary.

## Develop and verify

```sh
make verify
```

The verification gate formats and checks Go sources, runs unit and race tests, builds the CLI,
validates both plugin manifests and the shared skill, and performs a CLI smoke test.

Project documentation:

- [ARCHITECTURE.md](ARCHITECTURE.md) — package boundaries and execution flow
- [DESIGN.md](DESIGN.md) — product principles and key decisions
- [TESTING.md](TESTING.md) — local and CI verification
- [DEPLOYMENT.md](DEPLOYMENT.md) — release and local deployment boundaries
- [CONTRIBUTING.md](CONTRIBUTING.md) — contribution workflow

## License

Apache License 2.0. See [LICENSE](LICENSE).
