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
		s := tgbot.Summary{Account: acc, FlowGB: 100, UsedBytes: 5 * gib, ResetDay: 1, NextReset: "2027-01-01",
			Entries:        []tgbot.ServerUse{{Name: bad, Used: gib, Limit: 10 * gib}},
			LandingServers: []tgbot.ServerUse{{Name: bad, Pool: bad, Used: 2 * gib, Limit: 0, Nodes: []tgbot.NodeUse{{Name: bad, Used: gib}, {Name: bad, Used: gib, Limit: 2 * gib}}}}}
		texts := map[string]string{
			"me":      tgbot.MeText(s, now),
			"sub":     tgbot.SubText(acc, []tgbot.Sub{{Name: bad, URL: "https://p.example/s/a&b<c>" + bad}}, true),
			"welcome": tgbot.WelcomeText(acc, []tgbot.Account{acc, acc}),
			"start":   tgbot.StartText([]tgbot.Account{acc}),
			"unbind":  tgbot.UnbindAskText([]tgbot.Account{acc}),
		}
		for what, txt := range texts {
			checkHTML(t, what+" "+bad, txt)
			if !strings.Contains(tgbot.StripHTML(txt), bad) {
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
		InBytes:   3 * gib,
		OutBytes:  120*gib + gib*45/100,
		ResetDay:  1, NextReset: "2027-01-01",
		Forwards: 3, Landings: 2,
		Entries: []tgbot.ServerUse{
			{Name: "沪台IPLC", Used: 12*gib + gib*3/10, Limit: 100 * gib},
			{Name: "Dmit Nathan", Used: gib / 2, Limit: 100 * gib},
		},
		LandingServers: []tgbot.ServerUse{
			{Name: "Boil Hinet 158", Used: 200 * gib, Limit: 1000 * gib, Nodes: []tgbot.NodeUse{{Name: "usb2-hinet-a", Used: 120 * gib}, {Name: "usb2-hinet-b", Used: 80 * gib}}},
		},
	}
}

func TestMeTextUsb2(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	me := tgbot.MeText(usb2Summary(now), now)
	checkHTML(t, "me", me)
	// Same order as 我的状态: 账号 + 状态 + 到期 → 总流量 → 入口 → 落地 → 节点.
	order := []string{"👤 <b>usb2</b> · 用户", "🟢 正常", "📅 到期 <b>2027-02-01</b> · 还有 <b>48</b> 天",
		"📊 <b>总流量</b> · 已用 <b>123.45 GB</b> / 1000 GB", "\n<code>▰▱▱▱▱▱▱▱▱▱</code> <b>12.3%</b>\n",
		"🔄 16 天后重置（每月 1 号）\n",
		"🚪 <b>入口服务器</b> · 2 台", "沪台IPLC · <b>12.30</b> / 100 GB\n", "<code>▰▱▱▱▱▱▱▱▱▱</code> 12.3%",
		"Dmit Nathan · <b>0.50</b> / 100 GB\n",
		"🛬 <b>落地服务器 → 节点</b> · 1 台 · 2 个节点", "🖥 <b>Boil Hinet 158</b> · <b>200.00</b> / 1000 GB\n",
		"<code>▰▰▱▱▱▱▱▱▱▱</code> 20.0%", "├ usb2-hinet-a · 120.00 GB", "└ usb2-hinet-b · 80.00 GB", "🧩 转发规则 <b>3</b> 条 · 落地节点 <b>2</b> 个"}
	at := 0
	for _, want := range order {
		i := strings.Index(me[at:], want)
		if i < 0 {
			t.Fatalf("/me missing (or out of order) %q after byte %d:\n%s", want, at, me)
		}
		at += i + len(want)
	}
	// Round 2 (owner 12-17): no 本期起 / 剩余 / ↑↓ / per-row 剩 / 下次 any more.
	for _, gone := range []string{"剩", "↑", "↓", "下次", "本期", "不自动重置"} {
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
	// Expired + used up + unlimited account.
	s := usb2Summary(now)
	s.ExpTime = now.Add(-2 * 24 * time.Hour).UnixMilli()
	s.Entries[0].Used, s.Entries[0].Exhausted = 100*gib, true
	if me := tgbot.MeText(s, now); !strings.Contains(me, "🔴 已过期 · 📅 已于 <b>2026-12-14</b> 到期") || !strings.Contains(me, "沪台IPLC · <b>100.00</b> / 100 GB · 🔴 已用完") {
		t.Fatalf("expired / used up:\n%s", me)
	}
	s.FlowGB = 99999
	if me := tgbot.MeText(s, now); !strings.Contains(me, "📊 <b>总流量</b> · 已用 <b>123.45 GB</b> · 不限") || strings.Contains(me, "剩余 <b>") {
		t.Fatalf("unlimited:\n%s", me)
	}
	// Many nodes: top 8 + 「另 n 个节点」, folded into an expandable quote.
	s = usb2Summary(now)
	s.LandingServers[0].Nodes = nil
	for i := 0; i < 12; i++ {
		s.LandingServers[0].Nodes = append(s.LandingServers[0].Nodes, tgbot.NodeUse{Name: fmt.Sprintf("n%02d", i), Used: int64(12-i) * gib})
	}
	me = tgbot.MeText(s, now)
	checkHTML(t, "many", me)
	if !strings.Contains(me, "<blockquote expandable>🖥 <b>Boil Hinet 158</b>") || !strings.Contains(me, "├ n07 · 5.00 GB\n└ 另 4 个节点 · 共 10.00 GB</blockquote>") || strings.Contains(me, "n08") {
		t.Fatalf("top nodes:\n%s", me)
	}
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
	if !strings.Contains(me, "🛬 <b>落地服务器 → 节点</b>") || !strings.Contains(me, "👤 <b>&lt;b&gt;evil&lt;/b&gt;&amp;</b>") || !strings.Contains(me, "\n\n━━━━━━━━━━━━\n\n") {
		t.Fatalf("/me:\n%s", me)
	}
	btns := got[0].Buttons()
	if len(btns) != 2 || btns[0][0].Text != "📊 我的状态" || btns[0][1].Text != "📱 打开完整面板" || btns[1][0].Data != "tgp:sub" || btns[1][1].Data != "tgp:notify" {
		t.Fatalf("buttons %+v", btns)
	}
	// The quick buttons answer like the commands.
	r.f.PushCallback(ch, from, got[0].Int("message_id"), me, "tgp:sub")
	got = waitSends(t, r.f, 5101, 2)
	if !strings.Contains(got[1].Str("text"), "📎 <b>我的订阅</b> · <b>usb2</b>\n🔗 <b>主订阅</b>\n<code>https://panel.example.com/s/tokusb2</code>") {
		t.Fatalf("sub button:\n%s", got[1].Str("text"))
	}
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

// Round 2: the reset line = the page's 「18 天后重置」 tag with its ⓘ text
// written out; no reset → no line; > 10 years left → 「长期有效」.
func TestMeTextResetAndLongTerm(t *testing.T) {
	now := time.Date(2026, 12, 16, 17, 0, 0, 0, time.UTC) // 12-17 01:00 UTC+8
	s := usb2Summary(now)
	for next, want := range map[string]string{
		"2027-01-04": "\n🔄 18 天后重置（每月 1 号）",
		"2026-12-18": "\n🔄 明天重置（每月 1 号）",
		"2026-12-17": "\n🔄 今天重置（每月 1 号）",
		"":           "\n🔄 每月 1 号重置",
	} {
		s.NextReset = next
		if me := tgbot.MeText(s, now); !strings.Contains(me, want) {
			t.Fatalf("next %q: want %q:\n%s", next, want, me)
		}
	}
	s.ResetDay, s.NextReset = 0, ""
	if me := tgbot.MeText(s, now); strings.Contains(me, "🔄") || strings.Contains(me, "重置") {
		t.Fatalf("no reset still says so:\n%s", me)
	}
	s.ExpTime = now.Add(10762 * 24 * time.Hour).UnixMilli()
	if me := tgbot.MeText(s, now); !strings.Contains(me, "🟢 正常 · 📅 长期有效") || strings.Contains(me, "10762") {
		t.Fatalf("long term:\n%s", me)
	}
	s.ExpTime = now.Add(3650 * 24 * time.Hour).UnixMilli()
	if me := tgbot.MeText(s, now); !strings.Contains(me, "还有 <b>3650</b> 天") {
		t.Fatalf("10 years exactly:\n%s", me)
	}
}
