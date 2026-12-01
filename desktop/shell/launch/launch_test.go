package launch

import (
	"bytes"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/crueber/scriobh/desktop/shell/filename"
)

func TestTheListenLineIsReadStrictly(t *testing.T) {
	for line, want := range map[string]int{
		"LISTEN http://127.0.0.1:54321": 54321,
		"LISTEN http://127.0.0.1:1\r":   1,
		"LISTEN http://127.0.0.1:65535": 65535,
	} {
		if got, ok := ParseListen(line); !ok || got != want {
			t.Errorf("%q gave %d, %v", line, got, ok)
		}
	}
	for _, bad := range []string{
		"",
		"LISTEN",
		"LISTEN ",
		"LISTEN http://127.0.0.1:",
		"LISTEN http://127.0.0.1:0",
		"LISTEN http://127.0.0.1:65536",
		"LISTEN http://127.0.0.1:080",
		"LISTEN http://127.0.0.1:123456",
		"LISTEN http://127.0.0.1:80/",
		"LISTEN http://127.0.0.1:80 ",
		"LISTEN http://127.0.0.1:80\n",
		"LISTEN http://127.0.0.1:+80",
		"LISTEN http://127.0.0.1:-1",
		"LISTEN http://127.0.0.1:8a",
		"LISTEN http://127.0.0.1:80@example.com",
		"LISTEN https://127.0.0.1:443",
		"LISTEN http://localhost:8080",
		"LISTEN http://0.0.0.0:8080",
		"LISTEN http://example.com:80",
		"LISTEN http://[::1]:8080",
		"LISTEN  http://127.0.0.1:80",
		" LISTEN http://127.0.0.1:80",
		"listen http://127.0.0.1:80",
		"time=… msg=\"LISTEN http://127.0.0.1:80\"",
		"LISTEN http://127.0.0.1:８０",
	} {
		if p, ok := ParseListen(bad); ok {
			t.Errorf("%q gave %d", bad, p)
		}
	}
}

func TestTokensAre64HexCharactersAndDiffer(t *testing.T) {
	a, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewToken()
	if len(a) != 64 || strings.Trim(a, "0123456789abcdef") != "" || a == b {
		t.Errorf("%q %q", a, b)
	}
	if h := hex.EncodeToString([]byte{0x00, 0x0f, 0xa5, 0xff}); h != "000fa5ff" {
		t.Error(h)
	}
}

// The same token, nonce and answer as TestTheHealthzProofMatchesTheShellsVector in internal/desktopidp.
const (
	token = "5ca1ab1e5ca1ab1e5ca1ab1e5ca1ab1e5ca1ab1e5ca1ab1e5ca1ab1e5ca1ab1e"
	nonce = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	proof = "68976f01ca10fc56efcfd44364fc8a604e14f46723d71f4d717517802c04c899"
)

func head(lines ...string) string {
	return "HTTP/1.1 200 OK\r\n" + strings.Join(lines, "\r\n") + "\r\n\r\nok\n"
}

func TestTheProofIsTheOneTheServerMakes(t *testing.T) {
	if p := ExpectedProof(token, nonce); p != proof {
		t.Fatal(p)
	}
	if ExpectedProof(strings.ReplaceAll(token, "5", "6"), nonce) == proof {
		t.Error("another token, another answer")
	}
	if ExpectedProof(token, strings.ReplaceAll(nonce, "0", "1")) == proof {
		t.Error("another challenge, another answer")
	}
}

func TestOnlyExactlyOneRightProofIsAccepted(t *testing.T) {
	right := "X-Scriobh-Proof: " + proof
	ok := func(lines ...string) bool { return proofMatches(head(lines...), token, nonce) }
	if !ok("Content-Type: text/plain", right) {
		t.Error("the right proof")
	}
	if !ok("X-SCRIOBH-PROOF: " + proof) {
		t.Error("header names are not case sensitive")
	}
	if !ok("x-scriobh-proof:   " + proof + "  ") {
		t.Error("spaces around the value are not part of it")
	}
	for why, lines := range map[string][]string{
		"no proof":                  {"Content-Type: text/plain"},
		"a proof without the token": {"X-Scriobh-Proof: " + ExpectedProof("another token", nonce)},
		"two proof headers":         {right, right},
		"one right and one wrong":   {right, "X-Scriobh-Proof: " + strings.Repeat("0", 64)},
		"the answer is lower case":  {"X-Scriobh-Proof: " + strings.ToUpper(proof)},
		"too short":                 {"X-Scriobh-Proof: " + proof[:62]},
		"too long":                  {"X-Scriobh-Proof: " + proof + "00"},
		"not hex":                   {"X-Scriobh-Proof: " + proof[:63] + "g"},
		"another header":            {"X-Scriobh-Proof-Extra: " + proof},
	} {
		if ok(lines...) {
			t.Errorf("accepted: %s", why)
		}
	}
	if proofMatches("HTTP/1.1 200 OK\r\n\r\nX-Scriobh-Proof: "+proof+"\r\n", token, nonce) {
		t.Error("in the body")
	}
	if proofMatches(head(right), token, strings.ReplaceAll(nonce, "0", "1")) {
		t.Error("a proof for another challenge")
	}
}

func TestTheShellKeyIsTheOneTheServerDerives(t *testing.T) {
	key := ShellKey(token)
	if key != "df273ae541b1d2b556b04201920d974ac90f102420e414904784074538a002c7" {
		t.Fatal(key)
	}
	if key == proof {
		t.Error("the key and the healthz proof are not interchangeable")
	}
	if key == ShellKey(strings.ReplaceAll(token, "5", "6")) {
		t.Error("another token, another key")
	}
}

// canned is a server on a socket that answers each request with the next canned reply and keeps what it was sent. The
// shell's own requests (save now) go to the server's socket.
func canned(t *testing.T, replies ...string) (string, chan string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "cn") // t.TempDir() can be too long a path for a socket
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	l, err := net.Listen("unix", filepath.Join(dir, "s.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	seen := make(chan string, len(replies))
	go func() {
		for _, reply := range replies {
			c, err := l.Accept()
			if err != nil {
				return
			}
			var got []byte
			chunk := make([]byte, 512)
			for !bytes.Contains(got, []byte("\r\n\r\n")) {
				n, err := c.Read(chunk)
				got = append(got, chunk[:n]...)
				if err != nil || n == 0 {
					break
				}
			}
			seen <- string(got)
			c.Write([]byte(reply))
			c.Close()
		}
	}()
	return l.Addr().String(), seen
}

func TestSaveNowAndItsStatusAreAskedWithTheKeyAndReadStrictly(t *testing.T) {
	key := ShellKey(token)
	ok := func(body string) string {
		return "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n" + body
	}
	port, seen := canned(t,
		ok("{\"n\":3,\"pages\":2}\n"),
		ok("{\"n\":3,\"pending\":1,\"unsaved\":0,\"gone\":2}\n"),
		"HTTP/1.1 404 Not Found\r\n\r\nnot found",
		"HTTP/1.1 200 OK\r\n\r\n<html>a page</html>",
		"HTTP/1.1 409 Conflict\r\n\r\n{\"error\":\"that round is over\"}",
	)
	round, err := SaveNow(port, key)
	if err != nil || round != (SaveRound{N: 3, Pages: 2}) {
		t.Fatalf("%+v %v", round, err)
	}
	req := <-seen
	if !strings.HasPrefix(req, "POST /desktop/save-now HTTP/1.1\r\n") || !strings.Contains(req, "X-Scriobh-Shell: "+key+"\r\n") {
		t.Error(req)
	}
	if !strings.Contains(req, "Content-Length: 0\r\n") || !strings.Contains(req, "Host: localhost\r\n") {
		t.Error(req)
	}
	st, err := SaveStatusOf(port, key, 3)
	if err != nil || st != (SaveStatus{Pending: 1, Unsaved: 0, Gone: 2}) {
		t.Fatalf("%+v %v", st, err)
	}
	if req := <-seen; !strings.HasPrefix(req, "GET /desktop/save-status?n=3 HTTP/1.1\r\n") {
		t.Error(req)
	}
	// A server that does not know the request (404), one that answers with something else, and a round that is over.
	if _, err := SaveNow(port, key); err == nil {
		t.Error("404")
	}
	if _, err := SaveNow(port, key); err == nil {
		t.Error("a page")
	}
	if _, err := SaveStatusOf(port, key, 3); err == nil {
		t.Error("409")
	}
}

// The strict reading of the two answers, case by case (the Rust test reaches these through serde_json's as_i64 and
// as_u64; here they are asked directly).
func TestSaveAnswersAreIntegersOfTheRightSize(t *testing.T) {
	for body, good := range map[string]bool{
		`{"n":3,"pages":2}`:          true,
		`{"n":-1,"pages":0}`:         true,
		`{"n":3}`:                    false,
		`{"pages":2}`:                false,
		`{"n":3.0,"pages":2}`:        false,
		`{"n":"3","pages":2}`:        false,
		`{"n":3,"pages":-1}`:         false,
		`{"n":3,"pages":4294967296}`: false,
		`[1,2]`:                      false,
		`null`:                       false,
	} {
		port, _ := canned(t, "HTTP/1.1 200 OK\r\n\r\n"+body)
		if _, err := SaveNow(port, "k"); (err == nil) != good {
			t.Errorf("%s: %v", body, err)
		}
	}
	for body, good := range map[string]bool{
		`{"pending":0,"unsaved":0}`:             true,
		`{"pending":0,"unsaved":0,"gone":null}`: true,
		`{"pending":0,"unsaved":0,"gone":1}`:    true,
		`{"pending":0,"unsaved":0,"gone":"1"}`:  false,
		`{"pending":0}`:                         false,
		`{"unsaved":0,"gone":0}`:                false,
	} {
		port, _ := canned(t, "HTTP/1.1 200 OK\r\n\r\n"+body)
		if _, err := SaveStatusOf(port, "k", 1); (err == nil) != good {
			t.Errorf("%s: %v", body, err)
		}
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestALookAtTheHeadStopsAtTheEndOfTheHead(t *testing.T) {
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
			go func() {
				defer c.Close()
				c.Write([]byte("HTTP/1.1 200 OK\r\nX-A: b\r\n\r\nbody"))
				// The connection stays open and the body never ends.
				for {
					time.Sleep(500 * time.Millisecond)
					if _, err := c.Write([]byte("x")); err != nil {
						return
					}
				}
			}()
		}
	}()
	port := l.Addr().(*net.TCPAddr).Port
	began := time.Now()
	h, err := request(endpoint{port: port}, "GET", "/", "", 8192, true)
	if err != nil || !strings.HasPrefix(h, "HTTP/1.1 200 OK\r\nX-A: b\r\n\r\n") {
		t.Fatalf("%q %v", h, err)
	}
	// timing: not a budget: the other answer is reading on to the 4 s deadline; this tells stopping at the head from that.
	if time.Since(began) >= 2*time.Second {
		t.Error("it waited for a body it does not need")
	}
	// A body-reading call keeps reading until the deadline.
	if _, err := request(endpoint{port: port}, "GET", "/", "", 8192, false); err == nil {
		t.Error("a body that never ends was taken for an answer")
	}
}

func get(env []string, k string) []string {
	var out []string
	for _, kv := range env {
		if envName(kv) == k {
			out = append(out, kv[len(k)+1:])
		}
	}
	return out
}

func TestTheChildEnvironmentIsTheContractsAndDropsInheritedSettings(t *testing.T) {
	cfg := NewConfig("x", strings.Repeat("t", 64))
	cfg.BaseEnv = []string{
		"PATH=/usr/bin",
		"HOME=/home/a",
		"SCRIOBH_BASE_URL=https://evil.example",
		"SCRIOBH_DATA_DIR=/elsewhere",
		"SCRIOBH_LISTEN=0.0.0.0:80",
		"SCRIOBH_DESKTOP=0",
		"SCRIOBH_OIDC_STUB=1",
		"SCRIOBH_SECRET_KEY=from-a-profile-0123456789abcdef0123",
		"SCRIOBH_LAUNCH_TOKEN=stale",
		"scriobh_trust_proxy=true",
	}
	cfg.ExtraEnv = []string{"STANDIN_MODE=x", "SCRIOBH_OIDC_ISSUER=https://idp.example"}
	env := ChildEnv(cfg)
	for k, want := range map[string]string{
		"PATH":                 "/usr/bin",
		"HOME":                 "/home/a",
		"STANDIN_MODE":         "x",
		"SCRIOBH_DESKTOP":      "1",
		"SCRIOBH_LISTEN":       "127.0.0.1:0",
		"SCRIOBH_LAUNCH_TOKEN": strings.Repeat("t", 64),
	} {
		if got := get(env, k); !slices.Equal(got, []string{want}) {
			t.Errorf("%s: %q", k, got)
		}
	}
	for _, gone := range []string{"SCRIOBH_BASE_URL", "SCRIOBH_DATA_DIR", "SCRIOBH_OIDC_STUB", "SCRIOBH_SECRET_KEY", "SCRIOBH_OIDC_ISSUER", "scriobh_trust_proxy"} {
		if len(get(env, gone)) != 0 {
			t.Errorf("%s must not reach the server", gone)
		}
	}
	var names []string
	for _, kv := range env {
		if n := envName(kv); strings.HasPrefix(n, "SCRIOBH_") {
			names = append(names, n)
		}
	}
	if !slices.Equal(names, []string{"SCRIOBH_DESKTOP", "SCRIOBH_LISTEN", "SCRIOBH_LAUNCH_TOKEN"}) {
		t.Error(names)
	}

	cfg.SecretKey = strings.Repeat("k", 64)
	cfg.DataDir = "/tmp/dev"
	env = ChildEnv(cfg)
	if got := get(env, "SCRIOBH_SECRET_KEY"); !slices.Equal(got, []string{strings.Repeat("k", 64)}) {
		t.Error(got)
	}
	if got := get(env, "SCRIOBH_DATA_DIR"); !slices.Equal(got, []string{"/tmp/dev"}) {
		t.Error(got)
	}
}

func TestTheTailKeepsTheLastLinesAndCutsLongOnes(t *testing.T) {
	var tl tail
	for i := range tailLines + 25 {
		tl.push("line " + itoa(i))
	}
	if len(tl.lines) != tailLines || tl.lines[0] != "line 25" {
		t.Fatalf("%d lines, first %q", len(tl.lines), tl.lines[0])
	}
	tl.push(strings.Repeat("é", tailLineSize))
	if last := tl.lines[len(tl.lines)-1]; len(last) > tailLineSize || !strings.HasPrefix(last, "é") {
		t.Errorf("%d bytes", len(last))
	}
}

func TestSecretsAndControlCharactersAreRemovedFromWhatIsShown(t *testing.T) {
	tok := strings.Repeat("a1", 32)
	key := strings.Repeat("b2", 32)
	text := "start t=" + tok + "\nkey " + key + " again " + tok + "\n\x1b[31mred\x1b[0m\x07\r"
	got := scrub(text, []string{tok, key, ""})
	if strings.Contains(got, tok) || strings.Contains(got, key) {
		t.Error(got)
	}
	if n := strings.Count(got, redacted); n != 3 {
		t.Errorf("%d", n)
	}
	for _, c := range got {
		if c != '\n' && filename.IsControl(c) {
			t.Errorf("%q", got)
		}
	}
	if !strings.Contains(got, "red") {
		t.Error(got)
	}
}

type pair struct {
	line      string
	truncated bool
}

func linesOf(b []byte) []pair {
	var out []pair
	readLines(bytes.NewReader(b), func(l string, tr bool) { out = append(out, pair{l, tr}) })
	return out
}

func TestALineIsHandedOverWholeAndALongOneIsCutOnceAndMarked(t *testing.T) {
	got := linesOf([]byte("one\r\ntwo\n\nlast without a break"))
	want := []pair{{"one", false}, {"two", false}, {"", false}, {"last without a break", false}}
	if !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
	long := bytes.Repeat([]byte("x"), maxLineBytes*3+5)
	long = append(long, '\n')
	long = append(long, "after\n"...)
	got = linesOf(long)
	if len(got) != 2 {
		t.Fatalf("one logical line, not one per piece: %d", len(got))
	}
	if len(got[0].line) != maxLineBytes || !got[0].truncated {
		t.Errorf("%d %v", len(got[0].line), got[0].truncated)
	}
	if got[1] != (pair{"after", false}) {
		t.Errorf("%+v", got[1])
	}
}

func TestTheStartOfASecretLeftAtACutIsRemoved(t *testing.T) {
	tok := strings.Repeat("ab12cd34", 8)
	key := strings.Repeat("ef56", 16)
	secrets := []string{tok, key}
	if got := withoutPartialSecret("some text "+tok[:40], secrets); got != "some text " {
		t.Error(got)
	}
	if got := withoutPartialSecret(strings.Repeat("x", 10)+key[:1], secrets); got != "xxxxxxxxxx" {
		t.Error(got)
	}
	// Nothing to remove, and a whole secret is the scrubber's job, not this one's.
	if got := withoutPartialSecret("plain", secrets); got != "plain" {
		t.Error(got)
	}
	// Scrubbed first, as the reader does, a whole secret at the end of a cut line is not left half there.
	if got := withoutPartialSecret(scrub("t="+tok, secrets), secrets); got != "t="+redacted {
		t.Error(got)
	}
}

// app.rs a_refused_address_is_explained_by_what_happened.
func TestARefusedAddressIsExplainedByWhatHappened(t *testing.T) {
	if k, txt := RefusalText(ErrNotTheServer, "last words"); k != "notserver" || txt != "last words" {
		t.Error(k, txt)
	}
	if k, txt := RefusalText(ErrGone, ""); k != "start" || txt != "The server stopped as it started." {
		t.Error(k, txt)
	}
	if k, txt := RefusalText(ErrGone, "migration failed"); k != "start" || !strings.HasPrefix(txt, "migration failed\n") {
		t.Error(k, txt)
	}
	// A server that was slow is not called another program, and is not shown as the "notserver" window.
	if k, txt := RefusalText(ErrNoAnswer, ""); k != "start" || !strings.Contains(txt, "did not answer") {
		t.Error(k, txt)
	}
	// Every kind the shell can ask for has its words in the error page. The Wails shell puts them in a native
	// question (W2); until then the page's words are the ones to keep.
	page := readFile(t, "../../ui/error.js")
	for _, refused := range []error{ErrGone, ErrNoAnswer, ErrNotTheServer} {
		k, _ := RefusalText(refused, "")
		if !strings.Contains(page, "    "+k+": [") {
			t.Errorf("error.js has no text for %s", k)
		}
	}
}

// app.rs the_tail_is_cut_from_the_front_on_a_character_boundary.
func TestTheTailIsCutFromTheFrontOnACharacterBoundary(t *testing.T) {
	text := strings.Repeat("é", 3000) + "the end"
	cut := LastBytes(text, MaxTailBytes)
	if len(cut) > MaxTailBytes || !strings.HasSuffix(cut, "the end") || !strings.HasPrefix(cut, "é") {
		t.Errorf("%d bytes", len(cut))
	}
	if LastBytes("short", 100) != "short" {
		t.Error("short")
	}
	if got := ExitedText(ExitStatus{Code: 3, HasCode: true}, "tail"); got != "tail\nThe server exited with status 3." {
		t.Error(got)
	}
	if got := ExitedText(ExitStatus{}, ""); got != "The server was stopped by a signal." {
		t.Error(got)
	}
}

// The browser sign-in's port is asked over the socket with the key, and read strictly: one integer that fits a port.
func TestTheSignInPortIsAskedWithTheKeyAndReadStrictly(t *testing.T) {
	key := ShellKey(token)
	sock, seen := canned(t, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"port\":50123}")
	n, err := SignInPort(sock, key)
	if err != nil || n != 50123 {
		t.Fatalf("%d %v", n, err)
	}
	if req := <-seen; !strings.HasPrefix(req, "GET /desktop/signin-port HTTP/1.1\r\n") || !strings.Contains(req, "X-Scriobh-Shell: "+key+"\r\n") || !strings.Contains(req, "Host: localhost\r\n") {
		t.Error(req)
	}
	for body, good := range map[string]bool{
		`{"port":0}`:           true,
		`{"port":65535}`:       true,
		`{"port":65536}`:       false,
		`{"port":-1}`:          false,
		`{"port":"50123"}`:     false,
		`{"port":5.0}`:         false,
		`{"port":1,"other":2}`: false,
		`{}`:                   false,
		`<html>a page</html>`:  false,
	} {
		sock, _ := canned(t, "HTTP/1.1 200 OK\r\n\r\n"+body)
		if _, err := SignInPort(sock, key); (err == nil) != good {
			t.Errorf("%s: %v", body, err)
		}
	}
	sock, _ = canned(t, "HTTP/1.1 404 Not Found\r\n\r\nNot found.\n")
	if _, err := SignInPort(sock, key); err == nil {
		t.Error("404")
	}
	if _, err := SignInPort("", key); err == nil {
		t.Error("no socket")
	}
}
