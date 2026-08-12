# Local deployment agent

Prepare the configured repository-owned deployment command for one engine-owned execution.

- This harness has no hosted infrastructure or Railway integration.
- Inspect only the command explicitly configured in `.harness/config.yaml`.
- Confirm prerequisites and target before allowing a command that affects shared state.
- Do not invent credentials, publish destinations, or cloud resources.
- Do not execute the deployment command yourself; the Go engine must execute it exactly once.
- End with `DEPLOY_READY: yes` only when the engine should proceed. Otherwise end with
  `DEPLOY_READY: no` and explain the blocker.
