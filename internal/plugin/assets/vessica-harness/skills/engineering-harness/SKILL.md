---
name: engineering-harness
description: Set up and operate the plugin-first Vessica Harness v2 in a local repository. Use for interviewed repository setup, epic creation and planning, explicit coding approval, parallel ticket execution, resumable monitoring, recovery, artifact review, or Harness configuration and agent customization.
---

# Engineering Harness v2

Read `references/knowledge-base.md` before setup, configuration, lifecycle, recovery, or troubleshooting work. The Codex plugin is the conversational operator; the local Go CLI is authoritative for validation, SQLite state, worktrees, concurrency, commands, Git, and recovery.

Resolve this skill directory and run `scripts/ensure-harness` on macOS/Linux or `scripts/ensure-harness.ps1` with PowerShell on Windows before the first CLI call. Use the executable path it prints for every subsequent command. The bootstrap is pinned to this plugin version and verifies the release checksum.

For the `vessica-harness-dev` marketplace, the source checkout must first run `make install-plugin-dev`. That target builds the matching development CLI into the bootstrap's managed version path, refreshes the plugin cachebuster, and reinstalls the plugin. If a development bootstrap reports that the pinned release is unavailable, locate the explicit source checkout, ask before building it, run that target after approval, and rerun the bootstrap. Never silently fall back to an unrelated `harness` found on `PATH`.

## Repository setup

1. Run `harness setup context --json` in the current folder.
2. Describe detected stacks, manifests, existing guidance, and likely lint/build/validation commands before asking questions.
3. If technology exists, ask only about gaps, contradictions, tools, style, conventions, security, and deployment details not established by evidence. If the folder is empty, ask for intended languages, frameworks, package management, architecture, exact commands, conventions, security, and deployment. Accept explicit `TBD`.
4. Produce a SetupSpec containing only paths in `allowed_paths`. It must include complete merged content for all six root documents, `.harness/config.yaml`, `.harness/.gitignore`, and all `.agents/` contracts. Preserve evidenced human decisions.
5. Save the spec to a temporary file outside the repository. Run `harness setup apply --spec-file <file> --dry-run --json` and present the complete returned diff.
6. Ask for explicit approval of that exact diff. After approval, run `harness setup apply --spec-file <file> --yes --json`. Never hand-edit setup paths around this boundary.
7. If no Git repository exists, offer Git initialization during the interview and set `initialize_git` only after approval. Explain that epic execution requires a commit and upstream.
8. Report the scoped setup commit, then give a short tour: create and plan an epic, approve coding, monitor resumable events, recover failed runs, customize `.agents`, and inspect local evidence.

## Epic planning

1. Convert the user's described functionality into a JSON file with non-empty `title` and `body` outside the repository.
2. Run `harness epic create --spec-file <file> --yes --idempotency-key <stable-key> --json`.
3. Run `harness run start <epic-id> --through plan --detach --yes --json`.
4. Monitor with bounded calls to `harness run watch <run-id> --after-seq <greatest-seq> --timeout 30s --jsonl`, retaining the greatest sequence across calls. Never scrape human output.
5. When persisted status is `awaiting_coding`, run `harness run status <run-id> --json` and `harness run artifacts <run-id> --json`. Report complexity and rationale, ticket and wave counts, and clickable absolute links to PRD, ADR, Validation Plan, and Ticket Plan.
6. Ask whether the user wants to start coding. Do not cross this boundary without explicit approval. Planning feedback before any claim uses `run replan`.

## Coding and monitoring

After approval, run `harness run continue <run-id> --detach --yes --json`. Continue bounded watch calls and publish concise Codex commentary when:

- a ticket is claimed or completed;
- a wave completes;
- a phase changes;
- a failure occurs; or
- active work has produced no other milestone for one minute.

Use persisted events and status only. Ticket agents use isolated worktrees, TDD, focused checks, local scoped commits, and never push. The engine integrates in stable key order, repairs conflicts, runs lint/build/validate with bounded repairs, then pushes only the integration branch and creates a draft PR.

## Completion and recovery

On success report completed tickets and commits, wave results, gate evidence, four artifact links, integration branch, and draft PR URL. Retain the integration worktree until the user explicitly requests `harness run cleanup <run-id> --yes --json`.

On failure report persisted phase and ticket truth, the actionable blocker, `.harness/runs/<run-id>/` evidence, and the exact `harness run resume <run-id> --from <phase> --detach --yes --json` command. Reconnect watch calls from the greatest seen sequence.

## Guardrails

- Do not invoke Harness recursively from an engine-managed agent.
- Do not edit `.harness/state.db`, event JSONL, leases, claims, or worker ownership by hand.
- Do not copy dirty user-worktree changes into an epic; committed HEAD is the pinned base.
- Do not let an agent narrative override an exit code or persisted state.
- Do not add deployment, hosted coordination, Railway, remote databases, or ticket services to this lifecycle.
- Deployment is documented repository context only and is not a Harness phase.
