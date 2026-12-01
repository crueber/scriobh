//go:build !darwin && !linux

package desktopsock

import (
	"errors"
	"net"
)

// errNoPeerCredentials: this system has no peer credentials this package reads. On Windows the socket's folder carries
// an access list that allows only the person (and SYSTEM), set by the server (ownerOnly), and that is the protection;
// the credentials check is not made there (compiled only, never run).
var errNoPeerCredentials = errors.New("peer credentials are not read on this system")

// PeerUID is not available here: see errNoPeerCredentials.
func PeerUID(*net.UnixConn) (int, error) { return 0, errNoPeerCredentials }
