// Package inject lets plan 396 (手机本地) hand a connection that arrived on
// the phone-access port to a running forward's TCP service, so it passes the
// service's own listener chain (admission, stats, limiter) and Serve loop
// (连接数 / max_client_ips, protocol filter, handler) exactly like a client
// that dialled the forward's port — with the phone's real address.
//
// The tcp listener wraps its raw *net.TCPListener with Wrap (registered by
// service name). Inject queues the conn and sets a past accept deadline; the
// wrapper's Accept swallows that timeout and returns the queued conn. While
// nothing is injected (module off) Accept is one atomic load plus the raw
// Accept: the same conns in the same order with the same errors.
package inject

import (
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// maxQueue bounds conns waiting for the service's next Accept.
const maxQueue = 256

var (
	regMu sync.RWMutex
	reg   = map[string]*Listener{}
)

// deadliner is the part of *net.TCPListener the wrapper needs.
type deadliner interface {
	SetDeadline(t time.Time) error
}

// Listener is the wrapped raw listener of one service.
type Listener struct {
	net.Listener
	name    string
	dl      deadliner
	pending atomic.Int32
	mu      sync.Mutex
	queue   []net.Conn
	closed  bool
}

// Wrap registers ln under the service name and returns the wrapper. A
// listener without SetDeadline (not TCP), or an empty name, is returned as is.
func Wrap(service string, ln net.Listener) net.Listener {
	dl, ok := ln.(deadliner)
	if !ok || service == "" || ln == nil {
		return ln
	}
	l := &Listener{Listener: ln, name: service, dl: dl}
	regMu.Lock()
	reg[service] = l // a re-created service replaces its old entry
	regMu.Unlock()
	return l
}

// Accept returns an injected conn first, else the raw listener's next conn.
func (l *Listener) Accept() (net.Conn, error) {
	for {
		if l.pending.Load() > 0 {
			if c := l.pop(); c != nil {
				return c, nil
			}
		}
		c, err := l.Listener.Accept()
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				// Our own kick (the only deadline ever set on it).
				if l.isClosed() {
					return nil, net.ErrClosed
				}
				_ = l.dl.SetDeadline(time.Time{})
				continue
			}
		}
		return c, err
	}
}

func (l *Listener) pop() net.Conn {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.queue) == 0 {
		return nil
	}
	c := l.queue[0]
	l.queue[0] = nil
	l.queue = l.queue[1:]
	l.pending.Add(-1)
	return c
}

func (l *Listener) isClosed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closed
}

// Close closes the raw listener, drops queued conns and unregisters.
func (l *Listener) Close() error {
	l.mu.Lock()
	l.closed = true
	q := l.queue
	l.queue = nil
	l.pending.Store(0)
	l.mu.Unlock()
	for _, c := range q {
		_ = c.Close()
	}
	regMu.Lock()
	if reg[l.name] == l {
		delete(reg, l.name)
	}
	regMu.Unlock()
	return l.Listener.Close()
}

func (l *Listener) inject(c net.Conn) bool {
	l.mu.Lock()
	if l.closed || len(l.queue) >= maxQueue {
		l.mu.Unlock()
		return false
	}
	l.queue = append(l.queue, c)
	l.pending.Add(1)
	l.mu.Unlock()
	// Wake a blocked Accept (or make the next one return at once).
	_ = l.dl.SetDeadline(time.Unix(1, 0))
	return true
}

// Inject hands c to the named service. false = no such running service (or
// its queue is full); the caller still owns c then.
func Inject(service string, c net.Conn) bool {
	regMu.RLock()
	l := reg[service]
	regMu.RUnlock()
	if l == nil || c == nil {
		return false
	}
	return l.inject(c)
}

// Addr is the named service's listen address (nil = none).
func Addr(service string) net.Addr {
	regMu.RLock()
	l := reg[service]
	regMu.RUnlock()
	if l == nil {
		return nil
	}
	return l.Listener.Addr()
}

// Has reports whether the named service has a wrapped listener now.
func Has(service string) bool {
	regMu.RLock()
	defer regMu.RUnlock()
	return reg[service] != nil
}

// Count is the number of registered listeners (tests / diagnostics).
func Count() int {
	regMu.RLock()
	defer regMu.RUnlock()
	return len(reg)
}
