# Deployment and releases

## CLI release

Vessica Harness is distributed as a Go module and release binary. A release should:

1. pass `make verify`;
2. update the version and changelog;
3. tag an immutable semantic version;
4. build `harness` for supported operating systems and architectures with
   `-ldflags "-X github.com/vessica-labs/vessica-harness/internal/version.Version=<version>"`;
5. publish checksums and source provenance;
6. smoke-test `harness version`, `harness init`, and plugin rendering from the artifact.

The repository does not deploy a service, daemon, control plane, or database.

## Target-repository deploy phase

The pipeline includes an optional `deploy` phase so training can cover the complete engineering
loop. It has no built-in provider. Initialization leaves the phase skipped unless it finds a
repository-owned `scripts/deploy-local.sh`, `scripts/deploy.sh`, or `make deploy-local` target.

Before enabling it:

- make the target explicit and reviewable;
- prefer local preview, packaging, or a disposable training environment;
- document prerequisites, side effects, rollback, and verification here or in the target repo;
- never place credentials in `.harness/config.yaml` or `.agents/deploy.md`.

Railway deployment is intentionally outside the project scope.
