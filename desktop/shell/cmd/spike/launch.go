package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/crueber/scriobh/internal/desktopidp"
)

// The launch protocol, reduced to what the spike needs to get the stand-in up the way the Tauri shell does
// (launch.rs): a fresh token, the child's environment without any SCRIOBH_ name but the contract's four, standard
// input a pipe (the server stops when it closes), LISTEN read strictly, and /healthz asked with a fresh challenge whose
// answer must be the HMAC proof of internal/desktopidp before the window is sent the token.

var listenLine = regexp.MustCompile(`^LISTEN http://127\.0\.0\.1:([0-9]{1,5})$`)

type server struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	port  int
	token string
	done  chan struct{}
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func startServer(path, dataDir string) (*server, error) {
	token := randomHex(32)
	cmd := exec.Command(path)
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SCRIOBH_") {
			env = append(env, kv)
		}
	}
	cmd.Env = append(env, "SCRIOBH_DESKTOP=1", "SCRIOBH_LISTEN=127.0.0.1:0", "SCRIOBH_LAUNCH_TOKEN="+token, "SCRIOBH_DATA_DIR="+dataDir)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s := &server{cmd: cmd, stdin: stdin, token: token, done: make(chan struct{})}
	go func() { cmd.Wait(); close(s.done) }()
	lines := make(chan string, 1)
	go func() {
		r := bufio.NewReader(stdout)
		line, _ := r.ReadString('\n')
		lines <- strings.TrimRight(line, "\r\n")
		io.Copy(io.Discard, r)
	}()
	select {
	case line := <-lines:
		m := listenLine.FindStringSubmatch(line)
		if m == nil {
			s.stop()
			return nil, fmt.Errorf("the server's first line was not LISTEN: %q", clip(printable(line), 80))
		}
		s.port, _ = strconv.Atoi(m[1])
	case <-time.After(10 * time.Second):
		s.stop()
		return nil, errors.New("the server did not say where it listens")
	}
	if err := s.checkProof(); err != nil {
		s.stop()
		return nil, err
	}
	return s, nil
}

// checkProof asks /healthz with a fresh challenge and checks the answer is the proof only the server holding the
// token can give.
func (s *server) checkProof() error {
	nonce := randomHex(32)
	want, ok := desktopidp.NewLaunch(s.token).Proof(nonce)
	if !ok {
		return errors.New("bad nonce")
	}
	client := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for range 40 {
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/healthz", s.port), nil)
		req.Header.Set(desktopidp.ChallengeHeader, nonce)
		resp, err := client.Do(req)
		if err == nil {
			got := resp.Header.Get(desktopidp.ProofHeader)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				if got != want {
					return errors.New("the program on the port did not prove it is the server")
				}
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("the server never answered /healthz")
}

func (s *server) startURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/desktop/start?t=%s", s.port, s.token)
}

// stop closes the server's standard input, then asks it to stop, then kills it.
func (s *server) stop() {
	s.stdin.Close()
	select {
	case <-s.done:
		return
	case <-time.After(2 * time.Second):
	}
	s.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
		s.cmd.Process.Kill()
	}
}
