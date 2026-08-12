package harness

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vessica-labs/vessica-harness/internal/inspect"
	"github.com/vessica-labs/vessica-harness/internal/runner"
)

type UpgradeResult struct {
	Root       string         `json:"root"`
	DryRun     bool           `json:"dry_run"`
	Prompt     string         `json:"prompt,omitempty"`
	OutputPath string         `json:"output_path,omitempty"`
	Output     string         `json:"output,omitempty"`
	Before     inspect.Report `json:"before"`
	After      inspect.Report `json:"after,omitempty"`
}

func Upgrade(ctx context.Context, root, command, model, reasoning string, dryRun bool, stream io.Writer) (UpgradeResult, error) {
	report, err := inspect.Repository(root)
	if err != nil {
		return UpgradeResult{}, err
	}
	agent, err := os.ReadFile(filepath.Join(report.Root, ".agents", "harness-upgrade.md"))
	if err != nil {
		return UpgradeResult{}, fmt.Errorf("read harness-upgrade agent: %w", err)
	}
	prompt := strings.TrimSpace(string(agent)) + "\n\n## Inspection snapshot\n\n" + formatInspection(report)
	result := UpgradeResult{Root: report.Root, DryRun: dryRun, Before: report, Prompt: prompt}
	if dryRun {
		return result, nil
	}
	id := "upgrade-" + time.Now().UTC().Format("20060102T150405")
	outputRel := filepath.ToSlash(filepath.Join(".harness", "runs", id, "result.md"))
	result.OutputPath = outputRel
	runResult, err := (runner.Codex{Command: command, Stream: stream}).Run(ctx, runner.Request{
		Root: report.Root, Prompt: prompt, Sandbox: "workspace-write", Model: model, ReasoningEffort: reasoning,
		OutputPath: filepath.Join(report.Root, filepath.FromSlash(outputRel)),
		LogPath:    filepath.Join(report.Root, ".harness", "runs", id, "agent.log"),
	})
	if err != nil {
		return result, err
	}
	result.Prompt = ""
	result.Output = runResult.Output
	result.After, err = inspect.Repository(report.Root)
	return result, err
}

func formatInspection(report inspect.Report) string {
	var body strings.Builder
	body.WriteString("Repository root: `" + report.Root + "`\n")
	body.WriteString("Detected stacks: " + strings.Join(report.Stacks, ", ") + "\n")
	if len(report.Manifests) > 0 {
		body.WriteString("Detected manifests: " + strings.Join(report.Manifests, ", ") + "\n")
	}
	body.WriteString("Suggested lint command: `" + report.Commands["lint"] + "`\n")
	body.WriteString("Suggested build command: `" + report.Commands["build"] + "`\n")
	body.WriteString("Suggested validation command: `" + report.Commands["validate"] + "`\n")
	body.WriteString("Suggested deployment command: `" + report.Commands["deploy"] + "`\n")
	if len(report.Findings) > 0 {
		body.WriteString("\nCurrent findings:\n")
		for _, finding := range report.Findings {
			body.WriteString("- " + finding + "\n")
		}
	}
	return body.String()
}
