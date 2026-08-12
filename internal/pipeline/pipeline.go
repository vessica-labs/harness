package pipeline

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vessica-labs/vessica-harness/internal/config"
	"github.com/vessica-labs/vessica-harness/internal/runner"
)

type Options struct {
	Goal    string
	From    string
	Through string
	Model   string
	DryRun  bool
}

type Engine struct {
	Root   string
	Config config.Config
	Runner runner.Runner
	Output io.Writer
}

func (e Engine) Run(ctx context.Context, options Options) (State, error) {
	goal := strings.TrimSpace(options.Goal)
	if goal == "" {
		return State{}, fmt.Errorf("goal is required")
	}
	selected, err := selectPhases(e.Config.Pipeline, options.From, options.Through)
	if err != nil {
		return State{}, err
	}
	state := State{ID: newRunID(), Goal: goal, Status: "running", Root: e.Root, StartedAt: now()}
	for _, phase := range selected {
		status := "pending"
		if phase.Skip {
			status = "skipped"
		}
		state.Phases = append(state.Phases, PhaseState{Name: phase.Name, Status: status})
	}
	if options.DryRun {
		state.Status = "dry_run"
		state.FinishedAt = now()
		return state, nil
	}
	if e.Runner == nil {
		return state, fmt.Errorf("runner is not configured")
	}
	if err := saveState(e.Root, state); err != nil {
		return state, err
	}

	plan := ""
	for index, phase := range selected {
		if phase.Skip {
			continue
		}
		state.CurrentPhase = phase.Name
		state.Phases[index].Status = "running"
		state.Phases[index].StartedAt = now()
		if err := saveState(e.Root, state); err != nil {
			return state, err
		}
		if e.Output != nil {
			fmt.Fprintf(e.Output, "\n==> %s\n", phase.Name)
		}
		agentBody, err := os.ReadFile(filepath.Join(e.Root, filepath.FromSlash(phase.Agent)))
		if err != nil {
			return e.fail(state, index, fmt.Errorf("read %s agent: %w", phase.Name, err))
		}
		prompt := composePrompt(string(agentBody), state, phase, plan)
		outputRel := filepath.ToSlash(filepath.Join(".harness", "runs", state.ID, phase.Name+".md"))
		logRel := filepath.ToSlash(filepath.Join(".harness", "runs", state.ID, phase.Name+".log"))
		state.Phases[index].OutputPath = outputRel
		state.Phases[index].LogPath = logRel
		model := options.Model
		if model == "" {
			model = e.Config.Runner.Model
		}
		result, runErr := e.Runner.Run(ctx, runner.Request{
			Root: e.Root, Prompt: prompt, Sandbox: phase.Sandbox, Model: model,
			ReasoningEffort: e.Config.Runner.ReasoningEffort,
			OutputPath:      filepath.Join(e.Root, filepath.FromSlash(outputRel)),
			LogPath:         filepath.Join(e.Root, filepath.FromSlash(logRel)),
		})
		if runErr != nil {
			return e.fail(state, index, runErr)
		}
		if strings.TrimSpace(phase.Command) != "" {
			if phase.Name == "deploy" && !deployReady(result.Output) {
				return e.fail(state, index, fmt.Errorf("deploy agent did not confirm DEPLOY_READY: yes; deployment command was not run"))
			}
			if gateErr := runConfiguredCommand(ctx, e.Root, phase.Command, filepath.Join(e.Root, filepath.FromSlash(logRel)), e.Output); gateErr != nil {
				return e.fail(state, index, fmt.Errorf("%s gate failed: %w", phase.Name, gateErr))
			}
		}
		if phase.Name == "plan" {
			plan = result.Output
		}
		state.Phases[index].Status = "completed"
		state.Phases[index].FinishedAt = now()
		if err := saveState(e.Root, state); err != nil {
			return state, err
		}
	}
	state.Status = "completed"
	state.CurrentPhase = ""
	state.FinishedAt = now()
	if err := saveState(e.Root, state); err != nil {
		return state, err
	}
	return state, nil
}

func deployReady(output string) bool {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) == 0 {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(lines[len(lines)-1]), "DEPLOY_READY: yes")
}

func (e Engine) fail(state State, index int, err error) (State, error) {
	state.Status = "failed"
	state.FinishedAt = now()
	if index >= 0 && index < len(state.Phases) {
		state.Phases[index].Status = "failed"
		state.Phases[index].FinishedAt = now()
		state.Phases[index].Error = err.Error()
	}
	_ = saveState(e.Root, state)
	return state, err
}

func composePrompt(agent string, state State, phase config.Phase, plan string) string {
	var body strings.Builder
	body.WriteString(agent)
	body.WriteString("\n\n## Engine context\n\n")
	body.WriteString("You are running inside the local Vessica Harness pipeline. The Go engine owns phase order and run records. Do not invoke `harness run` recursively.\n\n")
	body.WriteString("Run ID: `" + state.ID + "`\n\n")
	body.WriteString("User goal:\n\n" + state.Goal + "\n")
	if plan != "" && phase.Name != "plan" {
		body.WriteString("\nPlan from the planning phase:\n\n" + plan + "\n")
	}
	if strings.TrimSpace(phase.Command) != "" {
		body.WriteString("\nConfigured command for this phase:\n\n```sh\n" + phase.Command + "\n```\n")
		if phase.Name == "deploy" {
			body.WriteString("Do not execute this deployment command. Inspect and prepare its prerequisites. End with exactly `DEPLOY_READY: yes` only if the Go engine should execute it once; otherwise end with `DEPLOY_READY: no` and explain the blocker.\n")
		} else {
			body.WriteString("Run this exact command from the repository root and repair failures. The Go engine will rerun it after you return; that exit status is authoritative.\n")
		}
	}
	return body.String()
}

func selectPhases(phases []config.Phase, from, through string) ([]config.Phase, error) {
	start, end := 0, len(phases)-1
	find := func(name string) int {
		for i, phase := range phases {
			if phase.Name == name {
				return i
			}
		}
		return -1
	}
	if from != "" {
		start = find(from)
		if start < 0 {
			return nil, fmt.Errorf("unknown starting phase %q", from)
		}
	}
	if through != "" {
		end = find(through)
		if end < 0 {
			return nil, fmt.Errorf("unknown ending phase %q", through)
		}
	}
	if start > end {
		return nil, fmt.Errorf("starting phase must not come after ending phase")
	}
	return phases[start : end+1], nil
}

func newRunID() string {
	random := make([]byte, 3)
	_, _ = rand.Read(random)
	return time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(random)
}
