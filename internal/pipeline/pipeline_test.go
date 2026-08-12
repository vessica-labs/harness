package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vessica-labs/vessica-harness/internal/config"
	"github.com/vessica-labs/vessica-harness/internal/runner"
)

type fakeRunner struct {
	phases []string
}

func (f *fakeRunner) Run(_ context.Context, request runner.Request) (runner.Result, error) {
	phase := filepath.Base(request.OutputPath)
	f.phases = append(f.phases, phase[:len(phase)-len(filepath.Ext(phase))])
	if err := os.MkdirAll(filepath.Dir(request.OutputPath), 0o755); err != nil {
		return runner.Result{}, err
	}
	if err := os.WriteFile(request.OutputPath, []byte("completed "+phase), 0o644); err != nil {
		return runner.Result{}, err
	}
	if err := os.WriteFile(request.LogPath, []byte("log"), 0o644); err != nil {
		return runner.Result{}, err
	}
	return runner.Result{Output: "completed " + phase}, nil
}

func TestEngineRunsOrderedPhasesAndSkipsDeploy(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	phases := []config.Phase{
		{Name: "plan", Agent: ".agents/plan.md", Sandbox: "read-only"},
		{Name: "code", Agent: ".agents/code.md", Sandbox: "workspace-write"},
		{Name: "deploy", Agent: ".agents/deploy.md", Sandbox: "workspace-write", Skip: true},
	}
	for _, phase := range phases {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(phase.Agent)), []byte("# "+phase.Name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fake := &fakeRunner{}
	engine := Engine{Root: root, Config: config.Config{Version: 1, Runner: config.RunnerConfig{Command: "codex"}, Pipeline: phases}, Runner: fake}
	state, err := engine.Run(context.Background(), Options{Goal: "Add a feature"})
	if err != nil {
		t.Fatal(err)
	}
	if state.Status != "completed" || state.Phases[2].Status != "skipped" {
		t.Fatalf("state=%+v", state)
	}
	if !reflect.DeepEqual(fake.phases, []string{"plan", "code"}) {
		t.Fatalf("phases=%v", fake.phases)
	}
	persisted, err := LoadState(root, state.ID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Status != "completed" {
		t.Fatalf("persisted=%+v", persisted)
	}
}

func TestEngineTreatsConfiguredCommandAsAuthoritative(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	agentPath := filepath.Join(root, ".agents", "validate.md")
	if err := os.WriteFile(agentPath, []byte("# validate"), 0o644); err != nil {
		t.Fatal(err)
	}
	phase := config.Phase{Name: "validate", Agent: ".agents/validate.md", Sandbox: "workspace-write", Command: "exit 7"}
	engine := Engine{
		Root:   root,
		Config: config.Config{Version: 1, Runner: config.RunnerConfig{Command: "codex"}, Pipeline: []config.Phase{phase}},
		Runner: &fakeRunner{},
	}
	state, err := engine.Run(context.Background(), Options{Goal: "Validate the change"})
	if err == nil {
		t.Fatal("expected gate failure")
	}
	if state.Status != "failed" || state.Phases[0].Status != "failed" {
		t.Fatalf("state=%+v", state)
	}
}

func TestDeployRequiresExplicitReadinessMarker(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".agents", "deploy.md"), []byte("# deploy"), 0o644); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(root, "deployed")
	phase := config.Phase{Name: "deploy", Agent: ".agents/deploy.md", Sandbox: "workspace-write", Command: "touch deployed"}
	engine := Engine{
		Root:   root,
		Config: config.Config{Version: 1, Runner: config.RunnerConfig{Command: "codex"}, Pipeline: []config.Phase{phase}},
		Runner: &fakeRunner{},
	}
	state, err := engine.Run(context.Background(), Options{Goal: "Deploy locally"})
	if err == nil {
		t.Fatal("expected deploy preflight failure")
	}
	if state.Status != "failed" {
		t.Fatalf("state=%+v", state)
	}
	if _, statErr := os.Stat(markerPath); !os.IsNotExist(statErr) {
		t.Fatalf("deployment command ran without readiness: %v", statErr)
	}
}
