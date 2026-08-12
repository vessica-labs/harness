package pipeline

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vessica-labs/harness/internal/config"
	"github.com/vessica-labs/harness/internal/harness"
	"github.com/vessica-labs/harness/internal/runner"
	"github.com/vessica-labs/harness/internal/state"
)

type planningRunner struct{ output string }

func (f planningRunner) Run(_ context.Context, _ runner.Request) (runner.Result, error) {
	return runner.Result{Output: f.output}, nil
}

type lifecycleRunner struct{ plan string }

func (f lifecycleRunner) Run(ctx context.Context, request runner.Request) (runner.Result, error) {
	switch {
	case strings.Contains(request.Prompt, "## Engine ticket contract"):
		path := filepath.Join(request.Root, "feature")
		if err := os.MkdirAll(path, 0o755); err != nil {
			return runner.Result{}, err
		}
		if err := os.WriteFile(filepath.Join(path, "feature.go"), []byte("package feature\n\nfunc Enabled() bool { return true }\n"), 0o644); err != nil {
			return runner.Result{}, err
		}
		if err := os.WriteFile(filepath.Join(path, "feature_test.go"), []byte("package feature\n\nimport \"testing\"\n\nfunc TestEnabled(t *testing.T) { if !Enabled() { t.Fatal(\"disabled\") } }\n"), 0o644); err != nil {
			return runner.Result{}, err
		}
		if _, err := runGit(ctx, request.Root, "add", "feature"); err != nil {
			return runner.Result{}, err
		}
		commit, err := runGit(ctx, request.Root, "commit", "-m", "feat: add enabled behavior")
		return runner.Result{Output: commit}, err
	case strings.Contains(request.Prompt, "## PR evidence"):
		return runner.Result{Output: `{"title":"Add enabled behavior","body":"## Outcome\nAdds enabled behavior.\n\n## Gate evidence\nAll configured gates passed."}`}, nil
	default:
		return runner.Result{Output: f.plan}, nil
	}
}

func TestPlanningRunsInIntegrationWorktreeAndCommitsArtifacts(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	t.Setenv("GIT_AUTHOR_NAME", "Harness Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Harness Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
	gitCommand(t, root, "init")
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/repo\n\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	spec, err := harness.CanonicalSpec(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := harness.Apply(ctx, root, spec, false); err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSpace(gitCommand(t, root, "rev-parse", "HEAD"))
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	epic, err := store.CreateEpic(ctx, state.EpicSpec{Title: "Add behavior", Body: "Implement the requested behavior."}, base, "main", "origin", "main", "test-epic")
	if err != nil {
		t.Fatal(err)
	}
	bundle := validBundle()
	body, _ := json.Marshal(bundle)
	engine := Engine{Root: root, Config: cfg, Store: store, Runner: planningRunner{output: string(body)}}
	run, created, err := engine.PrepareRun(ctx, epic.ID)
	if err != nil || !created {
		t.Fatalf("run=%+v created=%v err=%v", run, created, err)
	}
	if err := engine.Execute(ctx, run.ID, "plan"); err != nil {
		t.Fatal(err)
	}
	fresh, err := store.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Status != "awaiting_coding" || fresh.Complexity != "m" {
		t.Fatalf("run=%+v", fresh)
	}
	artifacts, err := store.ListArtifacts(ctx, run.ID)
	if err != nil || len(artifacts) != 4 {
		t.Fatalf("artifacts=%+v err=%v", artifacts, err)
	}
	for _, artifact := range artifacts {
		if _, err := os.Stat(filepath.Join(run.Worktree, filepath.FromSlash(artifact.Path))); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(artifact.Path))); !os.IsNotExist(err) {
			t.Fatalf("planning artifact leaked into user worktree: %s", artifact.Path)
		}
	}
	count := strings.TrimSpace(gitCommand(t, run.Worktree, "rev-list", "--count", base+"..HEAD"))
	if count != "1" {
		t.Fatalf("planning commit count=%s", count)
	}
}

func TestLifecycleUsesTicketWorktreeRunsGatesAndCreatesDraftPR(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	remote := t.TempDir()
	t.Setenv("GIT_AUTHOR_NAME", "Harness Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Harness Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
	gitCommand(t, root, "init")
	gitCommand(t, root, "branch", "-M", "main")
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/repo\n\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCommand(t, root, "add", "go.mod")
	gitCommand(t, root, "commit", "-m", "initial")
	spec, err := harness.CanonicalSpec(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := harness.Apply(ctx, root, spec, false); err != nil {
		t.Fatal(err)
	}
	gitCommand(t, remote, "init", "--bare")
	gitCommand(t, root, "remote", "add", "origin", remote)
	gitCommand(t, root, "push", "-u", "origin", "main")

	bin := t.TempDir()
	gh := filepath.Join(bin, "gh")
	script := "#!/bin/sh\nif [ \"$1 $2\" = \"auth status\" ]; then exit 0; fi\nif [ \"$1 $2\" = \"pr create\" ]; then echo https://github.example/pr/1; exit 0; fi\nexit 1\n"
	if err := os.WriteFile(gh, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	base := strings.TrimSpace(gitCommand(t, root, "rev-parse", "HEAD"))
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	epic, err := store.CreateEpic(ctx, state.EpicSpec{Title: "Add enabled behavior", Body: "Add a tested enabled function."}, base, "main", "origin", "main", "lifecycle-epic")
	if err != nil {
		t.Fatal(err)
	}
	bundle := validBundle()
	bundle.Complexity = "s"
	bundle.ComplexityRationale = "One focused implementation unit."
	bundle.Tickets = bundle.Tickets[:1]
	bundle.Tickets[0].OwnedPaths = []string{"feature"}
	bundle.Tickets[0].FocusedChecks = []string{"go test ./feature"}
	bundle.Tickets[0].SplitJustification = ""
	body, _ := json.Marshal(bundle)
	engine := Engine{Root: root, Config: cfg, Store: store, Runner: lifecycleRunner{plan: string(body)}}
	run, _, err := engine.PrepareRun(ctx, epic.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Execute(ctx, run.ID, "plan"); err != nil {
		t.Fatal(err)
	}
	approved, err := engine.ApproveCoding(ctx, run.ID)
	if err != nil || !approved {
		t.Fatalf("approved=%v err=%v", approved, err)
	}
	if err := engine.Execute(ctx, run.ID, "code"); err != nil {
		t.Fatal(err)
	}
	fresh, err := store.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Status != "completed" || fresh.PRURL != "https://github.example/pr/1" {
		t.Fatalf("run=%+v", fresh)
	}
	if _, err := os.Stat(filepath.Join(root, "feature", "feature.go")); !os.IsNotExist(err) {
		t.Fatal("ticket code leaked into the user's worktree")
	}
	if _, err := os.Stat(filepath.Join(run.Worktree, "feature", "feature.go")); err != nil {
		t.Fatal(err)
	}
	remoteBranch := strings.TrimSpace(gitCommand(t, root, "ls-remote", "--heads", "origin", run.IntegrationBranch))
	if remoteBranch == "" {
		t.Fatal("integration branch was not pushed")
	}
	phases, err := store.ListPhases(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range phases {
		if phase.Status != "completed" {
			t.Fatalf("phase=%+v", phase)
		}
	}
}

func gitCommand(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	body, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, body)
	}
	return string(body)
}

func runGit(ctx context.Context, root string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	body, err := cmd.CombinedOutput()
	return string(body), err
}
