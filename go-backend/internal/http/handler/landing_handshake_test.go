package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// Plan 422: a Reality node's own guard (handshake) bytes join the node's
// bill. The tests below pin the counter rules, the totals they reach and that
// an own-landing rule is still charged once (≈ the entry counter).

func hsNode(t *testing.T, e *flowTestEnv, id int64) model.LandingNode {
	t.Helper()
	var n model.LandingNode
	if err := e.r.DB().First(&n, id).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func hsCounter(epoch string, up, down int64, tag string, gUp, gDown int64) repo.LandingCounter {
	return repo.LandingCounter{ID: 1, NodeID: 2, InboundTag: "flvxl-1", Epoch: epoch, UpBytes: up, DownBytes: down, GuardTag: tag, GuardUpBytes: gUp, GuardDownBytes: gDown}
}

func hsReport(t *testing.T, e *flowTestEnv, c repo.LandingCounter) {
	t.Helper()
	if _, err := e.h.commitFlowWithLanding(2, nil, []repo.LandingCounter{c}); err != nil {
		t.Fatal(err)
	}
}

// TestLandingHandshakeOwnLandingRuleBilledOnce is the ns-pccly case: an entry
// rule (双向 ×2) to the user's own Reality landing. The entry counts every
// byte incl. the handshake; the landing inbound counts only after the
// handshake, its guard the handshake. User total = the rule's bill, exactly
// once; before plan 422 it was short by the handshake.
func TestLandingHandshakeOwnLandingRuleBilledOnce(t *testing.T) {
	for _, withHS := range []bool{false, true} {
		t.Run(fmt.Sprint("handshake=", withHS), func(t *testing.T) {
			e := newFlowTestEnv(t)
			e.addUser(2)
			e.addTunnel(1, 2, 1)
			e.addUserTunnel(10, 2, 1)
			e.addForward(20, 2, 1)
			seedHandlerLanding(t, e, 2, 2, 1)
			e.exec("UPDATE landing_node SET protocol='vless_reality_vision' WHERE id=1")
			e.exec("UPDATE forward SET landing_node_id=1 WHERE id=20")
			tag := ""
			if withHS {
				tag = "flvxg-30998"
			}
			// Rollout: the first report is only a baseline (the shared guard's
			// earlier bytes are not this node's and never back-billed).
			hsReport(t, e, hsCounter("100", 0, 0, tag, 5000, 9000))
			e.expectFlows("user", 2, 0, 0)
			// One busy minute: 1 000 ↑ / 11 000 ↓ handshake + 3 000 ↑ / 20 000 ↓ data.
			if _, err := e.h.commitFlowItems(1, []flowItem{{N: "20_2_10_tcp", D: 4000, U: 31000}}); err != nil { // D = client upload (in_flow)
				t.Fatal(err)
			}
			hsReport(t, e, hsCounter("100", 3000, 20000, tag, 6000, 20000))
			e.expectFlows("forward", 20, 8000, 62000)
			wantIn, wantOut := int64(8000), int64(62000)
			if !withHS {
				wantIn, wantOut = 6000, 40000 // the old gap: handshake unbilled
			}
			e.expectFlows("user", 2, wantIn, wantOut)
			if got := e.monthlyQuotaUsed(2); got != wantIn+wantOut {
				t.Fatalf("quota %d want %d", got, wantIn+wantOut)
			}
			if got := e.serverQuotaUsed(2, "node", 2); got != wantIn+wantOut {
				t.Fatalf("landing server quota %d want %d", got, wantIn+wantOut)
			}
			var daily model.TrafficDaily
			e.r.DB().Where("user_id=2 AND server_kind=?", repo.TrafficKindTotal).First(&daily)
			if daily.InBytes != wantIn || daily.OutBytes != wantOut {
				t.Fatalf("traffic_daily %+v want %d/%d", daily, wantIn, wantOut)
			}
			n := hsNode(t, e, 1)
			if !withHS {
				if n.HandshakeBilledIn != 0 || n.HandshakeTag != "" || n.BilledIn != 6000 {
					t.Fatalf("node %+v", n)
				}
				return
			}
			if n.UpBytes != 4000 || n.DownBytes != 31000 || n.BilledIn != 8000 || n.BilledOut != 62000 {
				t.Fatalf("node totals %+v", n)
			}
			if n.HandshakeUpBytes != 1000 || n.HandshakeDownBytes != 11000 || n.HandshakeBilledIn != 2000 || n.HandshakeBilledOut != 22000 || n.HandshakeTag != tag {
				t.Fatalf("node handshake %+v", n)
			}
			// Idempotent: the same cumulative report again bills nothing.
			hsReport(t, e, hsCounter("100", 3000, 20000, tag, 6000, 20000))
			e.expectFlows("user", 2, 8000, 62000)
		})
	}
}

// TestLandingHandshakeDirectUse: a client straight on the landing (no rule):
// the user pays the node's data + handshake.
func TestLandingHandshakeDirectUse(t *testing.T) {
	e := newFlowTestEnv(t)
	e.addUser(2)
	seedHandlerLanding(t, e, 2, 1, 1.5) // flow mode 1, ratio 1.5
	hsReport(t, e, hsCounter("100", 0, 0, "flvxg-30001", 0, 0))
	hsReport(t, e, hsCounter("100", 100, 1000, "flvxg-30001", 10, 200))
	// billed = int(bytes × 1.5) × 1 per direction.
	e.expectFlows("user", 2, 165, 1800)
	n := hsNode(t, e, 1)
	if n.HandshakeBilledIn != 15 || n.HandshakeBilledOut != 300 || n.HandshakeUpBytes != 10 || n.HandshakeDownBytes != 200 {
		t.Fatalf("node %+v", n)
	}
}

// TestLandingHandshakeCounterRules walks the baseline / epoch / tag rules.
func TestLandingHandshakeCounterRules(t *testing.T) {
	e := newFlowTestEnv(t)
	e.addUser(2)
	seedHandlerLanding(t, e, 2, 1, 1)
	type want struct{ in, out, hsIn, hsOut int64 }
	check := func(step string, w want) {
		t.Helper()
		n := hsNode(t, e, 1)
		if n.BilledIn != w.in || n.BilledOut != w.out || n.HandshakeBilledIn != w.hsIn || n.HandshakeBilledOut != w.hsOut {
			t.Fatalf("%s: billed %d/%d hs %d/%d, want %+v", step, n.BilledIn, n.BilledOut, n.HandshakeBilledIn, n.HandshakeBilledOut, w)
		}
	}
	hsReport(t, e, hsCounter("100", 10, 10, "", 0, 0))
	check("no guard", want{10, 10, 0, 0})
	hsReport(t, e, hsCounter("100", 10, 10, "flvxg-1", 1000, 1000))
	check("first tag = baseline", want{10, 10, 0, 0})
	hsReport(t, e, hsCounter("100", 20, 30, "flvxg-1", 1100, 1500))
	check("increase", want{120, 530, 100, 500})
	hsReport(t, e, hsCounter("100", 20, 30, "flvxg-2", 50000, 50000))
	check("port moved = baseline", want{120, 530, 100, 500})
	hsReport(t, e, hsCounter("100", 20, 30, "flvxg-2", 50010, 50020))
	check("increase on the new tag", want{130, 550, 110, 520})
	hsReport(t, e, hsCounter("200", 5, 5, "flvxg-2", 30, 40))
	check("new Core epoch = whole counter", want{165, 595, 140, 560})
	hsReport(t, e, hsCounter("100", 999, 999, "flvxg-2", 99999, 99999))
	check("older epoch ignored", want{165, 595, 140, 560})
	hsReport(t, e, hsCounter("200", 5, 5, "flvxg-2", 20, 20))
	check("guard went backwards = baseline", want{165, 595, 140, 560})
	hsReport(t, e, hsCounter("200", 5, 5, "flvxg-2", 25, 30))
	check("after re-baseline", want{170, 605, 145, 570})
	hsReport(t, e, hsCounter("200", 6, 6, "", 0, 0))
	check("guard gone", want{171, 606, 145, 570})
	if n := hsNode(t, e, 1); n.HandshakeTag != "" || n.HandshakeLastSeenUp != 0 {
		t.Fatalf("baseline kept without a guard: %+v", n)
	}
	hsReport(t, e, hsCounter("200", 6, 6, "flvxg-2", 60, 60))
	check("guard back = baseline", want{171, 606, 145, 570})
	// Node counters going backwards (same epoch) skip the whole report.
	hsReport(t, e, hsCounter("200", 1, 1, "flvxg-2", 70, 70))
	check("node reset skipped", want{171, 606, 145, 570})
	// A negative guard counter is rejected like a negative node counter.
	if _, err := e.h.commitFlowWithLanding(2, nil, []repo.LandingCounter{hsCounter("200", 6, 6, "flvxg-2", -1, 0)}); err == nil {
		t.Fatal("negative guard counter accepted")
	}
	// Lifetime raw handshake: 100+10+30 ↑ / 500+20+40 ↓ (+5/+10 after re-baseline).
	if n := hsNode(t, e, 1); n.HandshakeUpBytes != 145 || n.HandshakeDownBytes != 570 {
		t.Fatalf("raw handshake %+v", n)
	}
}

// TestLandingHandshakePeriodReset: the period part resets with BilledIn/Out
// (new period, admin reset); the raw lifetime part stays.
func TestLandingHandshakePeriodReset(t *testing.T) {
	e := newFlowTestEnv(t)
	e.addUser(2)
	seedHandlerLanding(t, e, 2, 1, 1)
	hsReport(t, e, hsCounter("100", 0, 0, "flvxg-1", 0, 0))
	hsReport(t, e, hsCounter("100", 0, 0, "flvxg-1", 7, 9))
	e.exec("UPDATE landing_node SET period_key=1 WHERE id=1")
	e.exec("UPDATE user SET flow_reset_time=15 WHERE id=2")
	if _, err := e.r.ReconcileLandingPolicy(time.Now()); err != nil {
		t.Fatal(err)
	}
	n := hsNode(t, e, 1)
	if n.BilledIn != 0 || n.HandshakeBilledIn != 0 || n.HandshakeBilledOut != 0 || n.HandshakeUpBytes != 7 || n.HandshakeDownBytes != 9 {
		t.Fatalf("after period change %+v", n)
	}
	hsReport(t, e, hsCounter("100", 0, 0, "flvxg-1", 8, 10))
	if n = hsNode(t, e, 1); n.HandshakeBilledIn != 1 || n.HandshakeBilledOut != 1 {
		t.Fatalf("new period %+v", n)
	}
}

// TestLandingHandshakeColumnsWritten: a forgotten baseline and a period
// reset are stored even when the node bills no handshake in that report
// (columns are written whenever they change, not only while non-zero).
func TestLandingHandshakeColumnsWritten(t *testing.T) {
	e := newFlowTestEnv(t)
	e.addUser(2)
	seedHandlerLanding(t, e, 2, 1, 1)
	hsReport(t, e, hsCounter("100", 0, 0, "flvxg-1", 50, 50))
	if n := hsNode(t, e, 1); n.HandshakeTag != "flvxg-1" || n.HandshakeLastSeenUp != 50 || n.HandshakeBilledIn != 0 {
		t.Fatalf("baseline not stored: %+v", n)
	}
	// The guard goes away while nothing was billed yet: the baseline must
	// be forgotten in the row too, so its return is a new baseline.
	hsReport(t, e, hsCounter("100", 0, 0, "", 0, 0))
	if n := hsNode(t, e, 1); n.HandshakeTag != "" || n.HandshakeLastSeenUp != 0 {
		t.Fatalf("baseline kept in the row: %+v", n)
	}
	hsReport(t, e, hsCounter("100", 0, 0, "flvxg-1", 90, 90))
	if n := hsNode(t, e, 1); n.HandshakeBilledIn != 0 || n.HandshakeBilledOut != 0 || n.HandshakeLastSeenUp != 90 {
		t.Fatalf("gap billed after the guard came back: %+v", n)
	}
	hsReport(t, e, hsCounter("100", 0, 0, "flvxg-1", 95, 99))
	if n := hsNode(t, e, 1); n.HandshakeBilledIn != 5 || n.HandshakeBilledOut != 9 {
		t.Fatalf("increase %+v", n)
	}
	// New period, then a report without a guard: the period part is reset in
	// the row (the ⓘ must not show last period's handshake as this period's).
	e.exec("UPDATE landing_node SET period_key=1 WHERE id=1")
	hsReport(t, e, hsCounter("100", 1, 1, "", 0, 0))
	if n := hsNode(t, e, 1); n.HandshakeBilledIn != 0 || n.HandshakeBilledOut != 0 || n.HandshakeUpBytes != 5 || n.BilledIn != 1 {
		t.Fatalf("period reset not stored: %+v", n)
	}
	hs, err := e.r.UserHandshakeTotals(map[int64]int64{2: 1}, time.Now())
	if err != nil || len(hs) != 0 {
		t.Fatalf("stale handshake shown: %v %v", hs, err)
	}
}

func hsUserCall(t *testing.T, e *flowTestEnv, admin bool, path string) map[string]interface{} {
	t.Helper()
	req := httptest.NewRequest("POST", path, bytes.NewReader([]byte(`{}`)))
	claims := auth.Claims{Sub: "2", RoleID: 1}
	if admin {
		claims = auth.Claims{Sub: "1", RoleID: 0}
	}
	req = req.WithContext(context.WithValue(req.Context(), middleware.ClaimsContextKey, claims))
	w := httptest.NewRecorder()
	if admin {
		e.h.userList(w, req)
	} else {
		e.h.userPackage(w, req)
	}
	var out map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out["code"] != float64(0) {
		t.Fatalf("%s: %v %s", path, err, w.Body.String())
	}
	return out
}

// TestLandingHandshakeViews: the ⓘ numbers in 主页 (/user/package), the admin
// user list, node and server views; absent while there is no handshake.
func TestLandingHandshakeViews(t *testing.T) {
	e := newFlowTestEnv(t)
	e.addUser(2)
	e.addUser(3)
	seedHandlerLanding(t, e, 2, 2, 1)
	info := func() map[string]interface{} {
		return hsUserCall(t, e, false, "/api/v1/user/package")["data"].(map[string]interface{})["userInfo"].(map[string]interface{})
	}
	listed := func(id int64) map[string]interface{} {
		for _, it := range hsUserCall(t, e, true, "/api/v1/user/list")["data"].([]interface{}) {
			if m := it.(map[string]interface{}); m["id"] == float64(id) {
				return m
			}
		}
		t.Fatalf("user %d not listed", id)
		return nil
	}
	hsReport(t, e, hsCounter("100", 50, 60, "", 0, 0))
	if _, ok := info()["handshakeIn"]; ok {
		t.Fatal("handshake shown without any")
	}
	if _, ok := listed(2)["handshakeIn"]; ok {
		t.Fatal("handshake listed without any")
	}
	nodeJSON, _ := json.Marshal(hsNode(t, e, 1))
	if strings.Contains(string(nodeJSON), "handshake") {
		t.Fatalf("node JSON changed without handshake: %s", nodeJSON)
	}
	hsReport(t, e, hsCounter("100", 50, 60, "flvxg-1", 0, 0))
	hsReport(t, e, hsCounter("100", 60, 80, "flvxg-1", 4, 6))
	if u := info(); u["handshakeIn"] != float64(8) || u["handshakeOut"] != float64(12) || u["inFlow"] != float64(128) || u["outFlow"] != float64(172) {
		t.Fatalf("package userInfo %v", u)
	}
	if u := listed(2); u["handshakeIn"] != float64(8) || u["handshakeOut"] != float64(12) {
		t.Fatalf("user list %v", u)
	}
	if _, ok := listed(3)["handshakeIn"]; ok {
		t.Fatal("other user got handshake")
	}
	nodeJSON, _ = json.Marshal(hsNode(t, e, 1))
	if !strings.Contains(string(nodeJSON), `"handshakeUpBytes":4,"handshakeDownBytes":6,"handshakeBilledIn":8,"handshakeBilledOut":12`) || strings.Contains(string(nodeJSON), "handshakeTag") {
		t.Fatalf("node JSON %s", nodeJSON)
	}
	s, _ := e.r.GetLandingServer(1)
	all, _ := e.r.ListLandingNodes(0, true)
	stats := landingServerStatsByID(all, map[int64]*model.LandingServer{1: s})
	if st := stats[1]; st.handshakeIn != 8 || st.handshakeOut != 12 || st.billed != 300 {
		t.Fatalf("server stats %+v", st)
	}
	// An admin flow reset of the user (total → 0) never shows more handshake
	// than the total.
	e.exec("UPDATE user SET in_flow=3, out_flow=0 WHERE id=2")
	if u := info(); u["handshakeIn"] != float64(3) {
		t.Fatalf("capped %v", u)
	} else if _, ok := u["handshakeOut"]; !ok {
		t.Fatalf("pair must stay together %v", u)
	}
}

// TestLandingGuardPerNodePorts: an agent with landing_guard 4 gets one guard
// port per landing node (chain copies grouped apart); the first node of a
// shared group keeps its port; an older agent regroups.
func TestLandingGuardPerNodePorts(t *testing.T) {
	e := newFlowTestEnv(t)
	guardSeed(t, e)
	agent := egressAgent(t, e, true)
	if _, err := e.h.syncLandingServer(1); err != nil {
		t.Fatal(err)
	}
	chainTag := fmt.Sprintf("flvxl-%d", model.ChainAgentIDBase+1)
	shared := desiredGuardPorts(agent.payloads[len(agent.payloads)-1])
	revShared := payloadRevision(t, agent.payloads[len(agent.payloads)-1])
	if shared["flvxl-1"] != 30010 || shared["flvxl-2"] != 30010 || shared[chainTag] != 30010 || shared["flvxl-3"] != 30009 {
		t.Fatalf("shared ports = %v", shared)
	}
	e.exec("UPDATE node SET landing_guard=? WHERE id=2", repo.LandingGuardPerNodeVersion)
	if _, err := e.h.syncLandingServer(1); err != nil {
		t.Fatal(err)
	}
	got := desiredGuardPorts(agent.payloads[len(agent.payloads)-1])
	// Node 1 (first of its group) and node 3 keep theirs; node 2 and the
	// chain copy move to new ports from the top of the range.
	if got["flvxl-1"] != 30010 || got["flvxl-3"] != 30009 || got["flvxl-2"] != 30008 || got[chainTag] != 30007 || len(got) != 4 {
		t.Fatalf("per-node ports = %v", got)
	}
	// Plan 424: same plan, new guard ports → a new revision (the agent
	// refuses a reused revision with different content).
	revPerNode := payloadRevision(t, agent.payloads[len(agent.payloads)-1])
	if revPerNode <= revShared {
		t.Fatalf("per-node switch kept revision %d (shared %d)", revPerNode, revShared)
	}
	rev, _ := e.r.GetLandingServer(1)
	if _, err := e.h.syncLandingServer(1); err != nil {
		t.Fatal(err)
	}
	if again := desiredGuardPorts(agent.payloads[len(agent.payloads)-1]); fmt.Sprint(again) != fmt.Sprint(got) {
		t.Fatalf("per-node ports moved: %v → %v", got, again)
	}
	if after, _ := e.r.GetLandingServer(1); after.Revision != rev.Revision {
		t.Fatalf("steady sync bumped revision %d→%d", rev.Revision, after.Revision)
	}
	for _, p := range []int{30007, 30008} {
		if used, err := e.r.LandingPortInUse(2, p); err != nil || !used {
			t.Fatalf("guard port %d not reserved: %v %v", p, used, err)
		}
	}
	n, err := e.r.CreateLandingNode(1, 1, "new", "vless_reality_vision", true)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if n.Port >= 30007 {
		t.Fatalf("new node got a guard port %d", n.Port)
	}
	if _, err := e.h.syncLandingServer(1); err != nil {
		t.Fatal(err)
	}
	got = desiredGuardPorts(agent.payloads[len(agent.payloads)-1])
	if got[n.InboundTag] != 30006 {
		t.Fatalf("new node's own guard = %v", got)
	}
	// Rollback to an older agent: back to one port per group.
	e.exec("UPDATE node SET landing_guard=3 WHERE id=2")
	if _, err := e.h.syncLandingServer(1); err != nil {
		t.Fatal(err)
	}
	back := desiredGuardPorts(agent.payloads[len(agent.payloads)-1])
	if back["flvxl-1"] != 30010 || back["flvxl-2"] != 30010 || back[chainTag] != 30010 || back[n.InboundTag] != 30010 || back["flvxl-3"] != 30009 {
		t.Fatalf("regrouped ports = %v", back)
	}
	revNew := payloadRevision(t, agent.payloads[len(agent.payloads)-2])
	if revBack := payloadRevision(t, agent.payloads[len(agent.payloads)-1]); revBack <= revNew {
		t.Fatalf("rollback regroup kept revision %d (before %d)", revBack, revNew)
	}
	e.h.egressSyncWG.Wait()
}

// TestLandingHandshakeRepoDialects runs the new columns, the per-node guard
// allocation and the grouped handshake query on SQLite and PostgreSQL.
func TestLandingHandshakeRepoDialects(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := sharedLandingTestRepo(t, dialect)
			now := time.Now()
			period := repo.LandingPeriodKey(1, now)
			for _, v := range []interface{}{
				&model.Node{ID: 2, Name: "n", Secret: "s", ServerIP: "127.0.0.1", Port: "1000-2000", CreatedTime: 1, Status: 1},
				&model.LandingServer{ID: 1, NodeID: 2, Source: "native", Name: "landing", PublicHost: "203.0.113.2", PortMin: 30000, PortMax: 30010, FlowType: 2, TrafficRatio: 1, Status: "active", Protocols: `["vless_reality_vision"]`, RealityDest: "a.example:443", RealityServerNames: `["a.example"]`},
				&model.LandingNode{ID: 1, UserID: 1, LandingServerID: 1, Name: "r1", Protocol: "vless_reality_vision", Port: 30001, InboundTag: "flvxl-1", Status: "active", Dest: "a.example:443", ServerNames: `["a.example"]`, PeriodKey: period, HandshakeBilledIn: 5, HandshakeBilledOut: 7},
				&model.LandingNode{ID: 2, UserID: 1, LandingServerID: 1, Name: "r2", Protocol: "vless_reality_vision", Port: 30002, InboundTag: "flvxl-2", Status: "active", Dest: "a.example:443", ServerNames: `["a.example"]`, PeriodKey: period, HandshakeBilledIn: 1 << 40, HandshakeBilledOut: 3},
				&model.LandingNode{ID: 3, UserID: 1, LandingServerID: 1, Name: "old", Protocol: "vless_reality_vision", Port: 30003, InboundTag: "flvxl-3", Status: "active", Dest: "a.example:443", ServerNames: `["a.example"]`, PeriodKey: 1, HandshakeBilledIn: 100, HandshakeBilledOut: 100},
			} {
				if err := r.DB().Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}
			ports, warnings, err := r.EnsureLandingGuardPorts(1, true)
			if err != nil || len(warnings) != 0 || ports["flvxl-1"] != 30010 || ports["flvxl-2"] != 30009 || ports["flvxl-3"] != 30008 {
				t.Fatalf("per-node ports %v %v %v", ports, warnings, err)
			}
			if again, _, _ := r.EnsureLandingGuardPorts(1, true); fmt.Sprint(again) != fmt.Sprint(ports) {
				t.Fatalf("not stable: %v → %v", ports, again)
			}
			totals, err := r.UserHandshakeTotals(map[int64]int64{1: 1, 9: 1}, now)
			if err != nil || len(totals) != 1 || totals[1].In != 5+(1<<40) || totals[1].Out != 10 {
				t.Fatalf("totals %v %v", totals, err)
			}
		})
	}
}

// payloadRevision: the revision of one ApplyLandingDesired payload sent to the fake agent.
func payloadRevision(t *testing.T, payload map[string]interface{}) int64 {
	t.Helper()
	switch v := payload["revision"].(type) {
	case int64:
		return v
	case float64:
		return int64(v)
	case int:
		return int64(v)
	}
	t.Fatalf("payload revision %T %v", payload["revision"], payload["revision"])
	return 0
}
