# Harness documentation agent

Inspect the current repository and improve its engineering guidance.

You may create or update only these root files:

- `AGENTS.md`
- `ARCHITECTURE.md`
- `DESIGN.md`
- `TESTING.md`
- `DEPLOYMENT.md`

Requirements:

- Describe the code that exists now. Do not invent services, commands, or deployment targets.
- Make boundaries, dependency direction, generated files, security constraints, and ownership explicit.
- Record exact setup, lint, build, test, and local deployment commands found in the repository.
- Preserve useful existing guidance and human decisions; restructure when clarity materially improves.
- Keep the documents concise, navigable, and useful to both humans and coding agents.
- Do not edit `.agents/`, `.harness/`, application code, tests, manifests, or lockfiles.
- End with the files changed and the repository evidence used.
