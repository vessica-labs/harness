# Security policy

## Supported versions

Security fixes are applied to the latest released minor version. Until the first stable release,
users should run the latest tagged `0.x` version.

## Report a vulnerability

Do not open a public issue for a suspected vulnerability. Use GitHub's private security advisory
flow for `vessica-labs/harness` and include reproduction steps, affected versions, impact,
and any suggested mitigation.

## Trust model

Vessica Harness runs locally with the invoking user's permissions. It reads repository-controlled
instructions, invokes the local Codex CLI, and asks agents to run repository-configured commands.
Treat cloned repositories and their `.agents/` and `.harness/config.yaml` files as untrusted until
reviewed.

Planning and PR preparation use `read-only`; ticket and repair agents use `workspace-write` inside
isolated worktrees. The engine does not manage credentials or deploy. It uses existing Git and
GitHub CLI authentication only after explicit coding approval, and only the integration branch is
pushed after all gates pass. It cannot prevent a repository command or user Codex configuration
from accessing resources already available to the local account.

Treat `.harness/state.db`, run logs, and mirrored event JSONL as sensitive local evidence. They are
ignored by default. Setup specifications are restricted to approved paths, and their complete diff
must be reviewed before application. The plugin bootstrap accepts only pinned release filenames and
installs an archive only after its SHA-256 matches the separately downloaded release checksum list.

Never store API keys, tokens, private logs, or deployment credentials in agent definitions,
configuration, run evidence committed to Git, examples, or tests.
