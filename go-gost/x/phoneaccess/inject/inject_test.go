package inject

import (
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

// Nothing injected: the wrapper is the raw listener (same conns, same errors).
func TestWrapPassThrough(t *testing.T) {
	raw := listen(t)
	ln := Wrap("t1_tcp", raw)
	defer ln.Close()
	go func() {
		c, err := net.Dial("tcp", raw.Addr().String())
		if err == nil {
			c.Write([]byte("x"))
			c.Close()
		}
	}()
	c, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 1)
	if _, err := c.Read(b); err != nil || b[0] != 'x' {
		t.Fatalf("read %q %v", b, err)
	}
	c.Close()
	ln.Close()
	if _, err := ln.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("after close: %v", err)
	}
	if Has("t1_tcp") {
		t.Fatal("still registered after close")
	}
}

func TestInjectWakesBlockedAccept(t *testing.T) {
	raw := listen(t)
	ln := Wrap("t2_tcp", raw)
	defer ln.Close()
	got := make(chan net.Conn, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			got <- c
		}
	}()
	time.Sleep(50 * time.Millisecond)
	a, b := net.Pipe()
	defer a.Close()
	if !Inject("t2_tcp", b) {
		t.Fatal("inject refused")
	}
	select {
	case c := <-got:
		if c != b {
			t.Fatal("wrong conn")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked Accept not woken")
	}
	// The listener still accepts real conns afterwards (deadline cleared).
	go func() {
		c, err := net.Dial("tcp", raw.Addr().String())
		if err == nil {
			time.Sleep(100 * time.Millisecond)
			c.Close()
		}
	}()
	done := make(chan error, 1)
	go func() {
		c, err := ln.Accept()
		if c != nil {
			c.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("real conn not accepted after an injection")
	}
	if Inject("nope_tcp", b) {
		t.Fatal("unknown service accepted a conn")
	}
}

// Many injections racing real dials: every conn comes out exactly once.
func TestInjectStress(t *testing.T) {
	raw := listen(t)
	ln := Wrap("t3_tcp", raw)
	const n = 200
	var wg sync.WaitGroup
	seen := make(chan net.Conn, 2*n)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			seen <- c
		}
	}()
	pipes := make([]net.Conn, 0, n)
	var mu sync.Mutex
	for i := 0; i < n; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			a, b := net.Pipe()
			mu.Lock()
			pipes = append(pipes, a)
			mu.Unlock()
			for !Inject("t3_tcp", b) {
				time.Sleep(time.Millisecond)
			}
		}()
		go func() {
			defer wg.Done()
			if c, err := net.Dial("tcp", raw.Addr().String()); err == nil {
				mu.Lock()
				pipes = append(pipes, c)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	deadline := time.After(5 * time.Second)
	for got := 0; got < 2*n; got++ {
		select {
		case c := <-seen:
			c.Close()
		case <-deadline:
			t.Fatalf("only %d of %d conns accepted", got, 2*n)
		}
	}
	ln.Close()
	for _, p := range pipes {
		p.Close()
	}
}
