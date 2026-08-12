package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRejectsVersionOneWithSetupMigration(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(root), []byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(root)
	if err == nil || !strings.Contains(err.Error(), "setup interview") || !strings.Contains(err.Error(), "version 2") {
		t.Fatalf("err=%v", err)
	}
}

func TestDefaultV2LifecycleContract(t *testing.T) {
	cfg := Default(map[string]string{"lint": "lint", "build": "build", "validate": "test"})
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.Execution.Concurrency != 3 || cfg.Execution.ClaimLease != "10m" || cfg.Execution.GateRepairAttempts != 2 {
		t.Fatalf("execution=%+v", cfg.Execution)
	}
	if _, ok := cfg.Commands["deploy"]; ok {
		t.Fatal("deploy command must not exist in v2")
	}
}
