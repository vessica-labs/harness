package version

import (
	"runtime/debug"
	"strings"
)

// Version is replaced by release builds with -ldflags.
var Version = "dev"

// Current returns the release version injected by a packaged build, or the
// module version recorded by `go install module@version`.
func Current() string {
	if value := strings.TrimSpace(Version); value != "" && value != "dev" {
		return value
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if value := strings.TrimSpace(info.Main.Version); value != "" && value != "(devel)" {
			return value
		}
	}
	return "dev"
}
