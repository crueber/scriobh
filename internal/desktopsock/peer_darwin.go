//go:build darwin

package desktopsock

import (
	"errors"
	"net"
	"syscall"
	"unsafe"
)

// xucred is struct xucred of <sys/ucred.h>, what LOCAL_PEERCRED answers.
type xucred struct {
	Version uint32
	UID     uint32
	NGroups int16
	Groups  [16]uint32
}

const (
	solLocal      = 0 // SOL_LOCAL
	localPeercred = 1 // LOCAL_PEERCRED
	xucredVersion = 0 // XUCRED_VERSION
)

// PeerUID is the user of the program at the other end of a socket connection, as the system reports it
// (getsockopt LOCAL_PEERCRED): not anything the peer says.
func PeerUID(c *net.UnixConn) (int, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred xucred
	var gerr error
	if err := raw.Control(func(fd uintptr) {
		size := uint32(unsafe.Sizeof(cred))
		_, _, e := syscall.Syscall6(syscall.SYS_GETSOCKOPT, fd, solLocal, localPeercred, uintptr(unsafe.Pointer(&cred)), uintptr(unsafe.Pointer(&size)), 0)
		if e != 0 {
			gerr = e
		}
	}); err != nil {
		return 0, err
	}
	if gerr != nil {
		return 0, gerr
	}
	if cred.Version != xucredVersion {
		return 0, errors.New("the system answered with credentials of an unknown shape")
	}
	return int(cred.UID), nil
}
