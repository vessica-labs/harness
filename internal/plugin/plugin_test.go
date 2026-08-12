package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallCodexAndClaudeBundlesShareKnowledgeBase(t *testing.T) {
	home := t.TempDir()
	codex, err := installCodex(home)
	if err != nil {
		t.Fatal(err)
	}
	claude, err := installClaude(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range []Result{codex, claude} {
		knowledge := filepath.Join(result.Path, "skills", "engineering-harness", "references", "knowledge-base.md")
		body, err := os.ReadFile(knowledge)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), "Vessica Harness knowledge base") {
			t.Fatalf("knowledge base missing from %s", result.Client)
		}
	}
	body, err := os.ReadFile(codex.Marketplace)
	if err != nil {
		t.Fatal(err)
	}
	var marketplace map[string]any
	if err := json.Unmarshal(body, &marketplace); err != nil {
		t.Fatal(err)
	}
	if marketplace["name"] != "personal" {
		t.Fatalf("marketplace=%v", marketplace)
	}
}
