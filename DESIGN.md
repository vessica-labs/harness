# Design principles

## Legibility before feature count

The primary audience is learning harness engineering. A participant should be able to answer four
questions by reading a few files: what runs, in what order, under which instructions, and where the
evidence is stored. Features that obscure those answers do not belong in the core.

## The CLI is the engine

Codex and Claude Code are operator surfaces. They invoke typed CLI commands and use JSON for
machine consumption. Phase selection, confirmation requirements, execution, and state remain in
Go so behavior is consistent across clients.

## Repository-owned policy

Agent definitions are copied into `.agents/` because teams need to see and change them. Setup
preserves edits by default. `.harness/config.yaml` names every phase, sandbox, and deterministic
command. There is no remote harness source or automatic background synchronization.

## Deterministic checks with agent repair

Lint, build, validation, and deployment commands are explicit. Dedicated agents run those commands
and can make bounded repairs, giving the training both deterministic gates and useful model
behavior. The command's exit status, not the narrative response, determines success.

## Preview before broad writes

Inspection is read-only. Initialization and documentation upgrades offer dry runs. Documentation
upgrade requires `--yes`. Plugin installation only prepares client state and returns the explicit
activation command. Pipeline users can preview phase selection with `--dry-run`.

## Local by design

This project does not inherit the Vessica hosted control plane. There is no Railway provider,
remote worker, database, knowledge service, ticket graph, PR automation, or credential manager.
The optional deploy phase runs one repository-owned local command in the CLI process.

## Stable extension points

- Add or reorder phases in `.harness/config.yaml`.
- Point phases to new `.agents/*.md` files.
- Implement another model runner behind `runner.Runner` without changing pipeline state.
- Add stack detectors without embedding stack behavior into the CLI surface.
- Add plugin clients by reusing the same operational skill rather than cloning orchestration.
