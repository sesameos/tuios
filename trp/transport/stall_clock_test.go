package transport

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/quic-go/quic-go"
)

type fakeStallConn struct {
	mu    sync.Mutex
	stats quic.ConnectionStats
	sent  []time.Time
}

func (c *fakeStallConn) ConnectionStats() quic.ConnectionStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stats
}

func (c *fakeStallConn) Context() context.Context { return context.Background() }

func (c *fakeStallConn) SendDatagram([]byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = append(c.sent, time.Now())
	return nil
}

func (c *fakeStallConn) probes() []time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Time(nil), c.sent...)
}

// TestStallProbeFindsThePathAfterAnOutage drives the probe through an outage
// in a synctest bubble: a write, 8 s in which nothing arrives, then packets
// again. It holds what TestE2EOutageRecoveryDoesNotWaitForTheQUICBackoff timed
// on a real link, with a clock that moves only when the probe waits: during
// the silence a probe goes out at least every stallMaxEvery, so the path is
// tried well inside QUIC's own backoff of about 5 s, and the first check
// after packets come back sends one more and disarms.
func TestStallProbeFindsThePathAfterAnOutage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn := &fakeStallConn{stats: quic.ConnectionStats{SmoothedRTT: 50 * time.Millisecond, PacketsReceived: 7}}
		p := newStallProbe(conn)
		defer p.stop()

		start := time.Now()
		p.wrote()
		outage := 8 * time.Second
		time.Sleep(outage)
		synctest.Wait()
		sent := conn.probes()
		if len(sent) == 0 {
			t.Fatal("no probe went out in an 8 s outage")
		}
		first := sent[0].Sub(start)
		if wait := stallWait(conn.ConnectionStats()) + stallMaxEvery; first > wait {
			t.Errorf("the first probe went out %v after the write, want within %v", first, wait)
		}
		for i := 1; i < len(sent); i++ {
			if gap := sent[i].Sub(sent[i-1]); gap > stallMaxEvery {
				t.Fatalf("probes %d and %d went out %v apart during the outage, want at most %v", i-1, i, gap, stallMaxEvery)
			}
		}
		if want := int(outage / stallMaxEvery); len(sent) < want {
			t.Errorf("%d probes in an %v outage, want at least %d", len(sent), outage, want)
		}

		back := time.Now()
		before := len(sent)
		conn.mu.Lock()
		conn.stats.PacketsReceived++
		conn.mu.Unlock()
		time.Sleep(stallMaxEvery)
		synctest.Wait()
		sent = conn.probes()
		if len(sent) != before+1 {
			t.Fatalf("%d probes after the path came back, want 1", len(sent)-before)
		}
		if after := sent[before].Sub(back); after > stallMaxEvery {
			t.Errorf("the probe after the path came back went out %v later, want within %v", after, stallMaxEvery)
		}
		if p.armed.Load() {
			t.Error("the probe is still armed after the path came back")
		}
	})
}
