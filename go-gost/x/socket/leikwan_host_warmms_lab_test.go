//go:build warmmslab && linux

package socket

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// Plan 395 lab only (go test -tags warmmslab -run TestWarmMsLabAgent): the 利群 host
// module's real read() on a lab host root (LAB_HOSTROOT, a copy of the baidu
// fixture whose run/leikwan-front-test/warm-ms.json the staged -warmms front
// rewrites), once every LAB_EVERY seconds (default 60, the agent's tick), writing
// the report the agent would send to LAB_OUT (the lab's ingest harness hands it to
// the panel's real ingest). Logs this loop's goroutines / heap. No command runs.
func TestWarmMsLabAgent(t *testing.T) {
	root, out := os.Getenv("LAB_HOSTROOT"), os.Getenv("LAB_OUT")
	if root == "" || out == "" {
		t.Skip("LAB_HOSTROOT / LAB_OUT not set")
	}
	every, _ := strconv.Atoi(os.Getenv("LAB_EVERY"))
	if every <= 0 {
		every = 60
	}
	minutes, _ := strconv.Atoi(os.Getenv("LAB_MINUTES"))
	if minutes <= 0 {
		minutes = 30
	}
	m := newLKHostManager(filepath.Join(root, "etc", "flvx_agent"))
	m.root = root
	m.run = func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
		return nil, os.ErrNotExist
	}
	m.segDump = func([]int) ([]lkSegSock, error) { return nil, nil }
	m.ctLive = func([]int) (map[int]int, error) { return nil, nil }
	until := time.Now().Add(time.Duration(minutes) * time.Minute)
	for time.Now().Before(until) {
		files, state := m.read()
		r := &LeiKwanHostReport{V: leiKwanHostVersion, At: time.Now().UnixMilli(), State: state, Files: files, Manage: m.status}
		raw, _ := json.Marshal(r)
		_ = os.WriteFile(out+".tmp", raw, 0o644)
		_ = os.Rename(out+".tmp", out)
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		n := 0
		for _, f := range state.Forwards {
			if f.Warm != nil {
				n++
			}
		}
		t.Logf("report %d B, forwards with warm %d, goroutines %d, heap %d KiB", len(raw), n, runtime.NumGoroutine(), ms.HeapAlloc>>10)
		time.Sleep(time.Duration(every) * time.Second)
	}
}
