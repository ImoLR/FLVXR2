package tgbot_test

// Plan 417 round 2 (user 12-16, 「这个一定要测试准确」): the send rules
// (tgbot.CheckSend), 接收通知 (/notify), the typed 授权码 and its limiter,
// the admin chat code next to it, and every broadcast / reply case — each
// asserting exactly which chats got a message (or none). The real handler
// + database run the same cases in tests/contract (SQLite + PostgreSQL).

import (
	"context"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/tgbot"
	"go-backend/internal/tgbot/tgtest"
)

func texts(f *tgtest.Fake, chat int64) []string {
	var out []string
	for _, c := range sends(f, chat) {
		out = append(out, c.Str("text"))
	}
	return out
}

// settle: every pushed update fetched and handled (the bot answers in the
// poll goroutine right after fetching).
func settle(t *testing.T, f *tgtest.Fake) {
	t.Helper()
	waitFor(t, "updates consumed", func() bool { return f.Pending() == 0 })
	time.Sleep(80 * time.Millisecond)
}

// ─── the rule itself ─────────────────────────────────────────────────

func TestCheckSendRules(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	past, future := now.Add(-time.Hour).UnixMilli(), now.Add(time.Hour).UnixMilli()
	ok := tgbot.NoticeAccount{UserID: 1, Exists: true, Linked: true, Status: 1, ExpTime: future}
	forever := tgbot.NoticeAccount{UserID: 2, Exists: true, Linked: true, Status: 1}
	expired := tgbot.NoticeAccount{UserID: 3, Exists: true, Linked: true, Status: 1, ExpTime: past}
	atNow := tgbot.NoticeAccount{UserID: 4, Exists: true, Linked: true, Status: 1, ExpTime: now.UnixMilli()}
	disabled := tgbot.NoticeAccount{UserID: 5, Exists: true, Linked: true, Status: 0, ExpTime: future}
	deleted := tgbot.NoticeAccount{UserID: 6}
	unbound := tgbot.NoticeAccount{UserID: 7, Exists: true, Status: 1}
	none, off, blocked := tgbot.Prefs{}, tgbot.Prefs{NotifyOff: true}, tgbot.Prefs{BlockedAt: 1}
	N, X, R := tgbot.SendNotice, tgbot.SendNoticeExpired, tgbot.SendReply
	acc := func(a ...tgbot.NoticeAccount) []tgbot.NoticeAccount { return a }
	cases := []struct {
		name string
		accs []tgbot.NoticeAccount
		p    tgbot.Prefs
		pol  tgbot.SendPolicy
		want string
	}{
		{"ok", acc(ok), none, N, ""},
		{"no expiry", acc(forever), none, N, ""},
		{"notify off", acc(ok), off, N, tgbot.SkipNotifyOff},
		{"blocked", acc(ok), blocked, N, tgbot.SkipBlocked},
		{"off + blocked", acc(ok), tgbot.Prefs{NotifyOff: true, BlockedAt: 1}, N, tgbot.SkipNotifyOff},
		{"expired", acc(expired), none, N, tgbot.SkipExpired},
		{"expires exactly now = expired", acc(atNow), none, N, tgbot.SkipExpired},
		{"expired + 也发给已过期", acc(expired), none, X, ""},
		{"expired + 也发给已过期 + off", acc(expired), off, X, tgbot.SkipNotifyOff},
		{"expired reply", acc(expired), none, R, ""},
		{"disabled", acc(disabled), none, N, tgbot.SkipDisabled},
		{"disabled + 也发给已过期", acc(disabled), none, X, tgbot.SkipDisabled},
		{"disabled reply", acc(disabled), none, R, tgbot.SkipDisabled},
		{"deleted", acc(deleted), none, N, tgbot.SkipDeleted},
		{"deleted + 也发给已过期", acc(deleted), none, X, tgbot.SkipDeleted},
		{"deleted reply", acc(deleted), none, R, tgbot.SkipDeleted},
		{"unbound", acc(unbound), none, N, tgbot.SkipUnbound},
		{"unbound reply", acc(unbound), none, R, tgbot.SkipUnbound},
		{"nobody", nil, none, N, tgbot.SkipUnbound},
		{"multi expired+ok", acc(expired, ok), none, N, ""},
		{"multi deleted+ok", acc(deleted, ok), none, N, ""},
		{"multi deleted+disabled", acc(deleted, disabled), none, N, tgbot.SkipDisabled},
		{"multi expired+disabled", acc(expired, disabled), none, N, tgbot.SkipExpired},
		{"multi deleted+expired + 也发给已过期", acc(deleted, expired), none, X, ""},
		{"multi deleted+unbound", acc(deleted, unbound), none, N, tgbot.SkipUnbound},
		{"multi ok + off", acc(ok, forever), off, N, tgbot.SkipNotifyOff},
		{"reply ignores notify off", acc(ok), off, R, ""},
		{"reply ignores blocked memory", acc(ok), blocked, R, ""},
		{"account reason before notify", acc(disabled), off, N, tgbot.SkipDisabled},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			if got := tgbot.CheckSend(c.accs, c.p, c.pol, now); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// ─── 授权码 typed / link, group, guide ─────────────────────────────────

func TestTypedCodeFormats(t *testing.T) {
	r := newPanelRig(t)
	r.addAdmin(t, 900)
	r.on(t)
	type tc struct {
		chat int64
		user int64
		msg  func(code string) string
	}
	cases := []tc{
		{6001, 21, func(c string) string { return c }},
		{6002, 22, func(c string) string { return strings.ToLower(c[:4]) + "-" + strings.ToLower(c[4:]) }},
		{6003, 23, func(c string) string { return "/bind " + c }},
		{6004, 24, func(c string) string { return "/start " + c }},
		{6005, 25, func(c string) string {
			var b strings.Builder
			for i, ch := range c {
				if i == 4 {
					b.WriteRune('－')
				}
				b.WriteRune(ch + 0xFEE0) // full width
			}
			return b.String()
		}},
		{6006, 26, func(c string) string { return "/start u_" + c }},
		{6007, 27, func(c string) string { return "/bind " + c[:4] + " " + c[4:] }},
		{6008, 28, func(c string) string { return "/bind@flvx_test_bot " + c[:4] + "-" + c[4:] }},
	}
	for _, c := range cases {
		r.p.addUser(tgbot.Account{UserID: c.user, Name: "acc" + string(rune('A'+c.user-21)), Status: 1})
		code := r.p.addCode(c.user)
		ch, from := priv(c.chat, "")
		r.f.PushMessage(ch, from, c.msg(code))
	}
	settle(t, r.f)
	for _, c := range cases {
		got := texts(r.f, c.chat)
		name := "acc" + string(rune('A'+c.user-21))
		if len(got) != 1 || !strings.HasPrefix(got[0], "✅ <b>绑定成功</b>\n👋 你好，<b>"+name+"</b>\n点下面的按钮查看 👇") {
			t.Fatalf("chat %d: %q", c.chat, got)
		}
		if accs, _ := r.p.Linked(c.chat); len(accs) != 1 || accs[0].UserID != c.user {
			t.Fatalf("chat %d linked %+v", c.chat, accs)
		}
	}

	// Group chats: a 授权码 is ignored in every form (not consumed).
	r.p.addUser(tgbot.Account{UserID: 29, Name: "grp", Status: 1})
	code := r.p.addCode(29)
	g := tgbot.Chat{ID: -100777, Type: "supergroup", Title: "G"}
	_, gu := priv(6009, "")
	for _, m := range []string{code, "/bind " + code, "/start " + code, "/start u_" + code, "/start"} {
		r.f.PushMessage(g, gu, m)
	}
	settle(t, r.f)
	if n := len(sends(r.f, -100777)); n != 0 {
		t.Fatalf("group got %d replies", n)
	}
	if accs, _ := r.p.Linked(6009); len(accs) != 0 {
		t.Fatal("bound from a group")
	}
	// …and the code still works in private.
	ch, from := priv(6009, "")
	r.f.PushMessage(ch, from, code)
	settle(t, r.f)
	if got := texts(r.f, 6009); len(got) != 1 || !strings.Contains(got[0], "✅ <b>绑定成功</b>\n👋 你好，<b>grp</b>") {
		t.Fatalf("private after group %q", got)
	}

	// Plain /start without a code (unbound): always the guide (5 s spacing);
	// other text: the guide at most once per 10 min.
	ch, from = priv(6010, "")
	r.f.PushMessage(ch, from, "/start")
	r.f.PushMessage(ch, from, "/start")
	settle(t, r.f)
	r.clk.Set(r.clk.Now().Add(6 * time.Second))
	r.f.PushMessage(ch, from, "/start")
	r.f.PushMessage(ch, from, "你好")
	r.f.PushMessage(ch, from, "在吗")
	settle(t, r.f)
	if got := texts(r.f, 6010); len(got) != 3 || got[0] != tgbot.TextUnbound || got[1] != tgbot.TextUnbound || got[2] != tgbot.TextUnbound {
		t.Fatalf("guide %q", got)
	}
	if tgbot.StripHTML(tgbot.TextUnbound) != "🔑 还没有绑定面板账号\n把 授权码 直接发过来（在网页面板「个人中心 → Telegram」自己生成，或找管理员要），或者点绑定链接。" {
		t.Fatal("guide text changed")
	}
	// Malformed: a format hint, not counted as a wrong try.
	ch, from = priv(6011, "")
	r.f.PushMessage(ch, from, "/bind xyz")
	r.f.PushMessage(ch, from, "/bind")
	settle(t, r.f)
	if got := texts(r.f, 6011); len(got) != 2 || got[0] != tgbot.TextCodeFormat || got[1] != tgbot.TextCodeFormat {
		t.Fatalf("format hint %q", got)
	}
	if strings.Contains(r.log.all(), code) {
		t.Fatal("code in logs")
	}
}

func TestWrongCodeLimit(t *testing.T) {
	r := newPanelRig(t)
	r.on(t)
	r.p.addUser(tgbot.Account{UserID: 31, Name: "lim", Status: 1})
	r.p.addUser(tgbot.Account{UserID: 32, Name: "other", Status: 1})
	right := r.p.addCode(31)
	ch, from := priv(6101, "")
	wrong := []string{"AAAA2222", "BBBB3333", "/bind CCCC4444", "/start DDDD5555", "eeee-6666"}
	for _, w := range wrong {
		r.f.PushMessage(ch, from, w)
	}
	settle(t, r.f)
	got := texts(r.f, 6101)
	if len(got) != 5 {
		t.Fatalf("5 wrong → %d replies %q", len(got), got)
	}
	for _, g := range got {
		if g != tgbot.TextBadCode {
			t.Fatalf("wrong code reply %q", g)
		}
	}
	// 6th try (even the right code): refused before the code is looked at.
	r.f.PushMessage(ch, from, right)
	r.f.PushMessage(ch, from, right) // within a minute: no second notice
	settle(t, r.f)
	got = texts(r.f, 6101)
	if len(got) != 6 || got[5] != tgbot.TextTooManyTries {
		t.Fatalf("6th %q", got)
	}
	if accs, _ := r.p.Linked(6101); len(accs) != 0 {
		t.Fatal("bound while limited")
	}
	r.p.mu.Lock()
	if len(r.p.codes) != 1 {
		t.Fatal("the right code was consumed while limited")
	}
	r.p.mu.Unlock()
	// Another chat is not affected.
	other := r.p.addCode(32)
	c2, f2 := priv(6102, "")
	r.f.PushMessage(c2, f2, other)
	settle(t, r.f)
	if g := texts(r.f, 6102); len(g) != 1 || !strings.Contains(g[0], "✅ <b>绑定成功</b>\n👋 你好，<b>other</b>") {
		t.Fatalf("other chat %q", g)
	}
	// 9 minutes later still limited, 10 minutes after the wrong tries it works.
	r.clk.Set(r.clk.Now().Add(9 * time.Minute))
	r.f.PushMessage(ch, from, right)
	settle(t, r.f)
	if g := texts(r.f, 6101); len(g) != 7 || g[6] != tgbot.TextTooManyTries {
		t.Fatalf("after 9 min %q", g)
	}
	r.clk.Set(r.clk.Now().Add(61 * time.Second))
	r.f.PushMessage(ch, from, right)
	settle(t, r.f)
	if g := texts(r.f, 6101); len(g) != 8 || !strings.Contains(g[7], "✅ <b>绑定成功</b>\n👋 你好，<b>lim</b>") {
		t.Fatalf("after 10 min %q", g)
	}
	// Used code again (another chat) and an expired code → 不对或已过期.
	c3, f3 := priv(6103, "")
	r.f.PushMessage(c3, f3, right)
	expCode, expHash, _ := tgbot.NewUserCode()
	r.p.mu.Lock()
	r.p.codes[expHash] = fakeCode{user: 32, exp: r.clk.Now().Add(-time.Second)}
	r.p.mu.Unlock()
	r.f.PushMessage(c3, f3, expCode)
	settle(t, r.f)
	if g := texts(r.f, 6103); len(g) != 2 || g[0] != tgbot.TextBadCode || g[1] != tgbot.TextBadCode {
		t.Fatalf("used / expired %q", g)
	}
}

func TestWrongCodeGlobalCap(t *testing.T) {
	r := newPanelRig(t)
	r.on(t)
	r.p.addUser(tgbot.Account{UserID: 41, Name: "late", Status: 1})
	right := r.p.addCode(41)
	// 12 chats × 5 wrong = 60 = the global cap.
	for c := int64(0); c < 12; c++ {
		ch, from := priv(6200+c, "")
		for i := 0; i < 5; i++ {
			r.f.PushMessage(ch, from, "ZZZZ"+string(tgbot.UserCodeAlphabet[c])+"22"+string(tgbot.UserCodeAlphabet[i]))
		}
	}
	settle(t, r.f)
	bad := 0
	for c := int64(0); c < 12; c++ {
		for _, g := range texts(r.f, 6200+c) {
			if g == tgbot.TextBadCode {
				bad++
			}
		}
	}
	if bad != 60 {
		t.Fatalf("wrong replies %d", bad)
	}
	ch, from := priv(6299, "")
	r.f.PushMessage(ch, from, right)
	settle(t, r.f)
	if g := texts(r.f, 6299); len(g) != 1 || g[0] != tgbot.TextTooManyTries {
		t.Fatalf("over the global cap %q", g)
	}
	r.clk.Set(r.clk.Now().Add(10 * time.Minute))
	r.f.PushMessage(ch, from, right)
	settle(t, r.f)
	if g := texts(r.f, 6299); len(g) != 2 || !strings.Contains(g[1], "✅ <b>绑定成功</b>\n👋 你好，<b>late</b>") {
		t.Fatalf("after the window %q", g)
	}
}

// The admin chat /start <CODE> keeps working next to typed 授权码.
func TestAdminChatCodeNextToUserCodes(t *testing.T) {
	r := newPanelRig(t)
	r.addAdmin(t, 900)
	r.on(t)
	r.p.addUser(tgbot.Account{UserID: 51, Name: "typed", Status: 1})
	userCode := r.p.addCode(51)
	adminCode, _, err := r.m.NewBindCode()
	if err != nil {
		t.Fatal(err)
	}
	if !r.m.IsPendingAdminCode(strings.ToLower(adminCode)) || r.m.IsPendingAdminCode(userCode) {
		t.Fatal("pending admin code check")
	}
	boss, bossU := priv(7001, "boss")
	r.f.PushMessage(boss, bossU, "/start "+adminCode)
	u, uu := priv(7002, "")
	r.f.PushMessage(u, uu, "/start "+userCode)
	settle(t, r.f)
	if n := len(r.m.Status().Chats); n != 2 {
		t.Fatalf("admin chats %d", n)
	}
	if g := texts(r.f, 7001); len(g) != 1 || strings.Contains(g[0], "授权码") || strings.Contains(g[0], "绑定成功") {
		t.Fatalf("admin chat bind reply %q", g)
	}
	if accs, _ := r.p.Linked(7001); len(accs) != 0 {
		t.Fatal("admin code treated as a user code")
	}
	if g := texts(r.f, 7002); len(g) != 1 || !strings.Contains(g[0], "✅ <b>绑定成功</b>\n👋 你好，<b>typed</b>") {
		t.Fatalf("user code %q", g)
	}
	if r.m.IsPendingAdminCode(adminCode) {
		t.Fatal("admin code still pending after use")
	}
	// A group admin chat works as before.
	adminCode2, _, _ := r.m.NewBindCode()
	r.f.PushMessage(tgbot.Chat{ID: -100555, Type: "group", Title: "运维群"}, bossU, "/start "+adminCode2)
	settle(t, r.f)
	if n := len(r.m.Status().Chats); n != 3 {
		t.Fatalf("group admin chat %d", n)
	}
}

// ─── 接收通知 ─────────────────────────────────────────────────────────

func TestNotifyCommand(t *testing.T) {
	r := newPanelRig(t)
	r.on(t)
	r.p.link(5001, 11, 12)
	ch, from := priv(5001, "usb_tg")
	r.f.PushMessage(ch, from, "/notify")
	settle(t, r.f)
	got := sends(r.f, 5001)
	if len(got) != 1 || got[0].Str("text") != tgbot.NotifyText(true) || got[0].Buttons()[0][0].Data != "tgp:notify:off" {
		t.Fatalf("/notify status %+v", got)
	}
	r.f.PushMessage(ch, from, "/notify off")
	settle(t, r.f)
	got = sends(r.f, 5001)
	if !r.p.pref(5001).NotifyOff || got[1].Str("text") != tgbot.NotifyText(false) || got[1].Buttons()[0][0].Data != "tgp:notify:on" {
		t.Fatalf("/notify off: pref %+v reply %q", r.p.pref(5001), got[1].Str("text"))
	}
	r.f.PushCallback(ch, from, got[1].Int("message_id"), got[1].Str("text"), "tgp:notify:on")
	waitFor(t, "edited", func() bool { return len(r.f.Calls("editMessageText")) == 1 })
	if r.p.pref(5001).NotifyOff || r.f.Calls("editMessageText")[0].Str("text") != tgbot.NotifyText(true) {
		t.Fatal("button on")
	}
	r.f.PushMessage(ch, from, "/notify 关闭")
	r.f.PushMessage(ch, from, "/notify maybe")
	settle(t, r.f)
	got = sends(r.f, 5001)
	if !r.p.pref(5001).NotifyOff || len(got) != 4 || got[3].Str("text") != tgbot.TextNotifyUsage {
		t.Fatalf("关闭 / usage: %+v %d", r.p.pref(5001), len(got))
	}
	// Unbound: answered as unbound, a button press changes nothing.
	c2, f2 := priv(5002, "")
	r.f.PushMessage(c2, f2, "/notify off")
	r.f.PushCallback(c2, f2, 1, "x", "tgp:notify:off")
	settle(t, r.f)
	if g := texts(r.f, 5002); len(g) != 1 || g[0] != tgbot.TextUnbound {
		t.Fatalf("unbound /notify %q", g)
	}
	r.p.mu.Lock()
	_, has := r.p.prefs[5002]
	r.p.mu.Unlock()
	if has {
		t.Fatal("pref stored for an unbound user")
	}
	var ans []string
	for _, c := range r.f.Calls("answerCallbackQuery") {
		ans = append(ans, c.Str("text"))
	}
	if ans[len(ans)-1] != "还没有绑定面板账号" {
		t.Fatalf("unbound button %q", ans)
	}
}

// ─── 发送通知: checked right before every single send ────────────────

type bcResult struct {
	mu  sync.Mutex
	res map[int]tgbot.BroadcastResult
}

func (b *bcResult) on(i int, r tgbot.BroadcastResult) { b.mu.Lock(); b.res[i] = r; b.mu.Unlock() }

func (b *bcResult) get(i int) tgbot.BroadcastResult {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.res[i]
}

func sentChats(f *tgtest.Fake) []int64 {
	var out []int64
	for _, c := range f.Calls("sendMessage") {
		out = append(out, c.Int("chat_id"))
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func eqIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestBroadcastSendRules(t *testing.T) {
	r := newPanelRig(t)
	r.on(t)
	now := r.clk.Now()
	past, future := now.Add(-24*time.Hour).UnixMilli(), now.Add(24*time.Hour).UnixMilli()
	add := func(id int64, status int, exp int64) {
		r.p.addUser(tgbot.Account{UserID: id, Name: "u" + string(rune('0'+id%100/10)) + string(rune('0'+id%10)), Status: status, ExpTime: exp})
	}
	add(101, 1, future) // TG 1: ok
	add(102, 1, future) // TG 2: 接收通知 off
	add(103, 1, past)   // TG 3: expired
	add(104, 0, future) // TG 4: 停用
	add(105, 1, future) // TG 5: deleted before the send
	add(106, 1, future) // TG 6: exists, unbound before the send
	add(107, 1, 0)      // TG 7: blocked earlier (remembered)
	add(108, 1, 0)      // TG 8: blocks the bot now (403)
	add(109, 1, past)   // TG 9: expired + ok → once
	add(110, 1, 0)
	add(111, 1, 0) // TG 10: deleted + 停用
	add(112, 0, 0)
	add(113, 1, future) // TG 11: deleted DURING the broadcast
	for tg, ids := range map[int64][]int64{1: {101}, 2: {102}, 3: {103}, 4: {104}, 5: {105}, 6: {106}, 7: {107}, 8: {108}, 9: {109, 110}, 10: {111, 112}, 11: {113}} {
		r.p.link(tg, ids...)
	}
	_ = r.p.SetNotify(2, false, now)
	_ = r.p.SetBlocked(7, now.UnixMilli())
	r.p.deleteUser(105)
	r.p.unlinkUser(106)
	r.p.deleteUser(111)
	r.f.BlockChat(8, true)
	// The first real send triggers the delete of TG 11's account.
	var once sync.Once
	r.f.OnCall(func(c tgtest.Call) {
		if c.Method == "sendMessage" {
			once.Do(func() { r.p.deleteUser(113) })
		}
	})
	targets := []tgbot.BroadcastTarget{
		{TGUserID: 1, UserIDs: []int64{101}}, {TGUserID: 2, UserIDs: []int64{102}}, {TGUserID: 3, UserIDs: []int64{103}},
		{TGUserID: 4, UserIDs: []int64{104}}, {TGUserID: 5, UserIDs: []int64{105}}, {TGUserID: 6, UserIDs: []int64{106}},
		{TGUserID: 7, UserIDs: []int64{107}}, {TGUserID: 8, UserIDs: []int64{108}}, {TGUserID: 9, UserIDs: []int64{109, 110}},
		{TGUserID: 10, UserIDs: []int64{111, 112}}, {TGUserID: 11, UserIDs: []int64{113}},
	}
	res := &bcResult{res: map[int]tgbot.BroadcastResult{}}
	if err := r.m.Broadcast(context.Background(), targets, "维护通知", nil, tgbot.SendNotice, res.on); err != nil {
		t.Fatal(err)
	}
	r.f.OnCall(nil)
	if got := sentChats(r.f); !eqIDs(got, []int64{1, 8, 9}) {
		t.Fatalf("sendMessage to %v, want [1 8 9] (8 = refused by Telegram)", got)
	}
	want := map[int]struct {
		state, reason string
	}{
		0: {"sent", ""}, 1: {"skipped", tgbot.SkipNotifyOff}, 2: {"skipped", tgbot.SkipExpired}, 3: {"skipped", tgbot.SkipDisabled},
		4: {"skipped", tgbot.SkipDeleted}, 5: {"skipped", tgbot.SkipUnbound}, 6: {"skipped", tgbot.SkipBlocked},
		7: {"failed", "对方已屏蔽机器人"}, 8: {"sent", ""}, 9: {"skipped", tgbot.SkipDisabled}, 10: {"skipped", tgbot.SkipDeleted},
	}
	for i, w := range want {
		g := res.get(i)
		state := "failed"
		if g.OK {
			state = "sent"
		} else if g.Skipped {
			state = "skipped"
		}
		if state != w.state || g.Error != w.reason {
			t.Errorf("target %d (TG %d): %s %q, want %s %q", i, targets[i].TGUserID, state, g.Error, w.state, w.reason)
		}
	}
	if r.p.pref(8).BlockedAt == 0 {
		t.Fatal("403 blocked not remembered")
	}

	// 「也发给已过期的用户」: expired in, 停用 never, blocked (remembered) skipped
	// without a call.
	r.f.Reset()
	res = &bcResult{res: map[int]tgbot.BroadcastResult{}}
	t2 := []tgbot.BroadcastTarget{targets[2], targets[3], targets[7], targets[8]}
	if err := r.m.Broadcast(context.Background(), t2, "续费提醒", nil, tgbot.SendNoticeExpired, res.on); err != nil {
		t.Fatal(err)
	}
	if got := sentChats(r.f); !eqIDs(got, []int64{3, 9}) {
		t.Fatalf("with expired: sendMessage to %v, want [3 9]", got)
	}
	if g := res.get(1); g.Error != tgbot.SkipDisabled || res.get(2).Error != tgbot.SkipBlocked {
		t.Fatalf("with expired: %+v %+v", g, res.get(2))
	}

	// He writes to the bot again → not blocked any more → gets the next one.
	r.f.BlockChat(8, false)
	ch, from := priv(8, "")
	r.f.PushMessage(ch, from, "我解除屏蔽了")
	settle(t, r.f)
	if r.p.pref(8).BlockedAt != 0 {
		t.Fatal("blocked mark kept after the user wrote")
	}
	r.f.Reset()
	res = &bcResult{res: map[int]tgbot.BroadcastResult{}}
	if err := r.m.Broadcast(context.Background(), []tgbot.BroadcastTarget{targets[7]}, "又一条", nil, tgbot.SendNotice, res.on); err != nil {
		t.Fatal(err)
	}
	if got := sentChats(r.f); !eqIDs(got, []int64{8}) || !res.get(0).OK {
		t.Fatalf("after unblock %v %+v", got, res.get(0))
	}

	// Re-bound after delete: TG 11 binds a new account → a new notice to
	// that account reaches him; one addressed to the deleted one does not.
	add(114, 1, future)
	code := r.p.addCode(114)
	c11, f11 := priv(11, "")
	r.f.PushMessage(c11, f11, code)
	settle(t, r.f)
	r.f.Reset()
	res = &bcResult{res: map[int]tgbot.BroadcastResult{}}
	if err := r.m.Broadcast(context.Background(), []tgbot.BroadcastTarget{{TGUserID: 11, UserIDs: []int64{113}}, {TGUserID: 11, UserIDs: []int64{114}}}, "新账号", nil, tgbot.SendNotice, res.on); err != nil {
		t.Fatal(err)
	}
	if got := sentChats(r.f); !eqIDs(got, []int64{11}) || res.get(0).Error != tgbot.SkipDeleted || !res.get(1).OK {
		t.Fatalf("re-bound %v %+v %+v", got, res.get(0), res.get(1))
	}
	// Multi-account where every account is gone: nothing.
	r.p.deleteUser(109)
	r.p.deleteUser(110)
	r.f.Reset()
	res = &bcResult{res: map[int]tgbot.BroadcastResult{}}
	_ = r.m.Broadcast(context.Background(), []tgbot.BroadcastTarget{targets[8]}, "x", nil, tgbot.SendNoticeExpired, res.on)
	if got := sentChats(r.f); len(got) != 0 || res.get(0).Error != tgbot.SkipDeleted {
		t.Fatalf("all deleted %v %+v", got, res.get(0))
	}
}

// ─── relay + admin reply ─────────────────────────────────────────────

// adminMsgFor: the admin-side message id of the last relay from tg.
func adminMsgFor(t *testing.T, r *panelRig, tg int64) int64 {
	t.Helper()
	var id int64
	waitFor(t, "relay saved", func() bool {
		r.p.mu.Lock()
		defer r.p.mu.Unlock()
		for k, v := range r.p.relay {
			if k[0] == 900 && v == tg && k[1] > id {
				id = k[1]
			}
		}
		return id > 0
	})
	return id
}

func TestRelayAndReplyRules(t *testing.T) {
	r := newPanelRig(t)
	r.addAdmin(t, 900)
	r.on(t)
	now := r.clk.Now()
	r.p.addUser(tgbot.Account{UserID: 21, Name: "exp", Status: 1, ExpTime: now.Add(-time.Hour).UnixMilli()})
	r.p.addUser(tgbot.Account{UserID: 22, Name: "quiet", Status: 1})
	r.p.addUser(tgbot.Account{UserID: 23, Name: "m1", Status: 1})
	r.p.addUser(tgbot.Account{UserID: 24, Name: "m2", Status: 1})
	r.p.link(5201, 21)
	r.p.link(5202, 22)
	r.p.link(5203, 23, 24)
	_ = r.p.SetNotify(5202, false, now)
	owner := tgbot.User{ID: 900, FirstName: "Owner"}
	reply := func(to int64, text string) {
		r.f.PushUpdate(tgbot.Update{Message: &tgbot.Message{From: &owner, Chat: tgbot.Chat{ID: 900, Type: "private"}, Text: text,
			ReplyTo: &tgbot.Message{MessageID: to, Chat: tgbot.Chat{ID: 900}}}})
		settle(t, r.f)
	}
	copiesTo := func(chat int64) int {
		n := 0
		for _, c := range r.f.Calls("copyMessage") {
			if c.Int("chat_id") == chat {
				n++
			}
		}
		return n
	}

	// From an expired user and a 接收通知-off user: delivered to the admin.
	c1, f1 := priv(5201, "exp_tg")
	c2, f2 := priv(5202, "quiet_tg")
	c3, f3 := priv(5203, "multi_tg")
	r.f.PushMessage(c1, f1, "到期了怎么续")
	r.f.PushMessage(c2, f2, "节点慢")
	r.f.PushMessage(c3, f3, "两个号")
	settle(t, r.f)
	adm := texts(r.f, 900)
	if len(adm) != 3 || adm[0] != "💬 来自 exp（已过期）（@exp_tg）\n到期了怎么续" || adm[1] != "💬 来自 quiet（@quiet_tg）\n节点慢" {
		t.Fatalf("relayed %q", adm)
	}
	m1, m2, m3 := adminMsgFor(t, r, 5201), adminMsgFor(t, r, 5202), adminMsgFor(t, r, 5203)

	// Replies: expired / notify off still get the 1-to-1 answer.
	reply(m1, "续费链接在面板里")
	reply(m2, "看一下")
	if copiesTo(5201) != 1 || copiesTo(5202) != 1 {
		t.Fatalf("replies to expired / notify-off: %d %d", copiesTo(5201), copiesTo(5202))
	}
	// 停用 → refused, nothing sent.
	r.p.setStatus(21, 0, 0)
	reply(m1, "停用后")
	if copiesTo(5201) != 1 || texts(r.f, 900)[len(texts(r.f, 900))-1] != tgbot.TextReplyDisabled {
		t.Fatalf("disabled: copies %d admin %q", copiesTo(5201), texts(r.f, 900))
	}
	// 解绑 → refused 「该用户已删除或已解绑，未发送」.
	r.p.setStatus(21, 1, 0)
	r.p.unlinkUser(21)
	reply(m1, "解绑后")
	if copiesTo(5201) != 1 || texts(r.f, 900)[len(texts(r.f, 900))-1] != tgbot.TextReplyGone {
		t.Fatalf("unbound: copies %d admin %q", copiesTo(5201), texts(r.f, 900))
	}
	// Deleted → refused the same way.
	r.p.deleteUser(22)
	reply(m2, "删除后")
	if copiesTo(5202) != 1 || texts(r.f, 900)[len(texts(r.f, 900))-1] != tgbot.TextReplyGone {
		t.Fatalf("deleted: copies %d", copiesTo(5202))
	}
	// Multi-account: one of two deleted → still bound → delivered.
	r.p.deleteUser(23)
	reply(m3, "另一个号还在")
	if copiesTo(5203) != 1 {
		t.Fatalf("multi with one deleted: %d", copiesTo(5203))
	}
	// After the delete his commands answer as unbound (10 min apart: the
	// unbound notice is rate-limited).
	for _, cmd := range []string{"/me", "/sub", "/notify"} {
		r.f.PushMessage(c2, f2, cmd)
		settle(t, r.f)
		r.clk.Set(r.clk.Now().Add(11 * time.Minute))
	}
	if g := texts(r.f, 5202); len(g) != 3 || g[0] != tgbot.TextUnbound || g[1] != tgbot.TextUnbound || g[2] != tgbot.TextUnbound {
		t.Fatalf("deleted user's commands %q", g)
	}
	// …and his messages are not relayed any more.
	before := len(texts(r.f, 900))
	r.f.PushMessage(c2, f2, "还在吗")
	settle(t, r.f)
	if len(texts(r.f, 900)) != before {
		t.Fatal("relayed a deleted user's message")
	}
}
