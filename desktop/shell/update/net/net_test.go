package net

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func run(fetch func(context.Context, func(int, int64)) ([]byte, error), cancel func() bool) ([]byte, error) {
	return runBounded(context.Background(), DefaultLimits(), cancel, fetch)
}

func never() bool { return false }

// pending is a download that never ends by itself (Rust's future::pending): only its context ends it.
func pending(ctx context.Context, _ func(int, int64)) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestADownloadWithinTheLimitsIsReturned(t *testing.T) {
	got, err := run(func(_ context.Context, onChunk func(int, int64)) ([]byte, error) {
		onChunk(5, 10)
		onChunk(5, 10)
		return []byte("0123456789"), nil
	}, never)
	if err != nil || string(got) != "0123456789" {
		t.Fatal(got, err)
	}
}

func TestAPackageThatSaysItIsTooBigIsRefusedAtOnce(t *testing.T) {
	began := time.Now()
	_, err := run(func(ctx context.Context, onChunk func(int, int64)) ([]byte, error) {
		onChunk(1, MaxPackage+1)
		return pending(ctx, onChunk)
	}, never)
	if !errors.Is(err, ErrTooBig) {
		t.Fatal(err)
	}
	// timing: not a budget: a refusal comes at once; the bound tells it from waiting out the download.
	if time.Since(began) > 2*time.Second {
		t.Fatal("it waited for a download that was refused")
	}
}

func TestAPackageThatGrowsPastTheLimitIsAbandoned(t *testing.T) {
	_, err := run(func(ctx context.Context, onChunk func(int, int64)) ([]byte, error) {
		for sent := int64(0); sent <= MaxPackage; sent += 64 * 1024 * 1024 {
			onChunk(64*1024*1024, -1) // no length announced: the bytes are counted
		}
		return pending(ctx, onChunk)
	}, never)
	if !errors.Is(err, ErrTooBig) {
		t.Fatal(err)
	}
}

func TestADownloadThatStallsEndsWhenThePersonTurnsTheSwitchOff(t *testing.T) {
	var off atomic.Bool
	time.AfterFunc(300*time.Millisecond, func() { off.Store(true) })
	began := time.Now()
	_, err := run(pending, off.Load)
	if !errors.Is(err, ErrCancelled) {
		t.Fatal(err)
	}
	// timing: not a budget: the bound tells a deadline or switch-off that ended the transfer from one left hanging.
	if time.Since(began) > 3*time.Second {
		t.Fatal(time.Since(began))
	}
}

func TestTheWatcherEndsWhenTheDownloadIsDroppedBeforeItFinishes(t *testing.T) {
	var looks atomic.Int64
	ctx, drop := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		_, _ = runBounded(ctx, DefaultLimits(), func() bool { looks.Add(1); return false }, pending)
		close(ended)
	}()
	time.Sleep(700 * time.Millisecond) // the watcher looks at least once
	drop()                             // the caller gives up on it, unfinished
	<-ended
	time.Sleep(700 * time.Millisecond) // let a look that was under way end
	afterDrop := looks.Load()
	if afterDrop < 1 {
		t.Fatal("the watcher never looked")
	}
	time.Sleep(1600 * time.Millisecond)
	if looks.Load() != afterDrop {
		t.Fatal("the watcher kept looking after its download was dropped")
	}
}

func TestAFailedDownloadIsAFailureAndALimitWinsOverIt(t *testing.T) {
	_, err := run(func(context.Context, func(int, int64)) ([]byte, error) { return nil, errors.New("network") }, never)
	if !errors.Is(err, ErrFailed) {
		t.Fatal(err)
	}
	_, err = run(func(_ context.Context, onChunk func(int, int64)) ([]byte, error) {
		onChunk(1, MaxPackage+1)
		return nil, errors.New("cut off")
	}, never)
	if !errors.Is(err, ErrTooBig) {
		t.Fatal(err)
	}
}

func TestARedirectIsFollowedOnlyOverHttpsAndOnlyAFewTimes(t *testing.T) {
	if RedirectDecision(0, "https") != nil || RedirectDecision(MaxRedirects-1, "https") != nil {
		t.Fatal("an https redirect is refused")
	}
	if RedirectDecision(MaxRedirects, "https") == nil {
		t.Fatal("a long chain")
	}
	for _, scheme := range []string{"http", "ftp", "file", "data", ""} {
		if RedirectDecision(0, scheme) == nil {
			t.Fatal(scheme)
		}
	}
}

// The numbers the notes state (held at compile time in Rust).
func TestTheLimitsAreTheOnesTheNotesState(t *testing.T) {
	if MaxPackage != 300*1024*1024 || CheckTimeout > 60*time.Second || IdleTimeout > 120*time.Second || DownloadTimeout > 30*time.Minute || MaxRedirects > 10 {
		t.Fatal("a limit moved")
	}
	if ConnectTimeout != 15*time.Second || CheckTimeout != 30*time.Second || IdleTimeout != 60*time.Second || DownloadTimeout != 20*time.Minute || WatchEvery != 500*time.Millisecond || MaxRedirects != 5 {
		t.Fatal("a limit differs from update_net.rs")
	}
	c := New(Options{})
	if c.Limits() != DefaultLimits() {
		t.Fatal("the zero options are not the default limits")
	}
	tr := c.hc.Transport.(*http.Transport)
	if tr.TLSHandshakeTimeout != ConnectTimeout || tr.ResponseHeaderTimeout != IdleTimeout || tr.Proxy == nil || c.hc.CheckRedirect == nil || c.hc.Timeout != 0 {
		t.Fatal("the transport does not carry the limits")
	}
}

// ---- against local servers

func tlsClient(srv *httptest.Server, l Limits) *Client {
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	return New(Options{Limits: l, RootCAs: pool})
}

func short() Limits {
	l := DefaultLimits()
	l.Idle = 300 * time.Millisecond
	l.Check = 2 * time.Second
	l.Download = 2 * time.Second
	l.Connect = 2 * time.Second
	l.MaxPackage = 1024
	l.WatchEvery = 50 * time.Millisecond
	return l
}

func TestAnHTTPRedirectIsRefused(t *testing.T) {
	var plainHits atomic.Int64
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plainHits.Add(1)
		w.Write([]byte("over plain http"))
	}))
	defer plain.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/pkg", http.StatusFound)
	}))
	defer srv.Close()
	c := tlsClient(srv, short())
	if _, err := c.Download(context.Background(), srv.URL+"/pkg", never); !errors.Is(err, ErrFailed) || !strings.Contains(err.Error(), "not https") {
		t.Fatal(err)
	}
	if _, _, err := c.Manifest(context.Background(), srv.URL+"/latest.json"); err == nil {
		t.Fatal("the check followed a redirect to http")
	}
	if plainHits.Load() != 0 {
		t.Fatal("a request went over plain http")
	}
}

func TestAnHTTPSRedirectIsFollowedFiveTimesAndNoMore(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/done" {
			w.Write([]byte("arrived"))
			return
		}
		var n int
		fmt.Sscanf(r.URL.Path, "/hop/%d", &n)
		limit := 0
		fmt.Sscanf(r.URL.Query().Get("hops"), "%d", &limit)
		if n >= limit {
			http.Redirect(w, r, "/done", http.StatusFound)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/hop/%d?hops=%d", n+1, limit), http.StatusFound)
	}))
	defer srv.Close()
	c := tlsClient(srv, short())
	// /hop/0?hops=4 redirects four times to /hop/4, which redirects once more to /done: five redirects.
	got, err := c.Download(context.Background(), srv.URL+"/hop/0?hops=4", never)
	if err != nil || string(got) != "arrived" {
		t.Fatal(got, err)
	}
	// six redirects: the sixth is refused
	if _, err := c.Download(context.Background(), srv.URL+"/hop/0?hops=5", never); err == nil || !strings.Contains(err.Error(), "too many redirects") {
		t.Fatal(err)
	}
}

func TestAnOversizePackageIsRefused(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/announced":
			w.Header().Set("Content-Length", "4096")
			w.Write(bytes.Repeat([]byte("x"), 4096))
		case "/unannounced":
			f := w.(http.Flusher)
			for i := 0; i < 8; i++ {
				w.Write(bytes.Repeat([]byte("x"), 512))
				f.Flush()
			}
		case "/fits":
			w.Write(bytes.Repeat([]byte("x"), 1024))
		case "/latest.json":
			w.Write(bytes.Repeat([]byte(" "), MaxManifest+1))
		}
	}))
	defer srv.Close()
	c := tlsClient(srv, short())
	for _, p := range []string{"/announced", "/unannounced"} {
		if _, err := c.Download(context.Background(), srv.URL+p, never); !errors.Is(err, ErrTooBig) {
			t.Fatalf("%s: %v", p, err)
		}
	}
	if got, err := c.Download(context.Background(), srv.URL+"/fits", never); err != nil || len(got) != 1024 {
		t.Fatal(len(got), err)
	}
	if _, _, err := c.Manifest(context.Background(), srv.URL+"/latest.json"); !errors.Is(err, ErrTooBig) {
		t.Fatalf("an oversize manifest: %v", err)
	}
}

func TestATransferThatStallsOrRunsTooLongEnds(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/silent": // headers, then nothing
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			select {
			case <-release:
			case <-r.Context().Done():
			}
		case "/no-headers":
			select {
			case <-release:
			case <-r.Context().Done():
			}
		case "/trickle": // a byte every 100 ms, never idle, never done
			w.Header().Set("Content-Length", "1000")
			for i := 0; i < 1000; i++ {
				select {
				case <-release:
					return
				case <-r.Context().Done():
					return
				case <-time.After(100 * time.Millisecond):
				}
				w.Write([]byte("x"))
				w.(http.Flusher).Flush()
			}
		}
	}))
	defer srv.Close()
	l := short()
	l.MaxPackage = 1 << 20
	c := tlsClient(srv, l)
	for _, p := range []string{"/silent", "/no-headers"} {
		began := time.Now()
		_, err := c.Download(context.Background(), srv.URL+p, never)
		// timing: not a budget: the bound tells a deadline or switch-off that ended the transfer from one left hanging.
		if !errors.Is(err, ErrFailed) || time.Since(began) > 1500*time.Millisecond {
			t.Fatalf("%s: %v after %v", p, err, time.Since(began))
		}
	}
	began := time.Now()
	if _, err := c.Download(context.Background(), srv.URL+"/trickle", never); !errors.Is(err, ErrFailed) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a download past its deadline: %v", err)
	}
	// timing: not a budget: the test sets a 2 s whole-download deadline; the bounds tell a kept deadline from none or an early end.
	if d := time.Since(began); d < 1900*time.Millisecond || d > 3500*time.Millisecond {
		t.Fatalf("the whole-download deadline was not kept: %v", d)
	}
	began = time.Now()
	// timing: not a budget: short() sets a 300 ms idle deadline; the bound tells a deadline that fired from a check left hanging.
	if _, _, err := c.Manifest(context.Background(), srv.URL+"/no-headers"); err == nil || time.Since(began) > 1500*time.Millisecond {
		t.Fatalf("a check that never answers: %v after %v", err, time.Since(began))
	}
}

func TestTheCheckSaysNoContentAndRefusesAFailedStatus(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/none":
			w.WriteHeader(http.StatusNoContent)
		case "/gone":
			http.NotFound(w, r)
		default:
			if r.Header.Get("Accept") != "application/json" {
				t.Errorf("accept %q", r.Header.Get("Accept"))
			}
			w.Write([]byte(`{"version":"1.0.0"}`))
		}
	}))
	defer srv.Close()
	c := tlsClient(srv, short())
	if _, none, err := c.Manifest(context.Background(), srv.URL+"/none"); err != nil || !none {
		t.Fatal(none, err)
	}
	if _, _, err := c.Manifest(context.Background(), srv.URL+"/gone"); err == nil {
		t.Fatal("a 404 was an answer")
	}
	if body, none, err := c.Manifest(context.Background(), srv.URL+"/latest.json"); err != nil || none || string(body) != `{"version":"1.0.0"}` {
		t.Fatal(string(body), none, err)
	}
	// a certificate the client does not trust is not an answer
	if _, _, err := New(Options{Limits: short()}).Manifest(context.Background(), srv.URL+"/latest.json"); err == nil {
		t.Fatal("an untrusted certificate was accepted")
	}
}
