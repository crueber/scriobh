package desktopsock

import (
	"errors"
	"net"
	"runtime"
)

// ownersOnly is the socket's listener on a system with peer credentials: a connection whose peer is not the server's
// own user is closed before a byte of it is read. The file's mode (0600, in a 0700 folder) already keeps others out;
// this holds when a volume or a mistake does not.
type ownersOnly struct {
	net.Listener
	uid int
}

func (l ownersOnly) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		uc, ok := c.(*net.UnixConn)
		if !ok {
			c.Close()
			continue
		}
		if uid, err := PeerUID(uc); err != nil || uid != l.uid {
			c.Close() // another user's program, or one whose user cannot be told: nothing is read from it
			continue
		}
		return c, nil
	}
}

// peerChecked wraps ln so that only uid's programs are served, where the system reports peer credentials. On Windows
// the folder's access list is the protection (ownerOnly) and ln is returned as it is.
func peerChecked(ln net.Listener, uid int) net.Listener {
	if runtime.GOOS == "windows" {
		return ln
	}
	return ownersOnly{Listener: ln, uid: uid}
}

// ErrNotTheServersUser is a socket whose listening program is not the person's own.
var ErrNotTheServersUser = errors.New("the program listening on the socket is not the person's own")
