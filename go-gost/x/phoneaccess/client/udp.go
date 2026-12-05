package client

import (
	"net"
	"sync"
	"time"
)

// udpRelay: 127.0.0.1:port (UDP) ↔ the forward's entry port, one upstream
// socket per local source; a session ends after udpIdle without a reply (its
// own read deadline — no shared timer).
type udpRelay struct {
	c    *Client
	r    *fwdRun
	pc   net.PacketConn
	mu   sync.Mutex
	sess map[string]*net.UDPConn
}

func (c *Client) newUDPRelay(r *fwdRun, addr string) (*udpRelay, error) {
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		return nil, err
	}
	u := &udpRelay{c: c, r: r, pc: pc, sess: map[string]*net.UDPConn{}}
	c.wg.Add(1)
	go func() { defer c.wg.Done(); u.loop() }()
	return u, nil
}

func (u *udpRelay) loop() {
	buf := make([]byte, 64<<10)
	for {
		n, src, err := u.pc.ReadFrom(buf)
		if err != nil {
			return
		}
		key := src.String()
		u.mu.Lock()
		s := u.sess[key]
		if s == nil && len(u.sess) < udpMaxSessions {
			addr, ok := u.c.directAddr(u.r)
			if ok {
				if ua, err := net.ResolveUDPAddr("udp", addr); err == nil { // IP literal: no DNS
					if conn, err := net.DialUDP("udp", nil, ua); err == nil {
						s = conn
						u.sess[key] = s
						u.c.wg.Add(1)
						go func(src net.Addr, s *net.UDPConn) { defer u.c.wg.Done(); u.back(src, key, s) }(src, s)
					}
				}
			}
		}
		u.mu.Unlock()
		if s != nil {
			_, _ = s.Write(buf[:n])
		}
	}
}

func (u *udpRelay) back(src net.Addr, key string, s *net.UDPConn) {
	buf := make([]byte, 64<<10)
	for {
		_ = s.SetReadDeadline(time.Now().Add(udpIdle))
		n, err := s.Read(buf)
		if err != nil {
			break
		}
		_, _ = u.pc.WriteTo(buf[:n], src)
	}
	u.mu.Lock()
	if u.sess[key] == s {
		delete(u.sess, key)
	}
	u.mu.Unlock()
	_ = s.Close()
}

func (u *udpRelay) close() {
	_ = u.pc.Close()
	u.mu.Lock()
	for k, s := range u.sess {
		_ = s.Close()
		delete(u.sess, k)
	}
	u.mu.Unlock()
}
