package stats

import (
	"sync"
	"testing"

	"github.com/go-gost/core/observer/stats"
)

// Plan 335: no counter wraps below zero (rickzong's paused UDP service showed
// inputBytes 18446744073709551615 = 2^64-1).
func TestCountersClampAtZero(t *testing.T) {
	s := NewStats(true).(*Stats)
	s.Add(stats.KindCurrentConns, -1)
	if got := s.Get(stats.KindCurrentConns); got != 0 {
		t.Fatalf("current conns after a stray decrement = %d", got)
	}
	s.Add(stats.KindCurrentConns, 2)
	s.Add(stats.KindCurrentConns, -1)
	if got := s.Get(stats.KindCurrentConns); got != 1 {
		t.Fatalf("current conns = %d, want 1", got)
	}
	s.Add(stats.KindInputBytes, 5)
	s.SubtractTraffic(7, 3) // more than counted
	if in, out := s.Get(stats.KindInputBytes), s.Get(stats.KindOutputBytes); in != 0 || out != 0 {
		t.Fatalf("after over-subtract in=%d out=%d", in, out)
	}
	s.Add(stats.KindOutputBytes, 9)
	s.SubtractTraffic(0, 4)
	if out := s.Get(stats.KindOutputBytes); out != 5 {
		t.Fatalf("out = %d, want 5", out)
	}
	s.Add(stats.KindInputBytes, -3)
	if in := s.Get(stats.KindInputBytes); in != 0 {
		t.Fatalf("negative byte add wrapped: %d", in)
	}
}

// Two takers of the same counters (the bug: both read X, both subtract X)
// never wrap and never count a byte twice or lose one.
func TestTakeTrafficConcurrentTakers(t *testing.T) {
	s := NewStats(true).(*Stats)
	const writers, perWriter = 4, 50000
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				s.Add(stats.KindInputBytes, 1)
				s.Add(stats.KindOutputBytes, 2)
			}
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	var mu sync.Mutex
	var gotIn, gotOut uint64
	var takers sync.WaitGroup
	for k := 0; k < 2; k++ {
		takers.Add(1)
		go func() {
			defer takers.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				in, out := s.TakeTraffic()
				if in > writers*perWriter || out > 2*writers*perWriter {
					t.Errorf("wrapped take in=%d out=%d", in, out)
					return
				}
				mu.Lock()
				gotIn += in
				gotOut += out
				mu.Unlock()
			}
		}()
	}
	takers.Wait()
	in, out := s.TakeTraffic()
	gotIn += in
	gotOut += out
	if gotIn != writers*perWriter || gotOut != 2*writers*perWriter {
		t.Fatalf("taken in=%d out=%d, want %d / %d", gotIn, gotOut, writers*perWriter, 2*writers*perWriter)
	}
	if s.Get(stats.KindInputBytes) != 0 || s.Get(stats.KindOutputBytes) != 0 {
		t.Fatal("counters not drained")
	}
}
