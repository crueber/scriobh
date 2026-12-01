package launch

// Review findings about the launch code, as tests (desktop/src-tauri/tests/review_launch.rs). Unix only: the
// "server" is a small sh script.

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func script(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the Rust tests are cfg(unix): the server is an sh script")
	}
	p := filepath.Join(t.TempDir(), "server.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// /healthz must not be asked before the child's exit is looked at: a server that prints LISTEN and dies at once
// would be reported ready if anything else answers 200 on that port, and the window would then be sent the launch
// token there.
func TestAChildThatHasExitedIsNotReadyBecauseSomethingElseAnswersHealthz(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			buf := make([]byte, 512)
			c.Read(buf)
			c.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
			c.Close()
		}
	}()
	port := l.Addr().(*net.TCPAddr).Port
	program := script(t, fmt.Sprintf("echo 'LISTEN http://127.0.0.1:%d'\nexit 3", port))
	tok, _ := NewToken()
	cfg := NewConfig(program, tok)
	cfg.StartupTimeout = 10 * time.Second
	r, err := Spawn(cfg)
	if err == nil {
		defer r.Close()
		time.Sleep(300 * time.Millisecond)
		st, exited := r.TryExit()
		t.Fatalf("Spawn returned a ready server on port %d whose process had exited (%v %v); the token URL would go to whatever holds the port", r.Port, st, exited)
	}
}

// A line is cut at 8192 bytes; a token that straddles the cut must not reach the tail in pieces.
func TestASecretThatStraddlesTheLineLimitIsStillRemovedFromTheTail(t *testing.T) {
	program := script(t, "printf '%8190s%s\\n' '' \"$SCRIOBH_LAUNCH_TOKEN\" >&2\nexit 3")
	tok, _ := NewToken()
	cfg := NewConfig(program, tok)
	cfg.StartupTimeout = 10 * time.Second
	_, err := Spawn(cfg)
	le := launchErr(t, err, Exited)
	if strings.Contains(le.Tail, tok[2:]) {
		t.Error("the last 62 of the token's 64 characters reached the error text")
	}
}
