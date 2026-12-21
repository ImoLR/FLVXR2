package handler

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"go-backend/internal/ddns"
	"go-backend/internal/store/model"
	"go-backend/internal/ws"
)

// Plan 444 「DDNS 永远跟着节点 IP」.

const (
	manianOld  = "111.253.252.243"
	manianNew  = "114.41.82.10"
	manianV6   = "2001:b011:9805:15db:be24:11ff:fed1:2032"
	manianDom  = "boilhinet2.imgamer.top"
	manianLate = "114.41.99.7"
)

func (l *ddnsLab) saveA(dom, source string) {
	l.t.Helper()
	cfg := map[string]interface{}{"enabled": true, "providerId": 1, "keepAddress": true, "records": []interface{}{
		map[string]interface{}{"domain": dom, "type": "A", "role": "main", "source": source},
	}}
	if code, msg, _ := adminPost(l.t, l.h.nodeUpdate, l.node48Body(cfg)); code != 0 {
		l.t.Fatalf("save: %d %s", code, msg)
	}
	l.wait()
}

func (l *ddnsLab) cfContent(dom, typ string) string {
	got := l.cf.find(dom, typ)
	if len(got) != 1 {
		l.t.Fatalf("cloudflare %s %s = %+v", typ, dom, got)
	}
	return got[0].Content
}

// (a) The 12-21 incident: record source 「面板看到的出口 IPv4」, the agent
// comes back over IPv6 and reports its new egress IPv4 two seconds later —
// the record follows right after the report event (no 「noaddr」, no wait
// for a timer).
func TestDDNSFollowIncidentPanelSourceAgentOnIPv6(t *testing.T) {
	l := newDDNSLab(t)
	l.clientIP = manianOld // agent on IPv4
	l.exec(`UPDATE node SET reported_ip_v4 = ? WHERE id = 23`, manianOld)
	l.saveA(manianDom, ddns.SourcePanel)
	if rec := l.records()[manianDom]; rec.Status != model.DDNSStatusSynced || rec.CurrentIP != manianOld {
		t.Fatalf("first sync: %+v", rec)
	}

	// 09:39:11 the line redialed; the agent reconnects over IPv6.
	l.clientIP = manianV6
	l.h.ddnsNodeOnline(23)
	l.wait()
	if rec := l.records()[manianDom]; rec.Status != model.DDNSStatusSynced || rec.CurrentIP != manianOld || rec.LastError != "" {
		t.Fatalf("after the IPv6 reconnect (reported IPv4 not in yet): %+v", rec)
	}

	// 09:39:13 the agent's public-IP check reports the new IPv4.
	calls := l.cf.totalCalls()
	l.h.applyNodePublicIPReport(23, manianNew, "")
	l.wait()
	rec := l.records()[manianDom]
	if rec.Status != model.DDNSStatusSynced || rec.CurrentIP != manianNew {
		t.Fatalf("after the report: %+v", rec)
	}
	if got := l.cfContent(manianDom, "A"); got != manianNew {
		t.Fatalf("cloudflare after the report = %s", got)
	}
	if n := l.cf.totalCalls() - calls; n != 1 {
		t.Fatalf("report event made %d Cloudflare calls, want 1 (one PUT)", n)
	}

	// Nothing known anywhere: noaddr names what was tried, DNS stays.
	l.exec(`UPDATE node SET reported_ip_v4 = '' WHERE id = 23`)
	l.h.onNodeAddrs(23, ws.NodeAddrs{V4: []string{}, V6: []string{manianV6}})
	l.wait()
	rec = l.records()[manianDom]
	if rec.Status != model.DDNSStatusNoAddr || rec.CurrentIP != manianNew ||
		rec.LastError != "找不到公网 IPv4（已试：面板看到的连接、节点上报的出口 IPv4、节点网卡）" {
		t.Fatalf("noaddr: %+v", rec)
	}
	// The NIC report brings a public IPv4 (no event for the A source itself):
	// the 5-minute pass picks it up.
	l.h.ddnsState().mu.Lock()
	l.h.ddnsState().addrs[23] = ddns.AgentAddrs{V4: []string{manianLate}, V6: []string{manianV6}}
	l.h.ddnsState().mu.Unlock()
	if n := l.h.ddnsConsistencyPass(context.Background()); n != 1 {
		t.Fatalf("consistency pass synced %d nodes, want 1", n)
	}
	if rec = l.records()[manianDom]; rec.Status != model.DDNSStatusSynced || rec.CurrentIP != manianLate {
		t.Fatalf("after the pass: %+v", rec)
	}
	if got := l.cfContent(manianDom, "A"); got != manianLate {
		t.Fatalf("cloudflare after the pass = %s", got)
	}
}

// The public-IP hook never reads the DB in the WS read loop: it only queues
// the per-node sync (a node without DDNS returns at once).
func TestDDNSFollowPublicIPHookNonBlocking(t *testing.T) {
	l := newDDNSLab(t)
	start := time.Now()
	for i := 0; i < 50; i++ {
		l.h.onNodePublicIPReport(23) // DDNS off on node 23: no-op sync
	}
	if took := time.Since(start); took > 200*time.Millisecond {
		t.Fatalf("hook took %s", took)
	}
	l.wait()
	if l.cf.totalCalls() != 0 {
		t.Fatal("Cloudflare called for a node without DDNS")
	}
}

// (b) The 5-minute pass: 0 Cloudflare calls while everything matches; a
// record left stale (lost event) or stuck in noaddr is fixed by the next pass.
func TestDDNSFollowConsistencyPassFixesStaleOnly(t *testing.T) {
	l := newDDNSLab(t)
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, l.node48Body(node48DDNS(nil))); code != 0 {
		t.Fatalf("save: %d %s", code, msg)
	}
	l.wait()
	l.agentReports(ctNew, cuIP)
	ctx := context.Background()
	start := l.cf.totalCalls()
	for i := 0; i < 100; i++ {
		if n := l.h.ddnsConsistencyPass(ctx); n != 0 {
			t.Fatalf("pass %d synced %d nodes while everything matches", i, n)
		}
	}
	if n := l.cf.totalCalls() - start; n != 0 {
		t.Fatalf("100 idle passes made %d Cloudflare calls", n)
	}

	// A lost event: the panel holds a newer NIC report than the record.
	m := l.h.ddnsState()
	m.mu.Lock()
	m.addrs[23] = ddns.AgentAddrs{V4: []string{}, V6: []string{ctOld, cuIP}}
	m.mu.Unlock()
	if n := l.h.ddnsConsistencyPass(ctx); n != 1 {
		t.Fatalf("stale pass synced %d nodes, want 1", n)
	}
	if rec := l.records()[ctDom]; rec.CurrentIP != ctOld || rec.Status != model.DDNSStatusSynced {
		t.Fatalf("ct after the pass: %+v", rec)
	}
	if got := l.cfContent(ctDom, "AAAA"); got != ctOld {
		t.Fatalf("cloudflare ct = %s", got)
	}
	after := l.cf.totalCalls()
	if n := l.h.ddnsConsistencyPass(ctx); n != 0 || l.cf.totalCalls() != after {
		t.Fatalf("pass after the fix synced %d nodes / %d calls", n, l.cf.totalCalls()-after)
	}

	// A record stuck in noaddr while its address is known again.
	l.exec(`UPDATE node_ddns_record SET status = 'noaddr', last_error = 'x' WHERE domain = ?`, cuDom)
	if n := l.h.ddnsConsistencyPass(ctx); n != 1 {
		t.Fatalf("noaddr pass synced %d nodes, want 1", n)
	}
	if rec := l.records()[cuDom]; rec.Status != model.DDNSStatusSynced || rec.LastError != "" || rec.CurrentIP != cuIP {
		t.Fatalf("cu after the pass: %+v", rec)
	}

	// The DDNS loop runs the pass on its own every 5 minutes.
	if ddns.ConsistencyEvery != 5*time.Minute {
		t.Fatalf("ConsistencyEvery = %s", ddns.ConsistencyEvery)
	}
}

// ddnsAlertEnv runs rule-alert passes with a synchronous flush (the shared
// ruleAlertTestEnv.pass can return between the flush and the send).
type ddnsAlertEnv struct{ *ruleAlertTestEnv }

func (e ddnsAlertEnv) setSend(h *Handler) {
	e.ruleAlertTestEnv.setSend(h)
	h.ruleAlertNote.gap = time.Hour // the timer never fires during a test; pass flushes
}

func (e ddnsAlertEnv) pass(h *Handler, at time.Time) []string {
	e.mu.Lock()
	before := len(e.sent)
	e.mu.Unlock()
	h.evaluateRuleAlerts(at)
	h.flushRuleAlerts()
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.sent[before:]...)
}

func (l *ddnsLab) alertEnv() ddnsAlertEnv {
	e := ddnsAlertEnv{&ruleAlertTestEnv{flowTestEnv: l.flowTestEnv}}
	e.setSend(l.h)
	// Rule alerts have run before (prod): no 「首次汇总」.
	now := time.Now().UnixMilli()
	if err := l.r.DB().Create(&model.RuleAlertState{AlertKey: model.RuleAlertInitKey, State: ruleAlertSent, FirstSeenAt: now, LastSeenAt: now, UpdatedTime: now}).Error; err != nil {
		l.t.Fatal(err)
	}
	return e
}

// (c) DNS ≠ the node's IP for two passes → one TG alert; nothing more while
// it lasts, nothing again after a panel restart; one 「已恢复」 after the fix.
func TestDDNSFollowAlertOnceRecoverOnce(t *testing.T) {
	l := newDDNSLab(t)
	e := l.alertEnv()
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, l.node48Body(node48DDNS(nil))); code != 0 {
		t.Fatalf("save: %d %s", code, msg)
	}
	l.wait()
	l.agentReports(ctNew, cuIP)
	t0 := time.Now()
	at := func(min int) time.Time { return t0.Add(time.Duration(min) * time.Minute) }
	if got := e.pass(l.h, at(0)); len(got) != 0 {
		t.Fatalf("healthy: %q", got)
	}

	// Cloudflare refuses every write; the CT address moves.
	l.cf.mu.Lock()
	l.cf.fail = 1 << 20
	l.cf.mu.Unlock()
	l.agentReports(ctOld, cuIP)
	if rec := l.records()[ctDom]; rec.Status != model.DDNSStatusFailed || rec.CurrentIP != ctNew {
		t.Fatalf("failing record: %+v", rec)
	}
	if got := e.pass(l.h, at(5)); len(got) != 0 {
		t.Fatalf("held one pass: %q", got)
	}
	got := e.pass(l.h, at(10))
	want := "🔴 节点「Leikwanhost 沪台IPLC」DDNS：" + ctDom + "（AAAA）\n  DNS 现值 " + ctNew + " → 应为 " + ctOld + "，原因：同步失败："
	if len(got) != 1 || !strings.HasPrefix(got[0], "⚠️ 规则告警：1 项新问题") || !strings.Contains(got[0], want) ||
		!strings.Contains(got[0], "处理：面板每 5 分钟自动重试") || strings.Contains(got[0], cuDom) {
		t.Fatalf("alert: %q", got)
	}
	for _, min := range []int{15, 20} {
		if got := e.pass(l.h, at(min)); len(got) != 0 {
			t.Fatalf("repeat at +%d: %q", min, got)
		}
	}

	// Panel restart: new handler, empty memory, same DB; the agent reconnects.
	h2 := &Handler{repo: l.r}
	m2 := h2.ddnsState()
	m2.newClient = l.cf.client
	m2.now = l.h.ddnsState().now
	m2.session = l.h.ddnsState().session
	h2.nodeCommandSender = l.h.nodeCommandSender
	e.setSend(h2)
	h2.onNodeAddrs(23, ws.NodeAddrs{V4: []string{}, V6: []string{ctOld, cuIP}})
	h2.WaitDDNS()
	for _, min := range []int{25, 30, 35} {
		if got := e.pass(h2, at(min)); len(got) != 0 {
			t.Fatalf("after restart +%d: %q", min, got)
		}
	}

	// Cloudflare is back: the retry fixes the record, one 「已恢复」.
	l.cf.mu.Lock()
	l.cf.fail = 0
	l.cf.mu.Unlock()
	l.advance(time.Hour)
	h2.ddnsDuePass(context.Background())
	if rec := l.records()[ctDom]; rec.Status != model.DDNSStatusSynced || rec.CurrentIP != ctOld {
		t.Fatalf("after the retry: %+v", rec)
	}
	if got := e.pass(h2, at(40)); len(got) != 0 {
		t.Fatalf("recovery held: %q", got)
	}
	got = e.pass(h2, at(45))
	if len(got) != 1 || got[0] != "✅ 规则告警已恢复：1 项\n✅ 已恢复：节点「Leikwanhost 沪台IPLC」DDNS："+ctDom+"（AAAA）" {
		t.Fatalf("recovery: %q", got)
	}
	for _, min := range []int{50, 55} {
		if got := e.pass(h2, at(min)); len(got) != 0 {
			t.Fatalf("after recovery +%d: %q", min, got)
		}
	}
}

// (c2) No address after every fallback on an online node → alert with the
// reason; the agent's report fixes it and the alert recovers.
func TestDDNSFollowAlertNoAddress(t *testing.T) {
	l := newDDNSLab(t)
	e := l.alertEnv()
	l.clientIP = manianV6
	l.exec(`UPDATE node SET reported_ip_v4 = ? WHERE id = 23`, manianOld)
	l.saveA(manianDom, ddns.SourcePanel)
	l.exec(`UPDATE node SET reported_ip_v4 = '' WHERE id = 23`)
	l.h.onNodeAddrs(23, ws.NodeAddrs{V4: []string{}, V6: []string{manianV6}})
	l.wait()
	t0 := time.Now()
	e.pass(l.h, t0)
	got := e.pass(l.h, t0.Add(5*time.Minute))
	if len(got) != 1 || !strings.Contains(got[0], "🔴 节点「Leikwanhost 沪台IPLC」DDNS："+manianDom+"（A）\n  DNS 现值 "+manianOld+"，找不到应指向的地址：找不到公网 IPv4（已试：面板看到的连接、节点上报的出口 IPv4、节点网卡）") {
		t.Fatalf("noaddr alert: %q", got)
	}
	l.h.applyNodePublicIPReport(23, manianNew, "")
	l.wait()
	if rec := l.records()[manianDom]; rec.Status != model.DDNSStatusSynced || rec.CurrentIP != manianNew {
		t.Fatalf("after the report: %+v", rec)
	}
	e.pass(l.h, t0.Add(10*time.Minute))
	if got := e.pass(l.h, t0.Add(15*time.Minute)); len(got) != 1 || !strings.Contains(got[0], "✅ 已恢复：节点「Leikwanhost 沪台IPLC」DDNS："+manianDom+"（A）") {
		t.Fatalf("recovery: %q", got)
	}
}

// (d) An offline node never alerts; an alert told before it went offline
// neither recovers nor repeats while it is away.
func TestDDNSFollowOfflineNoAlert(t *testing.T) {
	l := newDDNSLab(t)
	e := l.alertEnv()
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, l.node48Body(node48DDNS(nil))); code != 0 {
		t.Fatalf("save: %d %s", code, msg)
	}
	l.wait()
	l.agentReports(ctNew, cuIP)
	l.cf.mu.Lock()
	l.cf.fail = 1 << 20
	l.cf.mu.Unlock()
	l.agentReports(ctOld, cuIP)
	l.mu.Lock()
	l.online = false
	l.mu.Unlock()
	t0 := time.Now()
	for i := 0; i < 4; i++ {
		if got := e.pass(l.h, t0.Add(time.Duration(5*i)*time.Minute)); len(got) != 0 {
			t.Fatalf("offline pass %d: %q", i, got)
		}
	}
	// Online: told after two passes; offline again: no 「已恢复」.
	l.mu.Lock()
	l.online = true
	l.mu.Unlock()
	e.pass(l.h, t0.Add(20*time.Minute))
	if got := e.pass(l.h, t0.Add(25*time.Minute)); len(got) != 1 {
		t.Fatalf("online alert: %q", got)
	}
	l.mu.Lock()
	l.online = false
	l.mu.Unlock()
	for i := 6; i < 10; i++ {
		if got := e.pass(l.h, t0.Add(time.Duration(5*i)*time.Minute)); len(got) != 0 {
			t.Fatalf("offline again pass %d: %q", i, got)
		}
	}
	if n := l.h.ddnsConsistencyPass(context.Background()); n != 0 {
		t.Fatalf("consistency pass synced %d offline nodes", n)
	}
}

// (e) DDNS off (or 国内入口不用域名): neither synced by the pass nor alerted;
// a told alert ends with 「已不再提醒」.
func TestDDNSFollowDisabledNodeSkipped(t *testing.T) {
	l := newDDNSLab(t)
	e := l.alertEnv()
	if code, msg, _ := adminPost(t, l.h.nodeUpdate, l.node48Body(node48DDNS(nil))); code != 0 {
		t.Fatalf("save: %d %s", code, msg)
	}
	l.wait()
	l.agentReports(ctNew, cuIP)
	l.cf.mu.Lock()
	l.cf.fail = 1 << 20
	l.cf.mu.Unlock()
	l.agentReports(ctOld, cuIP)
	t0 := time.Now()
	e.pass(l.h, t0)
	if got := e.pass(l.h, t0.Add(5*time.Minute)); len(got) != 1 {
		t.Fatalf("alert: %q", got)
	}
	l.exec(`UPDATE node SET ddns_enabled = ? WHERE id = 23`, false)
	calls := l.cf.totalCalls()
	if n := l.h.ddnsConsistencyPass(context.Background()); n != 0 || l.cf.totalCalls() != calls {
		t.Fatalf("disabled node synced (%d nodes, %d calls)", n, l.cf.totalCalls()-calls)
	}
	e.pass(l.h, t0.Add(10*time.Minute))
	if got := e.pass(l.h, t0.Add(15*time.Minute)); len(got) != 1 || !strings.Contains(got[0], "✅ 已不再提醒（DDNS 已关闭或记录已删除）：节点「Leikwanhost 沪台IPLC」DDNS："+ctDom) {
		t.Fatalf("disabled: %q", got)
	}
	for i := 4; i < 8; i++ {
		if got := e.pass(l.h, t0.Add(time.Duration(5*i)*time.Minute)); len(got) != 0 {
			t.Fatalf("disabled pass %d: %q", i, got)
		}
	}
	// 国内入口不用域名 with DDNS still flagged on: skipped as well.
	l.exec(`UPDATE node SET ddns_enabled = ?, no_domain = ? WHERE id = 23`, true, true)
	checks, err := l.h.ddnsChecks()
	if err != nil || len(checks) != 0 {
		t.Fatalf("no-domain node checked: %d %v", len(checks), err)
	}
}

// Efficiency (plan 444): ~70 records like prod, 100 idle passes of the
// consistency pass and of the alert collector — 0 Cloudflare calls, 0 log
// lines, no goroutine growth; duration and allocations are logged.
func TestDDNSFollowIdlePassEfficiency(t *testing.T) {
	l := newDDNSLab(t)
	const nodes = 35
	m := l.h.ddnsState()
	now := time.Now().UnixMilli()
	for i := 0; i < nodes; i++ {
		id := int64(100 + i)
		rep := fmt.Sprintf("114.41.%d.10", i)
		nic4 := fmt.Sprintf("179.253.%d.113", i)
		v6 := fmt.Sprintf("2001:b011:9805:%x::2032", i+1)
		l.exec(`INSERT INTO node(id, name, secret, server_ip, port, created_time, status, ddns_enabled, ddns_provider_id, ddns_keep_address, reported_ip_v4)
			VALUES(?, ?, ?, '127.0.0.1', '1000-2000', ?, 1, ?, 1, ?, ?)`, id, fmt.Sprintf("node %d", id), fmt.Sprintf("s%d", id), now, true, true, rep)
		m.mu.Lock()
		m.addrs[id] = ddns.AgentAddrs{V4: []string{nic4}, V6: []string{v6}}
		m.mu.Unlock()
		var source, prefix, a string
		switch i % 4 {
		case 0:
			source, prefix, a = ddns.SourceStatic, "120.253.251.132", "120.253.251.132"
		case 1:
			source, a = ddns.SourceReported, rep
		case 2:
			source, a = ddns.SourcePanel, l.clientIP
		default:
			source, a = ddns.SourceIface, nic4
		}
		for _, rec := range []model.NodeDDNSRecord{
			{NodeID: id, Domain: fmt.Sprintf("n%d.imgamer.top", id), RecordType: "A", Role: "main", Source: source, SourcePrefix: prefix, CurrentIP: a},
			{NodeID: id, Domain: fmt.Sprintf("n%d-v6.imgamer.top", id), RecordType: "AAAA", Role: "extra", Source: ddns.SourceAuto, CurrentIP: v6},
		} {
			rec.ZoneID, rec.RecordID, rec.TTL, rec.Status, rec.LastSyncAt, rec.LastCheckAt = "zone1", "r-"+rec.Domain, ddns.RecordTTL, model.DDNSStatusSynced, now, now
			if err := l.r.DB().Create(&rec).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	ctx := context.Background()
	checks, err := l.h.ddnsChecks()
	if err != nil || len(checks) != 2*nodes {
		t.Fatalf("checks: %d %v", len(checks), err)
	}
	for _, c := range checks {
		if c.Off || c.Pick.Addr == "" || ddnsCheckNeedsSync(c) {
			t.Fatalf("lab record not in line: %+v", c)
		}
	}
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	runtime.GC()
	goBefore := runtime.NumGoroutine()
	calls := l.cf.totalCalls()
	var ms0, ms1 runtime.MemStats
	runtime.ReadMemStats(&ms0)
	start := time.Now()
	for i := 0; i < 100; i++ {
		if n := l.h.ddnsConsistencyPass(ctx); n != 0 {
			t.Fatalf("pass %d synced %d nodes", i, n)
		}
	}
	passDur := time.Since(start) / 100
	runtime.ReadMemStats(&ms1)
	passAllocs := (ms1.Mallocs - ms0.Mallocs) / 100
	passBytes := (ms1.TotalAlloc - ms0.TotalAlloc) / 100
	start = time.Now()
	for i := 0; i < 100; i++ {
		out, subjects := map[string]ruleAlert{}, map[string]bool{}
		if err := l.h.collectDDNSAlerts(out, subjects); err != nil {
			t.Fatal(err)
		}
		if len(out) != 0 || len(subjects) != 2*nodes {
			t.Fatalf("collector pass %d: %d alerts, %d subjects", i, len(out), len(subjects))
		}
	}
	alertDur := time.Since(start) / 100
	time.Sleep(50 * time.Millisecond)
	runtime.GC()
	goAfter := runtime.NumGoroutine()
	log.SetOutput(os.Stderr)
	if n := l.cf.totalCalls() - calls; n != 0 {
		t.Fatalf("100 idle passes made %d Cloudflare calls", n)
	}
	if logs.Len() != 0 {
		t.Fatalf("idle passes logged: %q", logs.String())
	}
	if goAfter > goBefore {
		t.Fatalf("goroutines %d → %d", goBefore, goAfter)
	}
	t.Logf("records=%d consistency pass: %s, %d allocs, %d KiB per pass; alert collector: %s per pass; goroutines %d → %d; CF calls 0; log lines 0",
		2*nodes, passDur, passAllocs, passBytes/1024, alertDur, goBefore, goAfter)
}
