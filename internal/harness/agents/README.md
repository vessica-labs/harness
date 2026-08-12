# Editable pipeline agents

These files are installed into a repository's `.agents/` directory by
`harness init`. The installed copies belong to that repository: teams should
read, review, and edit them to encode local engineering expectations.

The Go engine executes phases in the order defined by
`.harness/config.yaml`. Each phase combines one agent definition with an
optional deterministic command.
