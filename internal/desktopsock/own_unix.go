//go:build unix

package desktopsock

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// ownFolder checks that dir is a real folder (not a link) owned by the person running this process. A folder of the
// socket's own (mine) is then made 0700; the person's own folder that holds it (not mine) must already not be
// writable by the group or by others.
func ownFolder(dir string, mine bool) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return errors.New("not a folder")
	}
	if err := ownedByMe(dir, fi); err != nil {
		return err
	}
	if mine {
		if fi.Mode().Perm() != 0o700 {
			return os.Chmod(dir, 0o700)
		}
		return nil
	}
	return notWritableByOthers(dir, fi)
}

func ownedByMe(_ string, fi fs.FileInfo) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("its owner cannot be read")
	}
	if int(st.Uid) != os.Getuid() {
		return errors.New("it is owned by another user")
	}
	return nil
}

func notWritableByOthers(_ string, fi fs.FileInfo) error {
	if fi.Mode().Perm()&0o022 != 0 {
		return errors.New("it can be written by the group or by others")
	}
	return nil
}
