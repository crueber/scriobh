//go:build unix

package desktopsock

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// shortDir is a data folder whose socket path fits: t.TempDir() carries the test's name and can be too long for one.
func shortDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "sk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

func mode(t *testing.T, p string) os.FileMode {
	t.Helper()
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Mode()
}

// serveOnce answers one GET over the listener and reports what the request's Host was.
func serveOnce(t *testing.T, ln net.Listener, path string) string {
	t.Helper()
	got := make(chan string, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got <- r.Host; io.WriteString(w, "ok") })}
	go srv.Serve(ln)
	defer srv.Close()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	io.WriteString(conn, "GET /x HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n")
	b, _ := io.ReadAll(conn)
	if !strings.HasPrefix(string(b), "HTTP/1.1 200") {
		t.Fatalf("over the socket: %q", b)
	}
	return <-got
}

// TestTheSocketIsTheOwnersAlone: the usual place, its modes, the record, and an answer over it.
func TestTheSocketIsTheOwnersAlone(t *testing.T) {
	data := shortDir(t)
	ln, path, err := Listen(data)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if path != filepath.Join(data, "desktop", "scriobh.sock") {
		t.Fatalf("the socket is at %s, want <data>/desktop/scriobh.sock", path)
	}
	if m := mode(t, path); m&os.ModeSocket == 0 || m.Perm() != 0o600 {
		t.Errorf("the socket's mode is %v, want a socket 0600", m)
	}
	if m := mode(t, filepath.Dir(path)); m.Perm() != 0o700 {
		t.Errorf("the socket's folder is %v, want 0700", m)
	}
	if got, err := Find(data); err != nil || got != path {
		t.Errorf("the record says %q (%v), want %q", got, err, path)
	}
	if m := mode(t, Record(data)); m.Perm()&0o022 != 0 {
		t.Errorf("the record is writable by others: %v", m)
	}
	if err := Check(path); err != nil {
		t.Errorf("the client's check refused the server's own socket: %v", err)
	}
	if host := serveOnce(t, ln, path); host != "localhost" {
		t.Errorf("Host %q", host)
	}
}

// TestALeftoverSocketIsReplacedAndAnythingElseIsLeftAlone: the stale socket of a server that died is removed (Listen is
// called with the lock held); a file that is not a socket is never removed.
func TestALeftoverSocketIsReplacedAndAnythingElseIsLeftAlone(t *testing.T) {
	data := shortDir(t)
	ln, path, err := Listen(data)
	if err != nil {
		t.Fatal(err)
	}
	// What a killed server leaves: the file, with nobody listening.
	ul := ln.(ownersOnly).Listener.(*net.UnixListener)
	ul.SetUnlinkOnClose(false)
	ln.Close()
	if mode(t, path)&os.ModeSocket == 0 {
		t.Fatal("the leftover socket is not there to test with")
	}
	ln2, path2, err := Listen(data)
	if err != nil {
		t.Fatalf("a leftover socket stopped the next start: %v", err)
	}
	ln2.Close()
	if path2 != path {
		t.Errorf("the socket moved: %s", path2)
	}
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Listen(data); err == nil || !strings.Contains(err.Error(), "not a socket") {
		t.Errorf("a file in the socket's place was not refused: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "mine" {
		t.Error("the file in the socket's place was touched")
	}
}

// TestALongDataFolderPutsTheSocketInThePersonsOwnFolder: the path is too long for the system, so the socket goes in a
// short folder of the person's own, named by a hash of the data folder; the record says where.
func TestALongDataFolderPutsTheSocketInThePersonsOwnFolder(t *testing.T) {
	base := shortDir(t)
	data := filepath.Join(base, strings.Repeat("a-long-folder-name/", 6))
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "darwin" {
		run := shortDir(t)
		os.Chmod(run, 0o700)
		t.Setenv("XDG_RUNTIME_DIR", run)
	}
	want, fallback, err := Path(data)
	if err != nil {
		t.Fatal(err)
	}
	if !fallback || strings.HasPrefix(want, data) {
		t.Fatalf("a long data folder kept its socket under it: %s", want)
	}
	if !strings.Contains(want, fallbackName(data)) || len(want) > maxPath(runtime.GOOS) {
		t.Errorf("the fallback path %s is not named by the data folder's hash, or is too long", want)
	}
	if runtime.GOOS == "darwin" {
		// confstr(_CS_DARWIN_USER_TEMP_DIR), not $TMPDIR, which the environment can move.
		t.Setenv("TMPDIR", "/tmp")
		again, _, err := Path(data)
		if err != nil || again != want {
			t.Errorf("the fallback followed $TMPDIR: %s (%v), want %s", again, err, want)
		}
		if !strings.HasPrefix(want, "/var/folders/") && !strings.HasPrefix(want, "/private/var/folders/") {
			t.Errorf("the per-user folder is %s, want one under /var/folders", want)
		}
	}
	ln, path, err := Listen(data)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	defer os.RemoveAll(filepath.Dir(path))
	if path != want {
		t.Errorf("bound %s, want %s", path, want)
	}
	if m := mode(t, filepath.Dir(path)); m.Perm() != 0o700 {
		t.Errorf("the fallback folder is %v, want 0700", m)
	}
	if m := mode(t, path); m.Perm() != 0o600 {
		t.Errorf("the socket is %v, want 0600", m)
	}
	if got, err := Find(data); err != nil || got != path {
		t.Errorf("the record says %q (%v), want %q", got, err, path)
	}
	serveOnce(t, ln, path)
}

// TestThePersonsFolderMustBeTheirs: a per-user folder that others can write to is refused, not used.
func TestThePersonsFolderMustBeTheirs(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("the macOS folder comes from confstr and cannot be pointed elsewhere by a test")
	}
	base := shortDir(t)
	data := filepath.Join(base, strings.Repeat("a-long-folder-name/", 6))
	os.MkdirAll(data, 0o700)
	run := shortDir(t)
	os.Chmod(run, 0o777)
	t.Setenv("XDG_RUNTIME_DIR", run)
	if _, _, err := Listen(data); err == nil {
		t.Error("a world-writable XDG_RUNTIME_DIR was used")
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	if _, _, err := Listen(data); err == nil {
		t.Error("with no XDG_RUNTIME_DIR the socket went somewhere")
	}
}

// TestTheClientsCheck: a socket in a folder others can write to is refused before a key is sent.
func TestTheClientsCheck(t *testing.T) {
	data := shortDir(t)
	ln, path, err := Listen(data)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	os.Chmod(filepath.Dir(path), 0o777)
	if err := Check(path); err == nil || !strings.Contains(err.Error(), "written by the group or by others") {
		t.Errorf("a socket in a world-writable folder was accepted: %v", err)
	}
	os.Chmod(filepath.Dir(path), 0o770)
	if err := Check(path); err == nil {
		t.Error("a socket in a group-writable folder was accepted")
	}
	os.Chmod(filepath.Dir(path), 0o700)
	if err := Check(path); err != nil {
		t.Error(err)
	}
	f := filepath.Join(data, "plain")
	os.WriteFile(f, nil, 0o600)
	if err := Check(f); err == nil {
		t.Error("a plain file was accepted as the socket")
	}
	if _, err := Find(t.TempDir()); err != ErrNoRecord {
		t.Errorf("a folder with no record: %v", err)
	}
}

// TestAFolderOthersCanWriteToIsNotThePersons: the check made of the per-user folder before a socket goes in it (the
// macOS folder itself comes from confstr and cannot be pointed elsewhere, so the check is asked directly).
func TestAFolderOthersCanWriteToIsNotThePersons(t *testing.T) {
	for mode, ok := range map[os.FileMode]bool{0o700: true, 0o755: true, 0o770: false, 0o777: false, 0o702: false} {
		d := shortDir(t)
		if err := os.Chmod(d, mode); err != nil {
			t.Fatal(err)
		}
		if err := ownFolder(d, false); (err == nil) != ok {
			t.Errorf("a folder of mode %o: %v", mode, err)
		}
		os.Chmod(d, 0o700)
	}
	f := filepath.Join(shortDir(t), "file")
	os.WriteFile(f, nil, 0o600)
	if err := ownFolder(f, false); err == nil {
		t.Error("a file was taken for the folder")
	}
	link := filepath.Join(shortDir(t), "link")
	os.Symlink(shortDir(t), link)
	if err := ownFolder(link, true); err == nil {
		t.Error("a link was taken for the socket's folder")
	}
}

// TestOnlyThePersonsOwnProgramsAreServed: the server checks every connection's peer credentials and closes, before
// reading a byte, one whose user is not the server's own (here, the server is told to expect another user).
func TestOnlyThePersonsOwnProgramsAreServed(t *testing.T) {
	for _, tc := range []struct {
		uid    int
		served bool
	}{{os.Getuid(), true}, {os.Getuid() + 1, false}} {
		ln, path, err := listenAs(shortDir(t), tc.uid)
		if err != nil {
			t.Fatal(err)
		}
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "served") })}
		go srv.Serve(ln)
		c, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		c.Write([]byte("GET / HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n"))
		got, _ := io.ReadAll(c)
		c.Close()
		srv.Close()
		if served := strings.Contains(string(got), "served"); served != tc.served {
			t.Errorf("a peer of user %d (the server's is %d): served %v, want %v", os.Getuid(), tc.uid, served, tc.served)
		}
	}
}

// TestASocketWhoseModeDidNotTakeIsNotServed: on a volume that ignores the chmod, the socket is not left open to others.
func TestASocketWhoseModeDidNotTakeIsNotServed(t *testing.T) {
	afterChmod = func(p string) { os.Chmod(p, 0o666) }
	defer func() { afterChmod = func(string) {} }()
	if ln, _, err := Listen(shortDir(t)); err == nil {
		ln.Close()
		t.Fatal("a socket that others could open was served")
	}
}

// TestTheClientWantsTheFolderToBeThePersons: a socket in a folder another user owns is not used, even when nobody else
// can write to that folder.
func TestTheClientWantsTheFolderToBeThePersons(t *testing.T) {
	ln, path, err := Listen(shortDir(t))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := Check(path); err != nil {
		t.Fatalf("control: %v", err)
	}
	statDir = func(name string) (os.FileInfo, error) {
		fi, err := os.Stat(name)
		if err != nil {
			return nil, err
		}
		return otherOwner{fi}, nil
	}
	defer func() { statDir = os.Stat }()
	if err := Check(path); err == nil {
		t.Error("a socket in a folder another user owns was accepted")
	}
}

// otherOwner is a file's information with another user as its owner.
type otherOwner struct{ os.FileInfo }

func (o otherOwner) Sys() any {
	st := *o.FileInfo.Sys().(*syscall.Stat_t)
	st.Uid = uint32(os.Getuid() + 1)
	return &st
}

// TestTheClientWantsTheServerToBeThePersons: before a key is sent, the program listening on the socket must be the
// person's own, by the system's peer credentials.
func TestTheClientWantsTheServerToBeThePersons(t *testing.T) {
	ln, path, err := Listen(shortDir(t))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	if c, err := Dial(context.Background(), path); err != nil {
		t.Fatalf("the person's own server: %v", err)
	} else {
		c.Close()
	}
	if c, err := dialAs(context.Background(), path, os.Getuid()+1); err == nil {
		c.Close()
		t.Error("a server of another user was accepted")
	}
}
