// Package net is the network side of an update, in one place that can be audited: what the update client may do, and
// for how long. It is a port of desktop/src-tauri/src/update_net.rs.
//
// Every request has a deadline (the check, the connection, a stalled read, and the whole download), a redirect is
// followed only to another https address (no hop through plain http) and at most five times, and a download is
// abandoned when it is too big, when it takes too long, or when the person turns the switch off while it runs. None of
// this chooses WHERE the app looks: the address and the key are the build's values and nothing else. No other file in
// desktop/shell/update makes an HTTP client, sets a deadline or a redirect policy (a test in package update holds that).
package net

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	stdnet "net"
	"net/http"
	"sync/atomic"
	"time"
)

const (
	// MaxPackage is the largest package the app will take: the biggest one now (the AppImage) is about 100 MB.
	MaxPackage = 300 * 1024 * 1024
	// MaxManifest is the largest latest.json the app will read (the real one is under 2 KB). The Rust shell had no
	// limit of its own here beyond the check's deadline; this one is added.
	MaxManifest = 1024 * 1024
	// CheckTimeout bounds the check, which is one small file.
	CheckTimeout = 30 * time.Second
	// ConnectTimeout bounds making a connection (and its TLS handshake).
	ConnectTimeout = 15 * time.Second
	// IdleTimeout: no byte for this long ends a transfer.
	IdleTimeout = 60 * time.Second
	// DownloadTimeout bounds the whole download, from the request to the last byte.
	DownloadTimeout = 20 * time.Minute
	// WatchEvery is how often a download looks whether the person has turned the switch off.
	WatchEvery = 500 * time.Millisecond
	// MaxRedirects: a redirect is followed while fewer than this many have been; at most five are followed, the sixth
	// is refused.
	MaxRedirects = 5
)

// Limits are the numbers above, in one value so that a test can shorten them. Production uses DefaultLimits.
type Limits struct {
	MaxPackage, MaxManifest                    int64
	Check, Connect, Idle, Download, WatchEvery time.Duration
	MaxRedirects                               int
}

// DefaultLimits are the constants.
func DefaultLimits() Limits {
	return Limits{
		MaxPackage: MaxPackage, MaxManifest: MaxManifest,
		Check: CheckTimeout, Connect: ConnectTimeout, Idle: IdleTimeout, Download: DownloadTimeout, WatchEvery: WatchEvery,
		MaxRedirects: MaxRedirects,
	}
}

// Options make a Client. The update code passes the zero value: the default limits, the system's roots, real
// connections. Tests give a dialer that sends every connection to a local server, the roots that trust its
// certificate, and shorter limits.
type Options struct {
	// Limits, if zero, are DefaultLimits.
	Limits Limits
	// DialContext, if set, makes every connection (a test's local server). No proxy is used then.
	DialContext func(ctx context.Context, network, addr string) (stdnet.Conn, error)
	// RootCAs, if set, are the only roots trusted (a test's own certificate).
	RootCAs *x509.CertPool
}

var (
	// ErrTooBig: the package is larger than the limit.
	ErrTooBig = errors.New("the package is larger than the limit")
	// ErrCancelled: the person turned the switch off while it ran.
	ErrCancelled = errors.New("the download was abandoned: automatic checking was turned off")
	// ErrFailed: anything else (the network, a status, a deadline, a refused redirect).
	ErrFailed = errors.New("the download failed")

	errIdle = errors.New("no byte arrived within the idle limit")
)

// RedirectDecision is whether to follow a redirect to an address with this scheme, after this many earlier hops.
func RedirectDecision(previousHops int, scheme string) error {
	return redirectDecision(previousHops, scheme, MaxRedirects)
}

func redirectDecision(previousHops int, scheme string, max int) error {
	if previousHops >= max {
		return errors.New("too many redirects")
	}
	if scheme != "https" {
		return errors.New("a redirect to an address that is not https")
	}
	return nil
}

// Client is the update client with its deadlines and its redirect policy.
type Client struct {
	l  Limits
	hc *http.Client
}

// New makes the update client.
func New(o Options) *Client {
	l := o.Limits
	if l == (Limits{}) {
		l = DefaultLimits()
	}
	dialer := &stdnet.Dialer{Timeout: l.Connect, KeepAlive: 30 * time.Second}
	t := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   l.Connect,
		ResponseHeaderTimeout: l.Idle,
		ExpectContinueTimeout: time.Second,
		MaxIdleConns:          4,
		IdleConnTimeout:       90 * time.Second,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2:     true,
	}
	if o.DialContext != nil {
		t.Proxy = nil
		t.DialContext = func(ctx context.Context, network, addr string) (stdnet.Conn, error) {
			ctx, cancel := context.WithTimeout(ctx, l.Connect)
			defer cancel()
			return o.DialContext(ctx, network, addr)
		}
	}
	if o.RootCAs != nil {
		t.TLSClientConfig.RootCAs = o.RootCAs
	}
	return &Client{
		l: l,
		hc: &http.Client{
			Transport: t,
			// Redirects are followed (GitHub sends a release asset to its own storage host) but never to an address
			// that is not https, and never more than a few times. via holds the address first asked for, so the
			// redirects already followed are one fewer.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return redirectDecision(len(via)-1, req.URL.Scheme, l.MaxRedirects)
			},
		},
	}
}

// Limits are the client's limits.
func (c *Client) Limits() Limits { return c.l }

// Manifest asks for the update address's file, within the check's deadline and size. noContent is true for a 204,
// which the Tauri plugin takes as "no update".
func (c *Client) Manifest(ctx context.Context, address string) (body []byte, noContent bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, c.l.Check)
	defer cancel()
	var status int
	body, err = c.fetch(ctx, address, "application/json", c.l.MaxManifest, func(int, int64) {}, &status)
	if err != nil {
		return nil, false, err
	}
	return body, status == http.StatusNoContent, nil
}

// Download fetches a package within MaxPackage and DownloadTimeout, and gives up at once when cancel() says so (it is
// asked every WatchEvery). The error is ErrTooBig, ErrCancelled or ErrFailed (errors.Is). The caller verifies the bytes.
func (c *Client) Download(ctx context.Context, address string, cancel func() bool) ([]byte, error) {
	ctx, stop := context.WithTimeout(ctx, c.l.Download)
	defer stop()
	return runBounded(ctx, c.l, cancel, func(ctx context.Context, onChunk func(int, int64)) ([]byte, error) {
		return c.fetch(ctx, address, "application/octet-stream", c.l.MaxPackage, onChunk, nil)
	})
}

// fetch is one GET with the idle limit: a byte must arrive within Idle of the last one (and of the request).
func (c *Client) fetch(ctx context.Context, address, accept string, max int64, onChunk func(int, int64), status *int) ([]byte, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	idle := time.AfterFunc(c.l.Idle, func() { cancel(errIdle) })
	defer idle.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	resp, err := c.hc.Do(req)
	if err != nil {
		if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
			return nil, fmt.Errorf("%w (%w)", cause, err)
		}
		return nil, err
	}
	defer resp.Body.Close()
	if status != nil {
		*status = resp.StatusCode
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("the request failed with status %d", resp.StatusCode)
	}
	total := resp.ContentLength
	if total > max {
		onChunk(0, total)
		return nil, ErrTooBig
	}
	onChunk(0, total)
	var buf bytes.Buffer
	chunk := make([]byte, 64*1024)
	for {
		n, err := resp.Body.Read(chunk)
		if n > 0 {
			idle.Reset(c.l.Idle)
			buf.Write(chunk[:n])
			onChunk(n, total)
			if int64(buf.Len()) > max {
				return nil, ErrTooBig
			}
		}
		if errors.Is(err, io.EOF) {
			return buf.Bytes(), nil
		}
		if err != nil {
			if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
				return nil, fmt.Errorf("%w (%w)", cause, err)
			}
			return nil, err
		}
	}
}

// runBounded is the limits around any download: fetch is given the context to stop on and the callback to report each
// chunk to. Tested with stand-in downloads; Download is this with the real one. Whatever fetch made, a limit reached
// while it ran is what is reported, and a limit ends the wait at once, not at the next byte. The watcher that asks
// cancel() ends however this ends: finished, or its context cancelled by the caller.
func runBounded(ctx context.Context, l Limits, cancel func() bool, fetch func(context.Context, func(int, int64)) ([]byte, error)) ([]byte, error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var received atomic.Int64
	onChunk := func(n int, total int64) {
		soFar := received.Add(int64(n))
		if soFar > l.MaxPackage || total > l.MaxPackage {
			stop(ErrTooBig)
		}
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(l.WatchEvery)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				if cancel() {
					stop(ErrCancelled)
					return
				}
			}
		}
	}()
	type result struct {
		b   []byte
		err error
	}
	results := make(chan result, 1)
	go func() {
		b, err := fetch(ctx, onChunk)
		results <- result{b, err}
	}()
	limit := func() error {
		cause := context.Cause(ctx)
		if errors.Is(cause, ErrTooBig) || errors.Is(cause, ErrCancelled) {
			return cause
		}
		return nil
	}
	select {
	case r := <-results:
		if err := limit(); err != nil {
			return nil, err
		}
		if errors.Is(r.err, ErrTooBig) {
			return nil, ErrTooBig
		}
		if r.err != nil {
			return nil, fmt.Errorf("%w: %w", ErrFailed, r.err)
		}
		return r.b, nil
	case <-ctx.Done():
		if err := limit(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %w", ErrFailed, context.Cause(ctx))
	}
}
