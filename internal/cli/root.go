package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/vessica-labs/harness/internal/config"
	"github.com/vessica-labs/harness/internal/harness"
	"github.com/vessica-labs/harness/internal/pipeline"
	"github.com/vessica-labs/harness/internal/repo"
	"github.com/vessica-labs/harness/internal/runner"
	"github.com/vessica-labs/harness/internal/state"
	"github.com/vessica-labs/harness/internal/version"
)

type app struct {
	root string
	json bool
	out  io.Writer
	in   io.Reader
}

func NewRootCommand() *cobra.Command {
	a := &app{out: os.Stdout, in: os.Stdin}
	cmd := &cobra.Command{Use: "harness", Short: "Plugin-first local engineering orchestration", SilenceUsage: true, SilenceErrors: true, PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if a.root == "" {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			a.root = cwd
		}
		abs, err := filepath.Abs(a.root)
		if err != nil {
			return err
		}
		a.root = abs
		return nil
	}}
	cmd.PersistentFlags().StringVarP(&a.root, "root", "C", "", "repository root (default: current directory)")
	cmd.PersistentFlags().BoolVar(&a.json, "json", false, "write machine-readable JSON")
	cmd.AddCommand(newSetupCommand(a), newEpicCommand(a), newRunCommand(a), newVersionCommand(a), newWorkerCommand(a))
	return cmd
}

func newSetupCommand(a *app) *cobra.Command {
	parent := &cobra.Command{Use: "setup", Short: "Interview the user and install Harness v2", RunE: func(cmd *cobra.Command, args []string) error {
		return runTerminalSetup(cmd.Context(), a)
	}}
	parent.AddCommand(&cobra.Command{Use: "context", Short: "Inspect the repository for the setup interview", RunE: func(cmd *cobra.Command, args []string) error {
		if !a.json {
			return fmt.Errorf("setup context is a machine interface; pass --json")
		}
		value, err := harness.Context(a.root)
		if err != nil {
			return err
		}
		return a.print(value, func() {})
	}})
	var specFile string
	var dryRun, yes bool
	apply := &cobra.Command{Use: "apply", Short: "Preview or apply an approved setup specification", RunE: func(cmd *cobra.Command, args []string) error {
		if strings.TrimSpace(specFile) == "" {
			return fmt.Errorf("--spec-file is required")
		}
		if dryRun == yes {
			return fmt.Errorf("choose exactly one of --dry-run or --yes")
		}
		spec, err := harness.ReadSpec(specFile)
		if err != nil {
			return err
		}
		result, err := harness.Apply(cmd.Context(), a.root, spec, dryRun)
		if err != nil {
			return err
		}
		return a.print(result, func() { printSetupResult(a.out, result) })
	}}
	apply.Flags().StringVar(&specFile, "spec-file", "", "approved setup specification JSON file")
	apply.Flags().BoolVar(&dryRun, "dry-run", false, "show the complete restricted diff")
	apply.Flags().BoolVar(&yes, "yes", false, "apply and commit the approved paths")
	parent.AddCommand(apply)
	return parent
}

func runTerminalSetup(ctx context.Context, a *app) error {
	setupContext, err := harness.Context(a.root)
	if err != nil {
		return err
	}
	if a.json {
		return fmt.Errorf("interactive setup does not support --json; use setup context/apply for plugin automation")
	}
	fmt.Fprintln(a.out, "Detected stacks: "+orNone(setupContext.Inspection.Stacks))
	fmt.Fprintln(a.out, "Detected manifests: "+orNone(setupContext.Inspection.Manifests))
	fmt.Fprintln(a.out, "Suggested commands:")
	for _, name := range []string{"lint", "build", "validate"} {
		fmt.Fprintf(a.out, "  %-8s %s\n", name, emptyDefault(setupContext.Inspection.Commands[name], "TBD"))
	}
	questions := []string{
		"Languages, frameworks, package managers, or versions to add/correct (TBD is allowed)",
		"Architecture boundaries and dependency rules",
		"Lint command",
		"Build command",
		"Validation/test command",
		"Code style, naming, and review conventions",
		"Security, privacy, and secrets constraints",
		"Deployment environment and release procedure",
		"If this is not a Git repository, initialize Git and create the setup commit? (yes/no)",
	}
	reader := bufio.NewReader(a.in)
	answers := map[string]string{}
	for _, question := range questions {
		fmt.Fprint(a.out, question+": ")
		value, readErr := reader.ReadString('\n')
		if readErr != nil && strings.TrimSpace(value) == "" {
			return fmt.Errorf("read setup interview: %w", readErr)
		}
		answers[question] = strings.TrimSpace(value)
	}
	spec, err := generateSetupSpec(ctx, a.root, setupContext, answers)
	if err != nil {
		return err
	}
	preview, err := harness.Apply(ctx, a.root, spec, true)
	if err != nil {
		return err
	}
	printSetupResult(a.out, preview)
	fmt.Fprint(a.out, "Apply this exact diff and create a scoped setup commit? [y/N]: ")
	confirm, _ := reader.ReadString('\n')
	if !strings.EqualFold(strings.TrimSpace(confirm), "y") && !strings.EqualFold(strings.TrimSpace(confirm), "yes") {
		return fmt.Errorf("setup cancelled")
	}
	result, err := harness.Apply(ctx, a.root, spec, false)
	if err != nil {
		return err
	}
	printSetupResult(a.out, result)
	fmt.Fprintln(a.out, "\nTour: create an epic, plan it to awaiting_coding, approve coding, watch resumable events, inspect local evidence, and customize tracked .agents instructions. Integration worktrees remain available until explicit cleanup.")
	return nil
}

func generateSetupSpec(ctx context.Context, root string, setupContext harness.SetupContext, answers map[string]string) (harness.SetupSpec, error) {
	baseline, err := harness.CanonicalSpec(root, false)
	if err != nil {
		return harness.SetupSpec{}, err
	}
	payload, _ := json.MarshalIndent(map[string]any{"context": setupContext, "answers": answers, "baseline": baseline}, "", "  ")
	tempDir, err := os.MkdirTemp("", "harness-setup-")
	if err != nil {
		return harness.SetupSpec{}, err
	}
	defer os.RemoveAll(tempDir)
	prompt := setupContext.Prompt + "\n\nReturn exactly one JSON SetupSpec object with initialize_git and files. Include every approved path exactly once. Merge evidenced existing guidance rather than replacing human decisions. Use the answers below; explicit TBD values must remain visible.\n\n" + string(payload)
	result, err := (runner.Codex{Command: "codex"}).Run(ctx, runner.Request{Root: root, Prompt: prompt, Sandbox: "read-only", OutputPath: filepath.Join(tempDir, "spec.json"), LogPath: filepath.Join(tempDir, "setup.log")})
	if err != nil {
		return harness.SetupSpec{}, err
	}
	var spec harness.SetupSpec
	if err := json.Unmarshal([]byte(extractObject(result.Output)), &spec); err != nil {
		return harness.SetupSpec{}, fmt.Errorf("parse setup agent specification: %w", err)
	}
	if err := harness.ValidateSpec(spec); err != nil {
		return harness.SetupSpec{}, err
	}
	return spec, nil
}

func newEpicCommand(a *app) *cobra.Command {
	parent := &cobra.Command{Use: "epic", Short: "Create and inspect pinned engineering epics"}
	var specFile, idempotencyKey string
	var yes bool
	create := &cobra.Command{Use: "create", Short: "Create an epic pinned to committed HEAD", RunE: func(cmd *cobra.Command, args []string) error {
		if !yes {
			return fmt.Errorf("epic creation requires --yes")
		}
		if specFile == "" || idempotencyKey == "" {
			return fmt.Errorf("--spec-file and --idempotency-key are required")
		}
		body, err := os.ReadFile(specFile)
		if err != nil {
			return err
		}
		var spec state.EpicSpec
		if err := json.Unmarshal(body, &spec); err != nil {
			return fmt.Errorf("parse epic spec: %w", err)
		}
		if strings.TrimSpace(spec.Title) == "" || strings.TrimSpace(spec.Body) == "" {
			return fmt.Errorf("epic spec requires title and body")
		}
		cfg, store, err := loadRuntime(a.root)
		if err != nil {
			return err
		}
		defer store.Close()
		base, branch, remote, upstream, dirty, err := gitBase(cmd.Context(), a.root, cfg.Git.Remote)
		if err != nil {
			return err
		}
		created, err := store.CreateEpic(cmd.Context(), spec, base, branch, remote, upstream, idempotencyKey)
		if err != nil {
			return err
		}
		value := struct {
			Epic       state.Epic `json:"epic"`
			DirtyPaths []string   `json:"excluded_dirty_paths"`
		}{*created, dirty}
		return a.print(value, func() {
			fmt.Fprintf(a.out, "Epic %s created at %s; %d dirty paths were excluded.\n", created.ID, created.BaseSHA, len(dirty))
		})
	}}
	create.Flags().StringVar(&specFile, "spec-file", "", "epic intent JSON file")
	create.Flags().StringVar(&idempotencyKey, "idempotency-key", "", "stable request key")
	create.Flags().BoolVar(&yes, "yes", false, "confirm epic creation")
	parent.AddCommand(create)
	parent.AddCommand(&cobra.Command{Use: "list", Short: "List epics", RunE: func(cmd *cobra.Command, args []string) error {
		_, store, err := loadRuntime(a.root)
		if err != nil {
			return err
		}
		defer store.Close()
		values, err := store.ListEpics(cmd.Context())
		if err != nil {
			return err
		}
		return a.print(values, func() {
			for _, epic := range values {
				fmt.Fprintf(a.out, "%-28s %-10s %s\n", epic.ID, epic.Status, epic.Title)
			}
		})
	}})
	parent.AddCommand(&cobra.Command{Use: "view <epic-id>", Short: "View an epic", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		_, store, err := loadRuntime(a.root)
		if err != nil {
			return err
		}
		defer store.Close()
		value, err := store.GetEpic(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		return a.print(value, func() {
			fmt.Fprintf(a.out, "%s — %s\n%s\nBase: %s (%s)\n", value.ID, value.Title, value.Body, value.BaseSHA, value.BaseBranch)
		})
	}})
	return parent
}

func newRunCommand(a *app) *cobra.Command {
	parent := &cobra.Command{Use: "run", Short: "Plan, approve, execute, monitor, and recover epic runs"}
	parent.AddCommand(newRunStartCommand(a), newRunContinueCommand(a), newRunReplanCommand(a), newRunStatusCommand(a), newRunListCommand(a), newRunArtifactsCommand(a), newRunWatchCommand(a), newRunResumeCommand(a), newRunCleanupCommand(a))
	return parent
}

func newRunStartCommand(a *app) *cobra.Command {
	var through string
	var detach, yes bool
	cmd := &cobra.Command{Use: "start <epic-id>", Short: "Create an isolated run and plan the epic", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if !yes || through != "plan" {
			return fmt.Errorf("run start requires --through plan --yes")
		}
		engine, closeStore, err := loadEngine(a)
		if err != nil {
			return err
		}
		defer closeStore()
		run, created, err := engine.PrepareRun(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		if !created {
			return a.print(run, func() { fmt.Fprintf(a.out, "Epic already has run %s (%s).\n", run.ID, run.Status) })
		}
		if detach {
			if err := detachWorker(a.root, run.ID, "plan"); err != nil {
				return err
			}
		} else if err := engine.Execute(cmd.Context(), run.ID, "plan"); err != nil {
			return err
		}
		fresh, _ := engine.Store.GetRun(cmd.Context(), run.ID)
		return a.print(fresh, func() { fmt.Fprintf(a.out, "Run %s started for planning.\n", run.ID) })
	}}
	cmd.Flags().StringVar(&through, "through", "", "must be plan; coding requires explicit continue")
	cmd.Flags().BoolVar(&detach, "detach", false, "run in a detached local worker")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm run creation")
	return cmd
}

func newRunContinueCommand(a *app) *cobra.Command {
	var detach, yes bool
	cmd := &cobra.Command{Use: "continue <run-id>", Short: "Approve coding and continue through draft PR", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if !yes {
			return fmt.Errorf("run continue requires --yes")
		}
		engine, closeStore, err := loadEngine(a)
		if err != nil {
			return err
		}
		defer closeStore()
		approved, err := engine.ApproveCoding(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		if !approved {
			run, loadErr := engine.Store.GetRun(cmd.Context(), args[0])
			if loadErr != nil {
				return loadErr
			}
			return a.print(run, func() { fmt.Fprintf(a.out, "Run %s is already %s.\n", args[0], run.Status) })
		}
		if detach {
			err = detachWorker(a.root, args[0], "code")
		} else {
			err = engine.Execute(cmd.Context(), args[0], "code")
		}
		if err != nil {
			return err
		}
		run, _ := engine.Store.GetRun(cmd.Context(), args[0])
		return a.print(run, func() { fmt.Fprintf(a.out, "Run %s coding approved.\n", args[0]) })
	}}
	cmd.Flags().BoolVar(&detach, "detach", false, "run in a detached local worker")
	cmd.Flags().BoolVar(&yes, "yes", false, "approve coding")
	return cmd
}

func newRunReplanCommand(a *app) *cobra.Command {
	var feedbackFile string
	var yes bool
	cmd := &cobra.Command{Use: "replan <run-id>", Short: "Replace an unstarted plan transactionally", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if !yes || feedbackFile == "" {
			return fmt.Errorf("run replan requires --feedback-file and --yes")
		}
		body, err := os.ReadFile(feedbackFile)
		if err != nil {
			return err
		}
		engine, closeStore, err := loadEngine(a)
		if err != nil {
			return err
		}
		defer closeStore()
		if err := engine.Replan(cmd.Context(), args[0], string(body)); err != nil {
			return err
		}
		detail, err := engine.Detail(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		return a.print(detail, func() { fmt.Fprintf(a.out, "Run %s replanned and awaiting coding.\n", args[0]) })
	}}
	cmd.Flags().StringVar(&feedbackFile, "feedback-file", "", "planning feedback file")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm plan replacement")
	return cmd
}

func newRunStatusCommand(a *app) *cobra.Command {
	return &cobra.Command{Use: "status <run-id>", Short: "Show persisted run truth", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		engine, closeStore, err := loadEngine(a)
		if err != nil {
			return err
		}
		defer closeStore()
		detail, err := engine.Detail(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		return a.print(detail, func() { printRunDetail(a.out, detail) })
	}}
}

func newRunListCommand(a *app) *cobra.Command {
	return &cobra.Command{Use: "list", Short: "List runs", RunE: func(cmd *cobra.Command, args []string) error {
		_, store, err := loadRuntime(a.root)
		if err != nil {
			return err
		}
		defer store.Close()
		values, err := store.ListRuns(cmd.Context())
		if err != nil {
			return err
		}
		return a.print(values, func() {
			for _, run := range values {
				fmt.Fprintf(a.out, "%-28s %-18s %s\n", run.ID, run.Status, run.EpicID)
			}
		})
	}}
}

func newRunArtifactsCommand(a *app) *cobra.Command {
	return &cobra.Command{Use: "artifacts <run-id>", Short: "List authoritative planning artifacts", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		_, store, err := loadRuntime(a.root)
		if err != nil {
			return err
		}
		defer store.Close()
		values, err := store.ListArtifacts(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		run, err := store.GetRun(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		type linkedArtifact struct {
			state.Artifact
			AbsolutePath string `json:"absolute_path"`
		}
		linked := make([]linkedArtifact, 0, len(values))
		for _, artifact := range values {
			linked = append(linked, linkedArtifact{Artifact: artifact, AbsolutePath: filepath.Join(run.Worktree, filepath.FromSlash(artifact.Path))})
		}
		return a.print(linked, func() {
			for _, artifact := range linked {
				fmt.Fprintln(a.out, artifact.AbsolutePath)
			}
		})
	}}
}

func newRunWatchCommand(a *app) *cobra.Command {
	var after int64
	var timeout time.Duration
	var jsonl bool
	cmd := &cobra.Command{Use: "watch <run-id>", Short: "Stream bounded resumable event batches", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if !jsonl {
			return fmt.Errorf("run watch requires --jsonl")
		}
		_, store, err := loadRuntime(a.root)
		if err != nil {
			return err
		}
		defer store.Close()
		deadline := time.Now().Add(timeout)
		encoder := json.NewEncoder(a.out)
		for {
			events, err := store.ListEvents(cmd.Context(), args[0], after)
			if err != nil {
				return err
			}
			for _, event := range events {
				if err := encoder.Encode(event); err != nil {
					return err
				}
				after = event.Seq
			}
			if len(events) > 0 || time.Now().After(deadline) {
				return nil
			}
			select {
			case <-cmd.Context().Done():
				return cmd.Context().Err()
			case <-time.After(250 * time.Millisecond):
			}
		}
	}}
	cmd.Flags().Int64Var(&after, "after-seq", 0, "return events after this sequence")
	cmd.Flags().DurationVar(&timeout, "timeout", 30*time.Second, "maximum bounded wait")
	cmd.Flags().BoolVar(&jsonl, "jsonl", false, "write one JSON event per line")
	return cmd
}

func newRunResumeCommand(a *app) *cobra.Command {
	var from string
	var detach, yes bool
	cmd := &cobra.Command{Use: "resume <run-id>", Short: "Resume persisted work from a phase", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if !yes || from == "" {
			return fmt.Errorf("run resume requires --from and --yes")
		}
		engine, closeStore, err := loadEngine(a)
		if err != nil {
			return err
		}
		defer closeStore()
		if err := engine.Store.ResumeFrom(cmd.Context(), args[0], from); err != nil {
			return err
		}
		if detach {
			err = detachWorker(a.root, args[0], from)
		} else {
			err = engine.Execute(cmd.Context(), args[0], from)
		}
		if err != nil {
			return err
		}
		run, _ := engine.Store.GetRun(cmd.Context(), args[0])
		return a.print(run, func() { fmt.Fprintf(a.out, "Run %s resumed from %s.\n", args[0], from) })
	}}
	cmd.Flags().StringVar(&from, "from", "", "phase: plan, code, lint, build, validate, or pr")
	cmd.Flags().BoolVar(&detach, "detach", false, "run in a detached local worker")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm resume")
	return cmd
}

func newRunCleanupCommand(a *app) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{Use: "cleanup <run-id>", Short: "Remove retained run worktrees", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if !yes {
			return fmt.Errorf("run cleanup requires --yes")
		}
		engine, closeStore, err := loadEngine(a)
		if err != nil {
			return err
		}
		defer closeStore()
		if err := engine.Cleanup(cmd.Context(), args[0]); err != nil {
			return err
		}
		return a.print(map[string]any{"run_id": args[0], "cleaned": true}, func() { fmt.Fprintf(a.out, "Run %s worktrees removed.\n", args[0]) })
	}}
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm cleanup")
	return cmd
}

func newWorkerCommand(a *app) *cobra.Command {
	var from string
	cmd := &cobra.Command{Use: "worker <run-id>", Hidden: true, Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		engine, closeStore, err := loadEngine(a)
		if err != nil {
			return err
		}
		defer closeStore()
		return engine.Execute(cmd.Context(), args[0], from)
	}}
	cmd.Flags().StringVar(&from, "from", "", "worker phase")
	return cmd
}

func newVersionCommand(a *app) *cobra.Command {
	return &cobra.Command{Use: "version", Short: "Print the CLI version", RunE: func(cmd *cobra.Command, args []string) error {
		current := version.Current()
		return a.print(map[string]string{"version": current, "product": "vessica-harness"}, func() { fmt.Fprintln(a.out, current) })
	}}
}

func loadRuntime(root string) (config.Config, *state.Store, error) {
	cfg, err := config.Load(root)
	if err != nil {
		return config.Config{}, nil, err
	}
	store, err := state.Open(root)
	return cfg, store, err
}

func loadEngine(a *app) (pipeline.Engine, func(), error) {
	cfg, store, err := loadRuntime(a.root)
	if err != nil {
		return pipeline.Engine{}, func() {}, err
	}
	stream := io.Writer(io.Discard)
	if !a.json {
		stream = a.out
	}
	engine := pipeline.Engine{Root: a.root, Config: cfg, Store: store, Runner: runner.Codex{Command: cfg.Runner.Command, Stream: stream}, Output: stream}
	return engine, func() { _ = store.Close() }, nil
}

func detachWorker(root, runID, from string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Join(root, ".harness", "runs", runID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(dir, "worker.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()
	cmd := exec.Command(executable, "--root", root, "worker", runID, "--from", from)
	cmd.Dir, cmd.Stdout, cmd.Stderr = root, logFile, logFile
	cmd.Stdin = nil
	detachProcess(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start detached worker: %w", err)
	}
	return cmd.Process.Release()
}

func gitBase(ctx context.Context, root, configuredRemote string) (string, string, string, string, []string, error) {
	base, err := repo.Git(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return "", "", "", "", nil, fmt.Errorf("epic execution requires a Git repository with at least one commit: %w", err)
	}
	branch, err := repo.Git(ctx, root, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return "", "", "", "", nil, fmt.Errorf("epic execution requires a named current branch: %w", err)
	}
	upstream, err := repo.Git(ctx, root, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	if err != nil {
		return "", "", "", "", nil, fmt.Errorf("current branch must have a configured upstream: %w", err)
	}
	parts := strings.SplitN(strings.TrimSpace(upstream), "/", 2)
	if len(parts) != 2 || parts[0] != configuredRemote {
		return "", "", "", "", nil, fmt.Errorf("current upstream %s must use configured remote %s", strings.TrimSpace(upstream), configuredRemote)
	}
	status, _ := repo.Git(ctx, root, "status", "--porcelain")
	return strings.TrimSpace(base), strings.TrimSpace(branch), parts[0], parts[1], nonemptyLines(status), nil
}

func (a *app) print(value any, human func()) error {
	if !a.json {
		human()
		return nil
	}
	body, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(a.out, string(body))
	return err
}

func printSetupResult(out io.Writer, result harness.SetupResult) {
	label := "Setup applied"
	if result.DryRun {
		label = "Complete setup diff"
	}
	fmt.Fprintln(out, label+":")
	for _, change := range result.Changes {
		fmt.Fprintf(out, "\n--- %s (%s) ---\n%s", change.Path, change.Action, change.Diff)
	}
	if result.Commit != "" {
		fmt.Fprintln(out, "Scoped setup commit: "+result.Commit)
	}
}

func printRunDetail(out io.Writer, detail state.RunDetail) {
	fmt.Fprintf(out, "Run %s: %s\nEpic: %s\nPhase: %s\n", detail.Run.ID, detail.Run.Status, detail.Run.EpicID, emptyDefault(detail.Run.CurrentPhase, "none"))
	for _, phase := range detail.Phases {
		fmt.Fprintf(out, "  %-9s %-12s attempts=%d\n", phase.Name, phase.Status, phase.Attempts)
	}
	if detail.Run.Error != "" {
		fmt.Fprintln(out, "Blocker: "+detail.Run.Error)
	}
	if detail.Run.PRURL != "" {
		fmt.Fprintln(out, "Draft PR: "+detail.Run.PRURL)
	}
}

func extractObject(value string) string {
	start, end := strings.Index(value, "{"), strings.LastIndex(value, "}")
	if start >= 0 && end >= start {
		return value[start : end+1]
	}
	return value
}
func nonemptyLines(value string) []string {
	var out []string
	for _, line := range strings.Split(value, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}
func orNone(values []string) string {
	if len(values) == 0 {
		return "none"
	}
	return strings.Join(values, ", ")
}
func emptyDefault(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
