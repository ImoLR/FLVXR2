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
			"welcome": tgbot.WelcomeText(tgbot.MeText(s, now)),
			"start":   tgbot.StartText(tgbot.MeText(s, now)),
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
	// /start, the welcome: ≤ 4 short lines with one account.
	for _, txt := range []string{tgbot.StartText(me), tgbot.WelcomeText(me)} {
		if n := strings.Count(txt, "\n") + 1; n > 4 {
			t.Fatalf("%d lines:\n%s", n, txt)
		}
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
	if len(btns) != 2 || len(btns[0]) != 2 || len(btns[1]) != 2 ||
		btns[0][0].Text != "📊 流量与订阅" || web(btns[0][0]) != "https://panel.example.com/tg?tgapp=1" ||
		btns[0][1].Text != "🛰 线路状态" || web(btns[0][1]) != "https://panel.example.com/tg/lines?tgapp=1" ||
		btns[1][0].Text != "📎 订阅" || btns[1][0].Data != "tgp:sub" ||
		btns[1][1].Text != "📱 完整面板" || web(btns[1][1]) != "https://panel.example.com/dashboard?tgapp=1" {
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
