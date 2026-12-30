package handler

import (
	"strconv"
	"testing"

	"go-backend/internal/store/model"
	"go-backend/internal/ws"
)

// Plan 451: a paused 线路机 rule whose landing node was deleted (the lifecycle
// removes an expired user's nodes 7 days after expiry) is not 不合规 — not in
// the rule list mark/count and no TG rule alert. Everything else is unchanged.
func TestLineDanglingLandingNotFlaggedWhenPaused(t *testing.T) {
	e, _ := newChainEnv(t)
	e.exec(`INSERT INTO landing_server(id, source, node_id, name, public_host, status, revision, created_time, updated_time, protocols) VALUES (50, 'native', 2, 'land', '192.0.2.2', 'active', 1, 1, 1, '["ss2022","vless_reality_vision"]')`)
	e.exec(`INSERT INTO landing_node(id, user_id, landing_server_id, name, protocol, port, inbound_tag, status, created_time, updated_time) VALUES
		(91, 7, 50, 'ss', 'ss2022', 31001, 'flvxl-91', 'active', 1, 1),
		(92, 7, 50, 'rv', 'vless_reality_vision', 31002, 'flvxl-92', 'active', 1, 1)`)
	// 800: paused, landing node 225 deleted → leftover, not flagged (prod fw 714).
	// 801: active, landing node 226 deleted → traffic to a dead target, flagged.
	// 802: paused, existing SS landing node → still flagged.
	// 803: active, existing Reality landing node → compliant.
	// 804: paused, hand-typed target (no landing node) → still flagged.
	rules := []struct {
		id, landing int64
		status      int
	}{{800, 225, 0}, {801, 226, 1}, {802, 91, 0}, {803, 92, 1}, {804, 0, 0}}
	for i, f := range rules {
		e.addForward(f.id, 7, 10)
		e.exec("INSERT INTO forward_port(forward_id, node_id, port) VALUES(?, 1, ?)", f.id, 1850+i)
		e.exec("UPDATE forward SET landing_node_id = ?, status = ?, remote_addr = '192.0.2.2:31001' WHERE id = ?", f.landing, f.status, f.id)
	}
	want := map[int64]bool{800: false, 801: true, 802: true, 803: false, 804: true}

	items, err := e.r.ListForwards()
	if err != nil {
		t.Fatal(err)
	}
	if n := e.h.decorateForwardChains(items, true); n != 3 {
		t.Fatalf("decorate count = %d, want 3", n)
	}
	for _, item := range items {
		id := asInt64(item["id"], 0)
		if got := item["lineNonCompliant"] == true; got != want[id] {
			t.Fatalf("rule %d lineNonCompliant = %v, want %v", id, got, want[id])
		}
		if item["lineMachine"] != true {
			t.Fatalf("rule %d lost lineMachine", id)
		}
	}

	// The 转发 page admin count.
	e.h.wsServer = ws.NewServer(e.r, "test")
	code, msg, data := callAs(t, e.h.forwardList, 1, 0, map[string]interface{}{})
	e.h.wsServer = nil
	if code != 0 {
		t.Fatalf("list: %d %s", code, msg)
	}
	if n := asInt64(data["lineNonCompliantCount"], -1); n != 3 {
		t.Fatalf("lineNonCompliantCount = %d, want 3", n)
	}

	// The TG rule alerts (collectForwardRuleAlerts builds its own items).
	out := map[string]ruleAlert{}
	if err := e.h.collectForwardRuleAlerts(out, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	for id, flagged := range want {
		key := "fw:" + strconv.FormatInt(id, 10) + ":line"
		if _, ok := out[key]; ok != flagged {
			t.Fatalf("alert %s present = %v, want %v (alerts %v)", key, ok, flagged, out)
		}
	}

	// Resuming the leftover rule makes it 不合规 again (its node is gone).
	e.exec("UPDATE forward SET status = 1 WHERE id = 800")
	items, err = e.r.ListForwards()
	if err != nil {
		t.Fatal(err)
	}
	if n := e.h.decorateForwardChains(items, true); n != 4 {
		t.Fatalf("after resume count = %d, want 4", n)
	}
}

func TestPausedOnDeletedLanding(t *testing.T) {
	protocols := map[int64]string{91: "ss2022", 92: "vless_reality_vision"}
	for _, c := range []struct {
		f    model.Forward
		want bool
	}{
		{model.Forward{LandingNodeID: 225, Status: 0}, true},
		{model.Forward{LandingNodeID: 225, Status: 1}, false},
		{model.Forward{LandingNodeID: 91, Status: 0}, false},
		{model.Forward{LandingNodeID: 0, Status: 0}, false},
	} {
		if got := pausedOnDeletedLanding(c.f, protocols); got != c.want {
			t.Fatalf("%+v: got %v, want %v", c.f, got, c.want)
		}
	}
}
