package harness

import "embed"

// canonicalAgents is the source of truth installed into each repository.
//
//go:embed agents/*.md
var canonicalAgents embed.FS
