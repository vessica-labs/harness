package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Codex struct {
	Command string
	Stream  io.Writer
}

func (c Codex) Run(ctx context.Context, request Request) (Result, error) {
	command := strings.TrimSpace(c.Command)
	if command == "" {
		command = "codex"
	}
	path, err := exec.LookPath(command)
	if err != nil {
		return Result{}, fmt.Errorf("find Codex CLI %q: %w", command, err)
	}
	if err := os.MkdirAll(filepath.Dir(request.OutputPath), 0o755); err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(filepath.Dir(request.LogPath), 0o755); err != nil {
		return Result{}, err
	}
	logFile, err := os.Create(request.LogPath)
	if err != nil {
		return Result{}, fmt.Errorf("create agent log: %w", err)
	}
	defer logFile.Close()

	args := []string{"exec", "--cd", request.Root, "--sandbox", request.Sandbox, "--skip-git-repo-check", "--color", "never", "--output-last-message", request.OutputPath}
	if request.Model != "" {
		args = append(args, "--model", request.Model)
	}
	if request.ReasoningEffort != "" {
		args = append(args, "--config", "model_reasoning_effort="+request.ReasoningEffort)
	}
	args = append(args, "-")
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = request.Root
	cmd.Stdin = strings.NewReader(request.Prompt)
	var stderr bytes.Buffer
	stream := c.Stream
	if stream == nil {
		stream = io.Discard
	}
	cmd.Stdout = io.MultiWriter(logFile, stream)
	cmd.Stderr = io.MultiWriter(logFile, &stderr, stream)
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if len(detail) > 500 {
			detail = detail[len(detail)-500:]
		}
		return Result{}, fmt.Errorf("Codex CLI failed: %w: %s", err, detail)
	}
	body, err := os.ReadFile(request.OutputPath)
	if err != nil {
		return Result{}, fmt.Errorf("read Codex result: %w", err)
	}
	return Result{Output: strings.TrimSpace(string(body))}, nil
}
