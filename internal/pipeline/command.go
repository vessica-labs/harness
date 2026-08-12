package pipeline

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

func runConfiguredCommand(ctx context.Context, root, command, logPath string, stream io.Writer) error {
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open phase log: %w", err)
	}
	defer log.Close()
	if stream == nil {
		stream = io.Discard
	}
	header := "\n\n--- engine gate ---\n$ " + command + "\n"
	_, _ = io.WriteString(log, header)
	_, _ = io.WriteString(stream, header)

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", command)
	}
	cmd.Dir = root
	var tail bytes.Buffer
	cmd.Stdout = io.MultiWriter(log, stream, &tail)
	cmd.Stderr = io.MultiWriter(log, stream, &tail)
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(tail.String())
		if len(detail) > 800 {
			detail = detail[len(detail)-800:]
		}
		return fmt.Errorf("command %q: %w: %s", command, err, detail)
	}
	return nil
}
