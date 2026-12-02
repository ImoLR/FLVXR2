package handler

import (
	"context"
	"log"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Plan 357: a leak (goroutines, heap) must be visible in `docker logs` without
// a profiler: one line every 10 minutes.
const runtimeStatsPeriod = 10 * time.Minute

func (h *Handler) runRuntimeStatsLoop(ctx context.Context) {
	defer h.jobsWG.Done()
	ticker := time.NewTicker(runtimeStatsPeriod)
	defer ticker.Stop()
	var lastQueued, lastRuns uint64
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			lastQueued, lastRuns = h.logRuntimeStats(lastQueued, lastRuns)
		}
	}
}

func (h *Handler) logRuntimeStats(lastQueued, lastRuns uint64) (uint64, uint64) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	queued, runs, running, pending := h.flowEnforceStats()
	log.Printf("runtime: goroutines=%d heap_inuse=%dMB heap_sys=%dMB rss=%dMB flow_enforce queued=+%d runs=+%d running=%t pending=%d",
		runtime.NumGoroutine(), ms.HeapInuse>>20, ms.HeapSys>>20, processRSSBytes()>>20,
		queued-lastQueued, runs-lastRuns, running, pending)
	return queued, runs
}

// processRSSBytes reads the resident set size from /proc (0 elsewhere).
func processRSSBytes() uint64 {
	raw, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(raw))
	if len(fields) < 2 {
		return 0
	}
	pages, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return pages * uint64(os.Getpagesize())
}
