package inspect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepositoryDetectsMixedStackAndGuidance(t *testing.T) {
	root := t.TempDir()
	fixtures := map[string]string{
		"go.mod":         "module example.test/repo\n",
		"package.json":   `{"scripts":{"lint":"eslint .","build":"vite build","test":"vitest"}}`,
		"pnpm-lock.yaml": "lockfileVersion: '9.0'\n",
	}
	for name, body := range fixtures {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range documentationFiles {
		if err := os.WriteFile(filepath.Join(root, name), []byte(strings.Repeat("guidance ", 20)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	report, err := Repository(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(report.Stacks, ","); got != "Go,Node.js" {
		t.Fatalf("stacks=%q", got)
	}
	if !strings.Contains(report.Commands["build"], "go build ./...") || !strings.Contains(report.Commands["build"], "pnpm run build") {
		t.Fatalf("mixed build command=%q", report.Commands["build"])
	}
}
