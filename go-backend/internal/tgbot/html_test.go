package tgbot_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"go-backend/internal/tgbot"
)

// Plan 419: the bot's panel texts are parse_mode=HTML. These tests check the
// markup independently of the package's own tokenizer.

var (
	tagRe    = regexp.MustCompile(`<(/?)([a-zA-Z-]+)([^<>]*)>`)
	entityRe = regexp.MustCompile(`&(amp|lt|gt|quot|#[0-9]+);`)
)

// checkHTML: only Telegram tags we use, attributes only `expandable`,
// balanced, every & is an entity, no stray < or >.
func checkHTML(t *testing.T, what, s string) {
	t.Helper()
	allowed := map[string]bool{"b": true, "i": true, "code": true, "blockquote": true}
	var stack []string
	for _, m := range tagRe.FindAllStringSubmatch(s, -1) {
		name, attrs := m[2], strings.TrimSpace(m[3])
		if !allowed[name] {
			t.Fatalf("%s: tag <%s> not allowed:\n%s", what, name, s)
		}
		if m[1] == "/" {
			if len(stack) == 0 || stack[len(stack)-1] != name {
				t.Fatalf("%s: unbalanced </%s> (open %v):\n%s", what, name, stack, s)
			}
			stack = stack[:len(stack)-1]
			continue
		}
		if attrs != "" && !(name == "blockquote" && attrs == "expandable") {
			t.Fatalf("%s: attribute %q on <%s>:\n%s", what, attrs, name, s)
		}
		stack = append(stack, name)
	}
	if len(stack) != 0 {
		t.Fatalf("%s: unclosed %v:\n%s", what, stack, s)
	}
	rest := tagRe.ReplaceAllString(s, "")
	if strings.ContainsAny(rest, "<>") {
		t.Fatalf("%s: raw < or > in text:\n%s", what, s)
	}
	if strings.Count(rest, "&") != len(entityRe.FindAllString(rest, -1)) {
		t.Fatalf("%s: bare & in text:\n%s", what, s)
	}
}

const gib = int64(1 << 30)

func TestHTMLEscapesHostileNames(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	for _, bad := range []string{"<b>x</b>", "a & b", "</code><i>", `"><a href="javascript:x">`, "&amp;lt;", "</blockquote>"} {
		acc := tgbot.Account{UserID: 60, Name: bad, RoleID: 1, Status: 1, ExpTime: now.Add(48 * 24 * time.Hour).UnixMilli()}
		s := tgbot.Summary{Account: acc, FlowGB: 100, UsedBytes: 5 * gib}
		texts := map[string]string{
			"me":      tgbot.MeText(s, now),
			"sub":     tgbot.SubText(acc, []tgbot.Sub{{Name: bad, URL: "https://p.example/s/a&b<c>" + bad}}, true),
			"welcome": tgbot.WelcomeText([]tgbot.Summary{s}, now),
			"start":   tgbot.StartText([]tgbot.Summary{s, s}, now),
			"problem": tgbot.StartText([]tgbot.Summary{s, {Account: tgbot.Account{Name: bad, Status: 0}}}, now),
			"unbind":  tgbot.UnbindAskText([]tgbot.Account{acc}),
		}
		for what, txt := range texts {
			checkHTML(t, what+" "+bad, txt)
			shown := bad
			if r := []rune(bad); len(r) > 20 && (what == "start" || what == "welcome" || what == "problem") {
				shown = string(r[:20]) + "…" // plan 442: greeting names cut at 20
			}
			if !strings.Contains(tgbot.StripHTML(txt), shown) {
				t.Fatalf("%s: name %q not shown literally:\n%s", what, bad, tgbot.StripHTML(txt))
			}
		}
	}
	for _, txt := range []string{tgbot.HelpText(), tgbot.NotifyText(true), tgbot.NotifyText(false), tgbot.TextUnbound, tgbot.TextBadCode,
		tgbot.TextTooManyTries, tgbot.TextCodeFormat, tgbot.TextTooMany, tgbot.TextNoAdmin, tgbot.TextBindError, tgbot.TextSetFailed,
		tgbot.TextReadFailed, tgbot.TextNotifyUsage, tgbot.TextSubOff, tgbot.TextUnbindDone, tgbot.TextUnbindCancel} {
		checkHTML(t, "static", txt)
	}
}

func TestCapHTMLKeepsMarkupValid(t *testing.T) {
	long := "<b>" + strings.Repeat("a&amp;b ", 400) + "</b>\n<blockquote expandable>" + strings.Repeat("<code>▰▱</code> x&lt;y\n", 300) + "</blockquote>"
	for _, max := range []int{1, 7, 100, 1601, 2500, 3600} {
		got := tgbot.CapHTML(long, max)
		checkHTML(t, fmt.Sprint("cap ", max), got)
		if n := tgbot.VisibleLen(got); n > max+1 {
			t.Fatalf("cap %d: visible %d", max, n)
		}
		if !strings.Contains(got, "…") {
			t.Fatalf("cap %d: no ellipsis", max)
		}
	}
	if s := "<b>short</b> &amp; fine"; tgbot.CapHTML(s, 100) != s {
		t.Fatal("short text changed")
	}
	if tgbot.VisibleLen("<b>a&amp;</b>") != 2 || tgbot.StripHTML("<b>a&amp;&lt;</b>") != "a&<" {
		t.Fatal("visible / strip")
	}
}

func TestTextBar(t *testing.T) {
	cases := map[float64]int{0: 0, 0.01: 1, 4.9: 1, 5: 1, 15: 2, 55: 6, 99.4: 10, 100: 10, 250: 10, -3: 0}
	for pct, filled := range cases {
		got := tgbot.TextBar(pct)
		want := "<code>" + strings.Repeat("▰", filled) + strings.Repeat("▱", 10-filled) + "</code>"
		if got != want {
			t.Fatalf("bar %.2f = %s, want %s", pct, got, want)
		}
	}
}

func usb2Summary(now time.Time) tgbot.Summary {
	return tgbot.Summary{
		Account:   tgbot.Account{UserID: 60, Name: "usb2", RoleID: 1, Status: 1, ExpTime: now.Add(47*24*time.Hour + time.Hour).UnixMilli()},
		FlowGB:    1000,
		UsedBytes: 123*gib + gib*45/100,
	}
}

// Round 3 (owner 12-17): /me = two short lines — account + state + 「还有
// x 天」 (no date), then used / total. No per-server / per-node lists.
func TestMeTextShort(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	me := tgbot.MeText(usb2Summary(now), now)
	checkHTML(t, "me", me)
	if want := "👤 <b>usb2</b> · 🟢 正常 · 还有 <b>48</b> 天\n📊 已用 <b>123.45</b> / 1000 GB"; me != want {
		t.Fatalf("/me\n got %q\nwant %q", me, want)
	}
	for _, gone := range []string{"2027-02-01", "入口", "落地", "节点", "blockquote", "▰", "重置", "转发规则", "用户"} {
		if strings.Contains(me, gone) {
			t.Fatalf("/me still has %q:\n%s", gone, me)
		}
	}
	// Status markers.
	for _, c := range []struct {
		acc  tgbot.Account
		want string
	}{
		{tgbot.Account{Status: 1, ExpTime: now.Add(3 * 24 * time.Hour).UnixMilli()}, "🟡 快到期"},
		{tgbot.Account{Status: 1, ExpTime: now.Add(-time.Hour).UnixMilli()}, "🔴 已过期"},
		{tgbot.Account{Status: 0, ExpTime: now.Add(-time.Hour).UnixMilli()}, "⚪ 已停用"},
		{tgbot.Account{Status: 1}, "🟢 正常"},
	} {
		if got := tgbot.StatusMark(c.acc, now); got != c.want {
			t.Fatalf("status %+v = %s", c.acc, got)
		}
	}
	// The first line per state; used up; unlimited.
	s := usb2Summary(now)
	for _, c := range []struct {
		exp    time.Duration
		status int
		want   string
	}{
		{3*24*time.Hour - time.Hour, 1, "👤 <b>usb2</b> · 🟡 快到期 · 还有 <b>3</b> 天\n"},
		{-2*24*time.Hour - time.Hour, 1, "👤 <b>usb2</b> · 🔴 已过期 <b>3</b> 天\n"},
		{-time.Minute, 1, "👤 <b>usb2</b> · 🔴 已过期 <b>1</b> 天\n"},
		{10762 * 24 * time.Hour, 1, "👤 <b>usb2</b> · 🟢 正常 · 长期有效\n"},
		{3650 * 24 * time.Hour, 1, "👤 <b>usb2</b> · 🟢 正常 · 还有 <b>3650</b> 天\n"},
		{48 * 24 * time.Hour, 0, "👤 <b>usb2</b> · ⚪ 已停用\n"},
	} {
		s.ExpTime, s.Status = now.Add(c.exp).UnixMilli(), c.status
		if me := tgbot.MeText(s, now); !strings.HasPrefix(me, c.want) {
			t.Fatalf("exp %v status %d: want %q:\n%s", c.exp, c.status, c.want, me)
		}
	}
	s.ExpTime, s.Status = 0, 1
	if me := tgbot.MeText(s, now); !strings.Contains(me, "🟢 正常 · 永久有效\n") {
		t.Fatalf("permanent:\n%s", me)
	}
	s.UsedBytes = 1000 * gib
	if me := tgbot.MeText(s, now); !strings.HasSuffix(me, "📊 已用 <b>1000.00</b> / 1000 GB · 🔴 已用完") {
		t.Fatalf("used up:\n%s", me)
	}
	s.FlowGB = 99999
	if me := tgbot.MeText(s, now); !strings.HasSuffix(me, "📊 已用 <b>1000.00 GB</b> · 不限") {
		t.Fatalf("unlimited:\n%s", me)
	}
}

// Plan 442 (owner 12-20): /start and the welcome = greeting + buttons, no
// numbers; one line per account only when something is wrong.
func TestStartGreeting(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	usb2 := usb2Summary(now)
	acc := func(name string) tgbot.Summary {
		return tgbot.Summary{Account: tgbot.Account{Name: name, Status: 1, ExpTime: now.Add(48 * 24 * time.Hour).UnixMilli()}, FlowGB: 100, UsedBytes: 5 * gib}
	}
	check := func(what, got, want string) {
		t.Helper()
		checkHTML(t, what, got)
		if got != want {
			t.Fatalf("%s\n got %q\nwant %q", what, got, want)
		}
		for _, num := range []string{"GB", "已用 ", "123.45", "还有", "📊"} {
			if strings.Contains(got, num) {
				t.Fatalf("%s: still has %q:\n%s", what, num, got)
			}
		}
	}
	// One account, normal: greeting + hint only.
	check("single", tgbot.StartText([]tgbot.Summary{usb2}, now), "👋 你好，<b>usb2</b>\n点下面的按钮查看 👇")
	// 快到期 / 长期 / 永久 / 不限 (even far over) are not problems.
	soon, perm, unl := usb2, usb2, usb2
	soon.ExpTime = now.Add(2 * 24 * time.Hour).UnixMilli()
	perm.ExpTime = 0
	unl.FlowGB, unl.UsedBytes = 99999, 200000*gib
	check("fine", tgbot.StartText([]tgbot.Summary{soon, perm, unl}, now), "👋 你好，<b>usb2</b>\u00a0· <b>usb2</b>\u00a0· <b>usb2</b>\n点下面的按钮查看 👇")
	// Several accounts: names in order; > 3 → first 3 + 「等 N 个账号」.
	check("two", tgbot.StartText([]tgbot.Summary{acc("usb"), usb2}, now), "👋 你好，<b>usb</b>\u00a0· <b>usb2</b>\n点下面的按钮查看 👇")
	five := []tgbot.Summary{acc("a1"), acc("a2"), acc("a3"), acc("a4"), acc("a5")}
	check("five", tgbot.StartText(five, now), "👋 你好，<b>a1</b>\u00a0· <b>a2</b>\u00a0· <b>a3</b> 等 5 个账号\n点下面的按钮查看 👇")
	// Each problem, single account (no name in the problem line).
	disabled, expired, usedUp := usb2, usb2, usb2
	disabled.Status = 0
	expired.ExpTime = now.Add(-2*24*time.Hour - time.Hour).UnixMilli()
	usedUp.UsedBytes = 1000 * gib
	check("disabled", tgbot.StartText([]tgbot.Summary{disabled}, now), "👋 你好，<b>usb2</b>\n⚪ 已停用\n点下面的按钮查看 👇")
	check("expired", tgbot.StartText([]tgbot.Summary{expired}, now), "👋 你好，<b>usb2</b>\n🔴 已过期 <b>3</b> 天\n点下面的按钮查看 👇")
	check("used up", tgbot.StartText([]tgbot.Summary{usedUp}, now), "👋 你好，<b>usb2</b>\n🔴 流量已用完\n点下面的按钮查看 👇")
	// Most severe wins: 停用 > 过期 > 用完.
	worst := usb2
	worst.Status, worst.ExpTime, worst.UsedBytes = 0, expired.ExpTime, 1000*gib
	check("worst", tgbot.StartText([]tgbot.Summary{worst}, now), "👋 你好，<b>usb2</b>\n⚪ 已停用\n点下面的按钮查看 👇")
	worst.Status = 1
	check("expired+used", tgbot.StartText([]tgbot.Summary{worst}, now), "👋 你好，<b>usb2</b>\n🔴 已过期 <b>3</b> 天\n点下面的按钮查看 👇")
	// Several accounts: a line per affected account, with its name — also
	// for accounts past the first 3.
	ex := acc("a5")
	ex.ExpTime = expired.ExpTime
	five[4] = ex
	used := acc("usb")
	used.UsedBytes = 100 * gib
	check("multi problems", tgbot.StartText([]tgbot.Summary{used, usb2, five[0], five[1], ex}, now),
		"👋 你好，<b>usb</b>\u00a0· <b>usb2</b>\u00a0· <b>a1</b> 等 5 个账号\n🔴 usb 流量已用完\n🔴 a5 已过期 <b>3</b> 天\n点下面的按钮查看 👇")
	// Flow not readable (Summary{Account}) → no 用完 line, 停用 / 过期 still.
	check("no flow", tgbot.StartText([]tgbot.Summary{{Account: usb2.Account}}, now), "👋 你好，<b>usb2</b>\n点下面的按钮查看 👇")
	check("no flow expired", tgbot.StartText([]tgbot.Summary{{Account: expired.Account}}, now), "👋 你好，<b>usb2</b>\n🔴 已过期 <b>3</b> 天\n点下面的按钮查看 👇")
	// A long name is cut (one line), hostile names escaped.
	long := acc(strings.Repeat("长", 30))
	if got := tgbot.StartText([]tgbot.Summary{long}, now); !strings.HasPrefix(got, "👋 你好，<b>"+strings.Repeat("长", 20)+"…</b>\n") {
		t.Fatalf("long name:\n%s", got)
	}
	// Welcome = 绑定成功 + the same greeting.
	check("welcome", tgbot.WelcomeText([]tgbot.Summary{usb2, acc("usb")}, now), "✅ <b>绑定成功</b>\n👋 你好，<b>usb2</b>\u00a0· <b>usb</b>\n点下面的按钮查看 👇")
}

// /me through the bot: HTML parse mode, the usb2 block, icon buttons; a
// hostile account name stays text.
func TestMeCommandHTML(t *testing.T) {
	r := newPanelRig(t)
	r.on(t)
	now := r.clk.Now()
	r.p.addUser(tgbot.Account{UserID: 60, Name: "usb2", RoleID: 1, Status: 1, ExpTime: now.Add(48 * 24 * time.Hour).UnixMilli()})
	r.p.addUser(tgbot.Account{UserID: 61, Name: "<b>evil</b>&", RoleID: 1, Status: 1})
	r.p.mu.Lock()
	r.p.sums = map[int64]tgbot.Summary{60: usb2Summary(now)}
	r.p.mu.Unlock()
	r.p.link(5101, 60, 61)
	ch, from := priv(5101, "usb_tg")
	r.f.PushMessage(ch, from, "/me")
	got := waitSends(t, r.f, 5101, 1)
	me := got[0].Str("text")
	if got[0].Str("parse_mode") != "HTML" {
		t.Fatalf("parse mode %q", got[0].Str("parse_mode"))
	}
	checkHTML(t, "/me", me)
	// Round 3: two short blocks (2 lines each) split by a blank line.
	if !strings.HasPrefix(me, "👤 <b>usb2</b> · 🟢 正常 · 还有 <b>48</b> 天\n📊 已用 <b>123.45</b> / 1000 GB\n\n👤 <b>&lt;b&gt;evil&lt;/b&gt;&amp;</b> · 🟢 正常 · 永久有效\n📊 已用 ") || strings.Contains(me, "━") || strings.Count(me, "\n") != 4 {
		t.Fatalf("/me:\n%s", me)
	}
	// 📊 流量与订阅 · 🛰 线路状态 (Mini App pages) / 📎 订阅 (here) · 📱 完整面板.
	btns := got[0].Buttons()
	web := func(b tgbot.Button) string {
		if b.WebApp == nil {
			return ""
		}
		return b.WebApp.URL
	}
	// Plan 442 r2: rows 1 / 2 / 2 — 📊 流量与订阅 alone, 🛰 线路状态 · 📎 订阅,
	// 📱 完整面板 · 💬 联系管理员.
	if len(btns) != 3 || len(btns[0]) != 1 || len(btns[1]) != 2 || len(btns[2]) != 2 ||
		btns[0][0].Text != "📊 流量与订阅" || web(btns[0][0]) != "https://panel.example.com/tg?tgapp=1" ||
		btns[1][0].Text != "🛰 线路状态" || web(btns[1][0]) != "https://panel.example.com/tg/lines?tgapp=1" ||
		btns[1][1].Text != "📎 订阅" || btns[1][1].Data != "tgp:sub" || btns[1][1].WebApp != nil ||
		btns[2][0].Text != "📱 完整面板" || web(btns[2][0]) != "https://panel.example.com/dashboard?tgapp=1" ||
		btns[2][1].Text != "💬 联系管理员" || btns[2][1].Data != "tgp:contact" || btns[2][1].WebApp != nil {
		t.Fatalf("buttons %+v", btns)
	}
	// The quick buttons answer like the commands.
	r.f.PushCallback(ch, from, got[0].Int("message_id"), me, "tgp:sub")
	got = waitSends(t, r.f, 5101, 2)
	if !strings.Contains(got[1].Str("text"), "📎 <b>我的订阅</b> · <b>usb2</b>\n🔗 <b>主订阅</b>\n<code>https://panel.example.com/s/tokusb2</code>") {
		t.Fatalf("sub button:\n%s", got[1].Str("text"))
	}
	// Older messages' 🔔 通知 button still answers.
	r.f.PushCallback(ch, from, got[0].Int("message_id"), me, "tgp:notify")
	got = waitSends(t, r.f, 5101, 3)
	if got[2].Str("text") != tgbot.NotifyText(true) {
		t.Fatalf("notify button %q", got[2].Str("text"))
	}
	// Not bound: a quick button changes nothing and sends nothing.
	c2, f2 := priv(5102, "")
	r.f.PushCallback(c2, f2, 1, "x", "tgp:me")
	settle(t, r.f)
	if len(sends(r.f, 5102)) != 0 {
		t.Fatal("unbound quick button answered with a message")
	}
}

// Telegram refusing the markup: the same message goes out once more as
// plain text (sendMessage and editMessageText); other refusals are not
// retried.
func TestHTMLFallbackToPlain(t *testing.T) {
	r := newPanelRig(t)
	r.on(t)
	r.p.link(5201, 11)
	ch, from := priv(5201, "usb_tg")
	r.f.Fail("sendMessage", 400, 400, `Bad Request: can't parse entities: Unsupported start tag "x" at byte offset 3`, 0, 1)
	r.f.PushMessage(ch, from, "/help")
	got := waitSends(t, r.f, 5201, 2)
	if !got[0].Failed || got[0].Str("parse_mode") != "HTML" || got[1].Failed || got[1].Str("parse_mode") != "" || got[1].Str("text") != tgbot.StripHTML(tgbot.HelpText()) || strings.Contains(got[1].Str("text"), "<b>") {
		t.Fatalf("fallback %+v", got)
	}
	// Another 400 (not about the markup): no plain resend.
	r.f.Fail("sendMessage", 400, 400, "Bad Request: chat not found", 0, 1)
	r.f.PushMessage(ch, from, "/help")
	settle(t, r.f)
	if n := len(sends(r.f, 5201)); n != 3 {
		t.Fatalf("other 400 retried: %d sends", n)
	}
	// Edit (notify button) falls back too.
	r.f.PushMessage(ch, from, "/notify")
	got = waitSends(t, r.f, 5201, 4)
	r.f.Fail("editMessageText", 400, 400, "Bad Request: can't parse entities: Can't find end of the entity", 0, 1)
	r.f.PushCallback(ch, from, got[3].Int("message_id"), got[3].Str("text"), "tgp:notify:off")
	waitFor(t, "edits", func() bool { return len(r.f.Calls("editMessageText")) == 2 })
	edits := r.f.Calls("editMessageText")
	if !edits[0].Failed || edits[1].Failed || edits[1].Str("parse_mode") != "" || edits[1].Str("text") != tgbot.StripHTML(tgbot.NotifyText(false)) {
		t.Fatalf("edit fallback %+v", edits)
	}
}

// A very long /sub (many links) stays under Telegram's limit with valid
// markup.
func TestLongMessageCapped(t *testing.T) {
	r := newPanelRig(t)
	r.on(t)
	ids := []int64{}
	for i := int64(0); i < 40; i++ {
		id := 700 + i
		r.p.addUser(tgbot.Account{UserID: id, Name: strings.Repeat("长名字&<>", 6) + fmt.Sprint(i), Status: 1, RoleID: 1})
		ids = append(ids, id)
	}
	r.p.link(5301, ids...)
	ch, from := priv(5301, "")
	r.f.PushMessage(ch, from, "/sub")
	got := waitSends(t, r.f, 5301, 1)
	txt := got[0].Str("text")
	checkHTML(t, "long sub", txt)
	if n := tgbot.VisibleLen(txt); n > 4000 || !strings.HasSuffix(tgbot.StripHTML(txt), "…") {
		t.Fatalf("visible %d, tail %q", n, txt[len(txt)-40:])
	}
}

// Plan 442 through the bot: /start of a bound user = greeting (+ problem
// lines) + buttons 1 / 2 / 2, no numbers; /me keeps the numbers; a failed
// Summary read never blocks the greeting or the buttons.
func TestStartCommandGreeting(t *testing.T) {
	r := newPanelRig(t)
	r.on(t)
	now := r.clk.Now()
	r.p.addUser(tgbot.Account{UserID: 60, Name: "usb2", RoleID: 1, Status: 1, ExpTime: now.Add(48 * 24 * time.Hour).UnixMilli()})
	r.p.addUser(tgbot.Account{UserID: 61, Name: "old", RoleID: 1, Status: 1, ExpTime: now.Add(-3 * 24 * time.Hour).UnixMilli()})
	r.p.addUser(tgbot.Account{UserID: 62, Name: "full", RoleID: 1, Status: 1})
	r.p.addUser(tgbot.Account{UserID: 63, Name: "off", RoleID: 1, Status: 0})
	r.p.mu.Lock()
	r.p.sums = map[int64]tgbot.Summary{60: usb2Summary(now), 62: {FlowGB: 10, UsedBytes: 11 * gib}}
	r.p.sumErr = map[int64]error{63: fmt.Errorf("db down")}
	r.p.mu.Unlock()
	r.p.link(5201, 60, 61, 62, 63)
	ch, from := priv(5201, "multi")
	r.f.PushMessage(ch, from, "/start")
	got := waitSends(t, r.f, 5201, 1)
	want := "👋 你好，<b>usb2</b>\u00a0· <b>old</b>\u00a0· <b>full</b> 等 4 个账号\n🔴 old 已过期 <b>3</b> 天\n🔴 full 流量已用完\n⚪ off 已停用\n点下面的按钮查看 👇"
	if txt := got[0].Str("text"); txt != want || got[0].Str("parse_mode") != "HTML" {
		t.Fatalf("/start\n got %q\nwant %q", txt, want)
	}
	if b := got[0].Buttons(); len(b) != 3 || len(b[0]) != 1 || len(b[1]) != 2 || len(b[2]) != 2 || b[1][1].Data != "tgp:sub" || b[2][1].Data != "tgp:contact" {
		t.Fatalf("buttons %+v", b)
	}
	// /me: unchanged 2-line numbers per account, same buttons.
	r.f.PushMessage(ch, from, "/me")
	got = waitSends(t, r.f, 5201, 2)
	if me := got[1].Str("text"); !strings.HasPrefix(me, "👤 <b>usb2</b> · 🟢 正常 · 还有 <b>48</b> 天\n📊 已用 <b>123.45</b> / 1000 GB\n\n") ||
		!strings.Contains(me, "📊 已用 <b>11.00</b> / 10 GB · 🔴 已用完") {
		t.Fatalf("/me:\n%s", me)
	}
	if b := got[1].Buttons(); len(b) != 3 || len(b[0]) != 1 || len(b[1]) != 2 || len(b[2]) != 2 || b[2][1].Data != "tgp:contact" {
		t.Fatalf("/me buttons %+v", b)
	}
	// One account whose read fails: greeting + buttons all the same.
	r.p.mu.Lock()
	r.p.sumErr[60] = fmt.Errorf("db down")
	r.p.mu.Unlock()
	r.p.link(5202, 60)
	c2, f2 := priv(5202, "one")
	r.f.PushMessage(c2, f2, "/start")
	got = waitSends(t, r.f, 5202, 1)
	if txt := got[0].Str("text"); txt != "👋 你好，<b>usb2</b>\n点下面的按钮查看 👇" || len(got[0].Buttons()) != 3 {
		t.Fatalf("read failure %q %+v", txt, got[0].Buttons())
	}
}

// Plan 442 r2: 💬 联系管理员 → one short relay hint in the chat (nothing goes
// to the admins); no admin chat → TextNoAdmin; repeated taps within 10 s only
// stop the spinner; unbound → toast only; an admin's own chat → toast only;
// a 停用 account is linked like any other (its messages are relayed too).
func TestContactButton(t *testing.T) {
	r := newPanelRig(t)
	r.on(t)
	r.p.addUser(tgbot.Account{UserID: 70, Name: "usb2", RoleID: 1, Status: 1})
	r.p.addUser(tgbot.Account{UserID: 71, Name: "off", RoleID: 1, Status: 0})
	r.p.link(5301, 70)
	r.p.link(5302, 71)
	answers := func() []string {
		var out []string
		for _, c := range r.f.Calls("answerCallbackQuery") {
			out = append(out, c.Str("text"))
		}
		return out
	}
	ch, from := priv(5301, "usb_tg")
	// No admin chat bound: the hint would lie → TextNoAdmin.
	r.f.PushCallback(ch, from, 1, "x", "tgp:contact")
	got := waitSends(t, r.f, 5301, 1)
	if got[0].Str("text") != tgbot.TextNoAdmin || got[0].Str("parse_mode") != "HTML" {
		t.Fatalf("no admin: %q", got[0].Str("text"))
	}
	r.addAdmin(t, 900)
	r.clk.Set(r.clk.Now().Add(11 * time.Second))
	r.f.PushCallback(ch, from, 1, "x", "tgp:contact")
	got = waitSends(t, r.f, 5301, 2)
	want := "💬 <b>联系管理员</b>\n直接在这里发消息给我（文字、图片、语音都行），我会转给管理员。\n管理员的回复也会发到这里。"
	if got[1].Str("text") != want || tgbot.TextContact != want || len(got[1].Buttons()) != 0 {
		t.Fatalf("contact:\n%q", got[1].Str("text"))
	}
	checkHTML(t, "contact", want)
	// Tapped again right away: spinner stopped, no second message.
	r.f.PushCallback(ch, from, 1, "x", "tgp:contact")
	settle(t, r.f)
	if n := len(sends(r.f, 5301)); n != 2 {
		t.Fatalf("repeat tap sent %d", n)
	}
	if a := answers(); len(a) != 3 || a[2] != "" {
		t.Fatalf("answers %q", a)
	}
	// After 10 s it answers again.
	r.clk.Set(r.clk.Now().Add(11 * time.Second))
	r.f.PushCallback(ch, from, 1, "x", "tgp:contact")
	waitSends(t, r.f, 5301, 3)
	// Nothing went to the admin chat.
	if n := len(sends(r.f, 900)) + len(r.f.Calls("copyMessage")); n != 0 {
		t.Fatalf("admin got %d", n)
	}
	// 停用 account: same hint.
	c2, f2 := priv(5302, "off_tg")
	r.f.PushCallback(c2, f2, 1, "x", "tgp:contact")
	if g := waitSends(t, r.f, 5302, 1); g[0].Str("text") != want {
		t.Fatalf("停用: %q", g[0].Str("text"))
	}
	// Unbound: toast only, like the other quick buttons.
	c3, f3 := priv(5303, "")
	r.f.PushCallback(c3, f3, 1, "x", "tgp:contact")
	settle(t, r.f)
	if a := answers(); len(sends(r.f, 5303)) != 0 || a[len(a)-1] != "还没有绑定面板账号" {
		t.Fatalf("unbound: %q", a)
	}
	// The admin's own chat (bound too): its messages are never relayed → toast.
	r.p.addUser(tgbot.Account{UserID: 72, Name: "owner", RoleID: 0, Status: 1})
	r.p.link(900, 72)
	co, fo := priv(900, "owner_tg")
	r.f.PushCallback(co, fo, 1, "x", "tgp:contact")
	settle(t, r.f)
	if a := answers(); len(sends(r.f, 900)) != 0 || a[len(a)-1] != "你就是管理员：这里发的消息不会转发（用户点这个按钮会看到转发说明）" {
		t.Fatalf("admin chat: %q", a)
	}
	// The welcome after a bind carries the same keyboard.
	r.p.addUser(tgbot.Account{UserID: 73, Name: "fresh", RoleID: 1, Status: 1})
	code := r.p.addCode(73)
	c4, f4 := priv(5304, "")
	r.f.PushMessage(c4, f4, code)
	g := waitSends(t, r.f, 5304, 1)
	if b := g[0].Buttons(); !strings.HasPrefix(g[0].Str("text"), "✅ <b>绑定成功</b>") || len(b) != 3 || len(b[2]) != 2 || b[2][1].Text != "💬 联系管理员" || b[2][1].Data != "tgp:contact" {
		t.Fatalf("welcome buttons %+v", b)
	}
}
