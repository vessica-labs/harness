# Testing and verification

## Automated boundaries

Tests use temporary repositories, fake `runner.Runner` implementations, and temporary `git`, `gh`, or `codex` executables. They must never call the real Codex service, push a real branch, create a real PR, change a user's plugin marketplace, or use a hosted dependency.

## Focused checks

```sh
go test ./internal/config ./internal/inspect ./internal/harness
go test ./internal/state ./internal/pipeline ./internal/cli
go test ./internal/plugin
```

Coverage should exercise:

- setup detection, dynamic interviews, restricted specs, merges, atomic writes, scoped commits, unrelated dirt, and optional Git initialization;
- strict planning JSON, artifact headings, size caps, unknown dependencies, cycles, ownership overlap, wave computation, artifact commits, and pre-claim replanning;
- SQLite single-claim behavior, leases, heartbeats, worker ownership, idempotency, atomic transitions, and ordered cursors;
- dirty-worktree exclusion, pinned bases, concurrent run/ticket worktrees, scoped commits, deterministic integration, conflict recovery, and cleanup;
- authoritative gate exits, two-attempt repair limits, repair commits, phase stopping, and PR gating;
- fake GitHub auth, remote reachability, scoped integration push, draft PR body evidence, and failure recovery;
- plugin manifest validity, pinned checksum bootstrap, setup routing, artifact links, coding confirmation, event cursors, and milestone summaries.

## Full gate

```sh
make verify
```

This checks formatting, vet, unit and race tests, build, plugin assets, bootstrap shell syntax, and a disposable-repository CLI smoke test.

## Manual end-to-end

Use an authenticated Codex and GitHub CLI only in a disposable remote-backed repository:

1. install the development plugin;
2. complete the setup interview and inspect its scoped commit;
3. create a small epic and wait for `awaiting_coding`;
4. inspect all four artifacts and approve coding;
5. observe ticket/wave/gate events and the draft PR;
6. verify the original worktree remained unchanged except setup;
7. run explicit cleanup.

Live end-to-end execution is intentionally manual because it consumes model capacity and pushes a test branch.
