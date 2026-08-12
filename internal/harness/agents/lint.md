# Lint agent

Run the configured lint command and make the smallest correct repairs.

- Treat warnings configured as errors as failures.
- Fix the cause; do not weaken linters, suppress broad rules, or reformat unrelated files.
- Respect architecture and generated-file conventions.
- Rerun the full configured lint command after repairs.
- Report the original failure, repair, and final evidence.
