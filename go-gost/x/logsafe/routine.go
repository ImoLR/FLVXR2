package logsafe

import (
	"fmt"
	"sync"
	"time"
)

const routineLogInterval = 10 * time.Minute

// Plan 399: a key that never succeeds again (a target no longer probed, a
// forward-ID list that changed) used to stay forever. At routineMaxKeys the
// entries idle past routineIdle are dropped (no timer); if none is, the
// oldest goes.
const (
	routineMaxKeys = 4096
	routineIdle    = 24 * time.Hour
)

type routineFailure struct {
	last    time.Time
	seen    time.Time // last failure
	count   uint64
	pending uint64
}

// RoutineLogger keeps successful periodic operations silent. Failures are
// grouped by command and target, even when their error text changes. Its zero
// value is ready for concurrent use; state is removed on recovery.
type RoutineLogger struct {
	mu      sync.Mutex
	entries map[[2]string]*routineFailure
	now     func() time.Time
	emit    func(string)
}

// NewRoutineLogger returns a RoutineLogger that writes through emit (stdout when nil).
func NewRoutineLogger(emit func(string)) *RoutineLogger {
	return &RoutineLogger{emit: emit}
}

// Record logs the first failure, a count at most every ten minutes on subsequent
// failures, and one recovery. An empty failure means the operation succeeded.
func (l *RoutineLogger) Record(command, target, failure string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.now != nil {
		now = l.now()
	}
	emit := l.emit
	if emit == nil {
		emit = func(s string) { fmt.Println(s) }
	}
	key := [2]string{command, target}
	entry := l.entries[key]
	if failure == "" {
		if entry != nil {
			emit(fmt.Sprintf("✅ %s target=%q 已恢复（累计失败 %d 次，未汇总 %d 次）", command, Text(target), entry.count, entry.pending))
			delete(l.entries, key)
		}
		return
	}
	if entry == nil {
		if l.entries == nil {
			l.entries = make(map[[2]string]*routineFailure)
		}
		if len(l.entries) >= routineMaxKeys {
			l.pruneLocked(now)
		}
		l.entries[key] = &routineFailure{last: now, seen: now, count: 1}
		emit(fmt.Sprintf("❌ %s target=%q 首次失败: %q", command, Text(target), Text(failure)))
		return
	}
	entry.count++
	entry.pending++
	entry.seen = now
	if now.Sub(entry.last) >= routineLogInterval {
		emit(fmt.Sprintf("❌ %s target=%q 失败汇总: %d 次（累计 %d 次），最近错误: %q", command, Text(target), entry.pending, entry.count, Text(failure)))
		entry.last = now
		entry.pending = 0
	}
}

// pruneLocked drops idle entries, or the oldest one when none is idle.
func (l *RoutineLogger) pruneLocked(now time.Time) {
	var oldestKey [2]string
	var oldest time.Time
	for k, e := range l.entries {
		if now.Sub(e.seen) > routineIdle {
			delete(l.entries, k)
			continue
		}
		if oldest.IsZero() || e.seen.Before(oldest) {
			oldest, oldestKey = e.seen, k
		}
	}
	if len(l.entries) >= routineMaxKeys {
		delete(l.entries, oldestKey)
	}
}
