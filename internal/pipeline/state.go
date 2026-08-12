package pipeline

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type PhaseState struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	StartedAt  string `json:"started_at,omitempty"`
	FinishedAt string `json:"finished_at,omitempty"`
	OutputPath string `json:"output_path,omitempty"`
	LogPath    string `json:"log_path,omitempty"`
	Error      string `json:"error,omitempty"`
}

type State struct {
	ID           string       `json:"id"`
	Goal         string       `json:"goal"`
	Status       string       `json:"status"`
	Root         string       `json:"root"`
	CurrentPhase string       `json:"current_phase,omitempty"`
	StartedAt    string       `json:"started_at"`
	FinishedAt   string       `json:"finished_at,omitempty"`
	Phases       []PhaseState `json:"phases"`
}

func runDir(root, id string) string {
	return filepath.Join(root, ".harness", "runs", id)
}

func statePath(root, id string) string {
	return filepath.Join(runDir(root, id), "run.json")
}

func saveState(root string, state State) error {
	body, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	dir := runDir(root, state.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "run-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(append(body, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, statePath(root, state.ID))
}

func LoadState(root, id string) (State, error) {
	body, err := os.ReadFile(statePath(root, id))
	if err != nil {
		return State{}, fmt.Errorf("read run %s: %w", id, err)
	}
	var state State
	if err := json.Unmarshal(body, &state); err != nil {
		return State{}, fmt.Errorf("parse run %s: %w", id, err)
	}
	return state, nil
}

func ListStates(root string) ([]State, error) {
	entries, err := os.ReadDir(filepath.Join(root, ".harness", "runs"))
	if os.IsNotExist(err) {
		return []State{}, nil
	}
	if err != nil {
		return nil, err
	}
	states := make([]State, 0, len(entries))
	for i := len(entries) - 1; i >= 0; i-- {
		if !entries[i].IsDir() {
			continue
		}
		state, loadErr := LoadState(root, entries[i].Name())
		if loadErr == nil {
			states = append(states, state)
		}
	}
	return states, nil
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }
