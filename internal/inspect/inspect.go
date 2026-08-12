package inspect

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var documentationFiles = []string{"AGENTS.md", "ARCHITECTURE.md", "DESIGN.md", "TESTING.md", "DEPLOYMENT.md"}

type FileStatus struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Bytes  int64  `json:"bytes,omitempty"`
}

type Report struct {
	Root      string            `json:"root"`
	Stacks    []string          `json:"stacks"`
	Files     []FileStatus      `json:"files"`
	Commands  map[string]string `json:"suggested_commands"`
	Findings  []string          `json:"findings"`
	Ready     bool              `json:"ready"`
	Manifests []string          `json:"manifests"`
}

func Repository(root string) (Report, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return Report{}, err
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return Report{}, fmt.Errorf("repository root is not a directory: %s", abs)
	}
	report := Report{
		Root: abs, Commands: map[string]string{}, Stacks: []string{}, Files: []FileStatus{},
		Findings: []string{}, Manifests: []string{},
	}
	detectStacks(abs, &report)
	detectDocs(abs, &report)
	detectHarness(abs, &report)
	report.Ready = len(report.Findings) == 0
	return report, nil
}

func detectStacks(root string, report *Report) {
	type detector struct {
		file, stack, lint, build, validate string
	}
	detectors := []detector{
		{"go.mod", "Go", "go vet ./...", "go build ./...", "go test ./..."},
		{"Cargo.toml", "Rust", "cargo fmt --check && cargo clippy --all-targets --all-features -- -D warnings", "cargo build --all-targets", "cargo test --all-targets"},
	}
	commands := map[string][]string{"lint": {}, "build": {}, "validate": {}}
	for _, detector := range detectors {
		if fileExists(filepath.Join(root, detector.file)) {
			report.Stacks = append(report.Stacks, detector.stack)
			report.Manifests = append(report.Manifests, detector.file)
			commands["lint"] = append(commands["lint"], detector.lint)
			commands["build"] = append(commands["build"], detector.build)
			commands["validate"] = append(commands["validate"], detector.validate)
		}
	}
	if fileExists(filepath.Join(root, "pyproject.toml")) {
		report.Stacks = append(report.Stacks, "Python")
		report.Manifests = append(report.Manifests, "pyproject.toml")
		body, _ := os.ReadFile(filepath.Join(root, "pyproject.toml"))
		text := string(body)
		if strings.Contains(text, "ruff") {
			commands["lint"] = append(commands["lint"], "python -m ruff check .")
		}
		if strings.Contains(text, "[build-system]") {
			commands["build"] = append(commands["build"], "python -m build")
		}
		if strings.Contains(text, "pytest") || directoryExists(filepath.Join(root, "tests")) {
			commands["validate"] = append(commands["validate"], "python -m pytest")
		}
	}
	if fileExists(filepath.Join(root, "package.json")) {
		report.Stacks = append(report.Stacks, "Node.js")
		report.Manifests = append(report.Manifests, "package.json")
		packageManager := detectNodePackageManager(root)
		for phase, script := range map[string]string{"lint": "lint", "build": "build", "validate": "test"} {
			if nodeHasScript(filepath.Join(root, "package.json"), script) {
				commands[phase] = append(commands[phase], packageManager+" run "+script)
			}
		}
	}
	if len(report.Stacks) == 0 {
		report.Findings = append(report.Findings, "No supported stack manifest was detected; configure commands in .harness/config.yaml.")
	}
	for key, parts := range commands {
		report.Commands[key] = strings.Join(parts, " && ")
	}
	report.Commands["deploy"] = detectDeploy(root)
	sort.Strings(report.Manifests)
}

func detectNodePackageManager(root string) string {
	for _, candidate := range []struct{ lockfile, command string }{
		{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lockb", "bun"}, {"bun.lock", "bun"},
	} {
		if fileExists(filepath.Join(root, candidate.lockfile)) {
			return candidate.command
		}
	}
	return "npm"
}

func nodeHasScript(path, name string) bool {
	body, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var manifest struct {
		Scripts map[string]any `json:"scripts"`
	}
	return json.Unmarshal(body, &manifest) == nil && manifest.Scripts[name] != nil
}

func detectDeploy(root string) string {
	for _, candidate := range []string{"scripts/deploy-local.sh", "scripts/deploy.sh"} {
		if fileExists(filepath.Join(root, candidate)) {
			return "bash " + candidate
		}
	}
	if body, err := os.ReadFile(filepath.Join(root, "Makefile")); err == nil {
		if regexp.MustCompile(`(?m)^deploy-local\s*:`).Match(body) {
			return "make deploy-local"
		}
	}
	return ""
}

func detectDocs(root string, report *Report) {
	for _, name := range documentationFiles {
		status := FileStatus{Path: name}
		if info, err := os.Stat(filepath.Join(root, name)); err == nil && !info.IsDir() {
			status.Exists = true
			status.Bytes = info.Size()
			if info.Size() < 120 {
				report.Findings = append(report.Findings, name+" exists but is probably too short to guide an engineering agent.")
			}
		} else {
			report.Findings = append(report.Findings, name+" is missing.")
		}
		report.Files = append(report.Files, status)
	}
}

func detectHarness(root string, report *Report) {
	configPath := filepath.Join(root, ".harness", "config.yaml")
	if !fileExists(configPath) {
		report.Findings = append(report.Findings, ".harness/config.yaml is missing; run `harness init`.")
	}
	for _, name := range []string{"plan", "code", "lint", "build", "validate", "deploy", "harness-upgrade"} {
		if !fileExists(filepath.Join(root, ".agents", name+".md")) {
			report.Findings = append(report.Findings, ".agents/"+name+".md is missing.")
		}
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func directoryExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (r Report) JSON() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}
