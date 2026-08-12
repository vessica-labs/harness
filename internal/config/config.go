package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DirName    = ".harness"
	ConfigFile = "config.yaml"
	Version    = 2
)

type Config struct {
	Version   int               `yaml:"version" json:"version"`
	Runner    RunnerConfig      `yaml:"runner" json:"runner"`
	Execution ExecutionConfig   `yaml:"execution" json:"execution"`
	Artifacts ArtifactsConfig   `yaml:"artifacts" json:"artifacts"`
	Agents    map[string]string `yaml:"agents" json:"agents"`
	Commands  map[string]string `yaml:"commands" json:"commands"`
	Git       GitConfig         `yaml:"git" json:"git"`
}

type RunnerConfig struct {
	Command         string `yaml:"command" json:"command"`
	Model           string `yaml:"model,omitempty" json:"model,omitempty"`
	ReasoningEffort string `yaml:"reasoning_effort,omitempty" json:"reasoning_effort,omitempty"`
}

type ExecutionConfig struct {
	Concurrency        int    `yaml:"concurrency" json:"concurrency"`
	WorktreeRoot       string `yaml:"worktree_root" json:"worktree_root"`
	ClaimLease         string `yaml:"claim_lease" json:"claim_lease"`
	HeartbeatInterval  string `yaml:"heartbeat_interval" json:"heartbeat_interval"`
	GateRepairAttempts int    `yaml:"gate_repair_attempts" json:"gate_repair_attempts"`
}

type ArtifactsConfig struct {
	Directory string `yaml:"directory" json:"directory"`
}

type GitConfig struct {
	Remote string `yaml:"remote" json:"remote"`
	PRMode string `yaml:"pr_mode" json:"pr_mode"`
}

func Path(root string) string { return filepath.Join(root, DirName, ConfigFile) }

func Default(commands map[string]string) Config {
	return Config{
		Version: Version,
		Runner:  RunnerConfig{Command: "codex"},
		Execution: ExecutionConfig{
			Concurrency: 3, WorktreeRoot: ".harness/worktrees", ClaimLease: "10m",
			HeartbeatInterval: "1m", GateRepairAttempts: 2,
		},
		Artifacts: ArtifactsConfig{Directory: "docs/epics"},
		Agents: map[string]string{
			"plan": ".agents/plan.md", "code": ".agents/code.md", "conflict": ".agents/conflict.md",
			"lint": ".agents/lint.md", "build": ".agents/build.md", "validate": ".agents/validate.md", "pr": ".agents/pr.md",
		},
		Commands: map[string]string{
			"lint": strings.TrimSpace(commands["lint"]), "build": strings.TrimSpace(commands["build"]),
			"validate": strings.TrimSpace(commands["validate"]),
		},
		Git: GitConfig{Remote: "origin", PRMode: "draft"},
	}
}

func Load(root string) (Config, error) {
	data, err := os.ReadFile(Path(root))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("harness is not set up; install the Codex plugin and ask it to set up this repository")
		}
		return Config{}, fmt.Errorf("read harness config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse harness config: %w", err)
	}
	if cfg.Version == 1 {
		return Config{}, fmt.Errorf("harness config version 1 is unsupported; rerun the plugin setup interview to migrate to version 2")
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func Encode(cfg Config) ([]byte, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	body, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("encode harness config: %w", err)
	}
	return body, nil
}

func Save(root string, cfg Config) error {
	body, err := Encode(cfg)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(root, DirName), 0o755); err != nil {
		return fmt.Errorf("create harness directory: %w", err)
	}
	if err := os.WriteFile(Path(root), body, 0o644); err != nil {
		return fmt.Errorf("write harness config: %w", err)
	}
	return nil
}

func (c Config) Validate() error {
	if c.Version != Version {
		return fmt.Errorf("unsupported harness config version %d", c.Version)
	}
	if strings.TrimSpace(c.Runner.Command) == "" {
		return fmt.Errorf("runner.command is required")
	}
	if c.Execution.Concurrency < 1 {
		return fmt.Errorf("execution.concurrency must be positive")
	}
	if c.Execution.GateRepairAttempts < 0 {
		return fmt.Errorf("execution.gate_repair_attempts must not be negative")
	}
	for name, value := range map[string]string{"worktree_root": c.Execution.WorktreeRoot, "artifacts.directory": c.Artifacts.Directory} {
		if err := validateRelativePath(name, value); err != nil {
			return err
		}
	}
	for name, value := range c.Agents {
		if err := validateRelativePath("agents."+name, value); err != nil {
			return err
		}
	}
	for _, required := range []string{"plan", "code", "conflict", "lint", "build", "validate", "pr"} {
		if strings.TrimSpace(c.Agents[required]) == "" {
			return fmt.Errorf("agents.%s is required", required)
		}
	}
	if strings.TrimSpace(c.Git.Remote) == "" {
		return fmt.Errorf("git.remote is required")
	}
	if c.Git.PRMode != "draft" {
		return fmt.Errorf("git.pr_mode must be draft")
	}
	if _, err := c.ClaimLeaseDuration(); err != nil {
		return err
	}
	if _, err := c.HeartbeatDuration(); err != nil {
		return err
	}
	return nil
}

func (c Config) ClaimLeaseDuration() (time.Duration, error) {
	return parsePositiveDuration("execution.claim_lease", c.Execution.ClaimLease)
}

func (c Config) HeartbeatDuration() (time.Duration, error) {
	return parsePositiveDuration("execution.heartbeat_interval", c.Execution.HeartbeatInterval)
}

func parsePositiveDuration(name, value string) (time.Duration, error) {
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", name)
	}
	return d, nil
}

func validateRelativePath(name, value string) error {
	value = strings.TrimSpace(value)
	if value == "" || filepath.IsAbs(value) {
		return fmt.Errorf("%s must be a non-empty repository-relative path", name)
	}
	clean := filepath.Clean(value)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%s escapes the repository", name)
	}
	return nil
}
