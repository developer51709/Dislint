//go:build !windows

package engine

import (
	"os"
	"os/exec"
	"syscall"
)

// configureProcess puts the bot in its own process group so a bot that spawns
// workers (or a shell wrapper) can be torn down completely.
func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func terminateProcess(p *os.Process) error {
	if p == nil {
		return nil
	}
	// Negative PID signals the whole process group.
	if err := syscall.Kill(-p.Pid, syscall.SIGTERM); err != nil {
		return p.Signal(syscall.SIGTERM)
	}
	return nil
}
