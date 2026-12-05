//go:build warmmslab

package handler

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/repo"
)

// Plan 395 lab only (go test -tags warmmslab -run TestWarmMsLabIngest): hands the
// lab agent's reports (LAB_IN = "58=/path/report.json,…") to the panel's real
// ingest on the lab DB copy (LAB_DB) whenever the file changes, like an agent's
// system info would — the lab paneld then serves them. Never a prod DB.
func TestWarmMsLabIngest(t *testing.T) {
	db, in := os.Getenv("LAB_DB"), os.Getenv("LAB_IN")
	if db == "" || in == "" || !strings.Contains(db, "/lab/") {
		t.Skip("LAB_DB (a lab copy) / LAB_IN not set")
	}
	r, err := repo.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{repo: r}
	minutes, _ := strconv.Atoi(os.Getenv("LAB_MINUTES"))
	if minutes <= 0 {
		minutes = 30
	}
	last := map[string]time.Time{}
	until := time.Now().Add(time.Duration(minutes) * time.Minute)
	for time.Now().Before(until) {
		for _, kv := range strings.Split(in, ",") {
			node, path, ok := strings.Cut(kv, "=")
			id, _ := strconv.ParseInt(node, 10, 64)
			st, err := os.Stat(path)
			if !ok || id <= 0 || err != nil || !st.ModTime().After(last[path]) {
				continue
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			last[path] = st.ModTime()
			h.leiKwanHostIngest(id, raw)
			t.Logf("ingested node %d report %d B", id, len(raw))
		}
		time.Sleep(5 * time.Second)
	}
}
