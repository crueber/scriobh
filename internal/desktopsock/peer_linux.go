//go:build linux

package desktopsock

import (
	"net"
	"syscall"
)

// PeerUID is the user of the program at the other end of a socket connection, as the system reports it
// (getsockopt SO_PEERCRED): not anything the peer says.
func PeerUID(c *net.UnixConn) (int, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return 0, err
	}
	var uid int
	var gerr error
	if err := raw.Control(func(fd uintptr) {
		cred, e := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		if e != nil {
			gerr = e
			return
		}
		uid = int(cred.Uid)
	}); err != nil {
		return 0, err
	}
	return uid, gerr
}
