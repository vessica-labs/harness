package version

import "testing"

func TestCurrentPrefersInjectedVersion(t *testing.T) {
	original := Version
	Version = "v9.8.7"
	t.Cleanup(func() { Version = original })
	if got := Current(); got != "v9.8.7" {
		t.Fatalf("Current()=%q", got)
	}
}
