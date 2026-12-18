package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/repo"
)

// Plan 429: 「全部重新开启」 = 「重新开启转发最优」 on every auto-off rule.
func rbReenableAll(t *testing.T, e *flowTestEnv, roleID int) (int, map[string]int) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/forward/rule-best/reenable-all", strings.NewReader(`{}`))
	sub := "1"
	if roleID != 0 {
		sub = "2"
	}
	r = r.WithContext(context.WithValue(r.Context(), middleware.ClaimsContextKey, auth.Claims{Sub: sub, RoleID: roleID}))
	w := httptest.NewRecorder()
	e.h.forwardRuleBestReenableAll(w, r)
	var out struct {
		Code int            `json:"code"`
		Data map[string]int `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", w.Body.String(), err)
	}
	return out.Code, out.Data
}

func TestRuleBestReenableAll(t *testing.T) {
	e, _ := newRuleBestEnv(t)
	now := time.Unix(1_800_000_000, 0)

	// Nothing is off: 0 / 0 / 0.
	if code, data := rbReenableAll(t, e, 0); code != 0 || data["total"] != 0 || data["done"] != 0 || data["failed"] != 0 {
		t.Fatalf("empty: code %d data %v", code, data)
	}

	// b dies: the round starts a retry schedule for it on tunnel 20.
	dead := rbEnvDests()
	delete(dead, "b.example:443")
	rbEnvRound(t, e, rbEnvEdges(), rbEnvDests(), now)
	rbEnvRound(t, e, rbEnvEdges(), dead, now.Add(time.Minute))
	if _, deadN, _, _ := e.h.ruleBest.size(); deadN == 0 {
		t.Fatalf("no retry schedule to drop")
	}

	// 31 and 32 auto-off (valid marks); 33 has a stale mark (its targets
	// changed since), 34 none.
	for id, addr := range map[int64]string{31: "a.example:443,b.example:443", 32: "b.example:443"} {
		e.exec(`UPDATE forward SET rule_best_off_sig = ?, rule_best_off_target = 'b.example:443', rule_best_off_time = 1 WHERE id = ?`, repo.RuleBestOffSig(20, addr), id)
	}
	e.exec(`UPDATE forward SET rule_best_off_sig = ?, rule_best_off_target = 'x.example:443', rule_best_off_time = 1 WHERE id = 33`, repo.RuleBestOffSig(20, "x.example:443"))
	if _, count := rbListForwards(t, e, true); asInt64(count, -1) != 2 {
		t.Fatalf("admin count before = %v", count)
	}

	// Non-admins get 403 and change nothing.
	if code, _ := rbReenableAll(t, e, 1); code != 403 {
		t.Fatalf("user answered code %d", code)
	}
	if n := mustQueryInt(t, e.r, `SELECT COUNT(*) FROM forward WHERE id IN (31, 32) AND rule_best_off_sig <> ''`); n != 2 {
		t.Fatalf("user request cleared %d marks", 2-n)
	}

	// Admin: both cleared, schedules dropped, the others untouched.
	code, data := rbReenableAll(t, e, 0)
	if code != 0 || data["total"] != 2 || data["done"] != 2 || data["failed"] != 0 {
		t.Fatalf("admin: code %d data %v", code, data)
	}
	if n := mustQueryInt(t, e.r, `SELECT COUNT(*) FROM forward WHERE id IN (31, 32) AND rule_best_off_sig = '' AND rule_best_off_target = '' AND rule_best_off_time = 0`); n != 2 {
		t.Fatalf("cleared %d of 2", n)
	}
	if n := mustQueryInt(t, e.r, `SELECT COUNT(*) FROM forward WHERE id = 33 AND rule_best_off_sig <> '' AND rule_best_off_target = 'x.example:443'`); n != 1 {
		t.Fatalf("stale mark of 33 touched")
	}
	if n := mustQueryInt(t, e.r, `SELECT COUNT(*) FROM forward WHERE id = 34 AND rule_best_off_sig = '' AND rule_best_off_time = 0`); n != 1 {
		t.Fatalf("rule 34 changed")
	}
	if _, deadN, _, _ := e.h.ruleBest.size(); deadN != 0 {
		t.Fatalf("retry schedules left: %d", deadN)
	}
	if _, count := rbListForwards(t, e, true); asInt64(count, -1) != 0 {
		t.Fatalf("admin count after = %v", count)
	}

	// Again: nothing left.
	if code, data := rbReenableAll(t, e, 0); code != 0 || data["total"] != 0 {
		t.Fatalf("second call: code %d data %v", code, data)
	}
}
