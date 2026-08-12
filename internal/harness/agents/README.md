# Editable pipeline agents

These files are installed into a repository's `.agents/` directory by
`harness init`. The installed copies belong to that repository: teams should
read, review, and edit them to encode local engineering expectations.

The Go engine executes phases in the order defined by
`.harness/config.yaml`. Each phase combines one agent definition with an
optional deterministic command. The engine saves the agent's final Markdown
message as phase evidence, while process exits and `run.json` remain
authoritative.

Every canonical phase definition uses the same contract:

- **Mission** defines the phase's single responsibility.
- **Work method** gives an ordered, evidence-driven way to perform the work.
- **Boundaries** state what the phase must not do.
- **Output format** defines the exact headings expected in the saved phase
  report. Use `None` for an empty section rather than omitting the section.

Agents must report only work they actually performed. Commands must be shown
verbatim and labeled `PASS` or `FAIL`; never infer success from a promising
partial result. Keep reports concise enough for the next phase and a human
reviewer to scan quickly.
