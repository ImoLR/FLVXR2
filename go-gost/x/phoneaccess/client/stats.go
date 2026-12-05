package client

import (
	"sort"
	"sync"
	"time"
)

// WarmStats is plan 395's per-forward object (the 利群 front's warm-ms.json
// / the App's getState().forwards[].warmStats), filled by the phone pool:
// cold = TCP connect time of the entry's refill dials and direct (miss)
// dials (median of the hour), warm = streams that took a pooled conn.
type WarmStats struct {
	Size    int     `json:"size"`
	WarmN   int64   `json:"warmN"`
	MissN   int64   `json:"missN"`
	DeadN   int64   `json:"deadN"`
	TakeMs  float64 `json:"takeMs"`
	LostMs  float64 `json:"lostMs"`
	ColdN   int     `json:"coldN"`
	ColdMs  float64 `json:"coldMs"`
	WindowS int     `json:"windowS"`
}

const (
	bucketLen   = 5 * time.Minute
	buckets     = 12 // 1 h
	coldSamples = 32
	window      = time.Hour
)

type bucket struct {
	slot                int64
	warmN, missN, deadN int64
	takeMs, lostMs      float64
}

// fwdStats: one forward's last hour, fixed size (12 × 5 min).
type fwdStats struct {
	mu sync.Mutex
	b  [buckets]bucket
}

func (s *fwdStats) cur(now time.Time) *bucket {
	slot := now.UnixNano() / int64(bucketLen)
	b := &s.b[slot%buckets]
	if b.slot != slot {
		*b = bucket{slot: slot}
	}
	return b
}

func (s *fwdStats) warm(now time.Time, take time.Duration) {
	s.mu.Lock()
	b := s.cur(now)
	b.warmN++
	b.takeMs += ms(take)
	s.mu.Unlock()
}

func (s *fwdStats) dead(now time.Time, lost time.Duration) {
	s.mu.Lock()
	b := s.cur(now)
	b.deadN++
	b.lostMs += ms(lost)
	s.mu.Unlock()
}

func (s *fwdStats) miss(now time.Time) {
	s.mu.Lock()
	s.cur(now).missN++
	s.mu.Unlock()
}

func (s *fwdStats) sum(now time.Time) (out WarmStats) {
	s.mu.Lock()
	defer s.mu.Unlock()
	slot := now.UnixNano() / int64(bucketLen)
	for _, b := range s.b {
		if b.slot <= slot-buckets || b.slot > slot {
			continue
		}
		out.WarmN += b.warmN
		out.MissN += b.missN
		out.DeadN += b.deadN
		out.TakeMs += b.takeMs
		out.LostMs += b.lostMs
	}
	out.WindowS = int(window / time.Second)
	return out
}

// coldRing: the entry's TCP connect samples (fixed size).
type coldRing struct {
	mu   sync.Mutex
	at   [coldSamples]time.Time
	v    [coldSamples]float64
	next int
}

func (r *coldRing) add(now time.Time, d time.Duration) {
	r.mu.Lock()
	r.at[r.next], r.v[r.next] = now, ms(d)
	r.next = (r.next + 1) % coldSamples
	r.mu.Unlock()
}

// median of the last hour (n = samples used).
func (r *coldRing) median(now time.Time) (float64, int) {
	r.mu.Lock()
	vals := make([]float64, 0, coldSamples)
	for i := range r.v {
		if !r.at[i].IsZero() && now.Sub(r.at[i]) <= window {
			vals = append(vals, r.v[i])
		}
	}
	r.mu.Unlock()
	if len(vals) == 0 {
		return 0, 0
	}
	sort.Float64s(vals)
	m := vals[len(vals)/2]
	if len(vals)%2 == 0 {
		m = (vals[len(vals)/2-1] + vals[len(vals)/2]) / 2
	}
	return m, len(vals)
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
