package client

import (
	"context"
	"io"
	"net"
	"strconv"
	"sync"
	"time"
)

type closeWriter interface{ CloseWrite() error }

func closeWrite(c net.Conn) {
	if cw, ok := c.(closeWriter); ok {
		_ = cw.CloseWrite()
		return
	}
	_ = c.Close()
}

// stream: one local client conn of a forward.
type stream struct {
	c     *Client
	r     *fwdRun
	p     *entryPool
	lc    net.Conn
	start time.Time

	mu        sync.Mutex
	up        net.Conn
	pc        *pconn
	acked     bool
	replay    []byte
	overflow  bool
	dead      bool
	clientEOF bool
	finished  int // directions done (2 = end)
	closed    bool
	ackTimer  *time.Timer
}

// directAddr: the forward's own port on the entry (today's path).
func (c *Client) directAddr(r *fwdRun) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.plan.Entries {
		if e.NodeID == r.f.NodeID && e.Host != "" {
			return net.JoinHostPort(e.Host, strconv.Itoa(r.f.EntryPort)), true
		}
	}
	return "", false
}

func (c *Client) dialDirect(st *stream) (net.Conn, error) {
	addr, ok := c.directAddr(st.r)
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	t0 := c.opts.Now()
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	d, err := c.opts.Dial(ctx, "tcp", addr)
	cancel()
	if err != nil {
		return nil, err
	}
	if st.p != nil {
		c.mu.Lock()
		st.p.cold.add(c.opts.Now(), c.opts.Now().Sub(t0))
		c.mu.Unlock()
	}
	return d, nil
}

func (c *Client) stream(r *fwdRun, lc net.Conn) {
	now := c.opts.Now()
	st := &stream{c: c, r: r, lc: lc, start: now}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		_ = lc.Close()
		return
	}
	c.active[st] = struct{}{}
	r.streams++
	p := c.pools[r.f.NodeID]
	var pc *pconn
	usePool := c.warm && p != nil && p.e.Port > 0 && p.e.Pin != "" && c.plan.Token != ""
	burstMiss := false
	if usePool {
		st.p = p
		p.lastStream = now
		p.tickN++
		if p.sleeping {
			// Wake: this stream goes direct (expected, not a miss), the pool
			// refills for the next ones.
			p.sleeping = false
			p.want = p.size
			p.refillLocked()
		} else if pc = p.takeLocked(st); pc == nil {
			burstMiss = true
			p.growLocked(now)
		} else {
			p.refillLocked()
		}
		c.ensureTickLocked()
	} else if p != nil {
		st.p = p // direct dials still give cold readings
	}
	c.mu.Unlock()

	if pc == nil {
		if burstMiss {
			r.stats.miss(now)
		}
		c.runDirect(st)
		return
	}
	r.stats.warm(now, c.opts.Now().Sub(now))
	st.pc, st.up = pc, pc.tc
	if _, err := pc.tc.Write(streamHeader(r.f.ForwardID)); err != nil {
		st.markDead()
	} else {
		st.mu.Lock()
		if !st.acked && !st.dead {
			st.ackTimer = time.AfterFunc(c.ackTimeout(p), st.markDead)
		}
		st.mu.Unlock()
	}
	st.pumpUp()
}

// runDirect: miss / 转发预热 off — plain TCP to the forward's entry port.
func (c *Client) runDirect(st *stream) {
	d, err := c.dialDirect(st)
	if err != nil {
		_ = st.lc.Close()
		return
	}
	st.mu.Lock()
	st.up, st.acked = d, true
	st.mu.Unlock()
	go st.pumpDown(d)
	st.pumpUp()
}

// pumpUp: client → current upstream; bytes stay replayable until the ack.
func (st *stream) pumpUp() {
	buf := make([]byte, 32<<10)
	for {
		n, err := st.lc.Read(buf)
		if n > 0 {
			st.mu.Lock()
			if !st.acked {
				if !st.overflow && len(st.replay)+n <= maxReplay {
					st.replay = append(st.replay, buf[:n]...)
				} else {
					st.overflow = true
				}
			}
			up, acked := st.up, st.acked
			st.mu.Unlock()
			if _, werr := up.Write(buf[:n]); werr != nil && acked {
				st.closeAll()
				return
			}
		}
		if err != nil {
			st.mu.Lock()
			st.clientEOF = true
			up, switching := st.up, st.dead && !st.acked
			st.mu.Unlock()
			if !switching {
				closeWrite(up)
			}
			st.doneOne()
			return
		}
	}
}

// pumpDown: a direct upstream → client.
func (st *stream) pumpDown(d net.Conn) {
	_, _ = io.Copy(st.lc, d)
	closeWrite(st.lc)
	st.doneOne()
}

// fromPool: bytes from the pooled conn (first one = the ack). false = stop.
func (st *stream) fromPool(pc *pconn, b []byte) bool {
	st.mu.Lock()
	if st.pc != pc || st.dead || st.closed {
		st.mu.Unlock()
		return false
	}
	if !st.acked {
		if b[0] != 0x00 {
			st.mu.Unlock()
			st.markDead()
			return false
		}
		st.acked = true
		st.replay = nil
		if st.ackTimer != nil {
			st.ackTimer.Stop()
		}
		b = b[1:]
	}
	st.mu.Unlock()
	if len(b) > 0 {
		if _, err := st.lc.Write(b); err != nil {
			st.closeAll()
			return false
		}
	}
	return true
}

// poolEnded: the pooled conn ended (EOF / error) — before the ack it was dead.
func (st *stream) poolEnded(pc *pconn) {
	st.mu.Lock()
	mine := st.pc == pc && !st.dead
	acked := st.acked
	st.mu.Unlock()
	if !mine {
		return
	}
	if !acked {
		st.markDead()
		return
	}
	closeWrite(st.lc)
	st.doneOne()
}

// markDead: no ack in time (or EOF before it) — replay on a direct dial.
func (st *stream) markDead() {
	st.mu.Lock()
	if st.dead || st.acked || st.closed {
		st.mu.Unlock()
		return
	}
	st.dead = true
	pc := st.pc
	if st.ackTimer != nil {
		st.ackTimer.Stop()
	}
	st.mu.Unlock()
	if pc != nil {
		_ = pc.tc.Close()
	}
	now := st.c.opts.Now()
	st.r.stats.dead(now, now.Sub(st.start))
	d, err := st.c.dialDirect(st)
	st.mu.Lock()
	if err != nil || st.overflow || st.closed {
		st.mu.Unlock()
		if d != nil {
			_ = d.Close()
		}
		st.closeAll()
		return
	}
	if len(st.replay) > 0 {
		if _, err := d.Write(st.replay); err != nil {
			st.mu.Unlock()
			_ = d.Close()
			st.closeAll()
			return
		}
	}
	st.up, st.acked, st.replay = d, true, nil
	eof := st.clientEOF
	st.mu.Unlock()
	if eof {
		closeWrite(d)
	}
	go st.pumpDown(d)
}

func (st *stream) doneOne() {
	st.mu.Lock()
	st.finished++
	end := st.finished >= 2
	st.mu.Unlock()
	if end {
		st.closeAll()
	}
}

func (st *stream) closeAll() {
	st.mu.Lock()
	if st.closed {
		st.mu.Unlock()
		return
	}
	st.closed = true
	up := st.up
	st.c.mu.Lock()
	delete(st.c.active, st)
	st.c.mu.Unlock()
	if st.ackTimer != nil {
		st.ackTimer.Stop()
	}
	st.mu.Unlock()
	_ = st.lc.Close()
	if up != nil {
		_ = up.Close()
	}
}
