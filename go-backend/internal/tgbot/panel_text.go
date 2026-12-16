package tgbot

// Plan 419: the bot's user-facing texts in parse_mode=HTML — one icon per
// section line, bold titles and key numbers, 🟢🟡🔴⚪ status, a monospace
// ▰▱ bar, <code> for what to copy, blockquotes for long lists. Every dynamic
// value is escaped here (Esc / EscLine / Code). /me follows 我的状态 (/tg):
// 账号 + 状态 + 到期 → 总流量 → 入口服务器 → 落地服务器 → 节点.

import (
	"math"
	"strconv"
	"strings"
	"time"

	"go-backend/internal/renewal"
)

const (
	gib     = 1024 * 1024 * 1024
	dayMs   = int64(24 * time.Hour / time.Millisecond)
	soonMs  = 7 * dayMs // 🟡 快到期 at ≤ 7 days
	meNodes = 8         // nodes listed per 落地服务器, the rest summed up
	meRows  = 10        // 入口 / 落地 rows listed, the rest summed up
	// A list longer than this many lines folds into an expandable quote.
	foldLines = 4
	// longTermDays: more days left than this reads 「长期有效」 (round 2).
	longTermDays = 3650
)

// commandsLine: the short command list under /start and the welcome.
const commandsLine = "📊 /me 流量和到期 · 📎 /sub 订阅 · 🔔 /notify 通知 · ❓ /help 帮助"

// WelcomeText: after a successful bind (link or typed 授权码).
func WelcomeText(acc Account, accs []Account) string {
	var b strings.Builder
	b.WriteString("✅ <b>绑定成功</b>\n👤 账号 " + Bold(EscLine(acc.Name, 40)))
	if len(accs) > 1 {
		b.WriteString("\n🔗 这个 Telegram 现在绑定了 <b>" + strconv.Itoa(len(accs)) + "</b> 个账号：" + accountNamesHTML(accs))
	}
	b.WriteString("\n\n点下面的 <b>📱 打开面板</b>（或聊天框旁边的「打开面板」），就能直接在 Telegram 里用面板。")
	b.WriteString("\n" + Sep + "\n" + commandsLine)
	return b.String()
}

// StartText: /start of a bound user.
func StartText(accs []Account) string {
	return "👋 <b>你好，</b>" + accountNamesHTML(accs) +
		"\n点下面的 <b>📱 打开面板</b>（或聊天框旁边的「打开面板」），就能在 Telegram 里用面板。" +
		"\n" + Sep + "\n" + commandsLine
}

// HelpText: /help of a bound user.
func HelpText() string {
	return "❓ <b>帮助</b>\n" +
		"📊 /me — 流量、到期、各服务器和节点\n" +
		"📎 /sub — 我的订阅链接\n" +
		"🔔 /notify — 接收通知开关（on / off）\n" +
		"🔓 /unbind — 解除 Telegram 绑定\n" +
		Sep + "\n" +
		"🔑 绑定另一个面板账号：把它的 <b>授权码</b> 直接发给我\n" +
		"💬 直接发文字、图片或文件给我，会 <b>转给管理员</b>；管理员的回复也会发到这里（关掉通知也照样收得到）"
}

// UnbindAskText: the /unbind confirmation.
func UnbindAskText(accs []Account) string {
	return "🔓 <b>解除绑定？</b>\n将解除这个 Telegram 和面板账号 " + accountNamesHTML(accs) + " 的绑定。\n<i>解除后要找管理员重新要授权码。</i>"
}

// NotifyText: the /notify answer.
func NotifyText(on bool) string {
	if on {
		return "🔔 <b>接收通知：开</b> 🟢\n管理员群发的通知（维护、续费提醒等）会发到这里。\n<i>关闭后收不到群发通知；你发给我的消息照样转给管理员，管理员的回复也照样收到。</i>"
	}
	return "🔕 <b>接收通知：关</b> ⚪\n现在收不到管理员群发的通知。\n<i>你发给我的消息照样转给管理员，管理员的回复也照样收到。</i>"
}

// gbNum: bytes as GB with 2 decimals ("12.34").
func gbNum(bytes int64) string {
	return strconv.FormatFloat(float64(bytes)/gib, 'f', 2, 64)
}

func gbText(bytes int64) string { return gbNum(bytes) + " GB" }

// limitText: a limit as the admin typed it (whole GB without decimals).
func limitText(bytes int64) string {
	g := float64(bytes) / gib
	if g >= 1 && math.Abs(g-math.Round(g)) < 0.005 {
		return strconv.FormatInt(int64(math.Round(g)), 10) + " GB"
	}
	return gbText(bytes)
}

func pctText(p float64) string {
	switch {
	case p <= 0:
		return "0%"
	case p < 0.1:
		return "&lt;0.1%"
	}
	return strconv.FormatFloat(p, 'f', 1, 64) + "%"
}

// StatusMark: 🟢 正常 / 🟡 快到期 (≤ 7 天) / 🔴 已过期 / ⚪ 已停用.
func StatusMark(a Account, now time.Time) string {
	left := a.ExpTime - now.UnixMilli()
	switch {
	case a.Status == 0:
		return "⚪ 已停用"
	case a.ExpTime > 0 && left <= 0:
		return "🔴 已过期"
	case a.ExpTime > 0 && left <= soonMs:
		return "🟡 快到期"
	}
	return "🟢 正常"
}

// daysLeft: whole days until exp, rounded up (as 我的状态 counts them).
func daysLeft(exp int64, now time.Time) int64 {
	ms := exp - now.UnixMilli()
	if ms <= 0 {
		return 0
	}
	return (ms + dayMs - 1) / dayMs
}

// expiryText: 「📅 到期 2027-02-02 · 还有 48 天」 (> 10 years: 「📅 长期有效」).
func expiryText(exp int64, now time.Time) string {
	if exp <= 0 {
		return "📅 永久有效"
	}
	d := time.UnixMilli(exp).In(renewal.Zone).Format("2006-01-02")
	if exp <= now.UnixMilli() {
		return "📅 已于 " + Bold(d) + " 到期"
	}
	left := daysLeft(exp, now)
	if left > longTermDays {
		return "📅 长期有效"
	}
	return "📅 到期 " + Bold(d) + " · 还有 <b>" + strconv.FormatInt(left, 10) + "</b> 天"
}

// resetText (round 2, = the 「18 天后重置」 tag of 我的状态 with its ⓘ text
// written out): 「🔄 18 天后重置（每月 4 号）」; "" when the account never resets.
func resetText(day int, next string, now time.Time) string {
	if day <= 0 {
		return ""
	}
	monthly := "每月 " + strconv.Itoa(day) + " 号"
	n, err := time.ParseInLocation("2006-01-02", next, renewal.Zone)
	if err != nil {
		return "🔄 " + monthly + "重置"
	}
	y, m, dd := now.In(renewal.Zone).Date()
	today := time.Date(y, m, dd, 0, 0, 0, 0, renewal.Zone)
	left := int(math.Round(n.Sub(today).Hours() / 24))
	when := strconv.Itoa(left) + " 天后"
	switch {
	case left <= 0:
		when = "今天"
	case left == 1:
		when = "明天"
	}
	return "🔄 " + when + "重置（" + monthly + "）"
}

// usageLine: 「<b>12.30</b> / 100 GB」, 「… · 🔴 已用完」 or 「<b>0.50 GB</b> · 不限」
// (round 2: no 「剩 …」 — the page shows name + used / limit + bar only).
func usageLine(used, limit int64, exhausted bool) string {
	if limit <= 0 {
		return "<b>" + gbText(used) + "</b> · 不限"
	}
	s := "<b>" + gbNum(used) + "</b> / " + limitText(limit)
	if exhausted || used >= limit {
		return s + " · 🔴 已用完"
	}
	return s
}

// quote: lines as a blockquote; long lists fold (expandable).
func quote(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	open := "<blockquote>"
	if len(lines) > foldLines {
		open = "<blockquote expandable>"
	}
	return open + strings.Join(lines, "\n") + "</blockquote>"
}

// serverLines: one 入口 / 落地 row — name + numbers, the bar when limited,
// then (落地) its nodes as a small tree.
func serverLines(r ServerUse, withNodes bool) []string {
	head := EscLine(r.Name, 40)
	if withNodes {
		head = "🖥 " + Bold(head)
	}
	if r.Entry && withNodes {
		head += " · 也是入口"
	}
	if r.Pool != "" {
		head += " · 池「" + EscLine(r.Pool, 20) + "」"
		if r.PoolPaused {
			head += " 🔴 已用完"
		}
	}
	lines := []string{head + " · " + usageLine(r.Used, r.Limit, r.Exhausted)}
	if r.Limit > 0 {
		pct := float64(r.Used) / float64(r.Limit) * 100
		lines = append(lines, TextBar(pct)+" "+pctText(pct))
	}
	if !withNodes {
		return lines
	}
	nodes := r.Nodes
	rest, restUsed := 0, int64(0)
	if len(nodes) > meNodes {
		for _, n := range nodes[meNodes:] {
			rest++
			restUsed += n.Used
		}
		nodes = nodes[:meNodes]
	}
	for i, n := range nodes {
		branch := "├"
		if i == len(nodes)-1 && rest == 0 {
			branch = "└"
		}
		line := branch + " " + EscLine(n.Name, 40) + " · "
		if n.Limit > 0 {
			line += gbNum(n.Used) + " / " + limitText(n.Limit)
			if n.Used >= n.Limit {
				line += " 🔴"
			}
		} else {
			line += gbText(n.Used)
		}
		lines = append(lines, line)
	}
	if rest > 0 {
		lines = append(lines, "└ 另 "+strconv.Itoa(rest)+" 个节点 · 共 "+gbText(restUsed))
	}
	return lines
}

// rowsQuote: the first meRows rows (+ a 「另 n 台」 line) in one quote.
func rowsQuote(rows []ServerUse, withNodes bool) string {
	var lines []string
	shown := rows
	if len(shown) > meRows {
		shown = shown[:meRows]
	}
	for _, r := range shown {
		lines = append(lines, serverLines(r, withNodes)...)
	}
	if n := len(rows) - len(shown); n > 0 {
		var used int64
		for _, r := range rows[len(shown):] {
			used += r.Used
		}
		lines = append(lines, "… 另 "+strconv.Itoa(n)+" 台 · 共 "+gbText(used))
	}
	return quote(lines)
}

// MeText: one account's /me block, the same order as 我的状态.
func MeText(s Summary, now time.Time) string {
	var b strings.Builder
	role := "用户"
	if s.RoleID == 0 {
		role = "管理员"
	}
	b.WriteString("👤 " + Bold(EscLine(s.Name, 40)) + " · " + role)
	b.WriteString("\n" + StatusMark(s.Account, now) + " · " + expiryText(s.ExpTime, now))

	// 总流量 (round 2: used / total + bar + %, one reset line; no 剩余 / ↑↓)
	b.WriteString("\n" + Sep + "\n📊 <b>总流量</b>")
	switch {
	case s.FlowGB >= 99999:
		b.WriteString(" · 已用 <b>" + gbText(s.UsedBytes) + "</b> · 不限")
	default:
		total := s.FlowGB * gib
		b.WriteString(" · 已用 <b>" + gbText(s.UsedBytes) + "</b> / " + strconv.FormatInt(s.FlowGB, 10) + " GB")
		if total > 0 {
			pct := float64(s.UsedBytes) / float64(total) * 100
			b.WriteString("\n" + TextBar(pct) + " <b>" + pctText(pct) + "</b>")
			if s.UsedBytes >= total {
				b.WriteString(" · 🔴 已用完")
			}
		}
	}
	if r := resetText(s.ResetDay, s.NextReset, now); r != "" {
		b.WriteString("\n" + r)
	}

	// 入口服务器
	if len(s.Entries) > 0 {
		b.WriteString("\n🚪 <b>入口服务器</b> · " + strconv.Itoa(len(s.Entries)) + " 台\n")
		b.WriteString(rowsQuote(s.Entries, false))
	}
	// 落地服务器 → 节点
	if len(s.LandingServers) > 0 {
		nodes := 0
		for _, r := range s.LandingServers {
			nodes += len(r.Nodes)
		}
		b.WriteString("\n🛬 <b>落地服务器 → 节点</b> · " + strconv.Itoa(len(s.LandingServers)) + " 台 · " + strconv.Itoa(nodes) + " 个节点\n")
		b.WriteString(rowsQuote(s.LandingServers, true))
	}
	b.WriteString("\n🧩 转发规则 <b>" + strconv.FormatInt(s.Forwards, 10) + "</b> 条 · 落地节点 <b>" + strconv.FormatInt(s.Landings, 10) + "</b> 个")
	return b.String()
}

// SubText: one account's /sub block (URL = tap-to-copy <code>).
func SubText(a Account, subs []Sub, named bool) string {
	var b strings.Builder
	b.WriteString("📎 <b>我的订阅</b>")
	if named {
		b.WriteString(" · " + Bold(EscLine(a.Name, 40)))
	}
	if len(subs) == 0 {
		b.WriteString("\n还没有订阅链接，可以在面板「订阅」页生成。")
		return b.String()
	}
	for _, s := range subs {
		name := oneLine(s.Name, 40)
		if name == "" {
			name = "订阅"
		}
		b.WriteString("\n🔗 " + Bold(Esc(name)) + "\n" + Code(s.URL))
	}
	return b.String()
}

// SubCopyHint: once under /sub when it lists at least one link.
const SubCopyHint = "<i>点一下链接即可复制，粘贴到客户端的「从 URL 导入」</i>"

// joinAccounts: several accounts' blocks, clearly separated.
func joinAccounts(blocks []string) string {
	return strings.Join(blocks, "\n\n"+AccountSep+"\n\n")
}
