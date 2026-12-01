package auth

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// InProcessClient is the client a desktop instance uses to reach its own embedded issuer: discovery, the key set and
// the token exchange. It opens no connection at all. Each request is handed to h, the issuer's handler in this
// process, and its answer is read from memory. The issuer's URL (and so the `iss` it signs) stays the window's
// origin, base(); a request for any other host or scheme, or for a path outside the issuer's mount, is refused
// before h sees it, and a redirect is never followed.
//
// In desktop mode the window's port answers only the launch cookie's holder, and these requests carry none: going
// through the network they would be refused like any stranger's, so they do not go through the network.
func InProcessClient(base func() string, mount string, h http.Handler) *http.Client {
	return &http.Client{
		Timeout:       10 * time.Second,
		Transport:     inProcess{base: base, mount: mount, h: h},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// errNotTheIssuer is a request InProcessClient will not hand to the issuer.
var errNotTheIssuer = errors.New("auth: the desktop issuer's client asks only this instance's own issuer")

// inProcessMaxResponse bounds what one answer of the issuer may hold in memory.
const inProcessMaxResponse = 1 << 20

type inProcess struct {
	base  func() string
	mount string
	h     http.Handler
}

func (t inProcess) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	scheme, host, ok := strings.Cut(t.base(), "://")
	if !ok || req.URL == nil || req.URL.Scheme != scheme || req.URL.Host != host || req.URL.User != nil ||
		(req.URL.Path != t.mount && !strings.HasPrefix(req.URL.Path, t.mount+"/")) {
		return nil, errNotTheIssuer
	}
	in := req.Clone(req.Context())
	in.Host = host
	in.RequestURI = req.URL.RequestURI()
	in.RemoteAddr = "local"
	in.URL.Scheme, in.URL.Host = "", ""
	if req.Body != nil {
		// The issuer reads at most 16 KiB of a token request; a little more is read here so that its own limit decides.
		b, err := io.ReadAll(io.LimitReader(req.Body, 64<<10))
		if err != nil {
			return nil, err
		}
		in.Body = io.NopCloser(bytes.NewReader(b))
		in.ContentLength = int64(len(b))
	}
	rec := &memResponse{h: http.Header{}, status: http.StatusOK}
	t.h.ServeHTTP(rec, in)
	if rec.overflow {
		return nil, errors.New("auth: the desktop issuer's answer was too large")
	}
	return &http.Response{
		Status: http.StatusText(rec.status), StatusCode: rec.status, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: rec.h, Body: io.NopCloser(bytes.NewReader(rec.buf.Bytes())), ContentLength: int64(rec.buf.Len()), Request: req,
	}, nil
}

// memResponse is an http.ResponseWriter that keeps the answer in memory, up to inProcessMaxResponse.
type memResponse struct {
	h        http.Header
	status   int
	wrote    bool
	buf      bytes.Buffer
	overflow bool
}

func (m *memResponse) Header() http.Header { return m.h }

func (m *memResponse) WriteHeader(code int) {
	if !m.wrote {
		m.status, m.wrote = code, true
	}
}

func (m *memResponse) Write(b []byte) (int, error) {
	m.WriteHeader(http.StatusOK)
	if m.buf.Len()+len(b) > inProcessMaxResponse {
		m.overflow = true
		return 0, errors.New("auth: answer too large")
	}
	return m.buf.Write(b)
}
