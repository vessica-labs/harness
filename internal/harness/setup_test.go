package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vessica-labs/vessica-harness/internal/config"
)

func TestSetupCreatesConfigAndPreservesEditedAgent(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/repo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	custom := []byte("# Team plan agent\n")
	if err := os.WriteFile(filepath.Join(root, ".agents", "plan.md"), custom, 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Setup(root, false, false)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(root, ".agents", "plan.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != string(custom) {
		t.Fatalf("custom agent was overwritten: %q", body)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Pipeline[0].Name != "plan" || cfg.Pipeline[len(cfg.Pipeline)-1].Name != "deploy" {
		t.Fatalf("unexpected pipeline: %+v", cfg.Pipeline)
	}
	if !strings.Contains(strings.Join(result.Preserved, ","), ".agents/plan.md") {
		t.Fatalf("preserved=%v", result.Preserved)
	}
}
