//go:build windows

package engine

import (
	"os"
	"os/exec"
)

// Windows has no process groups in the POSIX sense; the child is killed
// directly. Job objects are M1 work (see the Windows risk in the plan).
func configureProcess(cmd *exec.Cmd) {}

func terminateProcess(p *os.Process) error {
	if p == nil {
		return nil
	}
	return p.Kill()
}
