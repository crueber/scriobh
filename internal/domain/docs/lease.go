package docs

import (
	"sync"
	"time"
)

// leaseTTL is how long a tab keeps the right to write a document without
// saving. Every save renews it, and so does the page itself every 10 s while it
// is in front (js/doc.js, startRenewal), so a live tab holds it three renewals
// over. It is short on purpose: a tab nobody renews any more (a browser that was
// killed, a lid closed on a laptop) cannot be told from a live one by anything
// but its silence, and the person reopening their own chapter should not be
// told it is open in another tab for longer than this.
const leaseTTL = 30 * time.Second

// leases is the single-writer lease per document. It is in memory because
// there is one replica; a restart clears it, and tabs simply reacquire.
type leases struct {
	mu  sync.Mutex
	m   map[string]lease
	now func() time.Time
}

type lease struct {
	tab     string
	expires time.Time
}

func newLeases() *leases { return &leases{m: map[string]lease{}, now: time.Now} }

// acquire gives doc to tab if it is free, expired, or already the tab's. With
// take it overrides another tab. It reports whether tab now holds the lease.
func (l *leases) acquire(doc, tab string, take bool) (held bool, expires time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	cur, ok := l.m[doc]
	if ok && now.After(cur.expires) {
		ok = false
	}
	if ok && cur.tab != tab && !take {
		return false, cur.expires
	}
	e := now.Add(leaseTTL)
	l.m[doc] = lease{tab: tab, expires: e}
	if len(l.m) > 4096 { // sweep
		for k, v := range l.m {
			if now.After(v.expires) {
				delete(l.m, k)
			}
		}
	}
	return true, e
}

// check reports whether a tab other than `tab` holds a live lease.
func (l *leases) heldByOther(doc, tab string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cur, ok := l.m[doc]
	return ok && l.now().Before(cur.expires) && cur.tab != tab
}

// release frees doc if tab holds it. Another tab's lease is left alone.
func (l *leases) release(doc, tab string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if cur, ok := l.m[doc]; ok && cur.tab == tab {
		delete(l.m, doc)
	}
}
