# Security policy

## Supported versions

Security fixes are applied to the latest released minor version. Until the first stable release,
users should run the latest tagged `0.x` version.

## Report a vulnerability

Do not open a public issue for a suspected vulnerability. Use GitHub's private security advisory
flow for `vessica-labs/vessica-harness` and include reproduction steps, affected versions, impact,
and any suggested mitigation.

## Trust model

Vessica Harness runs locally with the invoking user's permissions. It reads repository-controlled
instructions, invokes the local Codex CLI, and asks agents to run repository-configured commands.
Treat cloned repositories and their `.agents/` and `.harness/config.yaml` files as untrusted until
reviewed.

The engine narrows Codex phases to `read-only` or `workspace-write` by default, does not manage
credentials, and does not include remote deployment. It cannot prevent a repository command or
user Codex configuration from accessing resources already available to the local account.

Never store API keys, tokens, private logs, or deployment credentials in agent definitions,
configuration, run evidence committed to Git, examples, or tests.
