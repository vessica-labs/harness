package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vessica-labs/harness/internal/config"
	"github.com/vessica-labs/harness/internal/inspect"
	"github.com/vessica-labs/harness/internal/repo"
	"gopkg.in/yaml.v3"
)

var rootDocs = map[string]bool{
	"AGENTS.md": true, "ARCHITECTURE.md": true, "DESIGN.md": true,
	"TESTING.md": true, "SECURITY.md": true, "DEPLOYMENT.md": true,
}

var agentNames = []string{"README", "plan", "code", "conflict", "lint", "build", "validate", "pr"}

type SetupContext struct {
	Inspection   inspect.Report    `json:"inspection"`
	Existing     map[string]string `json:"existing"`
	AllowedPaths []string          `json:"allowed_paths"`
	Prompt       string            `json:"prompt"`
}

type SetupSpec struct {
	InitializeGit bool       `json:"initialize_git,omitempty"`
	Files         []SpecFile `json:"files"`
}

type SpecFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type SetupChange struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Before string `json:"before,omitempty"`
	After  string `json:"after"`
	Diff   string `json:"diff"`
}

type SetupResult struct {
	Root           string        `json:"root"`
	DryRun         bool          `json:"dry_run"`
	Changes        []SetupChange `json:"changes"`
	Commit         string        `json:"commit,omitempty"`
	InitializedGit bool          `json:"initialized_git,omitempty"`
}

type setupBackup struct {
	path   string
	body   []byte
	exists bool
}

func Context(root string) (SetupContext, error) {
	report, err := inspect.Repository(root)
	if err != nil {
		return SetupContext{}, err
	}
	allowed := []string{".harness/config.yaml", ".harness/.gitignore"}
	for path := range rootDocs {
		allowed = append(allowed, path)
	}
	for _, name := range agentNames {
		allowed = append(allowed, filepath.ToSlash(filepath.Join(".agents", name+".md")))
	}
	sort.Strings(allowed)
	existing := map[string]string{}
	for _, path := range allowed {
		if body, readErr := os.ReadFile(filepath.Join(report.Root, filepath.FromSlash(path))); readErr == nil {
			existing[path] = string(body)
		}
	}
	return SetupContext{Inspection: report, Existing: existing, AllowedPaths: allowed, Prompt: setupPrompt(report)}, nil
}

func setupPrompt(report inspect.Report) string {
	stack := strings.Join(report.Stacks, ", ")
	if stack == "" {
		stack = "none detected"
	}
	return fmt.Sprintf(`You are the Vessica Harness setup interviewer for this repository.

Detected stack: %s
Detected manifests: %s
Suggested commands: lint=%q, build=%q, validate=%q

Interview policy:
- First describe the detected technology and existing guidance.
- Ask only for missing, contradictory, or preference-driven details when a stack exists.
- With no stack, ask for intended language/framework, package manager, architecture, commands, conventions, testing, security, and deployment. Accept TBD.
- Capture exact commands and durable decisions; never invent tools or targets.
- Preserve useful existing human decisions and propose a merged result.

Output a JSON SetupSpec with initialize_git and files. Files may include only the six root engineering documents, .harness/config.yaml, .harness/.gitignore, and canonical .agents files. Every file must contain complete final content.`, stack, strings.Join(report.Manifests, ", "), report.Commands["lint"], report.Commands["build"], report.Commands["validate"])
}

func ReadSpec(path string) (SetupSpec, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return SetupSpec{}, fmt.Errorf("read setup spec: %w", err)
	}
	var spec SetupSpec
	if err := json.Unmarshal(body, &spec); err != nil {
		return SetupSpec{}, fmt.Errorf("parse setup spec: %w", err)
	}
	return spec, ValidateSpec(spec)
}

func ValidateSpec(spec SetupSpec) error {
	if len(spec.Files) == 0 {
		return fmt.Errorf("setup spec contains no files")
	}
	seen := map[string]bool{}
	for _, file := range spec.Files {
		path := filepath.ToSlash(filepath.Clean(file.Path))
		if !allowedSetupPath(path) {
			return fmt.Errorf("setup path is not allowed: %s", file.Path)
		}
		if seen[path] {
			return fmt.Errorf("duplicate setup path: %s", path)
		}
		seen[path] = true
		if strings.TrimSpace(file.Content) == "" {
			return fmt.Errorf("setup file is empty: %s", path)
		}
		if path == ".harness/config.yaml" {
			tmp, err := os.CreateTemp("", "harness-config-*.yaml")
			if err != nil {
				return err
			}
			name := tmp.Name()
			if _, err = tmp.WriteString(file.Content); err == nil {
				err = tmp.Close()
			} else {
				_ = tmp.Close()
			}
			defer os.Remove(name)
			if err != nil {
				return err
			}
			body, err := os.ReadFile(name)
			if err != nil {
				return err
			}
			var cfg config.Config
			if err := jsonOrYAML(body, &cfg); err != nil {
				return fmt.Errorf("invalid config in setup spec: %w", err)
			}
			if err := cfg.Validate(); err != nil {
				return err
			}
		}
	}
	for _, required := range []string{"AGENTS.md", "ARCHITECTURE.md", "DESIGN.md", "TESTING.md", "SECURITY.md", "DEPLOYMENT.md", ".harness/config.yaml", ".harness/.gitignore"} {
		if !seen[required] {
			return fmt.Errorf("setup spec missing required file %s", required)
		}
	}
	for _, name := range agentNames {
		path := filepath.ToSlash(filepath.Join(".agents", name+".md"))
		if !seen[path] {
			return fmt.Errorf("setup spec missing required file %s", path)
		}
	}
	return nil
}

func jsonOrYAML(body []byte, cfg *config.Config) error {
	// Config is YAML in normal setup; JSON is valid YAML and useful in tests.
	return yaml.Unmarshal(body, cfg)
}

func allowedSetupPath(path string) bool {
	if rootDocs[path] {
		return true
	}
	if path == ".harness/config.yaml" || path == ".harness/.gitignore" {
		return true
	}
	if strings.HasPrefix(path, ".agents/") && strings.HasSuffix(path, ".md") {
		name := strings.TrimSuffix(strings.TrimPrefix(path, ".agents/"), ".md")
		for _, allowed := range agentNames {
			if name == allowed {
				return true
			}
		}
	}
	return false
}

func Apply(ctx context.Context, root string, spec SetupSpec, dryRun bool) (SetupResult, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return SetupResult{}, err
	}
	if err := ValidateSpec(spec); err != nil {
		return SetupResult{}, err
	}
	result := SetupResult{Root: abs, DryRun: dryRun}
	for _, file := range spec.Files {
		path := filepath.ToSlash(filepath.Clean(file.Path))
		before, _ := os.ReadFile(filepath.Join(abs, filepath.FromSlash(path)))
		if string(before) != file.Content {
			action := "update"
			if len(before) == 0 {
				action = "create"
			}
			result.Changes = append(result.Changes, SetupChange{Path: path, Action: action, Before: string(before), After: file.Content, Diff: completeDiff(path, string(before), file.Content)})
		}
	}
	if dryRun {
		return result, nil
	}
	if len(result.Changes) == 0 {
		return result, nil
	}
	gitDir := filepath.Join(abs, ".git")
	if _, statErr := os.Stat(gitDir); os.IsNotExist(statErr) {
		if !spec.InitializeGit {
			return result, fmt.Errorf("folder is not a Git repository; set initialize_git after user confirmation")
		}
		if _, err := repo.Git(ctx, abs, "init"); err != nil {
			return result, err
		}
		result.InitializedGit = true
	} else if statErr != nil {
		return result, statErr
	}
	var backups []setupBackup
	for _, change := range result.Changes {
		target := filepath.Join(abs, filepath.FromSlash(change.Path))
		body, readErr := os.ReadFile(target)
		backups = append(backups, setupBackup{path: target, body: body, exists: readErr == nil})
		if err := writeAtomic(target, []byte(change.After)); err != nil {
			restore(backups)
			return result, err
		}
	}
	paths := make([]string, 0, len(result.Changes))
	for _, change := range result.Changes {
		paths = append(paths, change.Path)
	}
	args := append([]string{"add", "--"}, paths...)
	if _, err := repo.Git(ctx, abs, args...); err != nil {
		restore(backups)
		return result, err
	}
	commitArgs := append([]string{"commit", "--only", "-m", "harness: initialize repository guidance", "--"}, paths...)
	if _, err := repo.Git(ctx, abs, commitArgs...); err != nil {
		resetArgs := append([]string{"reset", "--"}, paths...)
		_, _ = repo.Git(ctx, abs, resetArgs...)
		restore(backups)
		return result, err
	}
	result.Commit, err = repo.Git(ctx, abs, "rev-parse", "HEAD")
	return result, err
}

func completeDiff(path, before, after string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "--- a/%s\n+++ b/%s\n@@ complete approved file @@\n", path, path)
	for _, line := range strings.Split(strings.TrimSuffix(before, "\n"), "\n") {
		if before != "" {
			fmt.Fprintln(&out, "-"+line)
		}
	}
	for _, line := range strings.Split(strings.TrimSuffix(after, "\n"), "\n") {
		if after != "" {
			fmt.Fprintln(&out, "+"+line)
		}
	}
	return out.String()
}

func writeAtomic(path string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".harness-setup-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.Write(body); err == nil {
		err = tmp.Chmod(0o644)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path)
}
func restore(backups []setupBackup) {
	for _, item := range backups {
		if item.exists {
			_ = writeAtomic(item.path, item.body)
		} else {
			_ = os.Remove(item.path)
		}
	}
}

func CanonicalSpec(root string, initializeGit bool) (SetupSpec, error) {
	ctx, err := Context(root)
	if err != nil {
		return SetupSpec{}, err
	}
	cfg := config.Default(ctx.Inspection.Commands)
	encoded, err := config.Encode(cfg)
	if err != nil {
		return SetupSpec{}, err
	}
	files := []SpecFile{
		{Path: ".harness/.gitignore", Content: "state.db\nstate.db-shm\nstate.db-wal\nruns/\nworktrees/\n"},
		{Path: ".harness/config.yaml", Content: string(encoded)},
	}
	err = fs.WalkDir(canonicalAgents, "agents", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		body, err := canonicalAgents.ReadFile(path)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(filepath.ToSlash(path), "agents/")
		files = append(files, SpecFile{Path: ".agents/" + rel, Content: string(body)})
		return nil
	})
	if err != nil {
		return SetupSpec{}, err
	}
	for _, name := range []string{"AGENTS.md", "ARCHITECTURE.md", "DESIGN.md", "TESTING.md", "SECURITY.md", "DEPLOYMENT.md"} {
		content := ctx.Existing[name]
		if strings.TrimSpace(content) == "" {
			content = "# " + strings.TrimSuffix(name, ".md") + "\n\nTBD during the setup interview.\n"
		}
		files = append(files, SpecFile{Path: name, Content: content})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return SetupSpec{InitializeGit: initializeGit, Files: files}, nil
}

func CanonicalAgent(name string) ([]byte, error) {
	if strings.ContainsAny(name, "/\\") || name == "" {
		return nil, fmt.Errorf("invalid agent name %q", name)
	}
	return canonicalAgents.ReadFile("agents/" + name + ".md")
}
