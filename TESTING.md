# Testing and verification

## Focused checks

Run tests for the package being changed:

```sh
go test ./internal/inspect
go test ./internal/harness
go test ./internal/pipeline
go test ./internal/plugin
```

Automated tests must not call the real Codex service or modify real user plugin configuration.
Use `runner.Runner` fakes and temporary directories.

## Full local gate

```sh
make verify
```

The full gate performs:

1. `gofmt` drift detection;
2. `go vet ./...`;
3. `go test ./...`;
4. `go test -race ./...`;
5. `go build ./cmd/harness`;
6. Codex plugin manifest validation;
7. shared skill validation;
8. Claude plugin manifest validation when `claude` is installed;
9. CLI initialization, inspection, and dry-run smoke tests in a temporary fixture.

## Manual smoke test

Use a disposable repository and authenticated Codex installation:

```sh
fixture="$(mktemp -d)"
git -C "$fixture" init
printf 'module example.test/training\n\ngo 1.25\n' > "$fixture/go.mod"
go run ./cmd/harness -C "$fixture" init
go run ./cmd/harness -C "$fixture" inspect
go run ./cmd/harness -C "$fixture" upgrade --dry-run
go run ./cmd/harness -C "$fixture" run --dry-run "Add a hello package"
```

A live end-to-end pipeline is intentionally manual because it consumes model capacity and can
write repository files.

## CI

GitHub Actions runs `make ci`, which omits client-specific validators that are unavailable on the
runner but includes formatting, vet, tests, race tests, build, static JSON/YAML checks, and the CLI
smoke test.
