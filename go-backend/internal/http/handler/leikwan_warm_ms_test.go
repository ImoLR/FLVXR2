package handler

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Plan 395: the 利群 预热 view from the front's window (same states as the
// FLVX tag; 现连 = the client's median TCP setup, extra incl. dead redials).
func TestLeiKwanWarmViewOf(t *testing.T) {
	w := &lkAgentWarmMs{Size: 10, WarmN: 120, MissN: 2, DeadN: 1, TakeMs: 0.6, LostMs: 30, ColdN: 9, ColdMs: 24, WindowS: 3600}
	v := lkWarmViewOf(w, 10, "百度云广州", "广港")
	// extra = (0.6 + 30 + 1×24) / 120 = 0.455 → 0.5; saved = 24 − 0.5
	if v == nil || v.Status != "faster" || v.SavedMs != 23.5 || v.ExtraMs != 0.5 || v.ColdMs != 24 || v.HitPct != 98 ||
		v.Kind != "leikwan" || v.PoolSize != 10 || v.HostSize != 10 || v.WindowMin != 60 || v.Streams != 122 || v.MinWarm != 10 || v.MinCold != 3 {
		t.Fatalf("%+v", v)
	}
	if len(v.Hops) != 1 || v.Hops[0].From != "百度云广州" || v.Hops[0].To != "广港" || !v.Hops[0].Lk || !v.Hops[0].Enough ||
		v.Hops[0].SavedMs == nil || *v.Hops[0].SavedMs != 23.5 || v.Hops[0].PoolSize != 10 {
		t.Fatalf("%+v", v.Hops)
	}
	raw, _ := json.Marshal(v)
	for _, k := range []string{`"status":"faster"`, `"savedMs":23.5`, `"kind":"leikwan"`, `"poolSize":10`, `"lk":true`, `"hitPct":98`} {
		if !json.Valid(raw) || !strings.Contains(string(raw), k) {
			t.Fatalf("%s missing in %s", k, raw)
		}
	}
	// Slower: dead pooled streams cost more than the setup they save.
	slow := lkWarmViewOf(&lkAgentWarmMs{Size: 4, WarmN: 20, DeadN: 4, LostMs: 4 * 900, ColdN: 5, ColdMs: 30, WindowS: 3600}, 4, "阿里广州", "广台")
	if slow.Status != "slower" || slow.SavedMs >= 0 || slow.Reason != "预热连接常被对方断开" || slow.ExtraMs != 186 {
		t.Fatalf("%+v", slow)
	}
	// < 10 warm streams → 预热中 · 数据不足 (no note); ≥ 10 but < 3 现连 → note.
	few := lkWarmViewOf(&lkAgentWarmMs{Size: 4, WarmN: 7, MissN: 1, ColdN: 9, ColdMs: 20}, 4, "a", "b")
	if few.Status != "warming" || few.Note != "" || few.Streams != 8 || few.WarmN != 7 || few.Hops[0].Enough || few.Hops[0].SavedMs != nil {
		t.Fatalf("%+v", few)
	}
	noCold := lkWarmViewOf(&lkAgentWarmMs{Size: 4, WarmN: 40, ColdN: 2, ColdMs: 20}, 4, "a", "b")
	if noCold.Status != "warming" || noCold.Note != "现连读数不足" || noCold.ColdN != 2 {
		t.Fatalf("%+v", noCold)
	}
	idle := lkWarmViewOf(&lkAgentWarmMs{Size: 4}, 4, "a", "b")
	if idle.Status != "warming" || idle.HitPct != 0 || idle.Streams != 0 {
		t.Fatalf("%+v", idle)
	}
	// No pool on the host now / nothing → nil (today's chip).
	if lkWarmViewOf(nil, 4, "a", "b") != nil || lkWarmViewOf(&lkAgentWarmMs{Size: 0, WarmN: 50, ColdN: 5}, 4, "a", "b") != nil {
		t.Fatal("expected nil")
	}
	// Exactly 0 saved counts as faster (FLVX: savedMs ≥ 0).
	if z := lkWarmViewOf(&lkAgentWarmMs{Size: 4, WarmN: 10, LostMs: 200, ColdN: 3, ColdMs: 20}, 4, "a", "b"); z.Status != "faster" || z.SavedMs != 0 {
		t.Fatalf("%+v", z)
	}
}

// The rule list (admin) carries warmState from the shown entry's stored
// report only for a fresh report of a plan-395 agent; users never get it.
func TestLeiKwanRuleWarmStateView(t *testing.T) {
	h, r := lkCapsFixture(t)
	rules, _ := r.ListLeiKwanRules(0)
	c := h.leiKwanRuleContext(rules, true)
	for _, x := range rules {
		if v := h.leiKwanRuleView(x, c, true); v["warmState"] != nil {
			t.Fatalf("fixture (old agents) rule %d: %v", x.ID, v["warmState"])
		}
	}
	host, _ := r.GetLeiKwanHost(58)
	host.Traffic = 1
	if err := r.SaveLeiKwanHostConfig(host); err != nil {
		t.Fatal(err)
	}
	ingest := func(warmMs int, at time.Time) {
		t.Helper()
		warm := map[string]any{"size": 10, "warmN": 120, "missN": 2, "deadN": 0, "takeMs": 0.4, "lostMs": 0, "coldN": 9, "coldMs": 24, "windowS": 3600}
		rep := map[string]any{"v": 1, "at": at.UnixMilli(), "state": map[string]any{"agentRunning": true, "rtt": 2, "warmMs": warmMs, "forwards": []any{
			map[string]any{"forwardId": 263, "listenPort": 10018, "state": "ready", "running": true, "warm": warm},
			map[string]any{"forwardId": 264, "listenPort": 10015, "state": "ready", "running": true},
		}}, "files": map[string]any{}, "manage": map[string]any{"manage": true}}
		raw, _ := json.Marshal(rep)
		h.leiKwanHostIngest(58, raw)
	}
	ingest(1, time.Now())
	c = h.leiKwanRuleContext(rules, true)
	seen := 0
	for _, x := range rules {
		v := h.leiKwanRuleView(x, c, true)
		ws, _ := v["warmState"].(*lkWarmView)
		pool, _ := v["accel"].(map[string]interface{})["warmMain"].(int)
		switch {
		case x.ForwardID == 263 && pool > 0:
			if ws == nil || ws.Status != "faster" || ws.SavedMs != 24 || ws.PoolSize != pool || ws.Hops[0].From == "" || ws.Hops[0].To == "" {
				t.Fatalf("rule %d: %+v", x.ID, ws)
			}
			seen++
		case ws != nil:
			t.Fatalf("rule %d (forward %d, pool %d) got %+v", x.ID, x.ForwardID, pool, ws)
		}
	}
	if seen == 0 {
		t.Fatal("no rule on forward 263 with a pool in the fixture")
	}
	// Users: no warmState.
	uc := h.leiKwanRuleContext(rules, false)
	for _, x := range rules {
		if v := h.leiKwanRuleView(x, uc, false); v["warmState"] != nil {
			t.Fatal("user view got warmState")
		}
	}
	// Older agent (no warmMs) → none, even with the field.
	ingest(0, time.Now())
	c = h.leiKwanRuleContext(rules, true)
	for _, x := range rules {
		if v := h.leiKwanRuleView(x, c, true); v["warmState"] != nil {
			t.Fatal("old agent report produced warmState")
		}
	}
	// Stale report → none.
	ingest(1, time.Now())
	c = h.leiKwanRuleContext(rules, true)
	for k, hr := range c.rtts {
		hr.reportedAt = time.Now().Add(-10 * time.Minute).UnixMilli()
		c.rtts[k] = hr
	}
	for _, x := range rules {
		if v := h.leiKwanRuleView(x, c, true); v["warmState"] != nil {
			t.Fatal("stale report produced warmState")
		}
	}
	// Entry offline → none.
	if err := r.UpdateNodeStatus(58, 0); err != nil {
		t.Fatal(err)
	}
	c = h.leiKwanRuleContext(rules, true)
	for _, x := range rules {
		if v := h.leiKwanRuleView(x, c, true); v["warmState"] != nil {
			t.Fatal("offline entry produced warmState")
		}
	}
}
