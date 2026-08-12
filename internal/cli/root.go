package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/vessica-labs/vessica-harness/internal/config"
	"github.com/vessica-labs/vessica-harness/internal/harness"
	"github.com/vessica-labs/vessica-harness/internal/inspect"
	"github.com/vessica-labs/vessica-harness/internal/pipeline"
	"github.com/vessica-labs/vessica-harness/internal/plugin"
	"github.com/vessica-labs/vessica-harness/internal/runner"
	"github.com/vessica-labs/vessica-harness/internal/version"
)

type app struct {
	root string
	json bool
	out  io.Writer
}

func NewRootCommand() *cobra.Command {
	a := &app{out: os.Stdout}
	cmd := &cobra.Command{
		Use:           "harness",
		Short:         "A legible local engineering harness for coding agents",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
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
		},
	}
	cmd.PersistentFlags().StringVarP(&a.root, "root", "C", "", "repository root (default: current directory)")
	cmd.PersistentFlags().BoolVar(&a.json, "json", false, "write machine-readable JSON")
	cmd.AddCommand(newInitCommand(a), newInspectCommand(a), newUpgradeCommand(a), newRunCommand(a), newPluginCommand(a), newVersionCommand(a))
	return cmd
}

func newInitCommand(a *app) *cobra.Command {
	var forceAgents, dryRun bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Install editable agents and repository-aware defaults",
		RunE: func(cmd *cobra.Command, args []string) error {
			result, err := harness.Setup(a.root, forceAgents, dryRun)
			if err != nil {
				return err
			}
			return a.print(result, func() {
				label := "Harness initialized in"
				if result.DryRun {
					label = "Harness setup preview for"
				}
				fmt.Fprintf(a.out, "%s %s\n", label, result.Root)
				for _, path := range result.Created {
					fmt.Fprintln(a.out, "  created  "+path)
				}
				for _, path := range result.Preserved {
					fmt.Fprintln(a.out, "  kept     "+path)
				}
			})
		},
	}
	cmd.Flags().BoolVar(&forceAgents, "force-agents", false, "replace installed .agents files with canonical definitions")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show files without writing")
	return cmd
}

func newInspectCommand(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "inspect",
		Short: "Inspect stack, engineering guidance, and harness completeness",
		RunE: func(cmd *cobra.Command, args []string) error {
			report, err := inspect.Repository(a.root)
			if err != nil {
				return err
			}
			return a.print(report, func() { printInspection(a.out, report) })
		},
	}
}

func newUpgradeCommand(a *app) *cobra.Command {
	var yes, dryRun bool
	var model string
	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Use Codex to create or improve repository engineering guidance",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(a.root)
			if err != nil {
				return err
			}
			if !dryRun && !yes {
				return fmt.Errorf("upgrade can edit AGENTS.md and engineering documents; preview with --dry-run, then repeat with --yes")
			}
			if model == "" {
				model = cfg.Runner.Model
			}
			stream := io.Writer(io.Discard)
			if !a.json {
				stream = a.out
			}
			result, err := harness.Upgrade(cmd.Context(), a.root, cfg.Runner.Command, model, cfg.Runner.ReasoningEffort, dryRun, stream)
			if err != nil {
				return err
			}
			return a.print(result, func() {
				if result.DryRun {
					fmt.Fprintln(a.out, result.Prompt)
					return
				}
				fmt.Fprintln(a.out, "Harness documentation upgrade completed.")
				fmt.Fprintln(a.out, "Agent summary: "+result.Output)
			})
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show the inspection and agent prompt without writing")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm Codex may edit the engineering guidance files")
	cmd.Flags().StringVar(&model, "model", "", "override the configured Codex model")
	return cmd
}

func newRunCommand(a *app) *cobra.Command {
	var from, through, model, goalFile string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "run [goal]",
		Short: "Run plan, code, lint, build, validate, and local deploy phases",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				return fmt.Errorf("provide the goal as one quoted argument or use --file")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			goal := ""
			if len(args) == 1 {
				goal = args[0]
			}
			if goalFile != "" {
				if goal != "" {
					return fmt.Errorf("use either a goal argument or --file, not both")
				}
				body, err := os.ReadFile(goalFile)
				if err != nil {
					return err
				}
				goal = string(body)
			}
			cfg, err := config.Load(a.root)
			if err != nil {
				return err
			}
			stream := io.Writer(io.Discard)
			if !a.json {
				stream = a.out
			}
			engine := pipeline.Engine{Root: a.root, Config: cfg, Runner: runner.Codex{Command: cfg.Runner.Command, Stream: stream}, Output: stream}
			state, err := engine.Run(cmd.Context(), pipeline.Options{Goal: goal, From: from, Through: through, Model: model, DryRun: dryRun})
			if err != nil {
				return err
			}
			return a.print(state, func() {
				fmt.Fprintf(a.out, "\nRun %s: %s\n", state.ID, state.Status)
				for _, phase := range state.Phases {
					fmt.Fprintf(a.out, "  %-10s %s\n", phase.Name, phase.Status)
				}
			})
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "start at this phase")
	cmd.Flags().StringVar(&through, "through", "", "stop after this phase")
	cmd.Flags().StringVar(&model, "model", "", "override the configured Codex model")
	cmd.Flags().StringVarP(&goalFile, "file", "f", "", "read the goal from a file")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show selected phases without invoking Codex")
	cmd.AddCommand(newRunStatusCommand(a), newRunListCommand(a))
	return cmd
}

func newRunStatusCommand(a *app) *cobra.Command {
	return &cobra.Command{
		Use: "status <run-id>", Short: "Show a persisted local run", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			state, err := pipeline.LoadState(a.root, args[0])
			if err != nil {
				return err
			}
			return a.print(state, func() {
				fmt.Fprintf(a.out, "Run %s: %s\nGoal: %s\n", state.ID, state.Status, state.Goal)
				for _, phase := range state.Phases {
					fmt.Fprintf(a.out, "  %-10s %s\n", phase.Name, phase.Status)
				}
			})
		},
	}
}

func newRunListCommand(a *app) *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "List persisted local runs",
		RunE: func(cmd *cobra.Command, args []string) error {
			states, err := pipeline.ListStates(a.root)
			if err != nil {
				return err
			}
			return a.print(states, func() {
				for _, state := range states {
					fmt.Fprintf(a.out, "%-24s %-10s %s\n", state.ID, state.Status, firstLine(state.Goal))
				}
			})
		},
	}
}

func newPluginCommand(a *app) *cobra.Command {
	parent := &cobra.Command{Use: "plugin", Short: "Install Codex and Claude Code wrappers"}
	install := &cobra.Command{Use: "install", Short: "Install a plugin wrapper"}
	for _, client := range []string{"codex", "claude"} {
		client := client
		install.AddCommand(&cobra.Command{
			Use: client, Short: "Install the " + client + " wrapper",
			RunE: func(cmd *cobra.Command, args []string) error {
				result, err := plugin.Install(cmd.Context(), client)
				if err != nil {
					return err
				}
				return a.print(result, func() {
					name := "Codex"
					if client == "claude" {
						name = "Claude Code"
					}
					fmt.Fprintf(a.out, "%s plugin prepared at %s\n", name, result.Path)
					if result.Command != "" {
						fmt.Fprintln(a.out, "Activate with: "+result.Command)
					}
				})
			},
		})
	}
	parent.AddCommand(install)
	return parent
}

func newVersionCommand(a *app) *cobra.Command {
	return &cobra.Command{Use: "version", Short: "Print the CLI version", RunE: func(cmd *cobra.Command, args []string) error {
		return a.print(map[string]string{"version": version.Version, "product": "vessica-harness"}, func() { fmt.Fprintln(a.out, version.Version) })
	}}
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

func printInspection(out io.Writer, report inspect.Report) {
	fmt.Fprintln(out, "Repository: "+report.Root)
	fmt.Fprintln(out, "Stacks: "+strings.Join(report.Stacks, ", "))
	fmt.Fprintln(out, "Suggested commands:")
	for _, name := range []string{"lint", "build", "validate", "deploy"} {
		value := report.Commands[name]
		if value == "" {
			value = "(not configured)"
		}
		fmt.Fprintf(out, "  %-10s %s\n", name, value)
	}
	if len(report.Findings) == 0 {
		fmt.Fprintln(out, "Findings: none")
		return
	}
	fmt.Fprintln(out, "Findings:")
	for _, finding := range report.Findings {
		fmt.Fprintln(out, "  - "+finding)
	}
}

func firstLine(value string) string {
	value = strings.TrimSpace(value)
	if index := strings.IndexByte(value, '\n'); index >= 0 {
		value = value[:index]
	}
	if len(value) > 80 {
		return value[:77] + "..."
	}
	return value
}
