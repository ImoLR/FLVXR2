package stats

import (
	"sync/atomic"

	"github.com/go-gost/core/observer"
	"github.com/go-gost/core/observer/stats"
)

type Stats struct {
	updated      atomic.Bool
	totalConns   atomic.Uint64
	currentConns atomic.Uint64
	inputBytes   atomic.Uint64
	outputBytes  atomic.Uint64
	totalErrs    atomic.Uint64
	resetTraffic bool
}

func NewStats(resetTraffic bool) stats.Stats {
	return &Stats{
		resetTraffic: resetTraffic,
	}
}

func (s *Stats) Add(kind stats.Kind, n int64) {
	if s == nil {
		return
	}
	switch kind {
	case stats.KindTotalConns:
		if n > 0 {
			s.totalConns.Add(uint64(n))
		}
	case stats.KindCurrentConns:
		addClamped(&s.currentConns, n)
	case stats.KindInputBytes:
		addClamped(&s.inputBytes, n)
	case stats.KindOutputBytes:
		addClamped(&s.outputBytes, n)
	case stats.KindTotalErrs:
		if n > 0 {
			s.totalErrs.Add(uint64(n))
		}
	}
	s.updated.Store(true)
}

func (s *Stats) Get(kind stats.Kind) uint64 {
	if s == nil {
		return 0
	}

	switch kind {
	case stats.KindTotalConns:
		return s.totalConns.Load()
	case stats.KindCurrentConns:
		return s.currentConns.Load()
	case stats.KindInputBytes:
		return s.inputBytes.Load() // 只获取，不自动清零
	case stats.KindOutputBytes:
		return s.outputBytes.Load() // 只获取，不自动清零
	case stats.KindTotalErrs:
		return s.totalErrs.Load()
	}
	return 0
}

// ResetTraffic overwrites the traffic counters.
//
// Deprecated: storing "current - reported" loses bytes added between the read and the
// store; use SubtractTraffic to remove bytes that were already reported.
func (s *Stats) ResetTraffic(reportedInputBytes, reportedOutputBytes uint64) {
	s.inputBytes.Store(reportedInputBytes)
	s.outputBytes.Store(reportedOutputBytes)
}

// SubtractTraffic atomically removes bytes that were read from the counters and reported.
// Bytes added concurrently stay counted. A counter never goes below 0 (plan 335).
func (s *Stats) SubtractTraffic(inputBytes, outputBytes uint64) {
	if s == nil {
		return
	}
	subClamped(&s.inputBytes, inputBytes)
	subClamped(&s.outputBytes, outputBytes)
}

// TakeTraffic returns the bytes counted since the previous take and zeroes the
// counters in one atomic step each (plan 335): bytes added concurrently stay for
// the next take, and two takers of the same counters get disjoint amounts. The
// old Get + SubtractTraffic pair let two takers read the same X and subtract it
// twice, which wrapped a paused UDP service's counter to 2^64-1.
func (s *Stats) TakeTraffic() (inputBytes, outputBytes uint64) {
	if s == nil {
		return 0, 0
	}
	return s.inputBytes.Swap(0), s.outputBytes.Swap(0)
}

// addClamped adds n (negative = decrement) without going below 0: a decrement
// that arrives before its increment must not wrap the unsigned counter.
func addClamped(v *atomic.Uint64, n int64) {
	if n >= 0 {
		v.Add(uint64(n))
		return
	}
	subClamped(v, uint64(-n))
}

func subClamped(v *atomic.Uint64, d uint64) {
	if d == 0 {
		return
	}
	for {
		cur := v.Load()
		next := uint64(0)
		if cur > d {
			next = cur - d
		}
		if v.CompareAndSwap(cur, next) {
			return
		}
	}
}

func (s *Stats) Reset() {
	s.updated.Store(false)
	s.totalConns.Store(0)
	s.currentConns.Store(0)
	s.inputBytes.Store(0)
	s.outputBytes.Store(0)
	s.totalErrs.Store(0)
}

func (s *Stats) IsUpdated() bool {
	return s.updated.Swap(false)
}

type StatsEvent struct {
	Kind    string
	Service string
	Client  string

	TotalConns   uint64
	CurrentConns uint64
	InputBytes   uint64
	OutputBytes  uint64
	TotalErrs    uint64
}

func (StatsEvent) Type() observer.EventType {
	return observer.EventStats
}
