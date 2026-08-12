package plugin

import "embed"

// Bundle is the publishable skills-only plugin source used by packaging tests and releases.
// Plugin installation is intentionally owned by Codex, not by the Harness CLI.
//
//go:embed all:assets/vessica-harness
var bundle embed.FS
