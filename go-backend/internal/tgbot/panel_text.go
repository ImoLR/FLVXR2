package tgbot

// Plan 419: the bot's user-facing texts in parse_mode=HTML — one icon per
// line, bold key numbers, 🟢🟡🔴⚪ status, <code> for what to copy. Every
// dynamic value is escaped here (Esc / EscLine / Code). Round 3: /start, /me
// and the welcome are SHORT (account + state + 「还有 x 天」 + used / total);
// the details live on the Mini App pages behind the buttons (📊 流量与订阅 ·
// 🛰 线路状态 · 📎 订阅 · 📱 完整面板).

import (
	"strconv"
	"strings"
	"time"
)

const (
	gib    = 1024 * 1024 * 1024
	dayMs  = int64(24 * time.Hour / time.Millisecond)
	soonMs = 7 * dayMs // 🟡 快到期 at ≤ 7 days
	// longTermDays: more days left than this reads 「长期有效」 (round 2).
	longTermDays = 3650
)

// WelcomeText: after a successful bind (link or typed 授权码). Round 3:
// 「✅ 绑定成功」 + the short body of the bound accounts; the buttons do the
// rest (📊 流量与订阅 · 🛰 线路状态 · 📎 订阅 · 📱 完整面板).
func WelcomeText(body string) string {
	return "✅ <b>绑定成功</b>\n" + body
}

// StartText: /start of a bound user (round 3: = the short /me body).
func StartText(body string) string { return body }

// HelpText: /help of a bound user (round 3: the essentials only).
func HelpText() string {
	return "❓ <b>帮助</b>\n" +
		"📊 /me 流量和到期 · 📎 /sub 订阅\n" +
		"🔔 /notify 通知开关 · 🔓 /unbind 解绑\n" +
		"🔑 发 <b>授权码</b> 给我 = 再绑一个账号\n" +
		"💬 发消息给我 = <b>转给管理员</b>"
}

// UnbindAskText: the /unbind confirmation.
func UnbindAskText(accs []Account) string {
	return "🔓 <b>解除绑定？</b>\n将解除这个 Telegram 和面板账号 " + accountNamesHTML(accs) + " 的绑定。\n<i>解除后要找管理员重新要授权码。</i>"
}

// NotifyText: the /notify answer (round 3: one line + one hint).
func NotifyText(on bool) string {
	if on {
		return "🔔 <b>接收通知：开</b> 🟢\n<i>管理员的群发通知会发到这里。</i>"
	}
	return "🔕 <b>接收通知：关</b> ⚪\n<i>收不到群发通知；管理员回复照常收到。</i>"
}

// gbNum: bytes as GB with 2 decimals ("12.34").
func gbNum(bytes int64) string {
	return strconv.FormatFloat(float64(bytes)/gib, 'f', 2, 64)
}

func gbText(bytes int64) string { return gbNum(bytes) + " GB" }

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

// expiryText (round 3, = the 到期 tag of 我的状态, no date): 「还有 48 天」,
// 「已过期 3 天」, 「长期有效」 (> 10 years) or 「永久有效」.
func expiryText(exp int64, now time.Time) string {
	if exp <= 0 {
		return "永久有效"
	}
	if ms := now.UnixMilli() - exp; ms >= 0 {
		ago := (ms + dayMs - 1) / dayMs
		if ago < 1 {
			ago = 1
		}
		return "已过期 <b>" + strconv.FormatInt(ago, 10) + "</b> 天"
	}
	left := daysLeft(exp, now)
	if left > longTermDays {
		return "长期有效"
	}
	return "还有 <b>" + strconv.FormatInt(left, 10) + "</b> 天"
}

// stateLine: 「👤 <b>usb2</b> · 🟢 正常 · 还有 48 天」 (expired: 「🔴 已过期 3 天」).
func stateLine(a Account, now time.Time) string {
	head := "👤 " + Bold(EscLine(a.Name, 40)) + " · "
	if a.Status != 0 && a.ExpTime > 0 && a.ExpTime <= now.UnixMilli() {
		return head + "🔴 " + expiryText(a.ExpTime, now)
	}
	if a.Status == 0 {
		return head + StatusMark(a, now)
	}
	return head + StatusMark(a, now) + " · " + expiryText(a.ExpTime, now)
}

// MeText: one account's short block (round 3, ≤ 2 lines — the 我的状态 /
// 线路状态 pages hold the details): state + 到期, then 总流量 used / total.
func MeText(s Summary, now time.Time) string {
	line := "📊 已用 "
	switch {
	case s.FlowGB >= 99999:
		line += "<b>" + gbText(s.UsedBytes) + "</b> · 不限"
	default:
		line += "<b>" + gbNum(s.UsedBytes) + "</b> / " + strconv.FormatInt(s.FlowGB, 10) + " GB"
		if total := s.FlowGB * gib; total > 0 && s.UsedBytes >= total {
			line += " · 🔴 已用完"
		}
	}
	return stateLine(s.Account, now) + "\n" + line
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
const SubCopyHint = "<i>点链接即可复制，到客户端「从 URL 导入」</i>"

// joinAccounts: several accounts' blocks, clearly separated.
func joinAccounts(blocks []string) string {
	return strings.Join(blocks, "\n\n"+AccountSep+"\n\n")
}

// joinShort: the short (2-line) blocks of several accounts — a blank line
// between them is enough (round 3).
func joinShort(blocks []string) string {
	return strings.Join(blocks, "\n\n")
}
