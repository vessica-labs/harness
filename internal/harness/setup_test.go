package harness

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanonicalSpecAndScopedApplyPreserveUnrelatedStagedWork(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init")
	git(t, root, "config", "user.email", "test@example.com")
	git(t, root, "config", "user.name", "Harness Test")
	write(t, root, "go.mod", "module example.test/repo\n\ngo 1.25\n")
	write(t, root, "notes.txt", "initial\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-m", "initial")
	write(t, root, "notes.txt", "unrelated staged change\n")
	git(t, root, "add", "notes.txt")

	spec, err := CanonicalSpec(root, false)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := Apply(context.Background(), root, spec, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Changes) < 10 || !strings.Contains(preview.Changes[0].Diff, "@@ complete approved file @@") {
		t.Fatalf("incomplete preview: %+v", preview.Changes)
	}
	result, err := Apply(context.Background(), root, spec, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(result.Commit) == "" {
		t.Fatal("setup did not create a scoped commit")
	}
	committed := git(t, root, "show", "--pretty=", "--name-only", "HEAD")
	if strings.Contains(committed, "notes.txt") {
		t.Fatalf("unrelated staged path was committed: %s", committed)
	}
	staged := git(t, root, "diff", "--cached", "--name-only")
	if !strings.Contains(staged, "notes.txt") {
		t.Fatalf("unrelated staged path was not preserved: %s", staged)
	}
}

func TestApplyCanInitializeGitAfterExplicitSpecApproval(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.test/repo\n")
	spec, err := CanonicalSpec(root, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_AUTHOR_NAME", "Harness Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Harness Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
	result, err := Apply(context.Background(), root, spec, false)
	if err != nil {
		t.Fatal(err)
	}
	if !result.InitializedGit || result.Commit == "" {
		t.Fatalf("result=%+v", result)
	}
}

func TestCanonicalAgentsDefineMissionMethodBoundariesAndExactSchema(t *testing.T) {
	agents := map[string]string{
		"plan": "complexity_rationale", "code": `"tdd"`, "conflict": `"staged"`,
		"lint": `"phase":"lint"`, "build": `"phase":"build"`,
		"validate": `"acceptance_evidence"`, "pr": `"title"`,
	}
	for name, roleSpecific := range agents {
		t.Run(name, func(t *testing.T) {
			body, err := CanonicalAgent(name)
			if err != nil {
				t.Fatal(err)
			}
			definition := string(body)
			for _, required := range []string{"## Mission", "## Work method", "## Boundaries", "## Output schema", "Return exactly one JSON object", roleSpecific} {
				if !strings.Contains(definition, required) {
					t.Errorf("canonical %s agent is missing %q", name, required)
				}
			}
		})
	}
}

func write(t *testing.T, root, path, body string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	body, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, body)
	}
	return string(body)
}
