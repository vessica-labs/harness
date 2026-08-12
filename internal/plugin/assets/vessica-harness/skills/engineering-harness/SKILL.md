---
name: engineering-harness
description: Operate the local Vessica Harness Go CLI to inspect or initialize a repository harness, improve AGENTS.md and engineering documentation, run the plan-code-lint-build-validate-deploy pipeline, inspect persisted runs, or troubleshoot setup. Use when the user mentions Vessica Harness, harness engineering, .agents, .harness/config.yaml, repository guidance upgrades, or asks Codex or Claude Code to drive the harness CLI.
---

# Engineering Harness

Treat the `harness` executable and files in the current repository as authoritative. Read
`references/knowledge-base.md` before answering detailed setup, configuration, pipeline,
plugin, or troubleshooting questions.

## Choose the operation

- Inspect without writing: run `harness inspect --json`.
- Preview setup: run `harness init --dry-run --json`. Initializing writes `.agents/` and
  `.harness/config.yaml`; show the preview and obtain confirmation before running
  `harness init --json`.
- Preview documentation improvement: run `harness upgrade --dry-run --json`. Explain that
  the confirmed command may edit only the root engineering guidance files, then obtain
  confirmation before `harness upgrade --yes --json`.
- Preview an engineering run: run `harness run --dry-run --json "<goal>"`. A real run can
  modify code, run repository commands, and invoke a configured local deployment; obtain
  confirmation before running it.
- Read persisted state with `harness run list --json` and
  `harness run status <run-id> --json`.
- Install a wrapper only when asked: use `harness plugin install codex --json` or
  `harness plugin install claude --json`, then report the returned activation command.

## Guardrails

- Never invoke `harness run` from inside an engine-managed phase; the Go engine owns phase order.
- Preserve repository-edited `.agents` files. Do not use `--force-agents` unless the user
  explicitly asks to replace them with canonical definitions.
- Do not hand-edit persisted files under `.harness/runs/`.
- Do not invent stack commands or a deployment target. Inspect the repository and use
  `.harness/config.yaml`.
- The deploy phase is local and skipped by default. This project has no Railway deployment path.
- Prefer JSON output for agent operation and report the real command, run ID, phase status,
  output paths, and error evidence.
- A successful agent message does not override a failed phase in `run.json`.

## Run handoff

After a run, summarize:

- overall persisted status;
- completed, skipped, or failed phases;
- files and behavior changed;
- validation commands and results;
- whether the local deploy phase ran;
- the `.harness/runs/<run-id>/` evidence location.
