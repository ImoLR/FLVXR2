package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// Plan 337 「规则告警全部发 TG」 (user 2026-11-29): every rule-related admin
// warning also reaches the admin on Telegram, not only the page.
//
//   - Event alerts (禁止端口扫描 / 单目标洪水 bans and 仅告警 hits, plans 202 /
//     330) were already sent at once; 解除禁用 now adds a line too.
//   - State alerts: the rule reasons of the 服务器 card ⚠ (the Go mirror of
//     serverAdminAttention below), forwards paused by the mainland-landing
//     rule and 线路机不合规 forwards. One pass every 5 minutes reads what the
//     服务器 / 转发 pages read and compares it with rule_alert_state: a new
//     alert is told once it is still there 4 minutes later (two passes), a
//     told alert that is gone for 4 minutes gets one 「已恢复」 line, each key
//     at most once an hour. Rows survive restarts, so nothing is told twice.

const (
	ruleAlertFirstDelay = 3 * time.Minute
	ruleAlertPeriod     = 5 * time.Minute
	// ruleAlertHold: an alert (or its recovery) must last this long — two
	// passes — before it is told; restarts and reconnect races never page.
	ruleAlertHold = 4 * time.Minute
	// ruleAlertGap: one new-alert notice per key per hour (a flapping key waits).
	ruleAlertGap = time.Hour
	// ruleAlertKeep: cleared rows are kept a day (the hourly gap), then pruned.
	ruleAlertKeep = 24 * time.Hour
	// ruleAlertMaxItems per Telegram message; the rest is counted.
	ruleAlertMaxItems = 10
	// ruleAlertItemMax caps one item's text (a long Core error).
	ruleAlertItemMax = 420
	// ruleAlertTextMax keeps a message under Telegram's 4096 UTF-16 limit
	// (fewer items are listed, the rest counted).
	ruleAlertTextMax = 3900
)

const (
	ruleAlertPending = "pending"
	ruleAlertSent    = "sent"
	ruleAlertCleared = "cleared"
)

// ruleAlert is one alert found by a pass.
type ruleAlert struct {
	Key     string
	Subject string // "ls:<server id>" | "fw:<forward id>"
	Level   string // "error" | "warn"
	// Label: 服务器「X」：禁止端口扫描检测异常 (header of the item, recovery line).
	Label string
	// Detail: what it means (+ who is affected); Fix: what to do.
	Detail string
	Fix    string
	// Keep (plan 399): the state is unknown this pass (node offline / not
	// reported yet) — an alert already on record stays as it is (no recovery,
	// no new notice); nothing new is created.
	Keep bool
}

// ruleAlertItem is one queued Telegram item.
type ruleAlertItem struct {
	kind  string // "new" | "recover" | "event"
	level string
	text  string
}

// ruleAlertNotifier merges the items of a pass and the events arriving
// meanwhile into at most one message a minute (like landingScanNotifier).
type ruleAlertNotifier struct {
	mu      sync.Mutex
	items   []ruleAlertItem
	first   bool // the pending items are the first-run summary
	last    time.Time
	timer   *time.Timer
	gap     time.Duration // 0 = landingScanNoticeGap (tests shorten it)
	missing map[string]time.Time
	// send overrides the Telegram send (tests); nil = sendScanNotice.
	send func(text string)
}

// runRuleAlertLoop evaluates the rule alerts every ruleAlertPeriod.
func (h *Handler) runRuleAlertLoop(ctx context.Context) {
	defer h.jobsWG.Done()
	timer := time.NewTimer(ruleAlertFirstDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			h.evaluateRuleAlerts(time.Now())
			timer.Reset(ruleAlertPeriod)
		}
	}
}

// evaluateRuleAlerts runs one pass: collect, compare with the stored rows,
// store the transitions, queue the Telegram items.
func (h *Handler) evaluateRuleAlerts(now time.Time) {
	if h == nil || h.repo == nil {
		return
	}
	// Plan 402: block notices not sent yet (send failed, panel restarted,
	// bot bound later) are retried with every pass.
	h.notifyScanBlocks()
	started := time.Now()
	cur, subjects, err := h.collectRuleAlerts()
	if err != nil {
		// Never 「recover」 everything because one read failed.
		log.Printf("[rule-alert] pass skipped: %v", err)
		return
	}
	rows, err := h.repo.ListRuleAlertStates()
	if err != nil {
		log.Printf("[rule-alert] pass skipped: %v", err)
		return
	}
	plan := planRuleAlerts(cur, subjects, rows, h.ruleAlertMissing(), now)
	if err := h.repo.SaveRuleAlertStates(plan.save, plan.deleteIDs); err != nil {
		log.Printf("[rule-alert] state not saved, nothing sent: %v", err)
		return
	}
	h.ruleAlertNote.mu.Lock()
	h.ruleAlertNote.missing = plan.missing
	h.ruleAlertNote.mu.Unlock()
	for _, a := range plan.news {
		log.Printf("[rule-alert] new %s: %s", a.Key, a.Label)
	}
	for _, line := range plan.recovered {
		log.Printf("[rule-alert] %s", line)
	}
	if took := time.Since(started); took > 2*time.Second {
		log.Printf("[rule-alert] pass took %s (%d alerts)", took.Round(time.Millisecond), len(cur))
	}
	if len(plan.news) == 0 && len(plan.recovered) == 0 {
		return
	}
	items := make([]ruleAlertItem, 0, len(plan.news)+len(plan.recovered))
	for _, a := range plan.news {
		items = append(items, ruleAlertItem{kind: "new", level: a.Level, text: ruleAlertItemText(a)})
	}
	for _, line := range plan.recovered {
		items = append(items, ruleAlertItem{kind: "recover", text: line})
	}
	h.queueRuleAlertItems(items, plan.firstRun)
}

func (h *Handler) ruleAlertMissing() map[string]time.Time {
	st := &h.ruleAlertNote
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make(map[string]time.Time, len(st.missing))
	for k, v := range st.missing {
		out[k] = v
	}
	return out
}

// ruleAlertPlan is the outcome of one pass (pure, see planRuleAlerts).
type ruleAlertPlan struct {
	save      []model.RuleAlertState
	deleteIDs []int64
	news      []ruleAlert
	recovered []string
	missing   map[string]time.Time
	firstRun  bool
}

// planRuleAlerts compares the alerts of a pass with the stored rows.
// missing: since when a told alert is absent (memory only: after a restart
// a recovery takes two passes again).
func planRuleAlerts(cur map[string]ruleAlert, subjects map[string]bool, rows []model.RuleAlertState, missing map[string]time.Time, now time.Time) ruleAlertPlan {
	nowMs := now.UnixMilli()
	hold, gap, keep := ruleAlertHold.Milliseconds(), ruleAlertGap.Milliseconds(), ruleAlertKeep.Milliseconds()
	p := ruleAlertPlan{missing: map[string]time.Time{}}
	byKey := map[string]model.RuleAlertState{}
	var init *model.RuleAlertState
	for i := range rows {
		if rows[i].AlertKey == model.RuleAlertInitKey {
			r := rows[i]
			init = &r
			continue
		}
		byKey[rows[i].AlertKey] = rows[i]
	}
	// First pass ever: everything found is pending; the next pass tells what
	// is still there as one 「首次汇总」 message.
	switch {
	case init == nil:
		p.save = append(p.save, model.RuleAlertState{AlertKey: model.RuleAlertInitKey, State: ruleAlertPending, FirstSeenAt: nowMs, LastSeenAt: nowMs, UpdatedTime: nowMs})
	case init.State == ruleAlertPending:
		p.firstRun = true
		done := *init
		done.State, done.LastSeenAt, done.UpdatedTime = ruleAlertSent, nowMs, nowMs
		p.save = append(p.save, done)
	}

	keys := make([]string, 0, len(cur))
	for k := range cur {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		a := cur[key]
		row, known := byKey[key]
		if a.Keep {
			continue
		}
		changed := false
		if !known {
			row = model.RuleAlertState{AlertKey: key, Subject: a.Subject, State: ruleAlertPending, FirstSeenAt: nowMs, LastSeenAt: nowMs}
			changed = true
		}
		if row.State == ruleAlertCleared {
			row.State, row.FirstSeenAt = ruleAlertPending, nowMs
			changed = true
		}
		if row.Label != a.Label || row.Subject != a.Subject {
			row.Label, row.Subject = a.Label, a.Subject
			changed = true
		}
		if row.State == ruleAlertPending && init != nil && nowMs-row.FirstSeenAt >= hold && nowMs-row.NoticeAt >= gap {
			row.State, row.NoticeAt = ruleAlertSent, nowMs
			p.news = append(p.news, a)
			changed = true
		}
		if changed {
			row.LastSeenAt, row.UpdatedTime = nowMs, nowMs
			p.save = append(p.save, row)
		}
	}

	for _, row := range rows {
		if row.AlertKey == model.RuleAlertInitKey {
			continue
		}
		if _, present := cur[row.AlertKey]; present {
			continue
		}
		switch row.State {
		case ruleAlertSent:
			since, ok := missing[row.AlertKey]
			if !ok {
				since = now
			}
			if now.Sub(since).Milliseconds() < hold {
				p.missing[row.AlertKey] = since
				continue
			}
			p.recovered = append(p.recovered, ruleAlertRecoveryLine(row, subjects))
			row.State, row.FirstSeenAt, row.UpdatedTime = ruleAlertCleared, 0, nowMs
			p.save = append(p.save, row)
		case ruleAlertPending:
			// Never told: nothing to take back. Keep the row only while its
			// last notice still holds the hourly gap.
			if row.NoticeAt > 0 && nowMs-row.NoticeAt < gap {
				row.State, row.FirstSeenAt, row.UpdatedTime = ruleAlertCleared, 0, nowMs
				p.save = append(p.save, row)
			} else if row.ID > 0 {
				p.deleteIDs = append(p.deleteIDs, row.ID)
			}
		case ruleAlertCleared:
			last := row.NoticeAt
			if row.LastSeenAt > last {
				last = row.LastSeenAt
			}
			if nowMs-last >= keep && row.ID > 0 {
				p.deleteIDs = append(p.deleteIDs, row.ID)
			}
		}
	}
	sort.SliceStable(p.news, func(i, j int) bool {
		if (p.news[i].Level == "error") != (p.news[j].Level == "error") {
			return p.news[i].Level == "error"
		}
		return false
	})
	return p
}

// ruleAlertRecoveryLine: 「✅ 已恢复：服务器「X」：…」 or, when the server /
// forward itself is gone, 「已删除」.
func ruleAlertRecoveryLine(row model.RuleAlertState, subjects map[string]bool) string {
	label := row.Label
	if label == "" {
		label = row.AlertKey
	}
	if strings.HasPrefix(row.Subject, "dd:") && !subjects[row.Subject] {
		// Plan 444: the node's DDNS was turned off or the record deleted.
		return "✅ 已不再提醒（DDNS 已关闭或记录已删除）：" + label
	}
	if row.Subject != "" && !subjects[row.Subject] {
		what := "服务器"
		if strings.HasPrefix(row.Subject, "fw:") {
			what = "转发"
		} else if strings.HasPrefix(row.Subject, "nd:") {
			what = "节点"
		}
		return fmt.Sprintf("✅ 已不再提醒（%s已删除）：%s", what, label)
	}
	return "✅ 已恢复：" + label
}

// ruleAlertItemText: 「🔴 label\n  detail\n  处理：fix」, capped.
func ruleAlertItemText(a ruleAlert) string {
	icon := "🟠"
	if a.Level == "error" {
		icon = "🔴"
	}
	parts := []string{icon + " " + a.Label}
	if a.Detail != "" {
		parts = append(parts, "  "+a.Detail)
	}
	if a.Fix != "" {
		parts = append(parts, "  处理："+a.Fix)
	}
	text := strings.Join(parts, "\n")
	if r := []rune(text); len(r) > ruleAlertItemMax {
		text = string(r[:ruleAlertItemMax-1]) + "…"
	}
	return text
}

// queueRuleAlertItems adds items to the next message (≤ 1 message a minute).
func (h *Handler) queueRuleAlertItems(items []ruleAlertItem, firstRun bool) {
	if len(items) == 0 {
		return
	}
	st := &h.ruleAlertNote
	st.mu.Lock()
	defer st.mu.Unlock()
	st.items = append(st.items, items...)
	st.first = st.first || firstRun
	if st.timer != nil {
		return // a flush is scheduled and takes these too
	}
	gap := st.gap
	if gap == 0 {
		gap = landingScanNoticeGap
	}
	wait := time.Until(st.last.Add(gap))
	if wait < 0 {
		wait = 0
	}
	st.timer = time.AfterFunc(wait, h.flushRuleAlerts)
}

func (h *Handler) flushRuleAlerts() {
	st := &h.ruleAlertNote
	st.mu.Lock()
	items, first, send := st.items, st.first, st.send
	st.items, st.first, st.timer, st.last = nil, false, nil, time.Now()
	st.mu.Unlock()
	if len(items) == 0 {
		return
	}
	text := ruleAlertMessage(items, first)
	if send != nil {
		send(text)
		return
	}
	h.sendScanNotice(text)
}

// ruleAlertMessage builds one Telegram message: header, ≤ 10 items (new
// errors, new warnings, recoveries, events), the rest counted, a footer.
func ruleAlertMessage(items []ruleAlertItem, firstRun bool) string {
	order := map[string]int{"new": 0, "recover": 1, "event": 2}
	sorted := append([]ruleAlertItem(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if order[a.kind] != order[b.kind] {
			return order[a.kind] < order[b.kind]
		}
		if a.kind == "new" && (a.level == "error") != (b.level == "error") {
			return a.level == "error"
		}
		return false
	})
	count := map[string]int{}
	for _, it := range sorted {
		count[it.kind]++
	}
	var head string
	switch {
	case count["new"] > 0 && firstRun:
		head = fmt.Sprintf("⚠️ 规则告警 · 首次汇总：%d 项（升级前就存在的问题）", count["new"])
	case count["new"] > 0:
		head = fmt.Sprintf("⚠️ 规则告警：%d 项新问题", count["new"])
	case count["recover"] > 0:
		head = fmt.Sprintf("✅ 规则告警已恢复：%d 项", count["recover"])
	default:
		head = "ℹ️ 禁止端口扫描：已解除禁用"
	}
	if count["new"] > 0 && count["recover"] > 0 {
		head += fmt.Sprintf("，%d 项已恢复", count["recover"])
	}
	n := len(sorted)
	if n > ruleAlertMaxItems {
		n = ruleAlertMaxItems
	}
	for {
		text := ruleAlertMessageWith(head, sorted, n, count["new"] > 0)
		if n <= 1 || utf16Len(text) <= ruleAlertTextMax {
			return text
		}
		n--
	}
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xFFFF {
			n++
		}
	}
	return n
}

// ruleAlertMessageWith lists the first n items and counts the rest.
func ruleAlertMessageWith(head string, sorted []ruleAlertItem, n int, footer bool) string {
	shown := sorted[:n]
	lines := []string{head}
	for _, it := range shown {
		lines = append(lines, it.text)
	}
	if rest := sorted[len(shown):]; len(rest) > 0 {
		c := map[string]int{}
		for _, it := range rest {
			c[it.kind]++
		}
		parts := []string{}
		if c["new"] > 0 {
			parts = append(parts, fmt.Sprintf("新问题 %d", c["new"]))
		}
		if c["recover"] > 0 {
			parts = append(parts, fmt.Sprintf("已恢复 %d", c["recover"]))
		}
		if c["event"] > 0 {
			parts = append(parts, fmt.Sprintf("解除禁用 %d", c["event"]))
		}
		lines = append(lines, fmt.Sprintf("…另有 %d 项（%s），面板上对应位置都有 ⚠", len(rest), strings.Join(parts, "，")))
	}
	if footer {
		lines = append(lines, "同一项 1 小时内最多提醒一次；处理好后会再发「已恢复」。")
	}
	return strings.Join(lines, "\n")
}

// ---- collectors ----

// collectRuleAlerts gathers the alerts of one pass and the subjects that
// exist (a told alert whose subject is gone recovers as 「已删除」).
func (h *Handler) collectRuleAlerts() (map[string]ruleAlert, map[string]bool, error) {
	out := map[string]ruleAlert{}
	subjects := map[string]bool{}
	if err := h.collectLandingRuleAlerts(out, subjects); err != nil {
		return nil, nil, err
	}
	if err := h.collectForwardRuleAlerts(out, subjects); err != nil {
		return nil, nil, err
	}
	if err := h.collectNodeProcAlerts(out, subjects); err != nil {
		return nil, nil, err
	}
	if err := h.collectDDNSAlerts(out, subjects); err != nil { // plan 444
		return nil, nil, err
	}
	return out, subjects, nil
}

// collectLandingRuleAlerts: the rule reasons of every 服务器 card ⚠, from the
// same admin view the page gets (one node query for all servers).
func (h *Handler) collectLandingRuleAlerts(out map[string]ruleAlert, subjects map[string]bool) error {
	ss, err := h.repo.ListLandingServers(0, true)
	if err != nil {
		return err
	}
	if len(ss) == 0 {
		return nil
	}
	all, err := h.repo.ListLandingNodes(0, true)
	if err != nil {
		return err
	}
	byID := make(map[int64]*model.LandingServer, len(ss))
	for i := range ss {
		byID[ss[i].ID] = &ss[i]
	}
	stats := landingServerStatsByID(all, byID)
	// Users with live nodes per server (named in the text).
	users := map[int64][]int64{}
	seen := map[[2]int64]bool{}
	ids := []int64{}
	for _, n := range all {
		if n.DeletePending || n.UserID <= 0 || seen[[2]int64{n.LandingServerID, n.UserID}] {
			continue
		}
		seen[[2]int64{n.LandingServerID, n.UserID}] = true
		users[n.LandingServerID] = append(users[n.LandingServerID], n.UserID)
		ids = append(ids, n.UserID)
	}
	names, _ := h.repo.UserNamesByIDs(ids)
	catalog := h.landingEgressCatalog()
	for _, s := range ss {
		subject := "ls:" + strconv.FormatInt(s.ID, 10)
		subjects[subject] = true
		view, err := ruleAlertServerFromView(h.landingServerAdminView(s, catalog, stats[s.ID]))
		if err != nil {
			continue
		}
		who := ruleAlertUserList(users[s.ID], names)
		for _, r := range landingServerRuleReasons(view) {
			a := ruleAlert{
				Key: subject + ":" + r.Key, Subject: subject, Level: r.Level,
				Label: fmt.Sprintf("服务器「%s」：%s", s.Name, r.Title), Detail: r.Detail, Fix: r.Fix,
			}
			if who != "" {
				if a.Detail != "" {
					a.Detail += "\n  "
				}
				a.Detail += who
			}
			out[a.Key] = a
		}
	}
	return nil
}

// ruleAlertUserList: 「在用用户：a、b、c 等 7 人」 (≤ 5 names).
func ruleAlertUserList(ids []int64, names map[int64]string) string {
	if len(ids) == 0 {
		return ""
	}
	list := []string{}
	for _, id := range ids {
		n := names[id]
		if n == "" {
			n = fmt.Sprintf("#%d", id)
		}
		list = append(list, n)
	}
	sort.Strings(list)
	if len(list) <= 5 {
		return "在用用户：" + strings.Join(list, "、")
	}
	return fmt.Sprintf("在用用户：%s 等 %d 人", strings.Join(list[:5], "、"), len(list))
}

// collectForwardRuleAlerts: forwards paused by the mainland-landing rule and
// (only when 线路机 tunnels exist) 线路机不合规 forwards — the same check as
// the 转发 page's 「线路机不合规 N 条」.
func (h *Handler) collectForwardRuleAlerts(out map[string]ruleAlert, subjects map[string]bool) error {
	fws, err := h.repo.RuleAlertForwards()
	if err != nil {
		return err
	}
	lines, err := h.repo.LineMachineTunnelIDs()
	if err != nil {
		return err
	}
	items := []map[string]interface{}{}
	byID := map[int64]repo.RuleAlertForward{}
	for _, f := range fws {
		subject := "fw:" + strconv.FormatInt(f.ID, 10)
		subjects[subject] = true
		byID[f.ID] = f
		who := ruleAlertForwardWho(f)
		if f.CNBlocked {
			reason := strings.TrimSpace(f.CNBlockedReason)
			detail := "规则：转发不能落地到中国大陆，面板每 10 分钟检查一次。\n  " + who
			if reason != "" {
				detail = reason + "。" + detail
			}
			key := subject + ":cn"
			out[key] = ruleAlert{Key: key, Subject: subject, Level: "error",
				Label:  fmt.Sprintf("转发「%s」：落地地址在中国大陆，已自动暂停", f.Name),
				Detail: detail,
				Fix:    "请用户把落地地址改到大陆以外；「转发」页这条转发上有 ⚠ 提示"}
		}
		if lines[f.TunnelID] && !strings.EqualFold(f.Mode, "wg_path") {
			items = append(items, map[string]interface{}{"id": f.ID, "tunnelId": f.TunnelID, "mode": f.Mode, "landingNodeId": f.LandingNodeID, "remoteAddr": f.RemoteAddr, "status": f.Status})
		}
	}
	if len(items) == 0 {
		return nil
	}
	h.decorateForwardChains(items, true)
	for _, item := range items {
		if flagged, _ := item["lineNonCompliant"].(bool); !flagged {
			continue
		}
		f := byID[asInt64(item["id"], 0)]
		subject := "fw:" + strconv.FormatInt(f.ID, 10)
		key := subject + ":line"
		out[key] = ruleAlert{Key: key, Subject: subject, Level: "warn",
			Label:  fmt.Sprintf("转发「%s」：线路机不合规", f.Name),
			Detail: "线路机隧道上的转发，目标必须是 VLESS Reality 落地节点（手填目标需管理员确认合规）。\n  " + ruleAlertForwardWho(f),
			Fix:    "「转发」页点「线路机不合规」定位到这条，改目标，或确认后勾「已确认合规」"}
	}
	return nil
}

func ruleAlertForwardWho(f repo.RuleAlertForward) string {
	user := f.UserName
	if user == "" {
		user = fmt.Sprintf("#%d", f.UserID)
	}
	if f.TunnelName != "" {
		return fmt.Sprintf("用户：%s · 隧道：%s", user, f.TunnelName)
	}
	return "用户：" + user
}

// ---- 服务器 card ⚠ → rule reasons (Go mirror of serverAdminAttention) ----

// ruleAlertServer is the part of an admin server view (the JSON the 服务器
// page gets) that serverAdminAttention reads.
type ruleAlertServer struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Source    string   `json:"source"`
	Protocols []string `json:"protocols"`
	Egress    *struct {
		State                string   `json:"state"`
		Error                string   `json:"error"`
		WithheldNodes        int      `json:"withheldNodes"`
		Supported            bool     `json:"supported"`
		AbuseDefaults        string   `json:"abuseDefaults"`
		AbuseRules           []string `json:"abuseRules"`
		CheckedAt            int64    `json:"checkedAt"`
		RestartConfirmed     bool     `json:"restartConfirmed"`
		CoreUpgradeRequired  bool     `json:"coreUpgradeRequired"`
		CoreUpgradeConfirmed bool     `json:"coreUpgradeConfirmed"`
		RealityGuard         *struct {
			Enabled bool   `json:"enabled"`
			State   string `json:"state"`
		} `json:"realityGuard"`
	} `json:"egress"`
	RealityRisk *struct {
		Listeners    int    `json:"listeners"`
		GuardState   string `json:"guardState"`
		GuardExposed bool   `json:"guardExposed"`
		CFDests      []struct {
			Host    string `json:"host"`
			Nodes   int    `json:"nodes"`
			Default bool   `json:"default"`
		} `json:"cfDests"`
	} `json:"realityRisk"`
	VendorOn       bool            `json:"vendorOn"`
	VendorOptions  json.RawMessage `json:"vendorOptions"`
	VendorFromNode bool            `json:"vendorFromNode"`
	VendorOther    string          `json:"vendorOther"`
	Vendor         string          `json:"vendor"`
	VendorNodeName string          `json:"vendorNodeName"`
	ScanGuard      *struct {
		State      string `json:"state"`
		FloodState string `json:"floodState"`
	} `json:"scanGuard"`
}

func ruleAlertServerFromView(v map[string]interface{}) (ruleAlertServer, error) {
	var s ruleAlertServer
	raw, err := json.Marshal(v)
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(raw, &s)
	return s, err
}

// ruleReason is one rule reason of a server card ⚠ (key = the TS key).
type ruleReason struct {
	Key, Level, Title, Detail, Fix string
}

const realityExposureDetail = "未认证的连接（任意 SNI）会被转给伪装目标，别人不用密钥就能借这台落地连到目标 CDN 上的其它网站（DMIT 11-22 公告：在 Cloudflare 上会被当成僵尸网络中转）。"

// landingServerRuleReasons mirrors the RULE reasons of serverAdminAttention
// (vite-frontend/src/pages/landing/admin-attention.tsx) — keep both in sync.
// Left out on purpose (not rules; later 「全部 TG 通知」 plan): shared-hold,
// a plain 「落地 Core 待升级」 with no rule waiting on it, and an old agent
// whose only gap is 节点连接数按入站计算.
func landingServerRuleReasons(s ruleAlertServer) []ruleReason {
	e := s.Egress
	if e == nil {
		return nil // non-admin view
	}
	native := s.Source != "shared"
	page := fmt.Sprintf("「服务器」页 → %s →「设置」", s.Name)
	out := []ruleReason{}
	add := func(key, level, title, detail, fix string) {
		out = append(out, ruleReason{Key: key, Level: level, Title: title, Detail: detail, Fix: fix})
	}

	if e.State == "error" {
		title := "出站与路由应用失败"
		if e.Error != "" {
			title += "：" + e.Error
		}
		add("egress-error", "error", title,
			"这台服务器的路由规则（内置防滥用、屏蔽厂商官网、自定义规则等）没有应用上。",
			page+"→ 出站与路由，按报错改好后重新保存")
	}
	if e.WithheldNodes > 0 {
		add("withheld", "error", fmt.Sprintf("%d 个落地节点因出站与路由未生效已暂停", e.WithheldNodes),
			"这些节点的用户现在连不上；规则生效后自动恢复。",
			page+"→ 出站与路由，看为什么没生效")
	}

	guardOn := e.RealityGuard != nil && e.RealityGuard.Enabled
	guardState := ""
	if e.RealityGuard != nil {
		guardState = e.RealityGuard.State
	}
	realityRuleReasons(s, native, guardOn, page, add)

	if s.VendorOn && len(s.VendorOptions) > 0 && string(s.VendorOptions) != "null" {
		other := ""
		if s.VendorFromNode {
			other = strings.TrimSpace(s.VendorOther)
		}
		nodeName := s.VendorNodeName
		if nodeName == "" {
			nodeName = s.Name
		}
		switch {
		case other != "":
			add("vendor-other", "error", fmt.Sprintf("屏蔽本机厂商官网未生效：厂商「%s」不在管理厂商列表", other),
				"这台机器的用户可以打开它的 VPS 厂商官网。",
				fmt.Sprintf("先在「管理厂商」补齐这个厂商的域名，再到节点「%s」重新选择厂商", nodeName))
		case s.Vendor == "":
			fix := page + "→ 出站与路由，选择厂商"
			if s.VendorFromNode {
				fix = fmt.Sprintf("在「服务器」页编辑节点「%s」，选择 VPS 厂商", nodeName)
			}
			add("vendor-unset", "warn", "屏蔽本机厂商官网未生效：未设置厂商",
				"这台机器的用户可以打开它的 VPS 厂商官网。", fix)
		}
	}
	if !native {
		return out
	}

	scan, flood := "", ""
	if s.ScanGuard != nil {
		scan, flood = s.ScanGuard.State, s.ScanGuard.FloodState
	}
	if guardOn && guardState == "error" {
		add("guard-error", "error", "Reality 防盗未生效：路由规则应用失败",
			"Reality 节点暂按未开启防盗处理，别人可能借这台落地连到伪装目标的 CDN。",
			page+"→ Reality 防盗，看报错后重新保存")
	}
	switch {
	case scan == "error":
		add("scan-error", "error", "禁止端口扫描检测异常：读取落地 Core 的扫描记录失败",
			"端口扫描现在可能没被拦住。",
			page+"→ 出站与路由 → 内置「禁止端口扫描」查看；一直异常就检查节点程序或重启落地 Core")
	case flood == "error":
		add("flood-error", "error", "单目标洪水检测异常：读取落地 Core 的扫描记录失败",
			"对同一目标的大量连接现在不会被发现。",
			page+"→ 出站与路由 → 内置「禁止端口扫描」查看；一直异常就检查节点程序或重启落地 Core")
	}

	confirmed := e.CoreUpgradeConfirmed
	upgradeFix := page + "勾选「保存时重启落地 Core 以升级」后保存（这台机器的落地连接会断开约 2 秒）"
	waitFix := "新版 Core 下载完成后，" + page + "里会出现确认勾选，确认后重启一次"
	switch {
	case e.CoreUpgradeRequired && !confirmed && scan == "core":
		add("scan-core", "warn", "禁止端口扫描未生效：落地 Core 待升级",
			"运行中的落地 Core 版本不支持，端口扫描不会被拦。", upgradeFix)
	case e.CoreUpgradeRequired && !confirmed && flood == "core":
		add("flood-core", "warn", "单目标洪水未生效：落地 Core 待升级",
			"运行中的落地 Core 版本不支持，对同一目标的大量连接不会被发现。", upgradeFix)
	case e.CoreUpgradeRequired && !confirmed:
		// plain 「落地 Core 待升级」: not a rule (later plan)
	case scan == "core" && !confirmed:
		add("scan-core", "warn", "禁止端口扫描未生效：落地 Core 需要重启一次",
			"运行中的落地 Core 版本不支持，端口扫描不会被拦。", waitFix)
	case flood == "core" && !confirmed:
		add("flood-core", "warn", "单目标洪水未生效：落地 Core 需要重启一次",
			"运行中的落地 Core 版本不支持，对同一目标的大量连接不会被发现。", waitFix)
	}

	if !e.RestartConfirmed {
		waiting := []string{}
		if e.AbuseDefaults == "restart" && e.CheckedAt > 0 {
			name := "内置防滥用规则"
			if len(e.AbuseRules) > 0 {
				name += "（" + strings.Join(e.AbuseRules, "、") + "）"
			}
			waiting = append(waiting, name)
		}
		if guardOn && guardState == "restart" {
			waiting = append(waiting, "Reality 防盗")
		}
		if e.State == "restart_required" {
			waiting = append(waiting, "出站与路由")
		}
		if len(waiting) > 0 {
			add("core-restart", "warn", fmt.Sprintf("落地 Core 需要重启一次，%s才会生效", strings.Join(waiting, "、")),
				"重启之前这些规则不起作用。",
				page+"勾选「保存时重启落地 Core 以启用」后保存（这台机器的落地连接会断开约 2 秒）")
		}
	}

	old := []string{}
	if !e.Supported {
		old = append(old, "出站与路由")
	}
	if guardOn && guardState == "agent_old" && stringSliceContains(s.Protocols, "vless_reality_vision") {
		old = append(old, "Reality 防盗")
	}
	if scan == "agent" {
		old = append(old, "禁止端口扫描")
	} else if flood == "agent" {
		old = append(old, "单目标洪水")
	}
	if len(old) > 0 {
		add("agent", "warn", fmt.Sprintf("节点程序版本过旧，%s未生效", strings.Join(old, "、")),
			"升级节点程序之前这些规则不起作用。",
			"在「服务器」页升级这台服务器的节点程序")
	}
	return out
}

// realityRuleReasons mirrors realityRiskReasons (plan 290).
func realityRuleReasons(s ruleAlertServer, native, guardOn bool, page string, add func(key, level, title, detail, fix string)) {
	risk := s.RealityRisk
	if risk == nil {
		return
	}
	if len(risk.CFDests) > 0 {
		live, def := false, false
		list := []string{}
		for _, d := range risk.CFDests {
			tags := []string{}
			if d.Nodes > 0 {
				live = true
				tags = append(tags, fmt.Sprintf("%d 个节点在用", d.Nodes))
			}
			if d.Default {
				def = true
				tags = append(tags, "新节点默认")
			}
			if len(tags) > 0 {
				list = append(list, fmt.Sprintf("%s（%s）", d.Host, strings.Join(tags, "，")))
			} else {
				list = append(list, d.Host)
			}
		}
		fix := []string{}
		if def {
			fix = append(fix, page+"→「伪装域名」给新节点换一个不在 Cloudflare 的域名")
		}
		if live {
			fix = append(fix, "在用的节点不会自动改（改了用户要更新订阅）：务必开启 Reality 防盗，再按需重建这些节点")
		}
		add("reality-cf", "error", "Reality 伪装目标托管在 Cloudflare："+strings.Join(list, "、"),
			"未认证流量可被借道到任意 CF 网站（DMIT 11-22 公告）。", strings.Join(fix, "；"))
	}
	if !risk.GuardExposed {
		return
	}
	state := risk.GuardState
	if native && guardOn && (state == "restart" || state == "error" || state == "agent_old") {
		return // the native reasons ask for the fix
	}
	why, fix := "未生效", page+"→ Reality 防盗，开启"
	switch state {
	case "off":
		why = "已关闭"
	case "shared":
		why = "不可用（这台共享服务器的妙妙屋 Helper 还不支持）"
		fix = "升级妙妙屋 Helper 后开启，或把 Reality 节点放到支持防盗的服务器"
	case "idle":
		why = "还没生效（节点没报告受保护的 Reality 节点）"
		fix = "确认节点在线；开启后通常 1 分钟内生效，一直不生效请检查节点程序"
		if !native {
			fix = "等妙妙屋 Helper 上报；一直不生效请检查妙妙屋那边"
		}
	case "error":
		why = "未生效（妙妙屋 Helper 应用失败）"
		fix = "检查妙妙屋 Helper 后重新保存"
	case "restart":
		why = "未生效（落地 Core 需要重启）"
		fix = "等妙妙屋重启落地 Core"
	}
	add("reality-guard-exposed", "warn", fmt.Sprintf("Reality 防盗%s：%d 个 VLESS Reality 节点没有防盗", why, risk.Listeners),
		realityExposureDetail, fix)
}

// ---- event lines (解除禁用) ----

// notifyScanUnblock queues 「已解除禁用」 for a node lifted by an admin.
func (h *Handler) notifyScanUnblock(n *model.LandingNode, by string) {
	if h == nil || h.repo == nil || n == nil {
		return
	}
	names, _ := h.repo.UserNamesByIDs([]int64{n.UserID})
	user := names[n.UserID]
	if user == "" {
		user = fmt.Sprintf("#%d", n.UserID)
	}
	server := fmt.Sprintf("#%d", n.LandingServerID)
	if s, err := h.repo.GetLandingServer(n.LandingServerID); err == nil && s != nil {
		server = s.Name
	}
	if by == "" {
		by = "管理员"
	}
	text := fmt.Sprintf("✅ 已解除禁用：落地节点「%s」（用户 %s，服务器 %s），操作人 %s", n.Name, user, server, by)
	h.queueRuleAlertItems([]ruleAlertItem{{kind: "event", text: text}}, false)
}

// notifyScanEventClosed: 解除禁用 on the record of a node deleted meanwhile —
// its owner may create nodes again.
func (h *Handler) notifyScanEventClosed(eventID int64, by string) {
	if h == nil || h.repo == nil {
		return
	}
	ev, err := h.repo.GetLandingScanEvent(eventID)
	if err != nil || ev == nil {
		return
	}
	names, _ := h.repo.UserNamesByIDs([]int64{ev.UserID})
	user := names[ev.UserID]
	if user == "" {
		user = fmt.Sprintf("#%d", ev.UserID)
	}
	server := fmt.Sprintf("#%d", ev.LandingServerID)
	if s, err := h.repo.GetLandingServer(ev.LandingServerID); err == nil && s != nil {
		server = s.Name
	}
	if by == "" {
		by = "管理员"
	}
	text := fmt.Sprintf("✅ 已解除限制：用户 %s 可以重新创建落地节点（被禁用的节点「%s」已删除，服务器 %s），操作人 %s", user, ev.NodeName, server, by)
	h.queueRuleAlertItems([]ruleAlertItem{{kind: "event", text: text}}, false)
}
