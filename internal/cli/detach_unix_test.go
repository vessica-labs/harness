//go:build !windows

package cli

import (
	"os/exec"
	"testing"
)

func TestDetachProcessStartsNewSession(t *testing.T) {
	cmd := exec.Command("true")
	detachProcess(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid {
		t.Fatal("detached worker must start in a new session")
	}
}
