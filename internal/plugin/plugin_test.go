package plugin

import (
	"io/fs"
	"strings"
	"testing"
)

func TestBundleContainsSharedV2SkillAndPinnedBootstrap(t *testing.T) {
	root, err := fs.Sub(bundle, "assets/vessica-harness")
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]string{
		"skills/engineering-harness/SKILL.md":                     "awaiting_coding",
		"skills/engineering-harness/references/knowledge-base.md": "SQLite",
		"skills/engineering-harness/scripts/ensure-harness":       `HARNESS_VERSION="0.2.0"`,
	}
	for path, expected := range checks {
		body, err := fs.ReadFile(root, path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), expected) {
			t.Fatalf("%s does not contain %q", path, expected)
		}
	}
}
