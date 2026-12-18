package session

import (
	"net"
	"sync"
	"testing"
	"time"
)

type deadlineConn struct {
	net.Conn
	mu    sync.Mutex
	reads []time.Time
}

func (c *deadlineConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.reads = append(c.reads, t)
	c.mu.Unlock()
	return c.Conn.SetReadDeadline(t)
}

// TestAttachDeadlineBoundsTheReply is a daemon that says hello and then
// stalls: it reads the attach and never answers. A client waiting for a new
// daemon sets AttachDeadline to the end of its wait, and the attach must give
// up by then, not after the 30 seconds an attach is otherwise given. The e2e
// suite cannot make a real daemon stall between its hello and its attach
// reply, so this is checked at the wire: the read deadline the attach sets is
// AttachDeadline itself, so no clock decides it.
func TestAttachDeadlineBoundsTheReply(t *testing.T) {
	clientEnd, daemonEnd := net.Pipe()
	t.Cleanup(func() {
		_ = clientEnd.Close()
		_ = daemonEnd.Close()
	})
	go func() {
		for {
			if _, err := ReadMessage(daemonEnd); err != nil {
				return
			}
		}
	}()

	conn := &deadlineConn{Conn: clientEnd}
	c := newTestTUIClient(conn)
	deadline := time.Now()
	c.AttachDeadline = deadline
	if _, err := c.AttachSession("work", false, 80, 24); err == nil {
		t.Fatal("the attach to a daemon that never answered succeeded")
	}
	conn.mu.Lock()
	reads := append([]time.Time(nil), conn.reads...)
	conn.mu.Unlock()
	if len(reads) == 0 {
		t.Fatal("the attach set no read deadline")
	}
	for _, d := range reads {
		if !d.IsZero() && !d.Equal(deadline) {
			t.Fatalf("the attach read with deadline %v, want AttachDeadline %v", d, deadline)
		}
	}
	if !c.AttachDeadline.IsZero() {
		t.Error("AttachDeadline was kept, so a later attach on this client would get it too")
	}
}
