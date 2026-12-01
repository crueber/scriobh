//go:build !darwin && !linux && !windows

package install

import (
	"os"
	"syscall"
)

func devOf(fi os.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(st.Dev), true
}

func installApp(Request) error      { return ErrUnsupported }
func installNSIS(Request) error     { return ErrUnsupported }
func installAppImage(Request) error { return ErrUnsupported }

// Relaunch is not offered on this system.
func Relaunch(string, []string) error { return ErrUnsupported }
