package client

import (
	"context"
	"crypto/tls"
	"math"
	"sync"
	"time"
)

// entryPool: the warm pool of one entry (shared by its forwards; the stream
// header names the forward). Guarded by Client.mu.
type entryPool struct {
	c        *Client
	e        Entry
	idle     []*pconn // oldest first; a stream takes the youngest
	dialing  int
	size     int // adaptive size (floor … ceil)
	want     int
	sleeping bool

	peaks      [peakSlots]uint16
	peakSlot   int64
	tickN      int
	lastMissAt time.Time
	lastShrink time.Time
	lastStream time.Time

	dialFails  int
	nextDialAt time.Time
	gen        int // flush generation: dials of an older one are dropped
	lastErr    string
	okAt       time.Time
	errAt      time.Time

	cold coldRing
}

// pconn: one pooled conn. Its reader goroutine runs from birth: while idle a
// return means the peer closed it (dead, dropped); once taken it is the
// stream's downstream pump (first byte = the server's ack).
type pconn struct {
	tc     *tls.Conn
	p      *entryPool
	born   time.Time
	expire time.Time

	mu     sync.Mutex
	st     *stream
	closed bool
}

func (pc *pconn) take(st *stream) bool {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if pc.closed || pc.st != nil {
		return false
	}
	pc.st = st
	return true
}

func (pc *pconn) closeIdle() {
	pc.mu.Lock()
	pc.closed = true
	pc.mu.Unlock()
	_ = pc.tc.Close()
}

func (pc *pconn) reader() {
	buf := make([]byte, 32<<10)
	for {
		n, err := pc.tc.Read(buf)
		pc.mu.Lock()
		st := pc.st
		if st == nil {
			pc.closed = true
		}
		pc.mu.Unlock()
		if st == nil {
			// Idle conn ended (peer close / reset / unexpected byte).
			_ = pc.tc.Close()
			pc.p.c.mu.Lock()
			pc.p.removeIdleLocked(pc)
			if !pc.p.sleeping {
				pc.p.refillLocked()
			}
			pc.p.c.mu.Unlock()
			return
		}
		if n > 0 && !st.fromPool(pc, buf[:n]) {
			return
		}
		if err != nil {
			st.poolEnded(pc)
			return
		}
	}
}

func (p *entryPool) removeIdleLocked(pc *pconn) {
	for i, x := range p.idle {
		if x == pc {
			p.idle = append(p.idle[:i], p.idle[i+1:]...)
			return
		}
	}
}

// flushLocked closes every idle conn; dials in flight are dropped on arrival.
func (p *entryPool) flushLocked() {
	for _, pc := range p.idle {
		pc.closeIdle()
	}
	p.idle = nil
	p.gen++
	p.want = 0
}

// takeLocked hands out the youngest idle conn (nil = miss).
func (p *entryPool) takeLocked(st *stream) *pconn {
	for len(p.idle) > 0 {
		pc := p.idle[len(p.idle)-1]
		p.idle = p.idle[:len(p.idle)-1]
		if pc.take(st) {
			return pc
		}
	}
	return nil
}

func sizeFormula(peak5s, floor, ceil int) int {
	f := int(math.Ceil(1.5*float64(peak5s))) + 2
	if f < floor {
		f = floor
	}
	if f > ceil {
		f = ceil
	}
	return f
}

func (p *entryPool) notePeakLocked(now time.Time) {
	slot := now.UnixNano() / int64(peakSlotLen)
	if slot != p.peakSlot {
		// Clear the slots skipped since the last tick (an hour of them at most).
		for s, n := p.peakSlot+1, 0; s <= slot && n < peakSlots; s, n = s+1, n+1 {
			p.peaks[s%peakSlots] = 0
		}
		p.peakSlot = slot
	}
	n := p.tickN
	if n > math.MaxUint16 {
		n = math.MaxUint16
	}
	if i := slot % peakSlots; uint16(n) > p.peaks[i] {
		p.peaks[i] = uint16(n)
	}
	p.tickN = 0
}

func (p *entryPool) peak5s() int {
	m := 0
	for _, v := range p.peaks {
		if int(v) > m {
			m = int(v)
		}
	}
	return m
}

// adaptLocked (once per tick): up to the formula at once, −1 per 15 min
// without a miss, never below the formula.
func (p *entryPool) adaptLocked(now time.Time) {
	p.notePeakLocked(now)
	floor, ceil := p.c.p.Floor, p.c.p.Ceil
	f := sizeFormula(p.peak5s(), floor, ceil)
	switch {
	case p.size < f:
		p.size = f
	case p.size > f:
		last := p.lastMissAt
		if p.lastShrink.After(last) {
			last = p.lastShrink
		}
		if now.Sub(last) >= shrinkEvery {
			p.size--
			p.lastShrink = now
		}
	}
	if p.size > ceil {
		p.size = ceil
	}
	if p.size < floor {
		p.size = floor
	}
}

// growLocked: a burst miss (the awake pool was empty) — 2 more at once.
func (p *entryPool) growLocked(now time.Time) {
	p.lastMissAt = now
	p.size += growPerMiss
	if p.size > p.c.p.Ceil {
		p.size = p.c.p.Ceil
	}
	p.want = p.size
	p.refillLocked()
}

// refillLocked starts dials while idle + dialing < want (≤ maxDials in
// flight, 1 after a failure).
func (p *entryPool) refillLocked() {
	c := p.c
	if p.sleeping || c.closed || !c.warm || p.e.Port <= 0 || p.e.Pin == "" || c.plan.Token == "" {
		return
	}
	now := c.opts.Now()
	if now.Before(p.nextDialAt) {
		return
	}
	need := p.want - len(p.idle) - p.dialing
	par := c.p.MaxDials
	if p.dialFails > 0 {
		par = 1
	}
	if free := par - p.dialing; free < need {
		need = free
	}
	for ; need > 0; need-- {
		p.dialing++
		gen := p.gen
		e, token := p.e, c.plan.Token
		c.wg.Add(1)
		go func() {
			defer c.wg.Done()
			tc, connect, err := c.dialFPA1(context.Background(), e, token)
			c.mu.Lock()
			defer c.mu.Unlock()
			p.dialing--
			now := c.opts.Now()
			if connect > 0 {
				p.cold.add(now, connect)
			}
			if err != nil {
				p.dialFails++
				p.lastErr = err.Error()
				p.errAt = now
				back := time.Second << uint(minInt(p.dialFails-1, 6))
				if back > maxBackoff {
					back = maxBackoff
				}
				p.nextDialAt = now.Add(back)
				return
			}
			p.dialFails, p.lastErr, p.okAt = 0, "", now
			if c.closed || p.sleeping || gen != p.gen || c.pools[p.e.NodeID] != p || len(p.idle) >= p.want {
				_ = tc.Close()
				return
			}
			pc := &pconn{tc: tc, p: p, born: now, expire: now.Add(randAge(c.p))}
			p.idle = append(p.idle, pc)
			c.wg.Add(1)
			go func() { defer c.wg.Done(); pc.reader() }()
			p.refillLocked()
		}()
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
