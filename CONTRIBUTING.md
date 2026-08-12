# Contributing

Thank you for helping make harness engineering easier to learn.

## Before opening a change

Open an issue for a large new capability or an architectural change. Small bug fixes,
documentation improvements, new detectors, and tests can go directly to a pull request.

Keep the core local, legible, and provider-neutral. Hosted orchestration, Railway integration,
external ticket systems, remote databases, and remote harness packs are out of scope. Local SQLite
and Git worktrees are intentional v2 coordination primitives.

## Development workflow

```sh
git clone https://github.com/vessica-labs/harness.git
cd vessica-harness
go mod download
make verify
```

When changing a canonical agent under `internal/harness/agents/`, update the matching dogfooded
`.agents/` file. When changing plugin behavior, update the shared skill or knowledge base and test
both rendered clients.

Add focused tests for behavior. Tests must use temporary directories and fake runners; they must
not call paid model services or write real user plugin state.

## Pull requests

Describe the problem, the design choice, user-visible behavior, and verification evidence. Keep
unrelated refactors separate. By contributing, you agree that your contribution is licensed under
the MIT License.
