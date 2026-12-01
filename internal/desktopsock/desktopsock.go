// Package desktopsock is where a desktop instance's Unix socket lives, how the server binds it, and how a client on
// the same computer finds it and checks it before trusting it with a key (docs/plans/DESKTOP-IPC.md, "The socket").
//
// The socket is <data>/desktop/scriobh.sock, in a folder of mode 0700, with mode 0600 itself. A data folder whose
// path would make the socket's longer than the system allows (104 bytes on macOS, 108 on Linux and Windows) puts it
// in a short folder of the person's own instead, named by a hash of the data folder: under $XDG_RUNTIME_DIR on Linux,
// the per-user temporary folder (confstr _CS_DARWIN_USER_TEMP_DIR) on macOS, and %LocalAppData% on Windows. Never a
// shared temporary folder. The path in use is always written to <data>/desktop/socket.
//
// Only desktop mode uses any of this; a server outside it has no socket.
package desktopsock

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	// Folder is the data folder's subfolder for desktop state.
	Folder = "desktop"
	// Name is the socket's file name.
	Name = "scriobh.sock"
	// RecordName is the file under Folder that names the socket in use.
	RecordName = "socket"
	// Host is the one Host header a request on the socket may carry.
	Host = "localhost"
	// RemoteAddr is the address every request on the socket is given: a socket peer has none, and everything that
	// reads one (the address bucket, the lockouts, the request log) gets this fixed value.
	RemoteAddr = "local"
)

// maxPath is the longest socket path the system takes, in bytes, without the terminating NUL.
func maxPath(goos string) int {
	switch goos {
	case "linux", "windows":
		return 107
	}
	return 103 // macOS and the BSDs: sun_path is 104 bytes
}

// Record is the file that names the socket in use, for dataDir.
func Record(dataDir string) string { return filepath.Join(dataDir, Folder, RecordName) }

// primary is the socket's usual place, for dataDir.
func primary(dataDir string) string { return filepath.Join(dataDir, Folder, Name) }

// fallbackName is the folder, under the person's own folder, for a data folder whose socket path is too long.
func fallbackName(dataDir string) string {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		abs = dataDir
	}
	sum := sha256.Sum256([]byte(abs))
	return "scriobh-" + hex.EncodeToString(sum[:8])
}

// Path is where the socket of dataDir goes: <data>/desktop/scriobh.sock, or, when that is too long, scriobh.sock in a
// folder named by a hash of the data folder under the person's own folder. fallback says which.
func Path(dataDir string) (path string, fallback bool, err error) {
	p := primary(dataDir)
	if len(p) <= maxPath(runtime.GOOS) {
		return p, false, nil
	}
	base, err := userFolder()
	if err != nil {
		return "", true, fmt.Errorf("the socket's path under the data folder is longer than this system allows (%d bytes), and %w", maxPath(runtime.GOOS), err)
	}
	p = filepath.Join(base, fallbackName(dataDir), Name)
	if len(p) > maxPath(runtime.GOOS) {
		return "", true, fmt.Errorf("the socket's path is too long even in the per-user folder %s", base)
	}
	return p, true, nil
}

// Listen binds the socket of dataDir and records its path. The caller must hold the data folder's single-instance
// lock: a socket left by a server that stopped without cleaning up is removed here, and only the lock's holder may.
// Anything at the path that is not a socket is left alone and is an error.
func Listen(dataDir string) (net.Listener, string, error) { return listenAs(dataDir, os.Getuid()) }

// afterChmod is called between the socket's chmod and its check, for the tests (a volume that ignores modes).
var afterChmod = func(string) {}

func listenAs(dataDir string, uid int) (net.Listener, string, error) {
	path, fallback, err := Path(dataDir)
	if err != nil {
		return nil, "", err
	}
	dir := filepath.Dir(path)
	if fallback {
		base := filepath.Dir(dir)
		if err := ownFolder(base, false); err != nil {
			return nil, "", fmt.Errorf("the per-user folder for the socket, %s: %w", base, err)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "", err
	}
	if err := ownFolder(dir, true); err != nil {
		return nil, "", fmt.Errorf("the socket's folder, %s: %w", dir, err)
	}
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&fs.ModeSocket == 0 {
			return nil, "", fmt.Errorf("%s is in the socket's place and is not a socket; it was left alone", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, "", fmt.Errorf("a socket left by an earlier start could not be removed: %w", err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, "", err
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, "", err
	}
	if err := os.Chmod(path, 0o600); err != nil && runtime.GOOS != "windows" {
		ln.Close()
		return nil, "", err
	}
	afterChmod(path)
	if runtime.GOOS != "windows" {
		// A volume that ignores modes would leave the socket open to others: it is not served then.
		fi, err := os.Lstat(path)
		if err != nil || fi.Mode().Perm() != 0o600 {
			ln.Close()
			return nil, "", fmt.Errorf("the socket %s is not readable by its owner alone after its mode was set (does this volume ignore permissions?); it is not served", path)
		}
	}
	ln = peerChecked(ln, uid)
	if err := writeRecord(dataDir, path); err != nil {
		ln.Close()
		return nil, "", fmt.Errorf("the socket's path could not be recorded: %w", err)
	}
	return ln, path, nil
}

// writeRecord writes the socket's path to <data>/desktop/socket, through a temporary file.
func writeRecord(dataDir, path string) error {
	rec := Record(dataDir)
	if err := os.MkdirAll(filepath.Dir(rec), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(rec), ".socket-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(path + "\n"); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), rec)
}

// statDir reads the socket's folder for Check; the tests replace it.
var statDir = os.Stat

// Dial connects to the socket at path for a client that is about to send a key: the program listening there must be
// the person's own.
func Dial(ctx context.Context, path string) (net.Conn, error) { return dialAs(ctx, path, os.Getuid()) }

func dialAs(ctx context.Context, path string, uid int) (net.Conn, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", path)
	if err != nil || runtime.GOOS == "windows" {
		// On Windows the folder's access list is what Check reads; no peer credentials are read there.
		return c, err
	}
	uc, ok := c.(*net.UnixConn)
	if !ok {
		c.Close()
		return nil, ErrNotTheServersUser
	}
	if peer, err := PeerUID(uc); err != nil || peer != uid {
		c.Close()
		return nil, ErrNotTheServersUser
	}
	return c, nil
}

// ErrNoRecord is a data folder with no socket recorded: no desktop instance has run there.
var ErrNoRecord = errors.New("no desktop instance's socket is recorded in this data folder")

// Find reads the socket's path from <data>/desktop/socket. It says nothing about whether a server is listening.
func Find(dataDir string) (string, error) {
	b, err := os.ReadFile(Record(dataDir))
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrNoRecord
	}
	if err != nil {
		return "", err
	}
	if len(b) > 4096 {
		return "", errors.New("the socket record is not a path")
	}
	p := strings.TrimRight(string(b), "\r\n")
	if p == "" || strings.ContainsAny(p, "\n\x00") || !filepath.IsAbs(p) {
		return "", errors.New("the socket record is not an absolute path")
	}
	return p, nil
}

// Check is what a client does before it sends a key over the socket at path: the socket must be owned by the person
// running the client, and its folder owned by the person and not writable by the group or by others (someone else could
// otherwise have put it there). On Windows the folder's owner must be the person and its access list may let nobody
// else write but SYSTEM and the Administrators; modes mean nothing there. After connecting, Dial checks the listening
// program's user too.
func Check(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if fi.Mode()&fs.ModeSocket == 0 && runtime.GOOS != "windows" {
		return fmt.Errorf("%s is not a socket", path)
	}
	if err := ownedByMe(path, fi); err != nil {
		return fmt.Errorf("the socket %s: %w", path, err)
	}
	dir := filepath.Dir(path)
	di, err := statDir(dir)
	if err != nil {
		return err
	}
	if err := ownedByMe(dir, di); err != nil {
		return fmt.Errorf("the socket's folder %s: %w", dir, err)
	}
	if err := notWritableByOthers(dir, di); err != nil {
		return fmt.Errorf("the socket's folder %s: %w", dir, err)
	}
	return nil
}
