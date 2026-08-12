package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	DirName    = ".harness"
	ConfigFile = "config.yaml"
)

type Config struct {
	Version  int          `yaml:"version" json:"version"`
	Runner   RunnerConfig `yaml:"runner" json:"runner"`
	Pipeline []Phase      `yaml:"pipeline" json:"pipeline"`
}

type RunnerConfig struct {
	Command         string `yaml:"command" json:"command"`
	Model           string `yaml:"model,omitempty" json:"model,omitempty"`
	ReasoningEffort string `yaml:"reasoning_effort,omitempty" json:"reasoning_effort,omitempty"`
}

type Phase struct {
	Name    string `yaml:"name" json:"name"`
	Agent   string `yaml:"agent" json:"agent"`
	Sandbox string `yaml:"sandbox" json:"sandbox"`
	Command string `yaml:"command,omitempty" json:"command,omitempty"`
	Skip    bool   `yaml:"skip,omitempty" json:"skip,omitempty"`
}

func Path(root string) string {
	return filepath.Join(root, DirName, ConfigFile)
}

func Default(commands map[string]string) Config {
	phase := func(name, sandbox string) Phase {
		return Phase{Name: name, Agent: filepath.ToSlash(filepath.Join(".agents", name+".md")), Sandbox: sandbox, Command: commands[name]}
	}
	commandPhase := func(name string) Phase {
		configured := phase(name, "workspace-write")
		configured.Skip = strings.TrimSpace(configured.Command) == ""
		return configured
	}
	return Config{
		Version: 1,
		Runner:  RunnerConfig{Command: "codex"},
		Pipeline: []Phase{
			phase("plan", "read-only"),
			phase("code", "workspace-write"),
			commandPhase("lint"),
			commandPhase("build"),
			commandPhase("validate"),
			commandPhase("deploy"),
		},
	}
}

func Load(root string) (Config, error) {
	data, err := os.ReadFile(Path(root))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("harness is not initialized; run `harness init`")
		}
		return Config{}, fmt.Errorf("read harness config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse harness config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func Save(root string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode harness config: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(root, DirName), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(Path(root), data, 0o644); err != nil {
		return fmt.Errorf("write harness config: %w", err)
	}
	return nil
}

func (c Config) Validate() error {
	if c.Version != 1 {
		return fmt.Errorf("unsupported harness config version %d", c.Version)
	}
	if strings.TrimSpace(c.Runner.Command) == "" {
		return fmt.Errorf("runner.command is required")
	}
	if len(c.Pipeline) == 0 {
		return fmt.Errorf("pipeline must contain at least one phase")
	}
	seen := map[string]bool{}
	for _, phase := range c.Pipeline {
		if strings.TrimSpace(phase.Name) == "" || strings.TrimSpace(phase.Agent) == "" {
			return fmt.Errorf("every pipeline phase requires name and agent")
		}
		if seen[phase.Name] {
			return fmt.Errorf("duplicate pipeline phase %q", phase.Name)
		}
		seen[phase.Name] = true
		switch phase.Sandbox {
		case "read-only", "workspace-write", "danger-full-access":
		default:
			return fmt.Errorf("phase %q has invalid sandbox %q", phase.Name, phase.Sandbox)
		}
	}
	return nil
}
