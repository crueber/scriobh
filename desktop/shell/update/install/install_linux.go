package install

import (
	"os"
	"os/exec"
	"syscall"
)

func devOf(fi os.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(st.Dev), true
}

func installAppImage(r Request) error {
	return installAppImageAt(r.Target, r.Package)
}

func installApp(Request) error  { return ErrUnsupported }
func installNSIS(Request) error { return ErrUnsupported }

// Relaunch starts the AppImage (or the program) again, as Tauri's process::restart does: the same file with the same
// arguments, in a process group of its own. The caller exits.
func Relaunch(program string, args []string) error {
	cmd := exec.Command(program, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd.Start()
}
