package docs

import (
	"sync"
	"time"

	"github.com/crueber/scriobh/internal/ops"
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
	if ok && !now.Before(cur.expires) {
		ok = false
	}
	if ok && cur.tab != tab && !take {
		return false, cur.expires
	}
	e := now.Add(leaseTTL)
	l.m[doc] = lease{tab: tab, expires: e}
	if len(l.m) > 4096 { // sweep
		for k, v := range l.m {
			if !now.Before(v.expires) {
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

// guardRevAndAcquire enforces active-lease ownership, optimistic revision match
// (without acquiring or renewing the lease on a stale revision), and atomic acquisition.
func (l *leases) guardRevAndAcquire(c *ops.Ctx, doc, tab string, base, rev int) error {
	if tab != "" && l.heldByOther(doc, tab) {
		return ops.ConflictWith("This document is open for writing in another tab.", map[string]any{"reason": "lease", "current_revision": rev})
	}
	if base != rev {
		return ops.ConflictWith("This document changed since you opened it.", map[string]any{"reason": "revision", "current_revision": rev})
	}
	return l.checkOrAcquire(c, doc, tab, rev)
}

// checkOrAcquire enforces the single-writer lease for doc. A dry run checks
// without taking or extending the lease; a real write atomically acquires it.
func (l *leases) checkOrAcquire(c *ops.Ctx, doc, tab string, rev int) error {
	if tab == "" {
		return nil
	}
	if c.DryRun() {
		if l.heldByOther(doc, tab) {
			return ops.ConflictWith("This document is open for writing in another tab.", map[string]any{"reason": "lease", "current_revision": rev})
		}
		return nil
	}
	if held, _ := l.acquire(doc, tab, false); !held {
		return ops.ConflictWith("This document is open for writing in another tab.", map[string]any{"reason": "lease", "current_revision": rev})
	}
	return nil
}
