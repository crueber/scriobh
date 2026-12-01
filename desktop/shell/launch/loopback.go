package launch

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// ErrTimedOut is an answer that was still arriving when the look's deadline passed.
var ErrTimedOut = errors.New("launch: the answer took too long")

// endpoint is where a request of the shell goes: the window's port on 127.0.0.1, or the server's socket. The window's
// port answers the shell only /healthz with the challenge (the proof of which program holds the port); everything
// else the shell asks of its server goes over the socket (docs/plans/DESKTOP-IPC.md).
type endpoint struct {
	port   int
	socket string
}

func (e endpoint) dial() (net.Conn, error) {
	if e.socket != "" {
		return net.DialTimeout("unix", e.socket, time.Second)
	}
	return net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(e.port)), time.Second)
}

// host is the Host header: the bound address on the port, and exactly "localhost" on the socket, the one the server
// takes there.
func (e endpoint) host() string {
	if e.socket != "" {
		return "localhost"
	}
	return "127.0.0.1:" + strconv.Itoa(e.port)
}

// LoopbackGet is one plain HTTP/1.1 request to the server's port on loopback, with short timeouts. No proxy setting
// applies: this is a socket to 127.0.0.1 and nothing else. It returns the head and body as read, at most limit
// bytes. The whole exchange is over within four seconds: an answer still arriving then is ErrTimedOut.
func LoopbackGet(port int, path, extraHeaders string, limit int) (string, error) {
	return request(endpoint{port: port}, "GET", path, extraHeaders, limit, false)
}

// SocketGet is LoopbackGet over the server's socket.
func SocketGet(socket, path, extraHeaders string, limit int) (string, error) {
	return request(endpoint{socket: socket}, "GET", path, extraHeaders, limit, false)
}

// request is LoopbackGet for any method and either endpoint; with headOnly, reading stops at the end of the response
// head (the blank line), which is all a check of headers needs, and limit bounds the head.
func request(ep endpoint, method, path, extraHeaders string, limit int, headOnly bool) (string, error) {
	began := time.Now()
	conn, err := ep.dial()
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if err := conn.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil {
		return "", err
	}
	// A POST here carries no body: the shell's requests of the server say everything in their address and one header.
	bodyLength := ""
	if method == "POST" {
		bodyLength = "Content-Length: 0\r\n"
	}
	if _, err := fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n%s%s\r\n",
		method, path, ep.host(), bodyLength, extraHeaders); err != nil {
		return "", err
	}
	var out []byte
	chunk := make([]byte, 1024)
	for len(out) < limit {
		left := lookDeadline - time.Since(began)
		if left <= 0 {
			return "", ErrTimedOut
		}
		if err := conn.SetReadDeadline(time.Now().Add(min(left, 2*time.Second))); err != nil {
			return "", err
		}
		n, err := conn.Read(chunk[:min(len(chunk), limit-len(out))])
		if n > 0 {
			// Only the part that can complete the blank line needs looking at.
			from := max(len(out)-3, 0)
			out = append(out, chunk[:n]...)
			if headOnly && bytes.Contains(out[from:], []byte("\r\n\r\n")) {
				break
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			if errors.Is(err, os.ErrDeadlineExceeded) {
				return "", ErrTimedOut
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return "", ErrTimedOut
			}
			return "", err
		}
	}
	return strings.ToValidUTF8(string(out), "�"), nil
}

// shellCall is a request the shell makes of its own server with its key, over the server's socket (the key never goes
// to the window's port): the status and the body (at most 4 KiB).
func shellCall(socket, method, path, key string) (int, string, error) {
	if socket == "" {
		return 0, "", errNoSocket
	}
	raw, err := request(endpoint{socket: socket}, method, path, "X-Scriobh-Shell: "+key+"\r\n", 4096, false)
	if err != nil {
		return 0, "", err
	}
	head, body, _ := strings.Cut(raw, "\r\n\r\n")
	first, _, _ := strings.Cut(head, "\n")
	fields := strings.Fields(first)
	if len(fields) < 2 {
		return 0, "", errNoStatus
	}
	status, err := strconv.ParseUint(fields[1], 10, 16)
	if err != nil {
		return 0, "", errNoStatus
	}
	return int(status), body, nil
}

var (
	errNoStatus = errors.New("launch: no status line")
	errNoSocket = errors.New("launch: the server named no socket")
)

// SaveRound is a round of "save now", as the server counts it.
type SaveRound struct {
	N int64
	// Pages is the writing pages that were asked. Zero means nobody was asked (no writing page has a live stream),
	// which is not the same as everything being saved.
	Pages uint32
}

// SaveStatus is how a round stands: pages that have not answered, pages that answered that they still hold unsaved
// text, and pages whose connection closed before they answered (nobody confirmed that their text was saved).
type SaveStatus struct {
	Pending uint32
	Unsaved uint32
	Gone    uint32
}

var (
	errNotSaveNow    = errors.New("launch: not a save-now answer")
	errNotSaveStatus = errors.New("launch: not a save-status answer")
)

func decodeObject(body string) (map[string]json.RawMessage, bool) {
	var m map[string]json.RawMessage
	if json.Unmarshal([]byte(body), &m) != nil || m == nil {
		return nil, false
	}
	return m, true
}

// jsonInt reads a JSON integer (not 3.0, not a string) that fits bits bits, signed or not.
func jsonInt(raw json.RawMessage, signed bool, bits int) (uint64, int64, bool) {
	s := strings.TrimSpace(string(raw))
	if signed {
		v, err := strconv.ParseInt(s, 10, bits)
		return 0, v, err == nil
	}
	v, err := strconv.ParseUint(s, 10, bits)
	return v, 0, err == nil
}

func u32Field(m map[string]json.RawMessage, name string) (uint32, bool) {
	raw, ok := m[name]
	if !ok {
		return 0, false
	}
	v, _, ok := jsonInt(raw, false, 32)
	return uint32(v), ok
}

// SaveNow asks the server to have its open writing pages save now. An error is "could not be asked" (the server is
// not there, or is a server that does not know this request): the caller treats that as nobody having been asked.
func SaveNow(socket, key string) (SaveRound, error) {
	status, body, err := shellCall(socket, "POST", "/desktop/save-now", key)
	if err != nil {
		return SaveRound{}, err
	}
	m, ok := decodeObject(body)
	if status != 200 || !ok {
		return SaveRound{}, errNotSaveNow
	}
	rawN, ok := m["n"]
	if !ok {
		return SaveRound{}, errNotSaveNow
	}
	_, n, ok := jsonInt(rawN, true, 64)
	if !ok {
		return SaveRound{}, errNotSaveNow
	}
	pages, ok := u32Field(m, "pages")
	if !ok {
		return SaveRound{}, errNotSaveNow
	}
	return SaveRound{N: n, Pages: pages}, nil
}

// SaveStatusOf is how round n stands.
func SaveStatusOf(socket, key string, n int64) (SaveStatus, error) {
	status, body, err := shellCall(socket, "GET", fmt.Sprintf("/desktop/save-status?n=%d", n), key)
	if err != nil {
		return SaveStatus{}, err
	}
	m, ok := decodeObject(body)
	if status != 200 || !ok {
		return SaveStatus{}, errNotSaveStatus
	}
	pending, ok1 := u32Field(m, "pending")
	unsaved, ok2 := u32Field(m, "unsaved")
	if !ok1 || !ok2 {
		return SaveStatus{}, errNotSaveStatus
	}
	// A server that does not say "gone" (an older one) has none; a present but non-u32 "gone" is invalid.
	var gone uint32
	if raw, ok := m["gone"]; ok && strings.TrimSpace(string(raw)) != "null" {
		g, ok := u32Field(m, "gone")
		if !ok {
			return SaveStatus{}, errNotSaveStatus
		}
		gone = g
	}
	return SaveStatus{Pending: pending, Unsaved: unsaved, Gone: gone}, nil
}

var errNotSignInPort = errors.New("launch: not a sign-in port answer")

// SignInPort asks the server which port its browser sign-in listener has now (0 when none is open): the one port on
// this computer, apart from the window's, whose start address the shell offers the system browser
// (docs/plans/DESKTOP-IPC.md, stage 2). It is asked over the socket with the shell's key, so a page cannot answer it.
func SignInPort(socket, key string) (int, error) {
	status, body, err := shellCall(socket, "GET", "/desktop/signin-port", key)
	if err != nil {
		return 0, err
	}
	m, ok := decodeObject(body)
	if status != 200 || !ok || len(m) != 1 {
		return 0, errNotSignInPort
	}
	raw, ok := m["port"]
	if !ok {
		return 0, errNotSignInPort
	}
	v, _, ok := jsonInt(raw, false, 16)
	if !ok {
		return 0, errNotSignInPort
	}
	return int(v), nil
}
