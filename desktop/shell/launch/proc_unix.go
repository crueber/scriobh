//go:build unix

package launch

import (
	"os"
	"os/exec"
	"syscall"
)

func hideWindow(*exec.Cmd) {}

// terminate sends SIGTERM. The process is this process's own child and has not been waited for, so its id cannot
// have been reused.
func terminate(p *os.Process) { _ = p.Signal(syscall.SIGTERM) }
