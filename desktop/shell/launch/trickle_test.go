package launch

// An answerer that sends a byte every second or so must not keep a look at the server going: one look is over within
// a fixed time, whatever arrives (a hang here would keep the launch from ever showing an error).
// desktop/src-tauri/tests/trickle.rs.

import (
	"net"
	"testing"
	"time"
)

func trickler(t *testing.T, first string) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				c.Write([]byte(first))
				for {
					time.Sleep(1500 * time.Millisecond)
					if _, err := c.Write([]byte("x")); err != nil {
						return
					}
				}
			}()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

func TestATricklingAnswerIsCutOffAtTheDeadline(t *testing.T) {
	port := trickler(t, "HTTP/1.1 200 OK\r\n")
	began := time.Now()
	got, err := LoopbackGet(port, "/healthz", "X-Scriobh-Challenge: ab\r\n", 8192)
	took := time.Since(began)
	if err == nil {
		t.Errorf("a look that never finishes is an error, got %q", got)
	}
	// timing: not a budget: the deadline is 4 s; the bound tells a look that is cut off from one that never ends.
	if took >= 8*time.Second {
		t.Errorf("the look took %v", took)
	}
}
