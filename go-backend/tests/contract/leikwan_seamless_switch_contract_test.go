package contract_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

// Plan 376 — 换主入口 without a break, through the API (SQLite + PostgreSQL):
// alice's clients dial her fixed entry name (plan 370). After 百度云广州 →
// 阿里广州 and the DNS confirm, the old entry stays open (watched) until her
// ports there saw no new connection for 5 min, then drains (new
// connections refused, established kept) until none is left, then closes;
// a client still dialing the closed entry shows as a red ⚠ attempt; the
// grant views (admin + the user's own) carry 「流量正在走」 / old entries /
// attempts; an old agent gets the old block instead of a drain.

func TestLeiKwanSeamlessSwitchContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) { leiKwanSeamlessSwitchFlow(t, dialect) })
	}
}

// lkReport376 is an agent report of a drain-capable (drain = 1) or old
// (drain = 0) agent with the given counters.
func lkReport376(drain int, epoch string, newC map[int]int64, bytes map[int]int64, blocked, drained []int, live map[int]int) json.RawMessage {
	tr := map[string]interface{}{"epoch": epoch, "ports": map[string][2]int64{}, "new": map[string]int64{}}
	for p, n := range newC {
		tr["new"].(map[string]int64)[fmt.Sprint(p)] = n
	}
	for p, b := range bytes {
		tr["ports"].(map[string][2]int64)[fmt.Sprint(p)] = [2]int64{b / 4, b - b/4}
	}
	if blocked != nil {
		tr["blocked"] = blocked
	}
	if drained != nil {
		tr["drained"] = drained
	}
	if live != nil {
		lv := map[string]int{}
		for p, n := range live {
			lv[fmt.Sprint(p)] = n
		}
		tr["live"] = lv
	}
	raw, _ := json.Marshal(map[string]interface{}{"v": 1, "at": time.Now().UnixMilli(),
		"state": map[string]interface{}{"drain": drain, "forwards": []interface{}{}}, "files": map[string]interface{}{},
		"manage": map[string]interface{}{"manage": false, "rev": 0, "force": 0}, "traffic": tr})
	return raw
}

func leiKwanSeamlessSwitchFlow(t *testing.T, dialect string) {
	e := newLKLineEnv(t, dialect)
	db := e.r.DB()
	e.must(db.Model(&model.LandingNode{}).Where("id IN ?", []int64{501, 502, 503}).Updates(map[string]interface{}{"server_key": "MTIzNDU2Nzg5MDEyMzQ1Ng==", "user_key": "YWJjZGVmZ2hpamtsbW5vcA=="}).Error)
	e.ok("/api/v1/leikwan/import/apply", e.admin, map[string]interface{}{"confirmed": true})
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 58, "backupLine": false})
	e.fake.Mu.Lock()
	e.fake.Options.ForwardLimit = 12
	e.fake.Mu.Unlock()
	e.fakeLimitRefresh()
	lineID := num(e.lineByName("利群·广港")["id"])
	ra := e.ok("/api/v1/leikwan-rule/create", e.user, map[string]interface{}{"lineId": lineID, "name": "我的广港", "landingNodeId": 501, "requestId": "req-376-a"})["rule"].(map[string]interface{})
	var xa model.LeiKwanRule
	e.must(db.First(&xa, num(ra["id"])).Error)
	pa := xa.ListenPort
	global := map[string]interface{}{"holdS": 30, "leaseSettleS": 30, "grace": "switch", "returnCheckS": 2.5, "ioError": "record", "coalesce": "off", "entryLock": true}
	e.ok("/api/v1/leikwan/setting/save", e.admin, map[string]interface{}{"global": global})
	// Her fixed name is handed out and answers 百度云广州 (plan 370).
	now := time.Now()
	e.must(db.Create(&model.LeiKwanEntryDomain{UserID: 2, Label: "lab376a", Domain: "lab376a.imgamer.top", RecordID: "rec376", RecordType: "CNAME",
		Target: "baidu-gz.imgamer.top", TargetNodeID: 58, DNSTarget: "baidu-gz.imgamer.top", DNSNodeID: 58, State: "active", Status: "synced",
		ReadyAt: now.UnixMilli(), CreatedTime: now.UnixMilli()}).Error)
	// Drain-capable agents on 百度云广州 / 阿里广州, an old one on 火山上海.
	ep58, ep60 := "e58", "e60"
	at := now.Add(-40 * time.Minute)
	e.h.IngestLeiKwanHostReportAt(58, lkReport376(1, ep58, map[int]int64{pa: 10}, map[int]int64{pa: 0}, nil, nil, nil), at)
	e.h.IngestLeiKwanHostReportAt(60, lkReport376(1, ep60, map[int]int64{pa: 0}, map[int]int64{pa: 0}, []int{pa}, nil, nil), at)
	e.h.IngestLeiKwanHostReportAt(61, lkReport376(0, "e61", nil, nil, []int{pa}, nil, nil), at)
	ports := func(node int64) (block, drain, watch map[int]bool) {
		t.Helper()
		b, d, w, err := e.h.LeiKwanHostSyncPorts(node)
		e.must(err)
		set := func(l []int) map[int]bool {
			m := map[int]bool{}
			for _, p := range l {
				m[p] = true
			}
			return m
		}
		return set(b), set(d), set(w)
	}
	grantOf := func() model.LeiKwanGrant {
		t.Helper()
		var g model.LeiKwanGrant
		e.must(db.Where("user_id = ?", 2).First(&g).Error)
		return g
	}
	adminGrant := func() map[string]interface{} {
		t.Helper()
		for _, it := range e.ok("/api/v1/leikwan/grant/list", e.admin, map[string]interface{}{})["grants"].([]interface{}) {
			if g := it.(map[string]interface{}); num(g["userId"]) == 2 {
				return g
			}
		}
		t.Fatal("alice grant missing")
		return nil
	}
	userGrant := func() map[string]interface{} {
		t.Helper()
		return e.ok("/api/v1/leikwan-rule/list", e.user, map[string]interface{}{})["grant"].(map[string]interface{})
	}

	// --- 换主入口 百度云广州 → 阿里广州; the name answers 阿里广州 30 min ago ---
	e.ok("/api/v1/leikwan/grant/save", e.admin, map[string]interface{}{"userId": 2, "mainEntryNodeId": 60, "backupLine": false})
	if g := grantOf(); g.PrevEntryNodeID != 58 || g.EntryDNSWait != 1 || g.EntryDrains != "" {
		t.Fatalf("after the change: %+v", g)
	}
	confirm := now.Add(-30 * time.Minute)
	if ok, err := e.r.ReleaseLeiKwanEntryDNSWait(2, 60, confirm.UnixMilli()); err != nil || !ok {
		t.Fatalf("release %v %v", ok, err)
	}
	b, d, w := ports(58)
	if b[pa] || d[pa] || !w[pa] {
		t.Fatalf("open: 58 must be open and watched: %v %v %v", b, d, w)
	}
	if b, _, _ := ports(61); !b[pa] {
		t.Fatal("火山上海 (old agent) must block")
	}
	gr := adminGrant()["grace"].(map[string]interface{})
	if gr["byTraffic"] != true || num(gr["until"]) != 0 || gr["drainNext"] != true || num(gr["capAt"]) != confirm.Add(2*time.Hour).UnixMilli() {
		t.Fatalf("grace view (by traffic): %+v", gr)
	}

	// A stale client opens connections on 58 until 12 min ago; traffic flows
	// on 阿里广州 now.
	for m := 30; m >= 0; m-- {
		t0 := now.Add(-time.Duration(m) * time.Minute)
		n := int64(10 + (30-m)*2)
		if m < 12 {
			n = 10 + 18*2
		}
		e.h.IngestLeiKwanHostReportAt(58, lkReport376(1, ep58, map[int]int64{pa: n}, map[int]int64{pa: int64(30-m) * 1000}, nil, nil, map[int]int{pa: 1}), t0)
		e.h.IngestLeiKwanHostReportAt(60, lkReport376(1, ep60, map[int]int64{pa: int64(30 - m)}, map[int]int64{pa: int64(30-m) * 80_000}, nil, nil, nil), t0)
		if m == 13 && e.h.LeiKwanLightPassAt(t0.Add(time.Second)) {
			t.Fatal("open ended while new connections came in")
		}
	}
	live := adminGrant()["live"].(map[string]interface{})
	tr := live["traffic"].([]interface{})
	if live["known"] != true || len(tr) != 2 || tr[0].(map[string]interface{})["name"] != "阿里广州" || tr[0].(map[string]interface{})["main"] != true {
		t.Fatalf("流量正在走: %+v", live)
	}
	old := live["old"].([]interface{})[0].(map[string]interface{})
	if old["phase"] != "open" || old["name"] != "百度云广州" || num(old["conns"]) != 1 || old["byTraffic"] != true || num(old["lastNew"]) == 0 {
		t.Fatalf("old entry open: %+v", old)
	}
	// 12 min quiet ≥ 5 → draining.
	if !e.h.LeiKwanLightPassAt(now.Add(time.Second)) {
		t.Fatal("open → draining did not happen")
	}
	g := grantOf()
	if g.PrevEntryNodeID != 0 || g.EntryDrains == "" {
		t.Fatalf("draining grant: %+v", g)
	}
	if b, d, w := ports(58); b[pa] || !d[pa] || w[pa] {
		t.Fatalf("draining: 58 must drain only: %v %v %v", b, d, w)
	}
	// The drain went to the agent; it still counts 1 established connection.
	e.h.IngestLeiKwanHostReportAt(58, lkReport376(1, ep58, map[int]int64{pa: 46}, map[int]int64{pa: 31_000}, nil, []int{pa}, map[int]int{pa: 1}), now.Add(5*time.Second))
	if e.h.LeiKwanLightPassAt(now.Add(6 * time.Second)) {
		t.Fatal("drain closed with a connection left")
	}
	ug := userGrant()
	if ug["grace"] != nil {
		t.Fatalf("user grace while draining: %+v", ug["grace"])
	}
	uo := ug["live"].(map[string]interface{})["old"].([]interface{})[0].(map[string]interface{})
	if uo["phase"] != "draining" || num(uo["conns"]) != 1 || uo["name"] != "百度云广州" {
		t.Fatalf("user view draining: %+v", uo)
	}
	// An old agent on 58 would get the block instead of the drain.
	e.h.IngestLeiKwanHostReportAt(58, lkReport376(0, ep58, map[int]int64{pa: 46}, nil, nil, []int{pa}, nil), now.Add(7*time.Second))
	if b, d, _ := ports(58); !b[pa] || d[pa] {
		t.Fatalf("old agent while draining: %v %v", b, d)
	}
	e.h.IngestLeiKwanHostReportAt(58, lkReport376(1, ep58, map[int]int64{pa: 46}, map[int]int64{pa: 31_000}, nil, []int{pa}, map[int]int{pa: 1}), now.Add(8*time.Second))

	// The last connection ends → closed; the stale client keeps dialing 58.
	e.h.IngestLeiKwanHostReportAt(58, lkReport376(1, ep58, map[int]int64{pa: 46}, map[int]int64{pa: 31_000}, nil, []int{pa}, map[int]int{pa: 0}), now.Add(10*time.Second))
	if !e.h.LeiKwanLightPassAt(now.Add(11 * time.Second)) {
		t.Fatal("drain did not close with 0 connections")
	}
	if g := grantOf(); g.PrevEntryNodeID != 0 || g.EntryDrains != "" {
		t.Fatalf("closed grant: %+v", g)
	}
	if b, d, w := ports(58); !b[pa] || d[pa] || w[pa] {
		t.Fatalf("closed: 58 must block: %v %v %v", b, d, w)
	}
	for i, n := range []int64{46, 52, 60} {
		e.h.IngestLeiKwanHostReportAt(58, lkReport376(1, ep58, map[int]int64{pa: n}, map[int]int64{pa: 31_000}, []int{pa}, nil, nil), now.Add(time.Duration(20+i*30)*time.Second))
	}
	att := userGrant()["live"].(map[string]interface{})["attempts"].([]interface{})
	if len(att) != 1 || att[0].(map[string]interface{})["name"] != "百度云广州" || num(att[0].(map[string]interface{})["count"]) != 14 {
		t.Fatalf("red ⚠ attempts: %+v", att)
	}
	if a := adminGrant()["live"].(map[string]interface{})["attempts"].([]interface{}); len(a) != 1 {
		t.Fatalf("admin attempts: %+v", a)
	}
	// Grant list JSON keeps the plan 364/370 grace keys for old clients.
	if !reflect.DeepEqual(adminGrant()["grace"], nil) {
		t.Fatalf("grace after close: %+v", adminGrant()["grace"])
	}
}
