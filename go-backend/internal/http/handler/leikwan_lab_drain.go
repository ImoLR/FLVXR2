//go:build leikwanlab

package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"time"
)

// Plan 376 lab only (never in release builds): FLVX_LEIKWAN_LAB_OBS=1 adds
// POST /api/v1/lab/leikwan/report {nodeId, at (ms), drain, traffic} — the
// host's stored report with state.drain and traffic replaced, ingested as if
// the agent had sent it at `at` — so the 「流量正在走 / 旧入口收尾 / 还在连已
// 停用的入口」 screens render from a copy of the prod DB without agents.
func init() {
	if os.Getenv("FLVX_LEIKWAN_LAB_OBS") != "1" {
		return
	}
	leiKwanLabRoutes = func(h *Handler, mux *http.ServeMux) {
		mux.HandleFunc("/api/v1/lab/leikwan/report", func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				NodeID  int64           `json:"nodeId"`
				At      int64           `json:"at"`
				Drain   int             `json:"drain"`
				Traffic json.RawMessage `json:"traffic"`
			}
			raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			if json.Unmarshal(raw, &req) != nil || req.NodeID <= 0 {
				http.Error(w, "bad request", 400)
				return
			}
			host, err := h.repo.EnsureLeiKwanHost(req.NodeID)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			rep := map[string]interface{}{}
			_ = json.Unmarshal([]byte(host.Report), &rep)
			if len(rep) == 0 {
				rep = map[string]interface{}{"v": 1, "state": map[string]interface{}{"forwards": []interface{}{}}, "files": map[string]interface{}{}, "manage": map[string]interface{}{}}
			}
			st, _ := rep["state"].(map[string]interface{})
			if st == nil {
				st = map[string]interface{}{}
			}
			st["drain"] = req.Drain
			rep["state"], rep["v"], rep["at"] = st, 1, req.At
			var tr interface{}
			_ = json.Unmarshal(req.Traffic, &tr)
			rep["traffic"] = tr
			out, _ := json.Marshal(rep)
			h.leiKwanHostIngestAt(req.NodeID, out, time.UnixMilli(req.At))
			_, _ = w.Write([]byte(`{"code":0}`))
		})
	}
}
