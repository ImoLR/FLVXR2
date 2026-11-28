package handler

import (
	"net/http"
	"sync"
	"time"

	"go-backend/internal/clientip"
	"go-backend/internal/http/middleware"
	"go-backend/internal/http/response"
	"go-backend/internal/ratelimit"
)

// Plan 334: GET /api/v1/node/whoami returns only the caller's public address
// as the panel sees it (internal/clientip: Cf-Connecting-Ip only when the
// request came through our own proxy chain, else the peer address). Agents ask
// it every ~60 s over a forced tcp4 and tcp6 dial, so a NAT node whose WS runs
// over the other family (or over a NAT that never drops it) still notices its
// public IPv4 / IPv6 change and reports it over the WS (ReportPublicIP).
//
// No secret, no database, nothing but the address: it is the same thing any
// "what is my IP" service tells anybody. Cheap on purpose: no access-log line,
// a per-address token bucket (agents need 2 per minute), refusals summarised
// once per minute.
type whoamiState struct {
	once     sync.Once
	rl       *ratelimit.Bucket
	refusals ratelimit.Refusals
}

func (h *Handler) whoamiInit() *whoamiState {
	st := &h.whoami
	st.once.Do(func() {
		st.rl = &ratelimit.Bucket{Burst: 20, Every: 3 * time.Second, MaxKeys: 4096}
		st.refusals = ratelimit.Refusals{Name: "node-whoami"}
	})
	return st
}

func (h *Handler) nodeWhoami(w http.ResponseWriter, r *http.Request) {
	middleware.SuppressRequestLog(w)
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusMethodNotAllowed)
		response.WriteJSON(w, response.Err(405, "请求失败"))
		return
	}
	st := h.whoamiInit()
	if !st.rl.Take(clientip.LimitKey(r)) {
		st.refusals.Note("rate")
		w.Header().Set("Retry-After", "5")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusTooManyRequests)
		response.WriteJSON(w, response.Err(429, "请求太频繁，请稍后再试"))
		return
	}
	ip := clientip.FromRequest(r)
	if ip == "" {
		response.WriteJSON(w, response.Err(-1, "无法识别来源地址"))
		return
	}
	response.WriteJSON(w, response.OK(map[string]string{"ip": ip}))
}
