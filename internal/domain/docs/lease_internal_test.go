package docs

import (
	"os"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"
)

// The chapter's lease (docs/ARCHITECTURE.md, the tab lease): a tab that holds a chapter keeps it for leaseTTL
// after its last renewal; a tab that asks while another live tab holds it is refused, and it is free for the
// next asker once that time is up. A locked page asks again every 10 s, so it can never take a live tab's lease.
func TestLeaseFreesWhenItsTimeIsUpAndNeverFromALiveTab(t *testing.T) {
	l := newLeases()
	start := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	clock := start
	l.now = func() time.Time { return clock }
	if held, _ := l.acquire("doc", "tabA", false); !held {
		t.Fatal("a free chapter must be given to the first tab that asks")
	}
	for _, at := range []time.Duration{10, 20, leaseTTL/time.Second - 1} { // A is silent, but its time has not run out
		clock = start.Add(at * time.Second)
		if held, _ := l.acquire("doc", "tabB", false); held {
			t.Fatalf("at %v tab B took a lease tab A still holds", at*time.Second)
		}
		if !l.heldByOther("doc", "tabB") {
			t.Fatalf("at %v tab B is not told that another tab holds the chapter", at*time.Second)
		}
	}
	clock = start.Add(leaseTTL + time.Second) // the lease has run out
	if held, _ := l.acquire("doc", "tabB", false); !held {
		t.Fatal("once the lease has run out, the next tab takes it without a take")
	}
	if held, _ := l.acquire("doc", "tabA", false); held {
		t.Fatal("tab A must be refused once tab B holds the chapter")
	}
}

// A person who comes back to their own chapter after the browser was killed or the lid was closed (no release
// ever arrived) must not be told it is open in another tab for long: a lease nobody renews is free within a
// minute, not the minute and a half it once took.
func TestLeaseOfATabThatNeverReturnedIsFreeWithinAMinute(t *testing.T) {
	if leaseTTL > time.Minute {
		t.Fatalf("a dead tab's lease holds the chapter for %v; the writer reopening it waits that long behind a banner", leaseTTL)
	}
	l := newLeases()
	start := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	clock := start
	l.now = func() time.Time { return clock }
	l.acquire("doc", "deadTab", false)
	clock = start.Add(time.Minute)
	if held, _ := l.acquire("doc", "reopenedTab", false); !held {
		t.Fatal("a minute after the last renewal the chapter is still held by a tab nobody renews")
	}
}

// A tab that renews keeps the chapter, however often the others ask.
func TestLeaseRenewedByItsHolderIsNeverTaken(t *testing.T) {
	l := newLeases()
	clock := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return clock }
	l.acquire("doc", "tabA", false)
	every := pageRenewal(t)
	for i := 0; i < 20; i++ {
		clock = clock.Add(every) // the page renews on its own interval
		if held, _ := l.acquire("doc", "tabA", false); !held {
			t.Fatalf("renewal %d by the holder was refused", i)
		}
		if held, _ := l.acquire("doc", "tabB", false); held {
			t.Fatalf("renewal %d: tab B took a live lease", i)
		}
		clock = clock.Add(leaseTTL - every - time.Second) // right up to the edge: the next renewal is due
		if held, _ := l.acquire("doc", "tabB", false); held {
			t.Fatalf("renewal %d: tab B took the lease before the holder's next renewal was due", i)
		}
		clock = clock.Add(time.Second)
	}
}

// pageRenewal reads the interval the writing page renews its lease at out of js/doc.js, so the page and the
// server cannot drift apart: a lease that expires between two renewals hands a live tab's chapter to another.
func pageRenewal(t *testing.T) time.Duration {
	t.Helper()
	b, err := os.ReadFile("../../../web/static/js/doc.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`setInterval\(renew, (\d+)\)`).FindSubmatch(b)
	if m == nil {
		t.Fatal("js/doc.js no longer renews with setInterval(renew, ms); update this test with it")
	}
	ms, _ := strconv.Atoi(string(m[1]))
	d := time.Duration(ms) * time.Millisecond
	if d*3 > leaseTTL {
		t.Fatalf("the page renews every %v but the lease lasts %v: one late renewal (a busy page) would cost a live tab its chapter; keep the lease at three renewals or more", d, leaseTTL)
	}
	return d
}

// The locked page asks again about as often as the page renews, so a freed chapter is taken within a lease and a
// check, not after another long wait.
func TestLockedPageChecksAboutAsOftenAsTheLeaseIsRenewed(t *testing.T) {
	b, err := os.ReadFile("../../../web/static/js/lock.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`setInterval\(tick, (\d+)\)`).FindSubmatch(b)
	if m == nil {
		t.Fatal("js/lock.js no longer checks with setInterval(tick, ms); update this test with it")
	}
	ms, _ := strconv.Atoi(string(m[1]))
	if d := time.Duration(ms) * time.Millisecond; d > pageRenewal(t) {
		t.Fatalf("the locked page checks every %v, slower than the %v a live page renews at", d, pageRenewal(t))
	}
}

func TestLeaseExactExpiryBoundaryAndConcurrency(t *testing.T) {
	l := newLeases()
	start := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	clock := start
	l.now = func() time.Time { return clock }
	if held, _ := l.acquire("doc", "tabA", false); !held {
		t.Fatal("tabA failed initial acquire")
	}
	// At exact expiration (now == cur.expires), heldByOther and acquire must agree: expired.
	clock = start.Add(leaseTTL)
	if l.heldByOther("doc", "tabB") {
		t.Fatal("heldByOther must be false at exact expiry")
	}
	if held, _ := l.acquire("doc", "tabB", false); !held {
		t.Fatal("acquire must succeed at exact expiry")
	}

	// Concurrent acquire race: only one of two competing tabs wins.
	l2 := newLeases()
	var wg sync.WaitGroup
	startCh := make(chan struct{})
	wins := make(chan string, 2)
	for _, tab := range []string{"tab1", "tab2"} {
		wg.Add(1)
		go func(tab string) {
			defer wg.Done()
			<-startCh
			if held, _ := l2.acquire("doc", tab, false); held {
				wins <- tab
			}
		}(tab)
	}
	close(startCh)
	wg.Wait()
	close(wins)
	if len(wins) != 1 {
		t.Fatalf("expected exactly 1 concurrent winner, got %d", len(wins))
	}
}
