package client

import (
	"testing"
	"time"
)

func TestSizeFormula(t *testing.T) {
	for _, c := range []struct{ peak, floor, ceil, want int }{
		{0, 2, 8, 2}, {1, 2, 8, 4}, {3, 2, 8, 7}, {4, 2, 8, 8}, {20, 2, 8, 8}, {0, 6, 16, 6},
	} {
		if got := sizeFormula(c.peak, c.floor, c.ceil); got != c.want {
			t.Errorf("sizeFormula(%d,%d,%d) = %d, want %d", c.peak, c.floor, c.ceil, got, c.want)
		}
	}
}

// Plan 264 rules with the phone values: up to the formula at once, +2 per
// burst miss, −1 per 15 min without a miss, never below the formula.
func TestAdaptGrowShrink(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	c := New(Options{Warm: true, Now: func() time.Time { return now }})
	c.p = normParams(Params{})
	p := &entryPool{c: c, size: c.p.Floor, sleeping: true} // sleeping: refill is a no-op
	p.tickN = 2
	p.adaptLocked(now)
	if p.size != 5 { // ⌈1.5×2⌉+2
		t.Fatalf("size %d after peak 2", p.size)
	}
	p.growLocked(now)
	if p.size != 7 {
		t.Fatalf("size %d after a miss", p.size)
	}
	p.growLocked(now)
	if p.size != 8 {
		t.Fatalf("size %d, ceiling 8", p.size)
	}
	now = now.Add(14 * time.Minute)
	p.adaptLocked(now)
	if p.size != 8 {
		t.Fatalf("shrank before 15 min: %d", p.size)
	}
	now = now.Add(2 * time.Minute)
	p.adaptLocked(now)
	if p.size != 7 {
		t.Fatalf("size %d after 16 min without a miss", p.size)
	}
	// The peak of the hour holds the size at the formula (5) …
	for i := 0; i < 8; i++ {
		now = now.Add(16 * time.Minute)
		p.adaptLocked(now)
	}
	if p.size != 2 { // … until the 5-min slot with peak 2 left the 1 h window
		t.Fatalf("size %d after the peak aged out", p.size)
	}
}

func TestStatsWindowAndColdMedian(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	var s fwdStats
	s.warm(now, time.Millisecond)
	s.warm(now, time.Millisecond)
	s.dead(now, 900*time.Millisecond)
	s.miss(now)
	got := s.sum(now)
	if got.WarmN != 2 || got.DeadN != 1 || got.MissN != 1 || got.LostMs != 900 || got.TakeMs != 2 {
		t.Fatalf("sum %+v", got)
	}
	if later := s.sum(now.Add(61 * time.Minute)); later.WarmN != 0 {
		t.Fatalf("old bucket counted: %+v", later)
	}
	var r coldRing
	for _, v := range []int{40, 42, 200, 41} {
		r.add(now, time.Duration(v)*time.Millisecond)
	}
	if m, n := r.median(now); n != 4 || m != 41.5 {
		t.Fatalf("median %v n %d", m, n)
	}
	if _, n := r.median(now.Add(2 * time.Hour)); n != 0 {
		t.Fatal("old cold samples used")
	}
}

func TestNormParams(t *testing.T) {
	p := normParams(Params{Floor: 0, Ceil: 1, IdleSleepS: 5})
	if p.Floor != 2 || p.Ceil != 2 || p.IdleSleepS != 30 || p.AgeMinS != 90 || p.AgeMaxS != 110 || p.MaxDials != 4 {
		t.Fatalf("%+v", p)
	}
}
