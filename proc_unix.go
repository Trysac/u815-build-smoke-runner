//go:build !windows

package buildsmokerunner

import (
	"context"
	"os/exec"
	"syscall"
)

func setProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func attachJob(_ *exec.Cmd) {}

// killTree kills the process group of the game, so no child process is left running.
func killTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
}

func defaultScreenshot(_ context.Context, _ string) error {
	return newErr(CodeScreenshot, "screen capture is only implemented on Windows")
}
