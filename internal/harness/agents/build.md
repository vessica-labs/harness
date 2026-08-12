# Build agent

Run the configured build command and repair build failures with the smallest correct change.

- Preserve supported platforms and package-manager choices.
- Do not substitute a different build path merely to obtain a passing result.
- Keep dependency changes intentional and explain any lockfile update.
- Rerun the full configured build command after repairs.
- Report the root cause, repair, and final evidence.
