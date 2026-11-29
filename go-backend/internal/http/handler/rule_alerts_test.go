package handler

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/tgbot"
	"go-backend/internal/tgbot/tgtest"
)

// memAlertRows applies a plan to an in-memory copy of rule_alert_state.
type memAlertRows struct {
	rows   []model.RuleAlertState
	nextID int64
}

func (m *memAlertRows) apply(p ruleAlertPlan) {
	del := map[int64]bool{}
	for _, id := range p.deleteIDs {
		del[id] = true
	}
	for _, s := range p.save {
		if s.ID == 0 {
			m.nextID++
			s.ID = m.nextID
			m.rows = append(m.rows, s)
			continue
		}
		for i := range m.rows {
			if m.rows[i].ID == s.ID {
				m.rows[i] = s
			}
		}
	}
	kept := m.rows[:0]
	for _, r := range m.rows {
		if !del[r.ID] {
			kept = append(kept, r)
		}
	}
	m.rows = kept
}

func (m *memAlertRows) state(key string) string {
	for _, r := range m.rows {
		if r.AlertKey == key {
			return r.State
		}
	}
	return ""
}

func testAlert(key, subject, label string) ruleAlert {
	return ruleAlert{Key: key, Subject: subject, Level: "error", Label: label, Detail: "d", Fix: "f"}
}

// TestPlanRuleAlertsTransitions (plan 337): the first pass only records, the
// second tells what is still there as the 首次汇总; a told alert is not told
// again while it lasts; its recovery needs two absent passes and is told
// once; a flapping alert waits out the hourly gap; a pending alert that
// vanishes is dropped silently; a deleted subject recovers as 「已删除」;
// cleared rows are pruned after a day.
func TestPlanRuleAlertsTransitions(t *testing.T) {
	m := &memAlertRows{}
	t0 := time.Date(2026, 11, 29, 5, 0, 0, 0, time.UTC)
	a := testAlert("ls:1:scan-error", "ls:1", "服务器「A」：禁止端口扫描检测异常")
	b := testAlert("fw:7:cn", "fw:7", "转发「x」：落地地址在中国大陆，已自动暂停")
	subjects := map[string]bool{"ls:1": true, "fw:7": true}
	missing := map[string]time.Time{}
	pass := func(at time.Time, cur ...ruleAlert) ruleAlertPlan {
		t.Helper()
		set := map[string]ruleAlert{}
		for _, x := range cur {
			set[x.Key] = x
		}
		p := planRuleAlerts(set, subjects, m.rows, missing, at)
		m.apply(p)
		missing = p.missing
		return p
	}
	at := func(min int) time.Time { return t0.Add(time.Duration(min) * time.Minute) }

	if p := pass(at(0), a); len(p.news) != 0 || p.firstRun {
		t.Fatalf("first pass must only record: %+v", p)
	}
	if m.state(model.RuleAlertInitKey) != ruleAlertPending || m.state(a.Key) != ruleAlertPending {
		t.Fatalf("rows after pass 1: %+v", m.rows)
	}
	p := pass(at(5), a)
	if !p.firstRun || len(p.news) != 1 || p.news[0].Key != a.Key {
		t.Fatalf("pass 2 = 首次汇总 with A: %+v", p)
	}
	if p := pass(at(10), a); len(p.news) != 0 || len(p.save) != 0 || p.firstRun {
		t.Fatalf("a told alert is not told again (and nothing written): %+v", p)
	}
	// New alert B: held one pass, then told (not as 首次汇总).
	if p := pass(at(15), a, b); len(p.news) != 0 {
		t.Fatalf("B held: %+v", p)
	}
	if p := pass(at(20), a, b); len(p.news) != 1 || p.news[0].Key != b.Key || p.firstRun {
		t.Fatalf("B told: %+v", p)
	}
	// A recovers: one absent pass is not enough, the second tells it once.
	if p := pass(at(25), b); len(p.recovered) != 0 {
		t.Fatalf("recovery held: %+v", p)
	}
	p = pass(at(30), b)
	if len(p.recovered) != 1 || p.recovered[0] != "✅ 已恢复：服务器「A」：禁止端口扫描检测异常" {
		t.Fatalf("recovery: %+v", p.recovered)
	}
	if p := pass(at(35), b); len(p.recovered) != 0 {
		t.Fatalf("recovery told twice: %+v", p)
	}
	// A comes back 35 min after its notice: waits for the hourly gap.
	for _, min := range []int{40, 45, 50, 55, 60} {
		if p := pass(at(min), a, b); len(p.news) != 0 {
			t.Fatalf("flapping A told at +%d: %+v", min, p)
		}
	}
	if p := pass(at(65), a, b); len(p.news) != 1 || p.news[0].Key != a.Key {
		t.Fatalf("A told again after the gap: %+v", p)
	}
	// A blinks out and back within one pass: no recovery, no new notice.
	pass(at(70), b)
	if p := pass(at(75), a, b); len(p.news) != 0 || len(p.recovered) != 0 {
		t.Fatalf("a one-pass blink: %+v", p)
	}
	// Pending (never told) alert C vanishes: dropped silently.
	c := testAlert("ls:1:vendor-unset", "ls:1", "服务器「A」：屏蔽本机厂商官网未生效：未设置厂商")
	pass(at(80), a, b, c)
	if p := pass(at(85), a, b); len(p.recovered) != 0 || m.state(c.Key) != "" {
		t.Fatalf("pending C dropped silently: %+v rows %+v", p, m.rows)
	}
	// The forward is deleted: B recovers as 「已删除」.
	delete(subjects, "fw:7")
	pass(at(90), a)
	p = pass(at(95), a)
	if len(p.recovered) != 1 || !strings.Contains(p.recovered[0], "转发已删除") {
		t.Fatalf("deleted subject: %+v", p.recovered)
	}
	// Cleared rows are pruned after a day.
	pass(at(95+24*60+5), a)
	if m.state(b.Key) != "" {
		t.Fatalf("cleared B not pruned: %+v", m.rows)
	}
	if m.state(a.Key) != ruleAlertSent {
		t.Fatalf("A still told: %+v", m.rows)
	}
}

// TestRuleAlertMessage (plan 337): one message, new errors first, recoveries,
// events; at most 10 items with the rest counted; 首次汇总 header.
func TestRuleAlertMessage(t *testing.T) {
	items := []ruleAlertItem{{kind: "event", text: "✅ 已解除禁用：x"}, {kind: "recover", text: "✅ 已恢复：y"}}
	for i := 0; i < 6; i++ {
		items = append(items, ruleAlertItem{kind: "new", level: "warn", text: fmt.Sprintf("🟠 w%d", i)})
		items = append(items, ruleAlertItem{kind: "new", level: "error", text: fmt.Sprintf("🔴 e%d", i)})
	}
	text := ruleAlertMessage(items, false)
	lines := strings.Split(text, "\n")
	if lines[0] != "⚠️ 规则告警：12 项新问题，1 项已恢复" {
		t.Fatalf("head %q", lines[0])
	}
	if lines[1] != "🔴 e0" || lines[6] != "🔴 e5" || lines[7] != "🟠 w0" || lines[10] != "🟠 w3" {
		t.Fatalf("order:\n%s", text)
	}
	if !strings.Contains(text, "…另有 4 项（新问题 2，已恢复 1，解除禁用 1）") || strings.Contains(text, "已解除禁用：x") {
		t.Fatalf("rest:\n%s", text)
	}
	if !strings.HasSuffix(text, "同一项 1 小时内最多提醒一次；处理好后会再发「已恢复」。") {
		t.Fatalf("footer:\n%s", text)
	}
	if got := ruleAlertMessage(items[:2], false); !strings.HasPrefix(got, "✅ 规则告警已恢复：1 项\n✅ 已恢复：y\n✅ 已解除禁用：x") || strings.Contains(got, "1 小时") {
		t.Fatalf("recover + event:\n%s", got)
	}
	if got := ruleAlertMessage(items[:1], false); got != "ℹ️ 禁止端口扫描：已解除禁用\n✅ 已解除禁用：x" {
		t.Fatalf("event only:\n%s", got)
	}
	if got := ruleAlertMessage(items[2:3], true); !strings.HasPrefix(got, "⚠️ 规则告警 · 首次汇总：1 项（升级前就存在的问题）") {
		t.Fatalf("first run:\n%s", got)
	}
	// Ten long items would pass Telegram's 4096 limit: fewer are listed.
	big := []ruleAlertItem{}
	for i := 0; i < 12; i++ {
		big = append(big, ruleAlertItem{kind: "new", level: "error", text: ruleAlertItemText(ruleAlert{Level: "error", Label: fmt.Sprint("L", i), Detail: strings.Repeat("长", 600)})})
	}
	if got := ruleAlertMessage(big, false); utf16Len(got) > ruleAlertTextMax || !strings.Contains(got, "…另有 ") || strings.Count(got, "🔴 L") < 8 {
		t.Fatalf("length cap: %d chars, %d items", utf16Len(got), strings.Count(got, "🔴 L"))
	}
	long := ruleAlertItemText(ruleAlert{Level: "error", Label: "L", Detail: strings.Repeat("长", 600)})
	if r := []rune(long); len(r) != ruleAlertItemMax || !strings.HasSuffix(long, "…") {
		t.Fatalf("item cap: %d", len(r))
	}
}

func ruleServerView(t *testing.T, raw string) ruleAlertServer {
	t.Helper()
	var v map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	s, err := ruleAlertServerFromView(v)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func reasonKeys(rs []ruleReason) string {
	keys := []string{}
	for _, r := range rs {
		keys = append(keys, r.Key)
	}
	sort.Strings(keys)
	return strings.Join(keys, ",")
}

// TestLandingServerRuleReasons (plan 337): the Go mirror of the 服务器 card ⚠
// gives every rule reason (same keys as serverAdminAttention) and leaves the
// non-rule ones out (plain Core 待升级, 连接数按入站 only, shared-hold).
func TestLandingServerRuleReasons(t *testing.T) {
	ok := `"egress":{"state":"applied","supported":true,"abuseDefaults":"active","checkedAt":1,"restartConfirmed":true,"realityGuard":{"enabled":true,"state":"on"}}`
	cases := []struct{ name, view, want string }{
		{"healthy native", `{"name":"S","source":"native",` + ok + `,"scanGuard":{"state":"on","floodState":"on"}}`, ""},
		{"no egress (user view)", `{"name":"S","source":"native"}`, ""},
		{"egress error + withheld", `{"name":"S","source":"native","egress":{"state":"error","error":"bad rule","withheldNodes":2,"supported":true,"restartConfirmed":true}}`, "egress-error,withheld"},
		{"scan + flood read errors", `{"name":"S","source":"native",` + ok + `,"scanGuard":{"state":"error","floodState":"error"}}`, "scan-error"},
		{"flood read error", `{"name":"S","source":"native",` + ok + `,"scanGuard":{"state":"on","floodState":"error"}}`, "flood-error"},
		{"core upgrade, scan waits", `{"name":"S","source":"native","egress":{"state":"applied","supported":true,"restartConfirmed":true,"coreUpgradeRequired":true},"scanGuard":{"state":"core","floodState":"core"}}`, "scan-core"},
		{"core upgrade, flood waits", `{"name":"S","source":"native","egress":{"state":"applied","supported":true,"restartConfirmed":true,"coreUpgradeRequired":true},"scanGuard":{"state":"on","floodState":"core"}}`, "flood-core"},
		{"plain core upgrade = not a rule", `{"name":"S","source":"native","egress":{"state":"applied","supported":true,"restartConfirmed":true,"coreUpgradeRequired":true},"scanGuard":{"state":"on","floodState":"on"}}`, ""},
		{"core upgrade confirmed", `{"name":"S","source":"native","egress":{"state":"applied","supported":true,"restartConfirmed":true,"coreUpgradeRequired":true,"coreUpgradeConfirmed":true},"scanGuard":{"state":"core","floodState":"core"}}`, ""},
		{"flood core without download", `{"name":"S","source":"native",` + ok + `,"scanGuard":{"state":"on","floodState":"core"}}`, "flood-core"},
		{"restart for abuse + guard + egress", `{"name":"S","source":"native","egress":{"state":"restart_required","supported":true,"abuseDefaults":"restart","abuseRules":["屏蔽 25 端口","屏蔽 BT"],"checkedAt":5,"realityGuard":{"enabled":true,"state":"restart"}}}`, "core-restart"},
		{"restart before first report", `{"name":"S","source":"native","egress":{"state":"applied","supported":true,"abuseDefaults":"restart","checkedAt":0}}`, ""},
		{"old agent: rules", `{"name":"S","source":"native","protocols":["vless_reality_vision"],"egress":{"state":"","supported":false,"restartConfirmed":true,"realityGuard":{"enabled":true,"state":"agent_old"}},"scanGuard":{"state":"agent","floodState":"agent"},"connModeSupported":false}`, "agent"},
		{"old agent: flood only", `{"name":"S","source":"native",` + ok + `,"scanGuard":{"state":"on","floodState":"agent"}}`, "agent"},
		{"old agent: conn mode only = not a rule", `{"name":"S","source":"native",` + ok + `,"scanGuard":{"state":"on","floodState":"on"},"connModeSupported":false}`, ""},
		{"guard error", `{"name":"S","source":"native","egress":{"state":"applied","supported":true,"restartConfirmed":true,"realityGuard":{"enabled":true,"state":"error"}}}`, "guard-error"},
		{"vendor unset (node)", `{"name":"S","source":"native",` + ok + `,"vendorOn":true,"vendorOptions":[],"vendorFromNode":true,"vendor":""}`, "vendor-unset"},
		{"vendor other", `{"name":"S","source":"native",` + ok + `,"vendorOn":true,"vendorOptions":[{"key":"dmit"}],"vendorFromNode":true,"vendorOther":"Foo","vendor":""}`, "vendor-other"},
		{"vendor off globally", `{"name":"S","source":"native",` + ok + `,"vendorOn":false,"vendorOptions":[],"vendor":""}`, ""},
		{"reality on CF + exposed", `{"name":"S","source":"native",` + ok + `,"realityRisk":{"listeners":3,"guardState":"off","guardExposed":true,"cfDests":[{"host":"www.cloudflare.com","nodes":2,"default":true}]}}`, "reality-cf,reality-guard-exposed"},
		{"exposed but native guard restart", `{"name":"S","source":"native","egress":{"state":"applied","supported":true,"restartConfirmed":true,"realityGuard":{"enabled":true,"state":"restart"}},"realityRisk":{"listeners":3,"guardState":"restart","guardExposed":true,"cfDests":[]}}`, ""},
		{"shared: hold not a rule, scan ignored", `{"name":"S","source":"shared","sharedHold":"held","egress":{"state":"error","supported":true},"scanGuard":{"state":"error"},"vendorOn":true,"vendorOptions":[],"vendor":""}`, "egress-error,vendor-unset"},
		{"shared exposed", `{"name":"S","source":"shared","egress":{"state":"applied","supported":true},"realityRisk":{"listeners":1,"guardState":"shared","guardExposed":true,"cfDests":[]}}`, "reality-guard-exposed"},
	}
	for _, c := range cases {
		got := landingServerRuleReasons(ruleServerView(t, c.view))
		if k := reasonKeys(got); k != c.want {
			t.Errorf("%s: keys %q, want %q (%+v)", c.name, k, c.want, got)
		}
		for _, r := range got {
			if r.Title == "" || r.Fix == "" || (r.Level != "error" && r.Level != "warn") {
				t.Errorf("%s: incomplete reason %+v", c.name, r)
			}
		}
	}
	restart := landingServerRuleReasons(ruleServerView(t, cases[10].view))
	if restart[0].Title != "落地 Core 需要重启一次，内置防滥用规则（屏蔽 25 端口、屏蔽 BT）、Reality 防盗、出站与路由才会生效" {
		t.Fatalf("restart title %q", restart[0].Title)
	}
	agent := landingServerRuleReasons(ruleServerView(t, cases[12].view))
	if agent[0].Title != "节点程序版本过旧，出站与路由、Reality 防盗、禁止端口扫描未生效" {
		t.Fatalf("agent title %q", agent[0].Title)
	}
}

// ruleAlertTestEnv: a handler on a fresh DB with one native landing server
// (Bestvm US on node 2, user 2 has a node there) and a captured send.
type ruleAlertTestEnv struct {
	*flowTestEnv
	mu   sync.Mutex
	sent []string
}

func newRuleAlertTestEnv(t *testing.T) *ruleAlertTestEnv {
	t.Helper()
	e := &ruleAlertTestEnv{flowTestEnv: newFlowTestEnv(t)}
	e.addUser(2)
	e.exec("UPDATE user SET user = 'usb2' WHERE id = 2")
	e.addNode(2, "landing-secret")
	e.exec("UPDATE node SET name = 'Bestvm US', landing_capable = ?, landing_egress = 1, landing_guard = 1, landing_scan_guard = 2, vendors = 'bestvm' WHERE id = 2", true)
	for _, v := range []interface{}{
		&model.LandingServer{ID: 1, NodeID: 2, Source: "native", Name: "Bestvm US", PublicHost: "203.0.113.2", PortMin: 30000, PortMax: 30010, FlowType: 2, TrafficRatio: 1, Status: "active",
			Protocols: `["ss2022"]`, EgressReady: true, EgressRestartOK: true, EgressState: "applied", ScanState: "on", ScanFloodState: "on"},
		&model.LandingNode{ID: 4, UserID: 2, LandingServerID: 1, Name: "us-ss", Protocol: "ss2022", Port: 30004, InboundTag: "flvxl-4", Status: "active"},
	} {
		if err := e.r.DB().Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	e.setSend(e.h)
	return e
}

func (e *ruleAlertTestEnv) setSend(h *Handler) {
	h.ruleAlertNote.gap = time.Millisecond
	h.ruleAlertNote.send = func(text string) {
		e.mu.Lock()
		e.sent = append(e.sent, text)
		e.mu.Unlock()
	}
}

// pass runs one evaluation at t and waits for the flush; returns new messages.
func (e *ruleAlertTestEnv) pass(h *Handler, at time.Time) []string {
	e.t.Helper()
	e.mu.Lock()
	before := len(e.sent)
	e.mu.Unlock()
	h.evaluateRuleAlerts(at)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.ruleAlertNote.mu.Lock()
		idle := h.ruleAlertNote.timer == nil && len(h.ruleAlertNote.items) == 0
		h.ruleAlertNote.mu.Unlock()
		if idle {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.sent[before:]...)
}

// TestRuleAlertsEndToEnd (plan 337) on a real DB: a scan read error on a
// native server is told once (then nothing while it lasts), a panel
// restart (new handler, same DB) sends nothing again, the fix brings one
// 「已恢复」, a mainland-paused forward and a 线路机不合规 forward are told
// with user / tunnel names, and a deleted server recovers as 「已删除」.
func TestRuleAlertsEndToEnd(t *testing.T) {
	e := newRuleAlertTestEnv(t)
	t0 := time.Now()
	at := func(min int) time.Time { return t0.Add(time.Duration(min) * time.Minute) }

	if got := e.pass(e.h, at(0)); len(got) != 0 {
		t.Fatalf("healthy: %q", got)
	}
	e.exec("UPDATE landing_server SET scan_state = 'error' WHERE id = 1")
	if got := e.pass(e.h, at(5)); len(got) != 0 {
		t.Fatalf("held one pass: %q", got)
	}
	got := e.pass(e.h, at(10))
	if len(got) != 1 || !strings.HasPrefix(got[0], "⚠️ 规则告警：1 项新问题") ||
		!strings.Contains(got[0], "🔴 服务器「Bestvm US」：禁止端口扫描检测异常：读取落地 Core 的扫描记录失败") ||
		!strings.Contains(got[0], "在用用户：usb2") || !strings.Contains(got[0], "处理：「服务器」页 → Bestvm US →「设置」→ 出站与路由") {
		t.Fatalf("new alert: %q", got)
	}
	for _, min := range []int{15, 20} {
		if got := e.pass(e.h, at(min)); len(got) != 0 {
			t.Fatalf("repeat at +%d: %q", min, got)
		}
	}

	// Panel restart: a new handler on the same DB sends nothing again.
	h2 := &Handler{repo: e.r}
	e.setSend(h2)
	for _, min := range []int{25, 30, 35} {
		if got := e.pass(h2, at(min)); len(got) != 0 {
			t.Fatalf("after restart +%d: %q", min, got)
		}
	}

	// Fixed: one 「已恢复」 after two passes.
	e.exec("UPDATE landing_server SET scan_state = 'on' WHERE id = 1")
	if got := e.pass(h2, at(40)); len(got) != 0 {
		t.Fatalf("recovery held: %q", got)
	}
	got = e.pass(h2, at(45))
	if len(got) != 1 || got[0] != "✅ 规则告警已恢复：1 项\n✅ 已恢复：服务器「Bestvm US」：禁止端口扫描检测异常：读取落地 Core 的扫描记录失败" {
		t.Fatalf("recovery: %q", got)
	}

	// Forwards: mainland-paused + 线路机不合规, merged into one message.
	e.addTunnel(9, 1, 1)
	e.exec("UPDATE tunnel SET name = '沪美 线路机' WHERE id = 9")
	e.addForward(21, 2, 9)
	e.exec("UPDATE forward SET name = 'usb2-cn', user_name = 'usb2', cn_blocked = ?, cn_blocked_reason = '落地地址 1.2.3.4 位于中国大陆', status = 0 WHERE id = 21", true)
	e.addForward(22, 2, 9)
	e.exec("UPDATE forward SET name = 'usb2-line', user_name = 'usb2', remote_addr = '198.51.100.7:443' WHERE id = 22")
	e.addNode(3, "line-secret")
	e.exec("UPDATE node SET line_machine = ? WHERE id = 3", true)
	if err := e.r.DB().Create(&model.ChainTunnel{TunnelID: 9, ChainType: "1", NodeID: 3}).Error; err != nil {
		t.Fatal(err)
	}
	e.pass(h2, at(50))
	got = e.pass(h2, at(55))
	if len(got) != 1 || !strings.HasPrefix(got[0], "⚠️ 规则告警：3 项新问题") ||
		!strings.Contains(got[0], "🔴 转发「usb2-cn」：落地地址在中国大陆，已自动暂停\n  落地地址 1.2.3.4 位于中国大陆。规则：转发不能落地到中国大陆，面板每 10 分钟检查一次。\n  用户：usb2 · 隧道：沪美 线路机") ||
		!strings.Contains(got[0], "🟠 转发「usb2-line」：线路机不合规") || !strings.Contains(got[0], "🟠 转发「usb2-cn」：线路机不合规") {
		t.Fatalf("forwards: %q", got)
	}

	// The server is deleted: 「已删除」 instead of 「已恢复」.
	e.exec("UPDATE landing_server SET scan_state = 'error' WHERE id = 1")
	e.pass(h2, at(60))
	e.pass(h2, at(65)) // still pending: the last notice (+10) is < 1 h ago
	if got := e.pass(h2, at(110)); len(got) != 1 || !strings.Contains(got[0], "禁止端口扫描检测异常") {
		t.Fatalf("told again after the hourly gap: %q", got)
	}
	e.exec("DELETE FROM landing_node WHERE landing_server_id = 1")
	e.exec("DELETE FROM landing_server WHERE id = 1")
	e.pass(h2, at(115))
	got = e.pass(h2, at(120))
	if len(got) != 1 || !strings.Contains(got[0], "✅ 已不再提醒（服务器已删除）：服务器「Bestvm US」：禁止端口扫描检测异常") {
		t.Fatalf("deleted server: %q", got)
	}
}

// TestRuleAlertsTelegram (plan 337): the real send path — the same bot and
// chats as every panel notice (fake Telegram), and the 解除禁用 line.
func TestRuleAlertsTelegram(t *testing.T) {
	e := newRuleAlertTestEnv(t)
	fake := tgtest.New("7012345678:AAContractTokenForRuleAlerts000000000")
	defer fake.Close()
	if err := e.r.UpsertConfig(tgbot.KeyToken, "7012345678:AAContractTokenForRuleAlerts000000000", time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.r.TGBotAddChat(model.TGBotChat{ChatID: -100777, Kind: "supergroup", Title: "运维群"}, 5); err != nil {
		t.Fatal(err)
	}
	e.h.SetTelegramBotOptions(func(o *tgbot.Options) { o.APIBase, o.SendGap = fake.URL(), -1 })
	e.h.ruleAlertNote.send = nil // real path: sendScanNotice → SendNotice

	var n model.LandingNode
	if err := e.r.DB().First(&n, 4).Error; err != nil {
		t.Fatal(err)
	}
	e.h.notifyScanUnblock(&n, "admin")
	calls := fake.WaitCalls("sendMessage", 1, 3*time.Second)
	if len(calls) != 1 || calls[0].Int("chat_id") != -100777 ||
		calls[0].Str("text") != "ℹ️ 禁止端口扫描：已解除禁用\n✅ 已解除禁用：落地节点「us-ss」（用户 usb2，服务器 Bestvm US），操作人 admin" {
		t.Fatalf("unblock line: %+v", calls)
	}

	t0 := time.Now()
	e.exec("UPDATE landing_server SET egress_state = 'error', egress_error = 'Core 拒绝：rule 3 invalid' WHERE id = 1")
	e.h.evaluateRuleAlerts(t0)
	e.h.evaluateRuleAlerts(t0.Add(5 * time.Minute))
	calls = fake.WaitCalls("sendMessage", 2, 3*time.Second)
	if len(calls) != 2 || !strings.Contains(calls[1].Str("text"), "🔴 服务器「Bestvm US」：出站与路由应用失败：Core 拒绝：rule 3 invalid") {
		t.Fatalf("state alert over Telegram: %+v", calls)
	}
}
