package handler

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/landingegress"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/tgbot"
	"go-backend/internal/tgbot/tgtest"
	"go-backend/internal/ws"
)

// TestLandingScanFloodFlow (plan 330 「单目标洪水」): the flood keys go only to
// agents with landing_scan_guard 2 and only while the mode is not 关闭
// (older agents and 关闭 keep the plan-202 payload and revision); a 仅告警
// notice is recorded and announced but never disables the node; daily peaks
// are stored as a max and written only when they rise; users see the flood
// line only in 直接禁用; a 直接禁用 hit is a plan-202 block with its own
// wording, lifted by 解除禁用.
func TestLandingScanFloodFlow(t *testing.T) {
	e := newFlowTestEnv(t)
	guardSeed(t, e)
	if err := e.r.DB().Create(&model.LandingServerUser{LandingServerID: 1, UserID: 2}).Error; err != nil {
		t.Fatal(err)
	}
	// Plan 402: fake Telegram (no token until the 直接禁用 step).
	fake := tgtest.New("7012345678:AAContractTokenForFloodFlow00000000000")
	defer fake.Close()
	e.h.SetTelegramBotOptions(func(o *tgbot.Options) { o.APIBase, o.SendGap = fake.URL(), -1 })
	const seq = int64(1795877484312097)
	var mu sync.Mutex
	var payloads []map[string]interface{}
	var hits, notices, peaks []map[string]any
	floodState := ""
	e.h.nodeCommandSender = func(id int64, method string, data interface{}, _ time.Duration) (ws.CommandResult, error) {
		mu.Lock()
		defer mu.Unlock()
		payload := data.(map[string]interface{})
		payloads = append(payloads, payload)
		out := map[string]interface{}{"revision": payload["revision"], "epoch": "1700000000000000001", "state": "running", "nodes": []repo.LandingCounter{}, "egress": map[string]any{"state": "applied", "ready": true}}
		if sg, ok := payload["scan_guard"].(map[string]interface{}); ok {
			seen := sg["seen"].(int64)
			keep := func(list []map[string]any) []map[string]any {
				kept := []map[string]any{}
				for _, h := range list {
					if h["seq"].(int64) > seen {
						kept = append(kept, h)
					}
				}
				return kept
			}
			hits, notices = keep(hits), keep(notices)
			rep := map[string]any{"state": "on", "hits": hits}
			if _, flood := sg["flood"]; flood {
				rep["flood"], rep["notices"], rep["flood_peaks"] = floodState, notices, peaks
			}
			out["scan_guard"] = rep
		}
		return ws.CommandResult{Success: true, Data: out}, nil
	}
	last := func() map[string]interface{} {
		mu.Lock()
		defer mu.Unlock()
		return payloads[len(payloads)-1]
	}
	sync := func() {
		t.Helper()
		if _, err := e.h.syncLandingServer(1); err != nil {
			t.Fatal(err)
		}
		e.h.egressSyncWG.Wait()
	}
	scanJSON := func() string {
		raw, _ := json.Marshal(last()["scan_guard"])
		return string(raw)
	}
	nodeRulesScan := func(uid int64, role int, node int64) map[string]any {
		t.Helper()
		v := dataMap(t, layerCall(t, e.h, "/api/v1/landing/node/rules/get", map[string]any{"id": node}, uid, role))
		return v["builtin"].(map[string]any)["scanGuard"].(map[string]any)
	}
	save := func(body map[string]any) map[string]any {
		t.Helper()
		out := layerCall(t, e.h, "/api/v1/landing/scan/save", body, 1, 0)
		if out.Code != 0 {
			t.Fatalf("save %v: %s", body, out.Msg)
		}
		e.h.egressSyncWG.Wait()
		return dataMap(t, out)
	}
	adminView := func() map[string]any {
		return dataMap(t, layerCall(t, e.h, "/api/v1/landing/scan/get", map[string]any{}, 1, 0))
	}

	// Defaults: on, 200 / 10 s, 仅告警.
	if v := adminView(); v["flood"].(float64) != 200 || v["floodWindowS"].(float64) != 10 || v["floodMode"] != "observe" {
		t.Fatalf("defaults %v", v)
	}
	// Plan-202 agent: the payload has no flood keys; the flood row says
	// 需要升级节点; the user's view has no flood keys at all.
	e.exec("UPDATE node SET landing_scan_guard=1 WHERE id=2")
	sync()
	v1JSON, v1Rev := scanJSON(), last()["revision"]
	if strings.Contains(v1JSON, "flood") {
		t.Fatalf("flood keys sent to a plan-202 agent: %s", v1JSON)
	}
	if srv := adminView()["servers"].([]any)[0].(map[string]any); srv["floodState"] != "agent" || srv["floodLabel"] != "未生效：需要升级节点" || srv["state"] != "on" {
		t.Fatalf("plan-202 agent row %v", srv)
	}
	userView := nodeRulesScan(2, 1, 4)
	for k := range userView {
		if strings.HasPrefix(k, "flood") {
			t.Fatalf("user view in 仅告警 has %s: %v", k, userView)
		}
	}
	userObserveJSON, _ := json.Marshal(userView)

	// 关闭 + capable agent: payload and revision byte-identical.
	save(map[string]any{"floodMode": "off"})
	e.exec("UPDATE node SET landing_scan_guard=2 WHERE id=2")
	sync()
	if scanJSON() != v1JSON || last()["revision"] != v1Rev {
		t.Fatalf("flood off changed the payload: %s rev %v → %v", scanJSON(), v1Rev, last()["revision"])
	}
	if srv := adminView()["servers"].([]any)[0].(map[string]any); srv["floodState"] != "flood_off" {
		t.Fatalf("off row %v", srv)
	}
	// A request without flood fields (page loaded before the release) keeps them.
	if v := save(map[string]any{"on": true, "horizontal": 100, "horizontalWeb": 500, "vertical": 30, "total": 1000}); v["floodMode"] != "off" || v["flood"].(float64) != 200 {
		t.Fatalf("old-page save lost the flood settings %v", v)
	}
	// Invalid flood settings are refused.
	for _, bad := range []map[string]any{{"flood": 10}, {"floodWindowS": 2}, {"floodMode": "kick"}, {"flood": 200001}} {
		if out := layerCall(t, e.h, "/api/v1/landing/scan/save", bad, 1, 0); out.Code == 0 {
			t.Fatalf("accepted %v", bad)
		}
	}

	// 仅告警: the keys go out, the revision moves; the Core is old → core.
	floodState = "core_update"
	save(map[string]any{"floodMode": "observe"})
	sync()
	sg := last()["scan_guard"].(map[string]interface{})
	if sg["flood"].(int) != 200 || sg["flood_window_s"].(int) != 10 || sg["flood_action"] != "observe" || last()["revision"] == v1Rev {
		t.Fatalf("observe payload %v rev %v", sg, last()["revision"])
	}
	if srv := adminView()["servers"].([]any)[0].(map[string]any); srv["floodState"] != "core" {
		t.Fatalf("old Core row %v", srv)
	}
	if card := serverCardScan(t, e, 1); card["floodState"] != "core" {
		t.Fatalf("server card %v", card)
	}
	floodState = "on"
	sync()
	if srv := adminView()["servers"].([]any)[0].(map[string]any); srv["floodState"] != "on" || srv["floodLabel"] != "生效中（仅告警）" {
		t.Fatalf("on row %v", srv)
	}
	// The user's view is still the plan-202 one, key for key.
	if raw, _ := json.Marshal(nodeRulesScan(2, 1, 4)); string(raw) != string(userObserveJSON) {
		t.Fatalf("user view changed in 仅告警:\n%s\n%s", raw, userObserveJSON)
	}

	// A notice + peaks: recorded, node stays active, seen pushed back.
	today := repo.LandingScanDay(time.Now())
	mu.Lock()
	notices = []map[string]any{{"id": 4, "inbound_tag": "flvxl-4", "type": "flood", "count": 200, "port": 443, "host": "203.0.113.80", "window_s": 10, "at": time.Now().UTC().Format(time.RFC3339), "seq": seq}}
	peaks = []map[string]any{{"id": 4, "inbound_tag": "flvxl-4", "day": today, "count": 250, "host": "203.0.113.80", "port": 443, "window_s": 10, "at": time.Now().UTC().Format(time.RFC3339)}}
	mu.Unlock()
	e.h.landingFloodNote.mu.Lock()
	e.h.landingFloodNote.timer = time.AfterFunc(time.Hour, func() {}) // hold the flush: inspect the queue
	e.h.landingFloodNote.mu.Unlock()
	sync()
	if n, _ := e.r.GetLandingNode(4); n.Status != "active" || n.ScanBlockedAt != 0 {
		t.Fatalf("observe notice disabled the node %+v", n)
	}
	if sg := last()["scan_guard"].(map[string]interface{}); sg["seen"].(int64) != seq {
		t.Fatalf("seen not pushed back: %v", sg["seen"])
	}
	events, total, _ := e.r.ListLandingScanEvents(0, 10)
	if total != 1 || !events[0].Observe || events[0].Blocked || events[0].TypeLabel != "单目标洪水·仅告警" || events[0].Reason != "同一目标 203.0.113.80:443 在 10 秒内被连接了 200 次" {
		t.Fatalf("observe event %+v", events)
	}
	if b, _ := e.r.LandingScanUserBlock(2); b != nil {
		t.Fatal("an observe notice restricts the owner")
	}
	view := adminView()
	pk := view["floodPeaks"].([]any)
	if len(pk) != 1 || pk[0].(map[string]any)["count"].(float64) != 250 || pk[0].(map[string]any)["target"] != "203.0.113.80:443" || pk[0].(map[string]any)["nodeName"] != "ss" || view["floodObserved24h"].(float64) != 1 {
		t.Fatalf("admin peaks %v observed %v", view["floodPeaks"], view["floodObserved24h"])
	}
	if view["blockedNodes"].(float64) != 0 {
		t.Fatal("observe counted as blocked")
	}
	// Telegram: one line per node per hour.
	e.h.notifyLandingFlood([]repo.LandingScanNotice{{NodeID: 4, NodeName: "ss", UserID: 2, ServerName: "landing", Block: repo.LandingScanBlock{Type: "flood", Count: 200, Port: 443, Host: "203.0.113.9", WindowS: 10}, Observe: true}}, time.Now())
	e.h.notifyLandingFlood([]repo.LandingScanNotice{{NodeID: 1, NodeName: "r1", UserID: 2, ServerName: "landing", Block: repo.LandingScanBlock{Type: "flood", Count: 200, Port: 80, Host: "203.0.113.10", WindowS: 10}, Observe: true}}, time.Now())
	e.h.landingFloodNote.mu.Lock()
	queued := append([]string(nil), e.h.landingFloodNote.pending...)
	e.h.landingFloodNote.timer.Stop()
	e.h.landingFloodNote.timer = nil
	e.h.landingFloodNote.mu.Unlock()
	if len(queued) != 2 || !strings.Contains(queued[0], "ss（用户") || !strings.Contains(queued[1], "r1（用户") {
		t.Fatalf("telegram queue %q", queued)
	}
	text := landingFloodNoticeText(queued)
	if !strings.HasPrefix(text, "⚠️ 单目标洪水·仅告警：2 个落地节点（未禁用）") || !strings.Contains(text, "同一目标 203.0.113.80:443 在 10 秒内被连接了 200 次") {
		t.Fatal(text)
	}

	// Peaks: a lower one writes nothing, a higher one raises the row.
	peakRow := func() model.LandingScanPeak {
		var p model.LandingScanPeak
		if err := e.r.DB().Where("landing_node_id = ? AND day = ?", 4, today).First(&p).Error; err != nil {
			t.Fatal(err)
		}
		return p
	}
	first := peakRow()
	mu.Lock()
	peaks[0]["count"], peaks[0]["host"] = 120, "203.0.113.99"
	mu.Unlock()
	sync()
	if p := peakRow(); p.Count != 250 || p.UpdatedTime != first.UpdatedTime || p.Host != "203.0.113.80" {
		t.Fatalf("lower peak rewrote the row %+v", p)
	}
	e.h.landingFloodPeaks.mu.Lock()
	e.h.landingFloodPeaks.seen = nil // a panel restart: the conditional upsert still keeps the max
	e.h.landingFloodPeaks.mu.Unlock()
	sync()
	if p := peakRow(); p.Count != 250 || p.Host != "203.0.113.80" {
		t.Fatalf("lower peak after restart replaced the max %+v", p)
	}
	mu.Lock()
	peaks[0]["count"], peaks[0]["host"] = 320, "203.0.113.81"
	mu.Unlock()
	sync()
	if p := peakRow(); p.Count != 320 || p.Host != "203.0.113.81" {
		t.Fatalf("higher peak not stored %+v", p)
	}

	// 直接禁用: users see the flood line; a flood hit disables like a scan.
	save(map[string]any{"floodMode": "block", "flood": 300, "floodWindowS": 20})
	sync()
	if sg := last()["scan_guard"].(map[string]interface{}); sg["flood_action"] != "block" || sg["flood"].(int) != 300 || sg["flood_window_s"].(int) != 20 {
		t.Fatalf("block payload %v", sg)
	}
	if u := nodeRulesScan(2, 1, 4); u["floodMode"] != "block" || u["flood"].(float64) != 300 || u["floodState"] != "on" || u["floodLabel"] != "生效中（直接禁用）" {
		t.Fatalf("user view in 直接禁用 %v", u)
	}
	if err := e.r.UpsertConfig(tgbot.KeyToken, "7012345678:AAContractTokenForFloodFlow00000000000", time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.r.TGBotAddChat(model.TGBotChat{ChatID: -100999, Kind: "supergroup", Title: "运维群"}, 5); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	hits = []map[string]any{{"id": 4, "inbound_tag": "flvxl-4", "type": "flood", "count": 300, "port": 8443, "host": "198.51.100.20", "window_s": 20, "at": time.Now().UTC().Format(time.RFC3339), "seq": seq + 7}}
	mu.Unlock()
	// Plan 402 order (user 12-06 ~17:00 TW): block first, TG after. The
	// pause pass is held (another pass owns the policy lock): the node is
	// disabled at once, the notice waits for the pause pass, and a stuck
	// pass never holds it back longer than scanNoticePauseWait.
	oldWait := scanNoticePauseWait
	scanNoticePauseWait = 400 * time.Millisecond
	e.h.landingPolicyMu.Lock()
	if _, err := e.h.syncLandingServer(1); err != nil {
		e.h.landingPolicyMu.Unlock()
		t.Fatal(err)
	}
	n, _ := e.r.GetLandingNode(4)
	if n.Status != "disabled" || n.ScanBlockedAt == 0 {
		e.h.landingPolicyMu.Unlock()
		t.Fatalf("flood block did not disable at once %+v", n)
	}
	if c := len(fake.Calls("sendMessage")); c != 0 {
		e.h.landingPolicyMu.Unlock()
		t.Fatalf("TG sent before the pause pass: %d", c)
	}
	if c := len(fake.WaitCalls("sendMessage", 1, 3*time.Second)); c != 1 {
		e.h.landingPolicyMu.Unlock()
		t.Fatalf("notice held back by a stuck pause pass: %d", c)
	}
	e.h.landingPolicyMu.Unlock()
	e.h.egressSyncWG.Wait()
	scanNoticePauseWait = oldWait
	// Plan 402: the admin notice went out after the pause pass (sync waits
	// for both), once.
	told := 0
	for _, c := range fake.Calls("sendMessage") {
		if text := c.Str("text"); strings.HasPrefix(text, "⚠️ 落地节点因「禁止端口扫描」规则已被禁用\n· ") {
			told++
			if !strings.Contains(text, "同一目标 198.51.100.20:8443 在 20 秒内被连接了 300 次") || !strings.Contains(text, "点「解除禁用」可恢复") {
				t.Fatalf("block notice text: %s", text)
			}
		}
	}
	if told != 1 {
		t.Fatalf("block notices sent during the sync = %d, want 1", told)
	}
	if ev, _, _ := e.r.ListLandingScanEvents(4, 1); len(ev) != 1 {
		t.Fatal("no event")
	}
	var unmarked int64
	e.r.DB().Model(&model.LandingScanEvent{}).Where("blocked = ? AND notice_at = 0", true).Count(&unmarked)
	if unmarked != 0 {
		t.Fatalf("%d block events not marked as told", unmarked)
	}
	var list []map[string]any
	raw, _ := json.Marshal(layerCall(t, e.h, "/api/v1/landing/node/list", map[string]any{}, 2, 1).Data)
	_ = json.Unmarshal(raw, &list)
	for _, v := range list {
		if v["id"].(float64) != 4 {
			continue
		}
		block := v["scanBlock"].(map[string]any)
		if block["message"] != "该落地节点因检测到对同一目标的大量连接（20 秒内 300 次，目标 198.51.100.20:8443）已被禁用，如有疑问请联系管理员" || block["typeLabel"] != "单目标洪水" {
			t.Fatalf("owner message %v", block)
		}
	}
	if b, _ := e.r.LandingScanUserBlock(2); b == nil || b.CreateMessage() != "你的落地节点因检测到对同一目标的大量连接（20 秒内 300 次，目标 198.51.100.20:8443）已被禁用，暂不能新建落地节点，如有疑问请联系管理员" {
		t.Fatalf("create refusal %+v", b)
	}
	if text := landingScanFloodBlockText([]string{"· ss"}); !strings.HasPrefix(text, "⚠️ 落地节点因「禁止端口扫描」规则已被禁用\n· ss") {
		t.Fatal(text)
	}
	if out := layerCall(t, e.h, "/api/v1/landing/node/scan/unblock", map[string]any{"id": 4}, 1, 0); out.Code != 0 {
		t.Fatal(out.Msg)
	}
	e.h.egressSyncWG.Wait()
	if n, _ := e.r.GetLandingNode(4); n.Status != "active" || n.ScanBlockedAt != 0 {
		t.Fatalf("解除禁用 %+v", n)
	}

	// Shares never get it.
	if st, label := landingScanFloodState(&model.LandingServer{Source: "shared"}, nil, landingegress.ScanGuardDefaults(), -1); st != "shared" || label != "共享服务器暂不支持" {
		t.Fatal(st, label)
	}
	// Turning the whole rule off: no flood keys, user view back to plan 202.
	save(map[string]any{"on": false})
	sync()
	if s := scanJSON(); strings.Contains(s, "flood") {
		t.Fatalf("rule off still sends flood: %s", s)
	}
	for k := range nodeRulesScan(2, 1, 4) {
		if strings.HasPrefix(k, "flood") {
			t.Fatalf("rule off user view has %s", k)
		}
	}
}

// serverCardScan: the admin server card's 禁止端口扫描 block.
func serverCardScan(t *testing.T, e *flowTestEnv, id int64) map[string]any {
	t.Helper()
	var list []map[string]any
	raw, _ := json.Marshal(layerCall(t, e.h, "/api/v1/landing/server/list", map[string]any{}, 1, 0).Data)
	_ = json.Unmarshal(raw, &list)
	for _, v := range list {
		if fmt.Sprint(v["id"]) == fmt.Sprint(id) {
			if sg, ok := v["scanGuard"].(map[string]any); ok {
				return sg
			}
		}
	}
	t.Fatalf("server %d card not found", id)
	return nil
}
