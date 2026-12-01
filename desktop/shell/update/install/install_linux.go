package install

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/crueber/scriobh/desktop/shell/update/policy"
)

func devOf(fi os.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(st.Dev), true
}

func installAppImage(r Request) error {
	return installAppImageAt(r.Target, r.Package, []func() (string, bool){
		func() (string, bool) { return os.TempDir(), true },
		func() (string, bool) { d, err := policy.LinuxCacheBase(); return d, err == nil },
		func() (string, bool) { return filepath.Dir(r.Target), true },
	})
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
