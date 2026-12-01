package launch

// The launch protocol, end to end, against the stand-in server in desktop/testdata/standin: a real child process,
// real pipes, a real loopback socket. No window and no display. A port of desktop/src-tauri/tests/launch.rs.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os/exec"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func getOK(t *testing.T, port int, path string) string {
	t.Helper()
	s, err := LoopbackGet(port, path, "", 1<<16)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	return s
}

func clean(st ExitStatus) Shutdown { return Shutdown{Kind: Clean, Status: st} }

var exit0 = ExitStatus{Code: 0, HasCode: true}

func TestALaunchFollowsTheContractAndAQuitIsClean(t *testing.T) {
	cfg, tok := config(t, standin(t), "")
	key := strings.Repeat("5e", 32)
	cfg.SecretKey = key
	// What a login profile might leave lying around must not reach the server.
	cfg.BaseEnv = append(cfg.BaseEnv, "SCRIOBH_BASE_URL=https://elsewhere.example", "SCRIOBH_OIDC_STUB=1")
	server := mustSpawn(t, cfg)
	if server.Port <= 0 {
		t.Fatal(server.Port)
	}

	report := getOK(t, server.Port, "/standin/report")
	_, body, _ := strings.Cut(report, "\r\n\r\n")
	var r map[string]any
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	if r["argc"] != 0.0 {
		t.Error("the server is started with no arguments:", r["argc"])
	}
	if r["token_in_argv"] != false || r["key_in_argv"] != false || r["key_len"] != 64.0 || r["stdin_is_a_pipe"] != true {
		t.Error(r)
	}
	want := []any{"SCRIOBH_DATA_DIR", "SCRIOBH_DESKTOP", "SCRIOBH_LAUNCH_TOKEN", "SCRIOBH_LISTEN", "SCRIOBH_SECRET_KEY"}
	if !reflect.DeepEqual(r["scriobh_names"], want) {
		t.Error(r["scriobh_names"])
	}
	if strings.Contains(report, tok) || strings.Contains(report, key) {
		t.Error("the report shows a secret")
	}

	// The address the webview is given works once and sets the launch cookie.
	start, err := server.StartURL(tok)
	if err != nil {
		t.Fatal(err)
	}
	path, ok := strings.CutPrefix(start, fmt.Sprintf("http://127.0.0.1:%d", server.Port))
	if !ok {
		t.Fatal("not a loopback address on the printed port:", start)
	}
	if s := status(getOK(t, server.Port, "/desktop/start?t=wrong")); s != "404" {
		t.Error(s)
	}
	first := getOK(t, server.Port, path)
	if !strings.HasPrefix(first, "HTTP/1.1 303") || !strings.Contains(first, "Set-Cookie: scriobh_desktop_launch=") || !strings.Contains(first, "Location: /\r\n") {
		t.Error(first)
	}
	if s := status(getOK(t, server.Port, path)); s != "404" {
		t.Error("the token is accepted once:", s)
	}

	began := time.Now()
	if got := server.Shutdown(10 * time.Second); got != clean(exit0) {
		t.Error(got)
	}
	// timing: not a budget: the grace is 10 s; under it the server stopped on its own, not killed after the grace.
	if time.Since(began) >= 5*time.Second {
		t.Error("the quit took", time.Since(began))
	}
	if _, err := LoopbackGet(server.Port, "/healthz", "", 64); err == nil {
		t.Error("something listens after the quit")
	}
	if got := server.Shutdown(time.Second); got.Kind != AlreadyGone {
		t.Error(got)
	}
}

func TestWithoutAKeyTheVariableIsAbsentNotEmpty(t *testing.T) {
	cfg, _ := config(t, standin(t), "")
	server := mustSpawn(t, cfg)
	if report := getOK(t, server.Port, "/standin/report"); strings.Contains(report, "SCRIOBH_SECRET_KEY") {
		t.Error(report)
	}
	server.Shutdown(5 * time.Second)
}

func TestASecondServerOnTheSameDataReportsAlreadyRunning(t *testing.T) {
	cfg, _ := config(t, standin(t), "")
	first := mustSpawn(t, cfg)
	again, _ := config(t, standin(t), "")
	again.DataDir = cfg.DataDir
	r, err := Spawn(again)
	if err == nil {
		r.Close()
		t.Fatal("a second server started on the same data")
	}
	launchErr(t, err, AlreadyRunning)
	// The first is untouched by the second's attempt, and so is its socket.
	if h, err := SocketGet(first.Socket, "/healthz", "", 4096); err != nil || !strings.HasPrefix(h, "HTTP/1.1 200") {
		t.Error(h, err)
	}
	if got := first.Shutdown(5 * time.Second); got != clean(exit0) {
		t.Error(got)
	}
}

func TestAServerThatNeverPrintsItsAddressTimesOutWithItsLastWords(t *testing.T) {
	cfg, _ := config(t, standin(t), "no-listen")
	cfg.StartupTimeout = 1200 * time.Millisecond
	began := time.Now()
	_, err := Spawn(cfg)
	le := launchErr(t, err, Timeout)
	if !strings.Contains(le.Tail, "never comes") {
		t.Errorf("%q", le.Tail)
	}
	// timing: not a budget: the startup timeout is 1.2 s; the bound tells a bounded wait from a launch left hanging.
	if time.Since(began) >= 8*time.Second {
		t.Error("the wait is bounded and the child is not left behind:", time.Since(began))
	}
}

func TestAServerThatListensButIsNeverHealthyTimesOut(t *testing.T) {
	cfg, _ := config(t, standin(t), "unhealthy")
	cfg.StartupTimeout = 1500 * time.Millisecond
	_, err := Spawn(cfg)
	launchErr(t, err, Timeout)
}

func TestAServerThatDiesAtOnceGivesItsStatusAndItsLastLines(t *testing.T) {
	cfg, _ := config(t, standin(t), "die-early")
	_, err := Spawn(cfg)
	le := launchErr(t, err, Exited)
	if le.Status != (ExitStatus{Code: 3, HasCode: true}) {
		t.Error(le.Status)
	}
	if !strings.Contains(le.Tail, "migration 0042 failed") || !strings.Contains(le.Tail, "newer version") {
		t.Errorf("%q", le.Tail)
	}
}

func TestAServerThatPrintsTheTokenOrTheKeyDoesNotGetThemShown(t *testing.T) {
	cfg, tok := config(t, standin(t), "leak")
	key := strings.Repeat("c4", 32)
	cfg.SecretKey = key
	_, err := Spawn(cfg)
	le := launchErr(t, err, Exited)
	if !strings.Contains(le.Tail, "starting with token") || !strings.Contains(le.Tail, "coloured") {
		t.Errorf("%q", le.Tail)
	}
	if strings.Contains(le.Tail, tok) {
		t.Error("the launch token reached the error text")
	}
	if strings.Contains(le.Tail, key) {
		t.Error("the key reached the error text")
	}
	for _, c := range le.Tail {
		if c != '\n' && (c < 0x20 || c >= 0x7f && c <= 0x9f) {
			t.Errorf("%q", le.Tail)
		}
	}
}

func TestAServerThatIgnoresTheRequestIsKilledAfterTheGracePeriod(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Rust test is cfg(unix): it ignores SIGTERM")
	}
	cfg, _ := config(t, standin(t), "ignore-term")
	server := mustSpawn(t, cfg)
	began := time.Now()
	if got := server.Shutdown(800 * time.Millisecond); got.Kind != Killed {
		t.Error(got)
	}
	took := time.Since(began)
	// timing: not a budget: the grace is 0.8 s; the bound tells a kill after it from a stop that never comes.
	if took < 800*time.Millisecond || took >= 5*time.Second {
		t.Error(took)
	}
	if _, err := LoopbackGet(server.Port, "/healthz", "", 64); err == nil {
		t.Error("still answering")
	}
}

// Rust stops the server when the handle is dropped; in Go, Close is that, and every path ends with it.
func TestAServerIsNotLeftBehindWhenItsHandleIsClosed(t *testing.T) {
	cfg, _ := config(t, standin(t), "")
	server, err := Spawn(cfg)
	if err != nil {
		t.Fatal(err)
	}
	port := server.Port
	server.Close()
	time.Sleep(200 * time.Millisecond)
	if _, err := LoopbackGet(port, "/healthz", "", 64); err == nil {
		t.Error("the server outlived its handle")
	}
}

func TestAProgramThatIsNotThereIsASpawnError(t *testing.T) {
	tok, _ := NewToken()
	_, err := Spawn(NewConfig("/nonexistent/scriobh-not-here", tok))
	launchErr(t, err, CannotStart)
}

func TestACrashAfterStartIsSeenWithItsLastLine(t *testing.T) {
	cfg, _ := config(t, standin(t), "die-after")
	server := mustSpawn(t, cfg)
	deadline := time.Now().Add(10 * time.Second)
	var st ExitStatus
	for {
		if s, ok := server.TryExit(); ok {
			st = s
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the stand-in was meant to exit")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if st != (ExitStatus{Code: 1, HasCode: true}) {
		t.Error(st)
	}
	time.Sleep(150 * time.Millisecond)
	if !strings.Contains(server.TailText(), "out of disk space") {
		t.Errorf("%q", server.TailText())
	}
}

// getAs is a request with a Host of the test's choosing, which LoopbackGet does not allow.
func getAs(t *testing.T, port int, host, path, headers string) string {
	t.Helper()
	c, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n%s\r\n", path, host, headers)
	b, _ := io.ReadAll(c)
	return string(b)
}

// The stand-in keeps to the contract as the Go side has it, so that what these tests and the smoke prove is the
// current one (contract changes 7 and 10). realserver_test.go asks the same of the real binary.
func TestTheStandInAnswersOnlyToItsOwnAddressAndHasNoLockout(t *testing.T) {
	cfg, tok := config(t, standin(t), "")
	server := mustSpawn(t, cfg)
	port := server.Port

	// Host: only 127.0.0.1:<port>, on every route.
	for _, path := range []string{"/healthz", "/", "/desktop/start?t=x"} {
		for _, host := range []string{fmt.Sprintf("localhost:%d", port), fmt.Sprintf("127.0.0.1:%d", (port+1)&0xffff), "example.com"} {
			if s := status(getAs(t, port, host, path, "")); s != "421" {
				t.Errorf("%s with Host %s: %s", path, host, s)
			}
		}
	}
	// The port check: plain /healthz is an unknown address on the port, and answered with the challenge or over the socket.
	if s := status(getAs(t, port, fmt.Sprintf("127.0.0.1:%d", port), "/healthz", "")); s != "404" {
		t.Error("plain /healthz on the port:", s)
	}
	if s := status(getAs(t, port, fmt.Sprintf("127.0.0.1:%d", port), "/healthz", "X-Scriobh-Challenge: "+strings.Repeat("ab", 32)+"\r\n")); s != "200" {
		t.Error("/healthz with the challenge:", s)
	}
	if h, err := SocketGet(server.Socket, "/healthz", "", 4096); err != nil || status(h) != "200" {
		t.Error("plain /healthz over the socket:", h, err)
	}
	if s := status(getOK(t, port, "/")); s != "404" {
		t.Error("the library without the launch cookie:", s)
	}

	// A request from another site does not spend the token; twelve wrong ones lock nothing.
	path := "/desktop/start?t=" + tok
	cross, err := LoopbackGet(port, path, "Sec-Fetch-Site: cross-site\r\n", 256)
	if err != nil || status(cross) != "404" {
		t.Error(cross, err)
	}
	for i := range 12 {
		if s := status(getOK(t, port, fmt.Sprintf("/desktop/start?t=%s%04d", strings.Repeat("0", 60), i))); s != "404" {
			t.Error(s)
		}
	}
	if ok := getOK(t, port, path); !strings.HasPrefix(ok, "HTTP/1.1 303") {
		t.Error("the right token still works after twelve wrong ones:", ok)
	}
	if s := status(getOK(t, port, path)); s != "404" {
		t.Error("and only once:", s)
	}
	server.Shutdown(5 * time.Second)
}

// startBare starts the stand-in with the contract's environment and the given standard input, not through Spawn,
// and reads its first line.
func startBare(t *testing.T, program string, cfg Config, pipeIn bool) (*exec.Cmd, io.WriteCloser, chan struct{}, string) {
	t.Helper()
	cmd := newBare(program, cfg)
	var in io.WriteCloser
	if pipeIn {
		w, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		in = w
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	lines := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(out).ReadString('\n')
		lines <- line
		io.Copy(io.Discard, out)
	}()
	go func() { cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		select {
		case <-done:
		default:
			cmd.Process.Kill()
			<-done
		}
	})
	select {
	case line := <-lines:
		return cmd, in, done, line
	case <-time.After(60 * time.Second):
		t.Fatal("no first line within 60 s")
	}
	return nil, nil, nil, ""
}

// newBare is the server started as Spawn starts it (no arguments, the contract's environment), with the streams left
// to the caller.
func newBare(program string, cfg Config) *exec.Cmd {
	cmd := exec.Command(program)
	cmd.Env = ChildEnv(cfg)
	return cmd
}

func exitedWithin(done chan struct{}, d time.Duration) bool {
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

// Contract change 23: the shell holds the server's standard input, and the end of it is the clean stop. This is what
// stops a server whose shell was killed.
func TestTheStandInStopsByItselfWhenItsStandardInputCloses(t *testing.T) {
	cfg, _ := config(t, standin(t), "")
	cmd, in, done, line := startBare(t, standin(t), cfg, true)
	if !strings.HasPrefix(line, "LISTEN http://127.0.0.1:") {
		t.Fatal(line)
	}
	if exitedWithin(done, 300*time.Millisecond) {
		t.Fatal("it must not stop while its standard input is open")
	}
	in.Close()
	if !exitedWithin(done, 10*time.Second) {
		t.Fatal("the stand-in outlived its shell")
	}
	if !cmd.ProcessState.Success() {
		t.Error(cmd.ProcessState)
	}
}

// A server that was started with no pipe on its standard input (by hand, from a service manager) is not a shell's
// child and is never stopped by the end of it.
func TestTheStandInIgnoresAStandardInputThatIsNotAPipe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Rust test is cfg(unix)")
	}
	cfg, _ := config(t, standin(t), "")
	_, _, done, _ := startBare(t, standin(t), cfg, false) // os/exec gives the null device when Stdin is nil
	if exitedWithin(done, 500*time.Millisecond) {
		t.Fatal("the null device reaches its end at once and must not stop the server")
	}
}

// Contract change 24: the port bound last time is bound again when it is free, so the origin survives a restart.
func TestTheStandInComesBackOnThePortItHad(t *testing.T) {
	cfg, _ := config(t, standin(t), "")
	first := mustSpawn(t, cfg)
	port := first.Port
	if got := first.Shutdown(5 * time.Second); got != clean(exit0) {
		t.Fatal(got)
	}
	again, _ := config(t, standin(t), "")
	again.DataDir = cfg.DataDir
	second := mustSpawn(t, again)
	if second.Port != port {
		t.Errorf("the origin changed across a restart: %d then %d", port, second.Port)
	}
	// Taken by someone else: any free port, and that one is remembered instead.
	if got := second.Shutdown(5 * time.Second); got != clean(exit0) {
		t.Fatal(got)
	}
	held, herr := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if herr == nil {
		defer held.Close()
	}
	third, _ := config(t, standin(t), "")
	third.DataDir = cfg.DataDir
	s3 := mustSpawn(t, third)
	if herr == nil && s3.Port == port {
		t.Error("a port in use cannot be bound again")
	}
	s3.Shutdown(5 * time.Second)
}

// Any program can answer /healthz, and the window is sent the launch token at the port. What answers has to show it
// holds the token, to a challenge that is new every time (Go change 30).
func TestAProgramThatAnswersHealthzWithoutTheProofIsNotSentTheToken(t *testing.T) {
	for _, mode := range []string{"no-proof", "wrong-proof"} {
		cfg, _ := config(t, standin(t), mode)
		began := time.Now()
		_, err := Spawn(cfg)
		launchErr(t, err, NotTheServer)
		// timing: not a budget: the startup timeout is 20 s; the bound tells a refusal at once from one at the timeout.
		if time.Since(began) >= 10*time.Second {
			t.Errorf("%s: refused at once, not after the timeout", mode)
		}
	}
}

func TestTheTokenIsNotSentToAProgramThatTookThePortAfterTheFirstLook(t *testing.T) {
	// Right for the first challenge, wrong after: the first check is Spawn's, the second is the last look before the
	// window is given its address.
	cfg, tok := config(t, standin(t), "proof-once")
	server := mustSpawn(t, cfg)
	if _, err := server.StartURL(tok); err != ErrNotTheServer {
		t.Error(err)
	}
	server.Shutdown(10 * time.Second)
}

func TestTheRightProofGetsTheAddressAndEachChallengeIsNew(t *testing.T) {
	cfg, tok := config(t, standin(t), "")
	server := mustSpawn(t, cfg)
	// Two requests with the same nonce get the same proof; the shell never sends one twice.
	n := strings.Repeat("ab", 32)
	ask := func(nonce string) string {
		s, err := LoopbackGet(server.Port, "/healthz", "X-Scriobh-Challenge: "+nonce+"\r\n", 4096)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	proofOf := func(r string) string {
		for _, l := range strings.Split(r, "\r\n") {
			if v, ok := strings.CutPrefix(l, "X-Scriobh-Proof: "); ok {
				return v
			}
		}
		t.Fatalf("no proof header in %q", r)
		return ""
	}
	a, b := ask(n), ask(strings.Repeat("cd", 32))
	if proofOf(a) != ExpectedProof(tok, n) || proofOf(a) == proofOf(b) {
		t.Error(proofOf(a), proofOf(b))
	}
	// No challenge, no proof; a malformed challenge, no proof.
	if strings.Contains(getOK(t, server.Port, "/healthz"), "X-Scriobh-Proof") || strings.Contains(ask("not a nonce"), "X-Scriobh-Proof") {
		t.Error("a proof without a proper challenge")
	}
	if start, err := server.StartURL(tok); err != nil || !strings.Contains(start, "/desktop/start?t=") {
		t.Error(start, err)
	}
	server.Shutdown(10 * time.Second)
}

// The launch reads the SOCKET line that follows LISTEN, takes the rest of the line as the path, and does not call a
// server ready without it: health is asked over the socket.
func TestTheSocketLineIsRequired(t *testing.T) {
	for line, want := range map[string]string{
		"SOCKET /a/b/scriobh.sock": "/a/b/scriobh.sock", "SOCKET /Users/x/Library/Application Support/Scriobh/desktop/scriobh.sock\r": "/Users/x/Library/Application Support/Scriobh/desktop/scriobh.sock",
		"SOCKET relative/scriobh.sock": "", "SOCKET ": "", "SOCKETS /a": "", "LISTEN http://127.0.0.1:1": "", "SOCKET /a\x1b[31m": "",
	} {
		if got, ok := ParseSocket(line); got != want || ok != (want != "") {
			t.Errorf("%q: %q %v, want %q", line, got, ok, want)
		}
	}
	cfg, _ := config(t, standin(t), "no-socket")
	cfg.StartupTimeout = 2 * time.Second
	r, err := Spawn(cfg)
	if err == nil {
		r.Close()
		t.Fatal("a server that names no socket was called ready")
	}
	launchErr(t, err, Timeout)
}
