package handler

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strconv"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// Plan 376 fixture on top of plan 364's: 百度云广州 58 and 阿里广州 60 run a
// drain-capable agent (火山上海 61 an old one), alice (user 2, port 20001
// held, 20002 「所有利群入口都可用」) moved 58 → 60 and her clients dial her
// fixed entry name.
func lkDrainFixture(t *testing.T, changedAt time.Time) (*Handler, *repo.Repository) {
	t.Helper()
	h, r := lkGraceFixture(t)
	for _, n := range []int64{58, 60} {
		lkSetDrainAgent(t, r, n, 1)
	}
	lkSetDrainAgent(t, r, 61, 0)
	lkNamed(t, r, 2)
	lkGraceSet(t, r, changedAt.UnixMilli())
	return h, r
}

func lkSetDrainAgent(t *testing.T, r *repo.Repository, node int64, drain int) {
	t.Helper()
	if _, err := r.EnsureLeiKwanHost(node); err != nil {
		t.Fatal(err)
	}
	if err := r.SaveLeiKwanHostReport(node, `{"v":1,"at":1,"state":{"drain":`+strconv.Itoa(drain)+`,"forwards":[]},"files":{},"manage":{"manage":false,"rev":0,"force":0}}`, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
}

func lkNamed(t *testing.T, r *repo.Repository, user int64) {
	t.Helper()
	now := time.Now().UnixMilli()
	d := model.LeiKwanEntryDomain{UserID: user, Label: "lab" + strconv.FormatInt(user, 10), Domain: "lab" + strconv.FormatInt(user, 10) + ".imgamer.top",
		RecordID: "rec", RecordType: "CNAME", State: model.LeiKwanEntryDomainActive, Status: "synced", ReadyAt: now, CreatedTime: now, DNSNodeID: 60, TargetNodeID: 60}
	if err := r.DB().Create(&d).Error; err != nil {
		t.Fatal(err)
	}
}

// lkSample feeds one minute's counters of a host into the observation.
type lkSample struct {
	newC    map[int]int64
	bytes   map[int]int64
	blocked []int
	drained []int
	live    map[int]int
}

func lkFeed(h *Handler, node int64, at time.Time, s lkSample) {
	tr := &lkTrafficView{Epoch: "ep" + strconv.FormatInt(node, 10), Ports: map[string][2]int64{}, New: map[string]int64{}, Blocked: s.blocked, Drained: s.drained}
	for _, p := range []int{20001, 20002, 20003} {
		tr.New[strconv.Itoa(p)] = s.newC[p]
		tr.Ports[strconv.Itoa(p)] = [2]int64{s.bytes[p] / 4, s.bytes[p] - s.bytes[p]/4}
	}
	if s.live != nil {
		tr.Live = map[string]int{}
		for p, n := range s.live {
			tr.Live[strconv.Itoa(p)] = n
		}
	}
	h.lkObsState().ingest(node, tr, 1, at.UnixMilli())
}

func lkSyncPorts(t *testing.T, h *Handler, node int64) (block, drain, watch []int) {
	t.Helper()
	b, d, w, err := h.LeiKwanHostSyncPorts(node)
	if err != nil {
		t.Fatal(err)
	}
	return b, d, w
}

func lkGrant(t *testing.T, r *repo.Repository, user int64) model.LeiKwanGrant {
	t.Helper()
	g, err := r.GetLeiKwanGrant(user)
	if err != nil || g == nil {
		t.Fatalf("grant %d: %v", user, err)
	}
	return *g
}

func lkCountPushes(t *testing.T) *int {
	t.Helper()
	n := 0
	old := lkPushEntryHosts
	lkPushEntryHosts = func(*Handler) { n++ }
	t.Cleanup(func() { lkPushEntryHosts = old })
	return &n
}

// open → draining by traffic (5 quiet minutes, ≥ 3 min after the confirm)
// → closed when the last established connection on the old entry ended.
func TestLeiKwanDrainPhasesByTraffic(t *testing.T) {
	t0 := time.Now().Add(-time.Hour).Truncate(time.Minute)
	h, r := lkDrainFixture(t, t0)
	pushes := lkCountPushes(t)

	// Open: 58 watches alice's held port (open, counted), 61 (old agent) blocks it.
	if b, d, w := lkSyncPorts(t, h, 58); len(d) != 0 || !reflect.DeepEqual(w, []int{20001}) || lkHas(b, 20001) {
		t.Fatalf("58 open: block %v drain %v watch %v", b, d, w)
	}
	if b, d, w := lkSyncPorts(t, h, 61); !lkHas(b, 20001) || d != nil || w != nil {
		t.Fatalf("61 (old agent): block %v drain %v watch %v", b, d, w)
	}
	// A stale client keeps opening connections on 58 until t0+4m.
	for m := 0; m <= 9; m++ {
		n := int64(m)
		if m > 4 {
			n = 4
		}
		lkFeed(h, 58, t0.Add(time.Duration(m)*time.Minute), lkSample{newC: map[int]int64{20001: n * 3}, bytes: map[int]int64{20001: int64(m) * 4096}, live: map[int]int{20001: 2}})
		at := t0.Add(time.Duration(m)*time.Minute + time.Second)
		moved := h.leiKwanLightPass(at)
		g := lkGrant(t, r, 2)
		switch {
		case m < 9 && (moved || g.PrevEntryNodeID != 58 || g.EntryDrains != ""):
			t.Fatalf("minute %d: open phase ended early: moved %v %+v", m, moved, g)
		case m == 9 && (!moved || g.PrevEntryNodeID != 0 || lkParseDrains(g.EntryDrains)[0].Node != 58):
			// last new conn t0+4m; quiet 5 min at t0+9m
			t.Fatalf("minute 9: not draining: %+v", g)
		}
	}
	if *pushes != 1 {
		t.Fatalf("pushes %d", *pushes)
	}
	since := lkParseDrains(lkGrant(t, r, 2).EntryDrains)[0].Since
	// Draining: 58 drops new connections only; 60 open; an old agent would block.
	if b, d, w := lkSyncPorts(t, h, 58); !reflect.DeepEqual(d, []int{20001}) || lkHas(b, 20001) || len(w) != 0 {
		t.Fatalf("58 draining: block %v drain %v watch %v", b, d, w)
	}
	if b, _, _ := lkSyncPorts(t, h, 60); lkHas(b, 20001) || lkHas(b, 20002) {
		t.Fatalf("60 main: %v", b)
	}
	// The sync the agent gets (JSON keys = the agent's LeiKwanHostSync).
	host, _ := r.EnsureLeiKwanHost(58)
	g, _ := h.newLKGen()
	s, _, _ := h.leiKwanHostSyncPayload(host, g)
	if raw, _ := json.Marshal(s); !bytes.Contains(raw, []byte(`"drain":[20001]`)) || bytes.Contains(raw, []byte(`"watch"`)) {
		t.Fatalf("sync JSON: %s", raw)
	}
	lkSetDrainAgent(t, r, 58, 0)
	if b, d, _ := lkSyncPorts(t, h, 58); !lkHas(b, 20001) || len(d) != 0 {
		t.Fatalf("58 draining on an old agent → blocked: %v %v", b, d)
	}
	lkSetDrainAgent(t, r, 58, 1)
	// Live count from before the drain began does not close it; 2 conns left keep it.
	if h.leiKwanLightPass(time.UnixMilli(since).Add(30 * time.Second)) {
		t.Fatal("closed on a live count taken before the drain")
	}
	lkFeed(h, 58, time.UnixMilli(since).Add(time.Minute), lkSample{newC: map[int]int64{20001: 12}, drained: []int{20001}, live: map[int]int{20001: 2}})
	if h.leiKwanLightPass(time.UnixMilli(since).Add(time.Minute + time.Second)) {
		t.Fatal("closed with 2 established connections left")
	}
	// The view: old entry 58 draining with 2 connections.
	v := h.leiKwanGrantLive(lkGrant(t, r, 2), lkRules(t, r), lkEntries(), map[int64]bool{58: true, 60: true}, true, time.UnixMilli(since).Add(time.Minute+2*time.Second))
	if len(v.Old) != 1 || v.Old[0].Phase != "draining" || v.Old[0].Conns != 2 || !v.Old[0].ConnsKnown {
		t.Fatalf("live view draining: %+v", v)
	}
	// Last connection gone → closed: 58 blocks alice's port both ways.
	lkFeed(h, 58, time.UnixMilli(since).Add(3*time.Minute), lkSample{newC: map[int]int64{20001: 12}, drained: []int{20001}, live: map[int]int{20001: 0}})
	if !h.leiKwanLightPass(time.UnixMilli(since).Add(3*time.Minute + time.Second)) {
		t.Fatal("not closed after the last connection ended")
	}
	if g := lkGrant(t, r, 2); g.PrevEntryNodeID != 0 || g.EntryDrains != "" {
		t.Fatalf("closed grant %+v", g)
	}
	if b, d, w := lkSyncPorts(t, h, 58); !lkHas(b, 20001) || lkHas(b, 20002) || len(d) != 0 || len(w) != 0 {
		t.Fatalf("58 closed: block %v drain %v watch %v", b, d, w)
	}
	// Idle: nothing in transition → nothing pushed.
	if h.leiKwanLightPass(time.UnixMilli(since).Add(5 * time.Minute)) {
		t.Fatal("idle pass moved something")
	}
}

// Caps: an old entry that keeps getting new connections goes draining after
// 2 h; draining with connections that never end closes after 2 h more.
func TestLeiKwanDrainCaps(t *testing.T) {
	t0 := time.Now().Add(-5 * time.Hour).Truncate(time.Minute)
	h, r := lkDrainFixture(t, t0)
	lkCountPushes(t)
	busy := func(at time.Time, n int64) {
		lkFeed(h, 58, at, lkSample{newC: map[int]int64{20001: n}, live: map[int]int{20001: 1}})
	}
	busy(t0, 0)
	for m := 1; m < 120; m += 10 {
		busy(t0.Add(time.Duration(m)*time.Minute), int64(m))
		if h.leiKwanLightPass(t0.Add(time.Duration(m)*time.Minute + time.Second)) {
			t.Fatalf("open phase ended at minute %d while new connections keep coming", m)
		}
	}
	busy(t0.Add(120*time.Minute), 200)
	if !h.leiKwanLightPass(t0.Add(120*time.Minute + time.Second)) {
		t.Fatal("open phase not ended at the 2 h cap")
	}
	since := time.UnixMilli(lkParseDrains(lkGrant(t, r, 2).EntryDrains)[0].Since)
	for m := 1; m < 120; m += 20 {
		lkFeed(h, 58, since.Add(time.Duration(m)*time.Minute), lkSample{drained: []int{20001}, live: map[int]int{20001: 1}})
		if h.leiKwanLightPass(since.Add(time.Duration(m)*time.Minute + time.Second)) {
			t.Fatalf("drain ended at minute %d with a connection left", m)
		}
	}
	if !h.leiKwanLightPass(since.Add(lkDrainCap + time.Second)) {
		t.Fatal("drain not ended at the 2 h cap")
	}
	if g := lkGrant(t, r, 2); g.EntryDrains != "" {
		t.Fatalf("after the drain cap: %+v", g)
	}
}

// Old agent on the old entry: plan 364 unchanged — 3 min, then closed
// outright (no drain is ever sent to it). IP-sub grant on a new agent
// (r2, user 12-03): no draining either — 3 min (or a sub pull), then
// closed outright as before plan 376.
func TestLeiKwanDrainFallbacks(t *testing.T) {
	t0 := time.Now().Add(-time.Hour)
	h, r := lkDrainFixture(t, t0)
	lkCountPushes(t)
	lkSetDrainAgent(t, r, 58, 0) // old agent on the old entry
	if b, d, w := lkSyncPorts(t, h, 58); lkHas(b, 20001) || d != nil || w != nil {
		t.Fatalf("58 old agent, open: %v %v %v", b, d, w)
	}
	if h.leiKwanLightPass(t0.Add(2 * time.Minute)) {
		t.Fatal("ended before 3 min")
	}
	if !h.leiKwanLightPass(t0.Add(3*time.Minute + time.Second)) {
		t.Fatal("old agent: not ended after 3 min")
	}
	if g := lkGrant(t, r, 2); g.PrevEntryNodeID != 0 || g.EntryDrains != "" {
		t.Fatalf("old agent → closed outright: %+v", g)
	}
	if b, _, _ := lkSyncPorts(t, h, 58); !lkHas(b, 20001) {
		t.Fatal("58 not blocked")
	}

	// IP-sub user (no handed-out name) on a new agent: 3 min → closed.
	lkSetDrainAgent(t, r, 58, 1)
	if err := r.DB().Where("user_id = ?", 2).Delete(&model.LeiKwanEntryDomain{}).Error; err != nil {
		t.Fatal(err)
	}
	t1 := time.Now().Add(-30 * time.Minute)
	lkGraceSet(t, r, t1.UnixMilli())
	if h.leiKwanLightPass(t1.Add(2 * time.Minute)) {
		t.Fatal("IP sub: ended before 3 min")
	}
	if !h.leiKwanLightPass(t1.Add(3*time.Minute + time.Second)) {
		t.Fatal("IP sub: not ended after 3 min")
	}
	if g := lkGrant(t, r, 2); g.PrevEntryNodeID != 0 || g.EntryDrains != "" {
		t.Fatalf("IP sub → closed outright: %+v", g)
	}
	if b, d, w := lkSyncPorts(t, h, 58); !lkHas(b, 20001) || len(d) != 0 || len(w) != 0 {
		t.Fatalf("58 after the IP-sub grace: block %v drain %v watch %v", b, d, w)
	}
	// IP sub: a sub pull ends the open phase too — closed outright.
	lkGraceSet(t, r, time.Now().Add(-10*time.Second).UnixMilli())
	if b, d, _ := lkSyncPorts(t, h, 58); len(d) != 0 || lkHas(b, 20001) {
		t.Fatalf("58 open for an IP sub (watched only): block %v drain %v", b, d)
	}
	h.leiKwanSubPulled(2, time.Now())
	if g := lkGrant(t, r, 2); g.PrevEntryNodeID != 0 || g.EntryDrains != "" {
		t.Fatalf("IP sub pull → closed outright: %+v", g)
	}
	if b, d, _ := lkSyncPorts(t, h, 58); !lkHas(b, 20001) || len(d) != 0 {
		t.Fatalf("58 after the pull: block %v drain %v", b, d)
	}
	// The grant view says so: no 「用完再关」 for an IP sub.
	lkGraceSet(t, r, time.Now().Add(-10*time.Second).UnixMilli())
	v := h.leiKwanGrantView(lkGrant(t, r, 2), lkEntries(), 1, "alice")
	if gr, _ := v["grace"].(map[string]interface{}); gr == nil || gr["drainNext"] != false || gr["byTraffic"] != nil || gr["closeBy"] != nil {
		t.Fatalf("IP-sub grace view: %+v", v["grace"])
	}
}

// r2 (user 12-03): a second 换主入口 of an IP-sub grant closes the earlier old
// entry outright (as before plan 376); a named grant drains it (below).
func TestLeiKwanDrainSecondSwitchIPSub(t *testing.T) {
	h, r := lkDrainFixture(t, time.Now().Add(-time.Minute))
	lkCountPushes(t)
	if err := r.DB().Model(&model.LeiKwanSetting{}).Where("id = ?", 1).UpdateColumn("entry_group_id", 7).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Where("user_id = ?", 2).Delete(&model.LeiKwanEntryDomain{}).Error; err != nil {
		t.Fatal(err)
	}
	lkSetDrainAgent(t, r, 61, 1)
	body := `{"userId":2,"mainEntryNodeId":61,"backupLine":false}`
	req := httptest.NewRequest("POST", "/api/v1/leikwan/grant/save", bytes.NewReader([]byte(body)))
	w := httptest.NewRecorder()
	h.leikwanGrantSave(w, req)
	if !bytes.Contains(w.Body.Bytes(), []byte(`"code":0`)) {
		t.Fatalf("save: %s", w.Body.String())
	}
	g := lkGrant(t, r, 2)
	if g.MainEntryNodeID != 61 || g.PrevEntryNodeID != 60 || g.EntryDNSWait != 0 || g.EntryDrains != "" {
		t.Fatalf("IP sub 60 → 61: %+v", g)
	}
	if b, d, _ := lkSyncPorts(t, h, 58); !lkHas(b, 20001) || len(d) != 0 {
		t.Fatalf("58 (the earlier old entry) must be closed for an IP sub: block %v drain %v", b, d)
	}
}

// Quota / expiry / 停用 stay hard cuts: a blocked rule's port is blocked on
// every host, never drained or watched, and an old entry with nothing left
// to keep closes at the next pass.
func TestLeiKwanDrainQuotaStaysHard(t *testing.T) {
	t0 := time.Now().Add(-time.Hour)
	h, r := lkDrainFixture(t, t0)
	lkCountPushes(t)
	if err := r.DB().Model(&model.LeiKwanGrant{}).Where("user_id = ?", 2).UpdateColumns(map[string]interface{}{"prev_entry_node_id": 0, "entry_drains": `[{"n":58,"s":` + strconv.FormatInt(t0.UnixMilli(), 10) + `}]`}).Error; err != nil {
		t.Fatal(err)
	}
	if _, d, _ := lkSyncPorts(t, h, 58); !reflect.DeepEqual(d, []int{20001}) {
		t.Fatalf("draining before the quota block: %v", d)
	}
	if err := r.DB().Model(&model.LeiKwanRule{}).Where("id = ?", 1).UpdateColumn("block_reason", "quota").Error; err != nil {
		t.Fatal(err)
	}
	for _, n := range []int64{58, 60, 61} {
		if b, d, w := lkSyncPorts(t, h, n); !lkHas(b, 20001) || lkHas(d, 20001) || lkHas(w, 20001) {
			t.Fatalf("node %d with a quota block: block %v drain %v watch %v", n, b, d, w)
		}
	}
	// (the phase pass alone: the light pass would first re-check the quota
	// of this fixture and lift the block)
	if h.leiKwanEntryPhasePass(t0.Add(70*time.Minute)) != 1 {
		t.Fatal("drain with nothing left to keep not closed")
	}
	if g := lkGrant(t, r, 2); g.EntryDrains != "" {
		t.Fatalf("%+v", g)
	}
}

// A second 换主入口 while the first old entry is still open: that one keeps
// its established connections (draining) instead of being cut; switching
// back onto a draining entry drops it from the list.
func TestLeiKwanDrainSecondSwitch(t *testing.T) {
	h, r := lkDrainFixture(t, time.Now().Add(-time.Minute))
	lkCountPushes(t)
	if err := r.DB().Model(&model.LeiKwanSetting{}).Where("id = ?", 1).UpdateColumn("entry_group_id", 7).Error; err != nil {
		t.Fatal(err)
	}
	// The name answers 阿里广州 60 now (alice's 主入口); 61 = 火山上海.
	save := func(main int64) {
		t.Helper()
		body := `{"userId":2,"mainEntryNodeId":` + strconv.FormatInt(main, 10) + `,"backupLine":false}`
		req := httptest.NewRequest("POST", "/api/v1/leikwan/grant/save", bytes.NewReader([]byte(body)))
		w := httptest.NewRecorder()
		h.leikwanGrantSave(w, req)
		if !bytes.Contains(w.Body.Bytes(), []byte(`"code":0`)) {
			t.Fatalf("save %d: %s", main, w.Body.String())
		}
	}
	lkSetDrainAgent(t, r, 61, 1)
	save(61)
	g := lkGrant(t, r, 2)
	if g.MainEntryNodeID != 61 || g.PrevEntryNodeID != 60 || g.EntryDNSWait != 1 {
		t.Fatalf("after 60 → 61: %+v", g)
	}
	if d := lkParseDrains(g.EntryDrains); len(d) != 1 || d[0].Node != 58 {
		t.Fatalf("58 (still open from 58 → 60) must drain, not be cut: %+v", d)
	}
	if b, d, w := lkSyncPorts(t, h, 58); !reflect.DeepEqual(d, []int{20001}) || lkHas(b, 20001) || len(w) != 0 {
		t.Fatalf("58: block %v drain %v watch %v", b, d, w)
	}
	if b, d, w := lkSyncPorts(t, h, 60); !reflect.DeepEqual(w, []int{20001}) || lkHas(b, 20001) || len(d) != 0 {
		t.Fatalf("60 (now the open old entry): block %v drain %v watch %v", b, d, w)
	}
	// Back onto 58 (draining): it is the 主入口 again, not draining.
	save(58)
	g = lkGrant(t, r, 2)
	for _, it := range lkParseDrains(g.EntryDrains) {
		if it.Node == 58 {
			t.Fatalf("main 58 still draining: %+v", g)
		}
	}
	if b, d, _ := lkSyncPorts(t, h, 58); lkHas(b, 20001) || lkHas(d, 20001) {
		t.Fatalf("58 main again: %v %v", b, d)
	}
}

// 「流量正在走」 and the red ⚠: bytes per entry over 5 min; refused attempts
// on a closed entry (≥ 5 on a port in 10 min) — attempts made while the port
// was still open there do not count, a scanner's single SYN does not either.
func TestLeiKwanLiveViewCloseBy(t *testing.T) {
	now := time.Now().Truncate(time.Minute)
	changed := now.Add(-10 * time.Minute)
	h, r := lkDrainFixture(t, changed)
	since := now.Add(-20 * time.Minute).UnixMilli()
	if err := r.DB().Model(&model.LeiKwanGrant{}).Where("user_id = ?", 2).UpdateColumn("entry_drains", `[{"n":61,"s":`+strconv.FormatInt(since, 10)+`}]`).Error; err != nil {
		t.Fatal(err)
	}
	caps := map[int64]bool{58: true, 60: true, 61: true}
	v := h.leiKwanGrantLive(lkGrant(t, r, 2), lkRules(t, r), lkEntries(), caps, true, now)
	got := map[string]int64{}
	for _, o := range v.Old {
		got[o.Phase] = o.CloseBy
	}
	if got["open"] != changed.UnixMilli()+(lkOpenCap+lkDrainCap).Milliseconds() || got["draining"] != since+lkDrainCap.Milliseconds() {
		t.Fatalf("closeBy %+v (old %+v)", got, v.Old)
	}
}

func TestLeiKwanLiveView(t *testing.T) {
	now := time.Now().Truncate(time.Minute)
	h, r := lkDrainFixture(t, now.Add(-time.Hour))
	if err := r.DB().Model(&model.LeiKwanGrant{}).Where("user_id = ?", 2).UpdateColumn("prev_entry_node_id", 0).Error; err != nil {
		t.Fatal(err)
	}
	g := lkGrant(t, r, 2)
	caps := map[int64]bool{58: true, 60: true}
	// 60 = main: 300 KB in 5 min; 58 (closed for alice): an old client.
	for m := 6; m >= 0; m-- {
		at := now.Add(-time.Duration(m) * time.Minute)
		lkFeed(h, 60, at, lkSample{bytes: map[int]int64{20001: int64(6-m) * 50_000}})
		// 58 was open until 8 min ago (counted then), closed since: 4 attempts
		// per minute while closed.
		lkFeed(h, 58, at, lkSample{newC: map[int]int64{20001: 100 + int64(6-m)*4}, blocked: []int{20001}})
	}
	// 61: a scanner's SYN on one port.
	lkFeed(h, 61, now.Add(-2*time.Minute), lkSample{blocked: []int{20001}})
	lkFeed(h, 61, now, lkSample{newC: map[int]int64{20001: 1}, blocked: []int{20001}})
	v := h.leiKwanGrantLive(g, lkRules(t, r), lkEntries(), caps, true, now)
	if !v.Known || len(v.Traffic) != 1 || v.Traffic[0].NodeID != 60 || !v.Traffic[0].Main || v.Traffic[0].Bytes != 250_000 {
		t.Fatalf("traffic %+v", v.Traffic)
	}
	if len(v.Attempts) != 1 || v.Attempts[0].NodeID != 58 || v.Attempts[0].Count != 24 {
		t.Fatalf("attempts %+v", v.Attempts)
	}
	// 「只开主入口」 off: nothing is closed → no ⚠, traffic still shown.
	if v := h.leiKwanGrantLive(g, lkRules(t, r), lkEntries(), caps, false, now); len(v.Attempts) != 0 || len(v.Traffic) != 1 {
		t.Fatalf("lock off: %+v", v)
	}
	// Attempts while the port was open (no block in the samples) are new
	// connections, not ⚠.
	lkFeed(h, 52, now.Add(-time.Minute), lkSample{newC: map[int]int64{20001: 1}})
	lkFeed(h, 52, now, lkSample{newC: map[int]int64{20001: 50}})
	if busiest, _, _ := h.lkObsState().attempts(52, []int{20001}, now.UnixMilli(), lkAttemptWin); busiest != 0 {
		t.Fatalf("open-port connections counted as attempts: %d", busiest)
	}
}

func lkHas(list []int, p int) bool {
	for _, v := range list {
		if v == p {
			return true
		}
	}
	return false
}

func lkRules(t *testing.T, r *repo.Repository) []model.LeiKwanRule {
	t.Helper()
	rules, err := r.ListLeiKwanRules(0)
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func lkEntries() []leiKwanEntryNode {
	return []leiKwanEntryNode{{ID: 58, Name: "百度云广州", Online: true}, {ID: 60, Name: "阿里广州", Online: true}, {ID: 61, Name: "火山上海", Online: true}}
}
