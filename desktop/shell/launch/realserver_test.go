package launch

// The launch contract against the real server, not the stand-in: the production binary built from this tree (see
// realServer). A port of desktop/src-tauri/tests/real_server.rs, which pins the contract as the Go side built it
// (docs/p8-notes/desktop-contract.md, changes 7, 10, 23, 24, 30). Where the Rust tests skipped without
// SCRIOBH_REAL_SERVER, these build the server, and a server that cannot be built fails them.

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func realConfig(t *testing.T, program, dir string) (Config, string) {
	t.Helper()
	tok, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	cfg := NewConfig(program, tok)
	cfg.DataDir = dir
	cfg.StartupTimeout = 60 * time.Second
	return cfg, tok
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestRealServerFollowsTheCurrentContract(t *testing.T) {
	bin := realServer(t)
	dir := filepath.Join(shortTemp(t), "contract")
	cfg, tok := realConfig(t, bin, dir)
	cfg.SecretKey = strings.Repeat("7c", 32)
	server := mustSpawn(t, cfg)
	port := server.Port
	n := strings.Repeat("ab", 32)
	challenge := "X-Scriobh-Challenge: " + n + "\r\n"

	// The socket (docs/plans/DESKTOP-IPC.md): Spawn read the SOCKET line, the server recorded the same path, and plain
	// /healthz is asked there. On the window's port plain /healthz is an unknown address.
	if rec, err := os.ReadFile(filepath.Join(dir, "desktop", "socket")); err != nil || strings.TrimSpace(string(rec)) != server.Socket {
		t.Errorf("desktop/socket holds %q (%v), the SOCKET line said %q", rec, err, server.Socket)
	}
	if plain, err := SocketGet(server.Socket, "/healthz", "", 4096); err != nil || !strings.HasPrefix(plain, "HTTP/1.1 200") || strings.Contains(plain, "X-Scriobh-Proof") {
		t.Error("plain /healthz over the socket:", plain, err)
	}
	if plain := getOK(t, port, "/healthz"); status(plain) != "404" {
		t.Error("plain /healthz on the window's port:", plain)
	}
	// The socket refuses the pages and the start address; the port refuses REST without the launch cookie.
	for _, path := range []string{"/", "/desktop/start?t=" + tok, "/auth/login", "/static/css/app.css"} {
		if got, err := SocketGet(server.Socket, path, "", 512); err != nil || status(got) != "404" {
			t.Error("over the socket", path, got, err)
		}
	}
	if got := getOK(t, port, "/api/v1/projects"); status(got) != "404" {
		t.Error("REST on the window's port:", got)
	}

	// Change 10: only the bound address is a Host. localhost is refused, the shell's own address works.
	if own := status(getAs(t, port, "127.0.0.1:"+strconv.Itoa(port), "/healthz", challenge)); own != "200" {
		t.Error(own)
	}
	if s := status(getAs(t, port, "localhost:"+strconv.Itoa(port), "/healthz", challenge)); s != "421" {
		t.Error("localhost:", s)
	}

	// Change 30: /healthz proves, to a fresh challenge, that the server holds the launch token. Spawn already required
	// it. A shell that held another token would not be given the server's address, and the right one is.
	if start, err := server.StartURL(tok); err != nil || !strings.Contains(start, "/desktop/start?t=") {
		t.Error(start, err)
	}
	if _, err := server.StartURL(strings.Repeat("1", 64)); err != ErrNotTheServer {
		t.Error(err)
	}
	asked, err := LoopbackGet(port, "/healthz", challenge, 4096)
	if err != nil || !strings.Contains(asked, "X-Scriobh-Proof: "+ExpectedProof(tok, n)) {
		t.Error(asked, err)
	}

	// Change 7: a request from another site does not spend the token; wrong guesses do not lock anything.
	path := "/desktop/start?t=" + tok
	if cross, err := LoopbackGet(port, path, "Sec-Fetch-Site: cross-site\r\n", 512); err != nil || status(cross) != "404" {
		t.Error(cross, err)
	}
	for i := range 12 {
		wrong, err := LoopbackGet(port, "/desktop/start?t="+strings.Repeat("0", 60)+leftPad(i), "", 256)
		if err != nil || status(wrong) != "404" {
			t.Error(wrong, err)
		}
	}
	ok, err := LoopbackGet(port, path, "", 4096)
	if err != nil || !strings.HasPrefix(ok, "HTTP/1.1 303") || !strings.Contains(ok, "scriobh_desktop_launch=") {
		t.Error("the right token must still work after twelve wrong ones:", ok, err)
	}
	if again, _ := LoopbackGet(port, path, "", 256); status(again) != "404" {
		t.Error("the token is accepted once:", again)
	}

	// The key travelled in the environment only: no key file was made in the data folder.
	if exists(filepath.Join(dir, "secret.key")) {
		t.Error("a key file was made although the shell passed a key")
	}
	if got := server.Shutdown(15 * time.Second); got != clean(exit0) {
		t.Error(got)
	}

	// Without a key the server makes its own file: this is why a failed keychain on existing data matters.
	cfg2, _ := realConfig(t, bin, dir)
	again := mustSpawn(t, cfg2)
	if !exists(filepath.Join(dir, "secret.key")) {
		t.Error("no key file without a key")
	}
	again.Shutdown(15 * time.Second)
}

func leftPad(i int) string {
	s := strconv.Itoa(i)
	return strings.Repeat("0", 4-len(s)) + s
}

func TestRealServerExitsByItselfWhenItsStandardInputCloses(t *testing.T) {
	bin := realServer(t)
	cfg, _ := realConfig(t, bin, filepath.Join(shortTemp(t), "eof"))
	cmd, in, done, line := startBare(t, bin, cfg, true)
	if !strings.HasPrefix(line, "LISTEN http://127.0.0.1:") {
		t.Fatal(line)
	}
	in.Close() // what the shell's death does
	if !exitedWithin(done, 10*time.Second) {
		t.Fatal("the server outlived its shell")
	}
	if !cmd.ProcessState.Success() {
		t.Error(cmd.ProcessState)
	}
}

// What kill -9 of the shell does: standard input, output and error lose their other end at once. The server's log
// line about it must not end the process on SIGPIPE (it did, with status 13, before the clean stop and the
// checkpoint).
func TestRealServerStopsCleanlyWhenItsInputOutputAndErrorAllLoseTheirReader(t *testing.T) {
	bin := realServer(t)
	cfg, _ := realConfig(t, bin, filepath.Join(shortTemp(t), "sigpipe"))
	outR, outW, _ := os.Pipe()
	errR, errW, _ := os.Pipe()
	inR, inW, _ := os.Pipe()
	cmd := newBare(bin, cfg)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = inR, outW, errW
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	inR.Close()
	outW.Close()
	errW.Close()
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	defer func() {
		if !exitedWithin(done, 0) {
			cmd.Process.Kill()
			<-done
		}
	}()
	// The first line is read on its own, so that a server that never prints it fails the test instead of hanging it.
	lines := make(chan string, 1)
	go func() {
		buf := make([]byte, 0, 128)
		one := make([]byte, 1)
		for {
			n, err := outR.Read(one)
			if n == 1 {
				if one[0] == '\n' {
					break
				}
				buf = append(buf, one[0])
			}
			if err != nil {
				break
			}
		}
		lines <- string(buf)
	}()
	var line string
	select {
	case line = <-lines:
	case <-time.After(60 * time.Second):
		t.Fatal("no LISTEN line within 60 s")
	}
	if !strings.HasPrefix(line, "LISTEN http://127.0.0.1:") {
		t.Fatal(line)
	}
	outR.Close()
	errR.Close()
	inW.Close()
	if !exitedWithin(done, 10*time.Second) {
		t.Fatal("the server outlived its shell")
	}
	// The exit status carries this test (the checkpoint is proved with writes in the Go server's own
	// TestDesktopSurvivesClosedOutput).
	if !cmd.ProcessState.Success() {
		t.Errorf("%v: a closed output ended the server before its clean stop", cmd.ProcessState)
	}
}

func TestRealServerComesBackOnTheSamePortAndASecondOneIsAlreadyRunning(t *testing.T) {
	bin := realServer(t)
	dir := filepath.Join(shortTemp(t), "port")
	cfg, _ := realConfig(t, bin, dir)
	first := mustSpawn(t, cfg)
	port := first.Port

	cfg2, _ := realConfig(t, bin, dir)
	r, err := Spawn(cfg2)
	if err == nil {
		r.Close()
		t.Fatal("a second server started on the same data")
	}
	launchErr(t, err, AlreadyRunning)
	if got := first.Shutdown(15 * time.Second); got != clean(exit0) {
		t.Fatal(got)
	}

	cfg3, _ := realConfig(t, bin, dir)
	second := mustSpawn(t, cfg3)
	if second.Port != port {
		// Tolerated only when something else holds the old port now (other tests start servers of their own), as
		// the server's own twin of this test does: the port is then in use, and taking a free one is the contract.
		l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err == nil {
			l.Close()
			t.Errorf("the origin changed across a restart although the port %d was free", port)
		} else {
			t.Logf("the old port %d was taken by another program; a free one (%d) was used", port, second.Port)
		}
	}
	second.Shutdown(15 * time.Second)
}

func TestTheShellEnvironmentNamesAreTheOnesTheRealServerAccepts(t *testing.T) {
	bin := realServer(t)
	// A profile that sets one of the refused variables must not stop the app: the shell drops it.
	cfg, _ := realConfig(t, bin, filepath.Join(shortTemp(t), "env"))
	cfg.BaseEnv = append(cfg.BaseEnv, "SCRIOBH_BASE_URL=https://elsewhere.example", "SCRIOBH_ADMIN_GROUP=admins", "SCRIOBH_TRUST_PROXY=true")
	s, err := Spawn(cfg)
	if err != nil {
		t.Fatal("variables from a login profile must not reach the server:", err)
	}
	defer s.Close()
	s.Shutdown(15 * time.Second)
}

// "Save now", before an update: the key the shell derives from its launch token is the one the real server derives,
// so the shell can ask, and a request without it, or with the healthz proof's key, is turned away as an unknown
// address.
func TestRealServerAnswersSaveNowToTheShellsKeyAndToNothingElse(t *testing.T) {
	bin := realServer(t)
	cfg, tok := realConfig(t, bin, filepath.Join(shortTemp(t), "savenow"))
	server := mustSpawn(t, cfg)
	socket, key := server.ShellAccess()
	if key != ShellKey(tok) || socket != server.Socket || socket == "" {
		t.Fatal("the shell's key and socket")
	}

	// No writing page has a live stream: nobody was asked, which is what the shell is told.
	round, err := SaveNow(socket, key)
	if err != nil || round.Pages != 0 {
		t.Fatalf("%+v %v", round, err)
	}
	if st, err := SaveStatusOf(socket, key, round.N); err != nil || st != (SaveStatus{}) {
		t.Errorf("%+v %v", st, err)
	}
	// A second round is the next number; asking for a round that is over is refused.
	next, err := SaveNow(socket, key)
	if err != nil || next.N != round.N+1 {
		t.Errorf("%+v %v", next, err)
	}
	if _, err := SaveStatusOf(socket, key, round.N); err == nil {
		t.Error("an old round is over")
	}

	// Another key, the token itself, and no key at all get the page an unknown address gets.
	for _, wrong := range []string{tok, strings.Repeat("0", 64), ExpectedProof(tok, strings.Repeat("ab", 32)), ""} {
		if _, err := SaveNow(socket, wrong); err == nil {
			t.Errorf("save-now accepted %q", wrong)
		}
	}
	bare, err := SocketGet(socket, "/desktop/save-status?n=1", "", 512)
	if err != nil || status(bare) != "404" {
		t.Error(bare, err)
	}
	// On the window's port it is an unknown address too, key or none, except for the Tauri shell's transition.
	if bare := getOK(t, server.Port, "/desktop/save-status?n=1"); status(bare) != "404" {
		t.Error(bare)
	}
	// The browser sign-in's port (an instance on its embedded issuer has none open): the same key, the socket only.
	if n, err := SignInPort(socket, key); err != nil || n != 0 {
		t.Errorf("the sign-in port: %d %v", n, err)
	}
	for _, wrong := range []string{tok, ExpectedProof(tok, strings.Repeat("ab", 32)), ""} {
		if _, err := SignInPort(socket, wrong); err == nil {
			t.Errorf("the sign-in port answered %q", wrong)
		}
	}
	if bare := getOK(t, server.Port, "/desktop/signin-port"); status(bare) != "404" {
		t.Error(bare)
	}
	server.Shutdown(15 * time.Second)
}
