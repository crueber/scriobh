//go:build darwin

package desktopsock

import (
	"errors"
	"path/filepath"
	"syscall"
	"unsafe"
)

// userFolder is the person's own folder for a socket whose usual path is too long: the per-user temporary folder that
// confstr(_CS_DARWIN_USER_TEMP_DIR) names (/var/folders/.../T), made by the system for this user alone. $TMPDIR is not
// read: the environment can point it anywhere, a shared /tmp among them.
func userFolder() (string, error) {
	p, err := confstr(csDarwinUserTempDir)
	if err != nil {
		return "", errors.New("the per-user temporary folder could not be found (confstr): " + err.Error())
	}
	if p == "" || !filepath.IsAbs(p) {
		return "", errors.New("the per-user temporary folder is not an absolute path")
	}
	return filepath.Clean(p), nil
}

// _CS_DARWIN_USER_TEMP_DIR, from <unistd.h>.
const csDarwinUserTempDir = 65537

// confstr calls libc's confstr(3) without cgo, the way golang.org/x/sys/unix calls libSystem on darwin: through an
// assembly trampoline (confstr_darwin_*.s) and the runtime's syscall entry.
func confstr(name int) (string, error) {
	buf := make([]byte, 1024)
	n, _, _ := syscall_syscall(libc_confstr_trampoline_addr, uintptr(name), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return "", errors.New("confstr gave nothing")
	}
	if n > uintptr(len(buf)) {
		return "", errors.New("confstr's answer is too long")
	}
	return string(buf[:n-1]), nil // n counts the terminating NUL
}

var libc_confstr_trampoline_addr uintptr

//go:cgo_import_dynamic libc_confstr confstr "/usr/lib/libSystem.B.dylib"

//go:linkname syscall_syscall syscall.syscall
func syscall_syscall(fn, a1, a2, a3 uintptr) (r1, r2 uintptr, err syscall.Errno)
