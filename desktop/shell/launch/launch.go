// Package launch starts, watches and stops the server.
//
// The server is the ordinary scriobh binary, started as a child of the shell. The shell talks to it over the child's
// standard streams and over loopback HTTP, and in no other way. See docs/p8-notes/desktop-contract.md for the
// protocol; the steps the shell owns are here.
//
// A port of desktop/src-tauri/src/launch.rs, with refusal_text and the exit texts of app.rs. Two things cannot be
// carried over as they are: Go has no destructor, so a Running must be closed (Close) where Rust stopped the child
// when its handle was dropped; and Go strings cannot be wiped, so the token and the key are not zeroed when they are
// no longer needed (Rust kept them in buffers that were).
package launch

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/crueber/scriobh/desktop/shell/filename"
	"github.com/crueber/scriobh/internal/desktopidp"
)

const (
	// StartupTimeout is how long the server has to print its address and answer /healthz.
	StartupTimeout = 30 * time.Second
	// ShutdownGrace is how long the server has to exit after it is asked to.
	ShutdownGrace = 10 * time.Second
	// ExitAlreadyRunning is the exit status of a server that found another one holding the data directory.
	ExitAlreadyRunning = 75

	tailLines    = 60
	tailLineSize = 600
	maxLineBytes = 8192
	redacted     = "[removed]"
	// settle is how long the server is given, after its first good /healthz, to show that it is still there.
	settle = 100 * time.Millisecond
	// lookDeadline is the most one look at the server may take, from connecting to the last byte: a program that
	// sends a byte every second or so would otherwise keep one request going for as long as the byte limit allows.
	lookDeadline = 4 * time.Second
)

// NewToken is a launch token: 32 bytes from the operating system, as 64 hex characters. It exists in this process's
// memory, in the child's environment and, once, in the address the webview first loads.
func NewToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

// ParseListen reads the server's "LISTEN http://127.0.0.1:<port>" line. Nothing else is accepted: not another
// host, not https, not a path, not a port of zero.
func ParseListen(line string) (int, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSuffix(line, "\r"), "LISTEN http://127.0.0.1:")
	if !ok || rest == "" || len(rest) > 5 || rest[0] == '0' {
		return 0, false
	}
	for i := 0; i < len(rest); i++ {
		if rest[i] < '0' || rest[i] > '9' {
			return 0, false
		}
	}
	p, err := strconv.Atoi(rest)
	if err != nil || p == 0 || p > 65535 {
		return 0, false
	}
	return p, true
}

// ParseSocket reads the server's "SOCKET <path>" line, which follows LISTEN: the rest of the line is the path (the
// macOS data folder's has a space in it). It must be absolute and hold no control character.
func ParseSocket(line string) (string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSuffix(line, "\r"), "SOCKET ")
	if !ok || rest == "" || len(rest) > 4096 || !filepath.IsAbs(rest) {
		return "", false
	}
	for _, c := range rest {
		if filename.IsControl(c) {
			return "", false
		}
	}
	return rest, true
}

// Config is what the shell needs to start the server.
type Config struct {
	Program string
	Token   string
	// SecretKey is from the keychain. Empty lets the server use its key file.
	SecretKey string
	// DataDir is only for development and tests: the contract leaves the data directory to the server.
	DataDir string
	// BaseEnv is the environment the child starts from, as NAME=value. Every SCRIOBH_* name in it is dropped.
	BaseEnv []string
	// ExtraEnv are extra variables for tests (the stand-in's failure modes). Never SCRIOBH_*.
	ExtraEnv       []string
	StartupTimeout time.Duration
	// EchoStderr, in development builds, also copies the server's standard error, scrubbed, to the shell's own.
	EchoStderr bool
}

// NewConfig is a Config with this process's environment and the default timeout.
func NewConfig(program, token string) Config {
	return Config{Program: program, Token: token, BaseEnv: os.Environ(), StartupTimeout: StartupTimeout}
}

// envName is the name of a NAME=value entry. A name may start with = on Windows (=C:=C:\…).
func envName(kv string) string {
	if i := strings.IndexByte(kv[min(1, len(kv)):], '='); i >= 0 {
		return kv[:i+min(1, len(kv))]
	}
	return kv
}

func isScriobhName(name string) bool {
	return len(name) >= 8 && strings.EqualFold(asciiOnly(name[:8]), "SCRIOBH_")
}

// asciiOnly keeps the comparison to ASCII letters, as Rust's to_ascii_uppercase does: strings.EqualFold would also
// fold the Kelvin sign and the long s.
func asciiOnly(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return "\x00"
		}
	}
	return s
}

// ChildEnv is the child's whole environment: what the shell was started with, minus every SCRIOBH_* name (so a
// variable left in a login profile cannot move the data directory, set a base URL or switch a mode), plus the
// contract's.
func ChildEnv(cfg Config) []string {
	var env []string
	for _, kv := range cfg.BaseEnv {
		if !isScriobhName(envName(kv)) {
			env = append(env, kv)
		}
	}
	for _, kv := range cfg.ExtraEnv {
		if !isScriobhName(envName(kv)) {
			env = append(env, kv)
		}
	}
	env = append(env, "SCRIOBH_DESKTOP=1", "SCRIOBH_LISTEN=127.0.0.1:0", "SCRIOBH_LAUNCH_TOKEN="+cfg.Token)
	if cfg.SecretKey != "" {
		env = append(env, "SCRIOBH_SECRET_KEY="+cfg.SecretKey)
	}
	if cfg.DataDir != "" {
		env = append(env, "SCRIOBH_DATA_DIR="+cfg.DataDir)
	}
	return env
}

// tail is the last lines of the server's standard error, for the error question.
type tail struct {
	mu    sync.Mutex
	lines []string
}

func (t *tail) push(line string) {
	cut := min(len(line), tailLineSize)
	for !filename.IsCharBoundary(line, cut) {
		cut--
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.lines) == tailLines {
		t.lines = t.lines[1:]
	}
	t.lines = append(t.lines, line[:cut])
}

func (t *tail) joined() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.Join(t.lines, "\n")
}

// scrub removes anything that must not be shown from text that came from the server: the launch token and the key,
// should the server ever print them, and every control character except the line break.
func scrub(text string, secrets []string) string {
	out := text
	for _, s := range secrets {
		if s != "" {
			out = strings.ReplaceAll(out, s, redacted)
		}
	}
	var b strings.Builder
	for _, c := range out {
		if c == '\n' || !filename.IsControl(c) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// withoutPartialSecret removes the first part of a secret from the end of a line that was cut at the length limit:
// the rest was dropped, so it is not a whole secret and scrub would not find it. Call it on text that has been
// scrubbed already: on a whole secret at the very end it would remove only a shorter start of it.
func withoutPartialSecret(text string, secrets []string) string {
	keep := len(text)
	for _, s := range secrets {
		for k := len(s) - 1; k >= 1; k-- {
			if filename.IsCharBoundary(s, k) && strings.HasSuffix(text, s[:k]) {
				keep = min(keep, len(text)-k)
				break
			}
		}
	}
	return text[:keep]
}

// readLines calls each(line, truncated) for every line the stream gives, until it ends. A line is kept up to
// maxLineBytes and the rest of a longer one is read and dropped (truncated is then true), so nothing grows without
// bound and a line is never handed over in pieces: a secret cannot straddle a cut that the caller does not know
// about.
func readLines(r io.Reader, each func(line string, truncated bool)) {
	emit := func(line []byte, truncated bool) {
		each(strings.TrimRight(strings.ToValidUTF8(string(line), "\uFFFD"), "\r\n"), truncated)
	}
	line := make([]byte, 0, 256)
	truncated := false
	chunk := make([]byte, 8192)
	for {
		n, err := r.Read(chunk)
		buf := chunk[:n]
		for len(buf) > 0 {
			used, end := len(buf), false
			if i := strings.IndexByte(string(buf), '\n'); i >= 0 {
				used, end = i+1, true
			}
			room := max(maxLineBytes-len(line), 0)
			line = append(line, buf[:min(used, room)]...)
			if used > room {
				truncated = true
			}
			buf = buf[used:]
			if end {
				emit(line, truncated)
				line = line[:0]
				truncated = false
			}
		}
		if err != nil {
			// The end of the stream, or an error: what was read last still counts as a line.
			if len(line) > 0 {
				emit(line, truncated)
			}
			return
		}
	}
}

// ExitStatus is how the server ended: its exit code, or none when a signal stopped it.
type ExitStatus struct {
	Code    int
	HasCode bool
}

func (s ExitStatus) String() string {
	if s.HasCode {
		return "status " + strconv.Itoa(s.Code)
	}
	return "a signal"
}

// Kind is what kind of failure a launch was.
type Kind int

const (
	// CannotStart: the program could not be started at all.
	CannotStart Kind = iota
	// AlreadyRunning: another server holds the data directory (exit status 75, or ALREADY_RUNNING printed).
	AlreadyRunning
	// Exited: the server exited before it was ready.
	Exited
	// Timeout: no LISTEN or SOCKET line, or /healthz never answered 200, within the time allowed.
	Timeout
	// NotTheServer: something answered /healthz with 200 at the server's port but could not prove that it holds the
	// launch token (no proof, or the wrong one): it is not the server this shell started, or not a server that can
	// be told from another program. The token was not sent to it, and the server that was started has been stopped.
	NotTheServer
)

// Error is a launch that did not give a ready server.
type Error struct {
	Kind Kind
	// Status is how the server ended, for Exited.
	Status ExitStatus
	// Tail is the server's last lines, scrubbed, for Exited, Timeout and NotTheServer.
	Tail string
	// Msg is the operating system's reason, for Spawn.
	Msg string
}

func (e *Error) Error() string {
	switch e.Kind {
	case CannotStart:
		return "launch: the server could not be started: " + e.Msg
	case AlreadyRunning:
		return "launch: another server holds the data directory"
	case Exited:
		return "launch: the server exited with " + e.Status.String()
	case Timeout:
		return "launch: the server was not ready in time"
	}
	return "launch: what answers at the port is not the server that was started"
}

// Why the window was not given its address.
var (
	// ErrGone: the server has exited; the token is not offered to a port nobody is serving from any more.
	ErrGone = errors.New("launch: the server has exited")
	// ErrNotTheServer: what answers at the port could not prove that it holds the launch token.
	ErrNotTheServer = errors.New("launch: what answers at the port is not the server")
	// ErrNoAnswer: the server has not exited but did not answer /healthz in time, over several tries (a stalled
	// machine, or a server that is stuck): it is not said to be another program.
	ErrNoAnswer = errors.New("launch: the server did not answer")
)

// ShutdownKind is how a stop went.
type ShutdownKind int

const (
	// Clean: the server exited by itself after it was asked to.
	Clean ShutdownKind = iota
	// Killed: the grace period ran out and the server was killed.
	Killed
	// AlreadyGone: it had already exited.
	AlreadyGone
)

// Shutdown is how a stop went, with the exit status for Clean and AlreadyGone.
type Shutdown struct {
	Kind   ShutdownKind
	Status ExitStatus
}

func (s Shutdown) String() string {
	return fmt.Sprintf("%s(%s)", [...]string{"Clean", "Killed", "AlreadyGone"}[s.Kind], s.Status)
}

// Running is a running server.
type Running struct {
	Port int
	// Socket is the server's socket, from its SOCKET line: /healthz and the shell's own requests go there.
	Socket  string
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	tail    *tail
	secrets []string
	// shellKey is what the shell presents with its own requests to this server (see ShellKey); derived from the
	// token, which is not kept for any other purpose.
	shellKey string
	done     chan struct{}
	status   ExitStatus
	stdinMu  sync.Mutex
}

// TryExit is the exit status, if the server has exited.
func (r *Running) TryExit() (ExitStatus, bool) {
	select {
	case <-r.done:
		return r.status, true
	default:
		return ExitStatus{}, false
	}
}

func sleep(d time.Duration) {
	if d > 0 {
		time.Sleep(d)
	}
}

// Spawn starts the server and waits until it is ready: the LISTEN and SOCKET lines, then GET /healthz over the socket
// answering 200 with the proof that it holds the token, then the same proof from whatever holds the window's port.
func Spawn(cfg Config) (*Running, error) {
	deadline := time.Now().Add(cfg.StartupTimeout)
	cmd := exec.Command(cfg.Program)
	// No arguments: the token and the key travel in the environment only, where another user's ps cannot see them.
	cmd.Args = []string{cfg.Program}
	cmd.Env = ChildEnv(cfg)
	hideWindow(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, &Error{Kind: CannotStart, Msg: err.Error()}
	}
	// Pipes of our own, not StdoutPipe: Wait closes those, and the last lines a server writes before it exits are
	// the ones the error question needs.
	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, &Error{Kind: CannotStart, Msg: err.Error()}
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		return nil, &Error{Kind: CannotStart, Msg: err.Error()}
	}
	cmd.Stdout, cmd.Stderr = outW, errW
	if err := cmd.Start(); err != nil {
		outR.Close()
		outW.Close()
		errR.Close()
		errW.Close()
		return nil, &Error{Kind: CannotStart, Msg: err.Error()}
	}
	outW.Close()
	errW.Close()

	secrets := []string{cfg.Token}
	if cfg.SecretKey != "" {
		secrets = append(secrets, cfg.SecretKey)
	}
	r := &Running{cmd: cmd, stdin: stdin, tail: &tail{}, secrets: secrets, shellKey: ShellKey(cfg.Token), done: make(chan struct{})}
	go func() {
		err := cmd.Wait()
		st := ExitStatus{}
		if ps := cmd.ProcessState; ps != nil && ps.ExitCode() >= 0 {
			st = ExitStatus{Code: ps.ExitCode(), HasCode: true}
		} else if err == nil {
			st = ExitStatus{Code: 0, HasCode: true}
		}
		r.status = st
		close(r.done)
	}()

	var already atomic.Bool
	ports := make(chan int, 1)
	sockets := make(chan string, 1)
	go func() {
		defer outR.Close()
		sent, sentSocket := false, false
		readLines(outR, func(line string, truncated bool) {
			// A line that was cut is never one of the three this reads.
			if truncated {
				return
			}
			if line == "ALREADY_RUNNING" {
				already.Store(true)
			}
			if !sent {
				if p, ok := ParseListen(line); ok {
					ports <- p
					sent = true
				}
			} else if !sentSocket {
				if p, ok := ParseSocket(line); ok {
					sockets <- p
					sentSocket = true
				}
			}
		})
	}()
	go func() {
		defer errR.Close()
		readLines(errR, func(line string, truncated bool) {
			if line == "ALREADY_RUNNING" && !truncated {
				already.Store(true)
			}
			// The whole line is scrubbed before anything is cut from it (the tail keeps 600 bytes of it), so a cut
			// can never leave part of a secret behind.
			clean := scrub(line, secrets)
			if truncated {
				clean = withoutPartialSecret(clean, secrets)
			}
			if cfg.EchoStderr {
				fmt.Fprintf(os.Stderr, "server: %s\n", clean)
			}
			r.tail.push(clean)
		})
	}()

	exited := func(st ExitStatus) error {
		if (st.HasCode && st.Code == ExitAlreadyRunning) || already.Load() {
			return &Error{Kind: AlreadyRunning}
		}
		return &Error{Kind: Exited, Status: st, Tail: r.TailText()}
	}
	timedOut := func() error {
		t := r.TailText()
		r.Shutdown(2 * time.Second)
		return &Error{Kind: Timeout, Tail: t}
	}

	// Step 1: the address, then the socket.
	for r.Port == 0 || r.Socket == "" {
		select {
		case p := <-ports:
			r.Port = p
			continue
		case p := <-sockets:
			r.Socket = p
			continue
		case <-time.After(50 * time.Millisecond):
		}
		if st, ok := r.TryExit(); ok {
			// Let the readers drain what the child wrote last.
			sleep(100 * time.Millisecond)
			return nil, exited(st)
		}
		if !time.Now().Before(deadline) {
			return nil, timedOut()
		}
	}

	// Step 2: ready. /healthz is asked over the socket, with the challenge: the socket is the server's own, and the
	// shell's key will be sent there. Then the window's port: whoever holds it is sent the launch token, so it has to
	// prove, to its own fresh challenge, that it holds the token too. The child is looked at before the first request,
	// after the proofs (once more after a short settle, because a server that prints its address and dies at once may
	// not have been reaped yet), and the port is proved again just before the window is opened (StartURL).
	for {
		if st, ok := r.TryExit(); ok {
			sleep(100 * time.Millisecond)
			return nil, exited(st)
		}
		h := healthz(endpoint{socket: r.Socket}, cfg.Token)
		if h == proven {
			// The socket is the server; now the port. A server that is alive answers at once; a few tries cover a busy
			// moment. Something that answers there without the proof is another program.
			h = healthz(endpoint{port: r.Port}, cfg.Token)
			for i := 0; i < 3 && h == down; i++ {
				sleep(100 * time.Millisecond)
				h = healthz(endpoint{port: r.Port}, cfg.Token)
			}
		}
		switch h {
		case proven:
			sleep(min(settle, time.Until(deadline)))
			if st, ok := r.TryExit(); ok {
				sleep(100 * time.Millisecond)
				return nil, exited(st)
			}
			return r, nil
		case unproven:
			// Something answers, and it is not the server that was started (or it cannot show that it is). Nothing
			// is sent to it, and waiting longer will not change what it is. A child that died just now, with
			// another program answering in its place, is a server that exited (with its status, and the
			// already-running classification), not one that was swapped.
			sleep(100 * time.Millisecond)
			if st, ok := r.TryExit(); ok {
				sleep(100 * time.Millisecond)
				return nil, exited(st)
			}
			t := r.TailText()
			r.Shutdown(2 * time.Second)
			return nil, &Error{Kind: NotTheServer, Tail: t}
		}
		if !time.Now().Before(deadline) {
			return nil, timedOut()
		}
		sleep(100 * time.Millisecond)
	}
}

// ShellAccess is what the shell needs to make its own requests of this server: its socket and its key. The key only
// ever goes over the socket.
func (r *Running) ShellAccess() (string, string) { return r.Socket, r.shellKey }

// StartURL is the address the webview loads first. It carries the launch token, so it is never logged or shown. It
// is given only after two looks: the server has not exited (the token is not offered to a port nobody is serving
// from any more), and /healthz at the port, asked a fresh challenge now, answers with the proof that needs the token
// (the program that answers is the server that was started, not another one that took its port). What remains is
// the instant between this check and the window's own request, which nothing in the shell can close.
func (r *Running) StartURL(token string) (string, error) {
	if _, ok := r.TryExit(); ok {
		return "", ErrGone
	}
	// A server that is alive answers at once; a few tries cover a busy moment, not a program that is not there.
	h := healthz(endpoint{port: r.Port}, token)
	for i := 0; i < 3 && h == down; i++ {
		sleep(100 * time.Millisecond)
		h = healthz(endpoint{port: r.Port}, token)
	}
	if h != proven {
		// Gone in the meantime (another program may have taken its port): that is what is reported.
		sleep(100 * time.Millisecond)
		if _, ok := r.TryExit(); ok {
			return "", ErrGone
		}
		if h == down {
			return "", ErrNoAnswer
		}
		return "", ErrNotTheServer
	}
	if _, ok := r.TryExit(); ok {
		return "", ErrGone
	}
	return fmt.Sprintf("http://127.0.0.1:%d/desktop/start?t=%s", r.Port, token), nil
}

// TailText is the last lines of standard error with the token, the key and control characters removed.
func (r *Running) TailText() string { return scrub(r.tail.joined(), r.secrets) }

func (r *Running) closeStdin() {
	r.stdinMu.Lock()
	defer r.stdinMu.Unlock()
	if r.stdin != nil {
		r.stdin.Close()
		r.stdin = nil
	}
}

// Shutdown asks the server to stop and waits. Closing its standard input is the request that works on every
// platform, and the server honours it (contract change 23: it stops as on SIGTERM, status 0). On Unix a SIGTERM
// follows at once; it is redundant with the real server and only matters for one that does not read its standard
// input. After grace the process is killed.
func (r *Running) Shutdown(grace time.Duration) Shutdown {
	if st, ok := r.TryExit(); ok {
		return Shutdown{Kind: AlreadyGone, Status: st}
	}
	r.closeStdin()
	terminate(r.cmd.Process)
	deadline := time.Now().Add(grace)
	for {
		if st, ok := r.TryExit(); ok {
			return Shutdown{Kind: Clean, Status: st}
		}
		if !time.Now().Before(deadline) {
			break
		}
		sleep(25 * time.Millisecond)
	}
	_ = r.cmd.Process.Kill()
	<-r.done
	return Shutdown{Kind: Killed}
}

// Close makes sure the server does not outlive its handle: a server still running is killed, and waited for. Rust
// did this when the handle was dropped; in Go every path that ends with a Running must call Close (a defer).
func (r *Running) Close() {
	if _, ok := r.TryExit(); !ok {
		_ = r.cmd.Process.Kill()
		<-r.done
	}
	r.closeStdin()
}

// The look at /healthz.
type health int

const (
	// proven: 200, with the proof that only a process holding the launch token can make.
	proven health = iota
	// unproven: 200, without the proof or with a wrong one.
	unproven
	// down: no answer, or one that is not 200 (the server may still be starting).
	down
)

// ExpectedProof is the proof the server should give for nonce (64 lower-case hex characters, as sent) when it holds
// token: HMAC-SHA-256 under k of the nonce's characters, where k is HMAC-SHA-256 under the token's characters of the
// fixed message "scriobh desktop healthz key v1". It is the server's own computation (internal/desktopidp), not a
// copy. Empty for a nonce of another shape, which the shell never sends.
func ExpectedProof(token, nonce string) string {
	p, ok := desktopidp.NewLaunch(token).Proof(nonce)
	if !ok {
		return ""
	}
	return p
}

// proofMatches is whether the response head carries exactly one proof header, and it is the right one for nonce.
// The comparison is constant-time, on the decoded bytes.
func proofMatches(head, token, nonce string) bool {
	head, _, _ = strings.Cut(head, "\r\n\r\n")
	var values []string
	for i, line := range strings.Split(head, "\r\n") {
		if i == 0 {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(asciiOnly(name), desktopidp.ProofHeader) {
			values = append(values, strings.TrimSpace(value))
		}
	}
	if len(values) != 1 {
		return false
	}
	v := values[0]
	if len(v) != 64 {
		return false
	}
	for i := 0; i < len(v); i++ {
		if !(v[i] >= '0' && v[i] <= '9' || v[i] >= 'a' && v[i] <= 'f') {
			return false
		}
	}
	got, err := hex.DecodeString(v)
	if err != nil {
		return false
	}
	want, err := hex.DecodeString(ExpectedProof(token, nonce))
	if err != nil || len(want) != 32 {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

// healthz is one GET /healthz with a fresh challenge, on the window's port or over the socket. The response head fits
// well inside the limit; the body is not read for anything.
func healthz(ep endpoint, token string) health {
	nonce, err := NewToken()
	if err != nil {
		return down
	}
	head, err := request(ep, "GET", "/healthz", desktopidp.ChallengeHeader+": "+nonce+"\r\n", 8192, true)
	if err != nil || !(strings.HasPrefix(head, "HTTP/1.1 200") || strings.HasPrefix(head, "HTTP/1.0 200")) {
		return down
	}
	if proofMatches(head, token, nonce) {
		return proven
	}
	return unproven
}

// ShellKey is the key the shell presents, in the X-Scriobh-Shell header, with a request of its own to the server
// (save now, before an update): the lower-case hex of HMAC-SHA-256 under the token's characters of the fixed message
// desktopidp.ShellKeyLabel (the server's desktopidp.Launch.ShellOK; the same test vector is held on both sides). A
// page never sees the token, so it cannot make it.
func ShellKey(token string) string {
	m := hmac.New(sha256.New, []byte(token))
	m.Write([]byte(desktopidp.ShellKeyLabel))
	return hex.EncodeToString(m.Sum(nil))
}

// RefusalText is the error question's kind and text for a server whose address was not given to the window. A
// server that had exited keeps its last lines and says so; one that could not prove itself is said to be that and
// nothing else; one that merely did not answer in time is not called another program (app.rs refusal_text).
func RefusalText(refused error, tail string) (kind, text string) {
	withTail := func(said string) string {
		if tail == "" {
			return said
		}
		return tail + "\n" + said
	}
	switch {
	case errors.Is(refused, ErrGone):
		return "start", withTail("The server stopped as it started.")
	case errors.Is(refused, ErrNoAnswer):
		return "start", withTail("The server did not answer in time. Choose Restart to try again.")
	}
	return "notserver", tail
}

// ExitedText is what the error question says of a server that exited: its last lines, then its status (app.rs, for
// a launch that exited and for the supervisor's server that stopped by itself).
func ExitedText(st ExitStatus, tail string) string {
	status := "The server was stopped by a signal."
	if st.HasCode {
		status = fmt.Sprintf("The server exited with status %d.", st.Code)
	}
	if tail == "" {
		return status
	}
	return tail + "\n" + status
}

// MaxTailBytes is the most of the server's last lines the error question shows.
const MaxTailBytes = 4000

// LastBytes is the end of text, at most max bytes, cut on a character boundary.
func LastBytes(text string, max int) string {
	if len(text) <= max {
		return text
	}
	start := len(text) - max
	for !filename.IsCharBoundary(text, start) {
		start++
	}
	return text[start:]
}
