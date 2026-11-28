package contract_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	httpserver "go-backend/internal/http"
	"go-backend/internal/http/handler"
)

// Plan 334: GET /api/v1/node/whoami answers only the caller's address with
// the panel's trusted client-IP rule (Cf-Connecting-Ip only behind our own
// proxy hop), without a token, and refuses floods per address.
func TestNodeWhoamiContract(t *testing.T) {
	const jwt = "plan334-whoami"
	r := landingContractRepo(t, "sqlite")
	router := httpserver.NewRouter(handler.New(r, jwt, "test"), jwt, r)
	call := func(method, remote string, hdr map[string]string) (*httptest.ResponseRecorder, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/node/whoami", nil)
		req.RemoteAddr = remote
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec, out
	}
	ipOf := func(out map[string]any) string {
		data, _ := out["data"].(map[string]any)
		ip, _ := data["ip"].(string)
		return ip
	}

	// A direct public peer: a client-sent Cf-Connecting-Ip is ignored.
	rec, out := call(http.MethodGet, "203.0.114.7:5555", map[string]string{"Cf-Connecting-Ip": "1.2.3.4"})
	if rec.Code != 200 || out["code"] != float64(0) || ipOf(out) != "203.0.114.7" {
		t.Fatalf("direct peer: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cache-control = %q", rec.Header().Get("Cache-Control"))
	}
	if len(out) != 4 || len(out["data"].(map[string]any)) != 1 {
		t.Fatalf("answer must carry only the address: %s", rec.Body.String())
	}
	// Through cloudflared (loopback peer): Cloudflare's header is the client.
	if rec, out = call(http.MethodGet, "127.0.0.1:40000", map[string]string{"Cf-Connecting-Ip": "2400:cb00:2049::7"}); ipOf(out) != "2400:cb00:2049::7" {
		t.Fatalf("via cloudflared: %s", rec.Body.String())
	}
	// Through the frontend nginx (docker peer + X-Real-IP public).
	if rec, out = call(http.MethodGet, "172.18.0.3:40000", map[string]string{"X-Real-IP": "198.51.101.9", "Cf-Connecting-Ip": "9.9.9.9"}); ipOf(out) != "198.51.101.9" {
		t.Fatalf("via nginx: %s", rec.Body.String())
	}
	// A login token is not needed and a bogus one is not checked.
	if rec, out = call(http.MethodGet, "203.0.114.8:1", map[string]string{"Authorization": "not-a-jwt"}); out["code"] != float64(0) {
		t.Fatalf("bogus token: %s", rec.Body.String())
	}
	if rec, _ = call(http.MethodPost, "203.0.114.9:1", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", rec.Code)
	}
	// Rate limit per address (burst 20): the 21st call in a row is refused,
	// another address is not affected.
	refused := 0
	for i := 0; i < 21; i++ {
		if rec, _ = call(http.MethodGet, "203.0.114.10:1", nil); rec.Code == http.StatusTooManyRequests {
			refused++
		}
	}
	if refused != 1 {
		t.Fatalf("refused %d of 21", refused)
	}
	if rec, out = call(http.MethodGet, "203.0.114.11:1", nil); ipOf(out) != "203.0.114.11" {
		t.Fatalf("other address limited: %s", rec.Body.String())
	}
}
