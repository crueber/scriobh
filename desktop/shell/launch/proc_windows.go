//go:build windows

package launch

import (
	"os"
	"os/exec"
	"syscall"
)

// createNoWindow keeps Windows from opening a console window for the server.
const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
}

// terminate does nothing on Windows: closing standard input is the request there.
func terminate(*os.Process) {}
