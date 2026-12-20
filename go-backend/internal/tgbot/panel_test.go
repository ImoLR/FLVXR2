package tgbot_test

// Plan 417 「TG 面板」 bot-side tests: initData verification, the Mini App
// switch (menu button + commands), user binding, quick commands, the
// two-way relay and 「发送通知」 — all against tgtest.Fake.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/tgbot"
	"go-backend/internal/tgbot/tgtest"
)

const webAppURL = "https://panel.example.com/?tgapp=1"

// ─── initData ────────────────────────────────────────────────────────

// signRaw computes the hash over vals (minus "hash" and the skipped keys)
// independently of the package (per the Bot API docs).
func signRaw(token string, vals url.Values, skip ...string) string {
	sk := map[string]bool{"hash": true}
	for _, s := range skip {
		sk[s] = true
	}
	keys := []string{}
	for k := range vals {
		if !sk[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		lines = append(lines, k+"="+vals.Get(k))
	}
	sec := hmac.New(sha256.New, []byte("WebAppData"))
	sec.Write([]byte(token))
	m := hmac.New(sha256.New, sec.Sum(nil))
	m.Write([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(m.Sum(nil))
}

func TestVerifyInitData(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	user := tgbot.WebAppUser{ID: 5550001, FirstName: "Usb", Username: "usb_tg"}
	good := tgbot.SignInitData(testToken, user, now.Add(-time.Hour), map[string]string{"query_id": "AAQ", "chat_type": "sender"})
	u, err := tgbot.VerifyInitData(testToken, good, now)
	if err != nil || u.ID != 5550001 || u.Username != "usb_tg" {
		t.Fatalf("good initData: %+v %v", u, err)
	}
	// Independent signer = same answer (the docs' algorithm).
	vals, _ := url.ParseQuery(good)
	if signRaw(testToken, vals) != vals.Get("hash") {
		t.Fatal("SignInitData differs from the documented algorithm")
	}
	tamper := func(k, v string) string {
		vv, _ := url.ParseQuery(good)
		vv.Set(k, v)
		return vv.Encode()
	}
	uj, _ := json.Marshal(tgbot.WebAppUser{ID: 1, FirstName: "Admin"})
	bad := map[string]string{
		"bad hash":       tamper("hash", strings.Repeat("0", 64)),
		"short hash":     tamper("hash", "abcd"),
		"tampered user":  tamper("user", string(uj)),
		"tampered field": tamper("query_id", "AAX"),
		"added field":    good + "&start_param=x",
		"other token":    tgbot.SignInitData("7012345678:AAOtherTokenxxxxxxxxxxxxxxxxxxxxxxxxx", user, now, nil),
		"old auth_date":  tgbot.SignInitData(testToken, user, now.Add(-25*time.Hour), nil),
		"future":         tgbot.SignInitData(testToken, user, now.Add(time.Hour), nil),
		"empty":          "",
		"too long":       tgbot.SignInitData(testToken, user, now, map[string]string{"x": strings.Repeat("a", 5000)}),
	}
	// Missing user: valid hash but no user field.
	nv := url.Values{}
	nv.Set("auth_date", "1799999000")
	nv.Set("hash", signRaw(testToken, nv))
	bad["missing user"] = nv.Encode()
	// Duplicate key.
	bad["duplicate"] = good + "&auth_date=1799999000"
	// Bot user.
	bad["bot user"] = tgbot.SignInitData(testToken, tgbot.WebAppUser{ID: 9, IsBot: true}, now, nil)
	for name, data := range bad {
		if _, err := tgbot.VerifyInitData(testToken, data, now); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	if _, err := tgbot.VerifyInitData("", good, now); err == nil {
		t.Fatal("empty token accepted")
	}
	// 24 h exactly is still fine, one second more is not.
	edge := tgbot.SignInitData(testToken, user, now.Add(-24*time.Hour), nil)
	if _, err := tgbot.VerifyInitData(testToken, edge, now); err != nil {
		t.Fatalf("24 h: %v", err)
	}
	if _, err := tgbot.VerifyInitData(testToken, edge, now.Add(time.Second)); err == nil {
		t.Fatal("24 h + 1 s accepted")
	}
	// Bot API 8.0 "signature": in the HMAC string (docs) — and also a
	// client whose hash left it out.
	sv := url.Values{}
	sv.Set("user", string(mustJSON(user)))
	sv.Set("auth_date", "1799999000")
	sv.Set("signature", "c2lnbmF0dXJl")
	sv.Set("hash", signRaw(testToken, sv))
	if _, err := tgbot.VerifyInitData(testToken, sv.Encode(), now); err != nil {
		t.Fatalf("with signature: %v", err)
	}
	sv.Set("hash", signRaw(testToken, sv, "signature"))
	if _, err := tgbot.VerifyInitData(testToken, sv.Encode(), now); err != nil {
		t.Fatalf("signature left out: %v", err)
	}
}

func mustJSON(v interface{}) []byte { b, _ := json.Marshal(v); return b }

func TestUserCodes(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		code, hash, err := tgbot.NewUserCode()
		if err != nil || len(code) != 8 || len(hash) != 64 || tgbot.HashUserCode(code) != hash || seen[code] {
			t.Fatalf("code %q hash %q %v", code, hash, err)
		}
		if strings.Trim(code, tgbot.UserCodeAlphabet) != "" || strings.ContainsAny(code, "0O1IL") {
			t.Fatalf("code %q outside the alphabet", code)
		}
		seen[code] = true
		if l := tgbot.UserBindLink("Fxboard_bot", code); l != "https://t.me/Fxboard_bot?start=u_"+code {
			t.Fatalf("link %q", l)
		}
		if f := tgbot.FormatUserCode(code); f != code[:4]+"-"+code[4:] {
			t.Fatalf("format %q", f)
		}
	}
	// Every typed form = the same code; anything else = "".
	for in, want := range map[string]string{
		"ABCD2345": "ABCD2345", "abcd2345": "ABCD2345", "ABCD-2345": "ABCD2345", " abcd - 2345 ": "ABCD2345",
		"AB CD 23 45": "ABCD2345", "ＡＢＣＤ－２３４５": "ABCD2345", "abcd—2345": "ABCD2345", "u_ABCD2345": "ABCD2345",
		"ABCD2345\n": "ABCD2345",
		"":           "", "ABCD234": "", "ABCD23456": "", "ABCD0345": "", "ABCDO345": "", "ABCD1345": "", "ABCDI345": "", "ABCDL345": "",
		"ABCD$345": "", "测试测试测试测试": "", "hello123": "",
	} {
		if got := tgbot.NormalizeUserCode(in); got != want {
			t.Fatalf("normalize %q = %q, want %q", in, got, want)
		}
	}
	if tgbot.HashUserCode("abcd-2345") != tgbot.HashUserCode("ABCD2345") || tgbot.HashUserCode("ABCD0345") != "" {
		t.Fatal("hash must follow the normalized code")
	}
	if _, err := tgbot.NormalizeWebAppURL("http://x.example.com"); err == nil {
		t.Fatal("http URL accepted")
	}
	if u, err := tgbot.NormalizeWebAppURL("https://flvxx.imgamer.top"); err != nil || u != "https://flvxx.imgamer.top/?tgapp=1" {
		t.Fatalf("normalize %q %v", u, err)
	}
}

// ─── fake panel ──────────────────────────────────────────────────────

// fakePanel mirrors what the handler + repository do (the contract test
// runs the real thing on SQLite + PostgreSQL).
type fakePanel struct {
	mu       sync.Mutex
	codes    map[string]fakeCode // hash → panel user
	users    map[int64]tgbot.Account
	links    map[int64][]int64 // tg user → panel users
	relay    map[[2]int64]int64
	prefs    map[int64]tgbot.Prefs
	seen     int
	unbound  []int64
	subsOff  bool
	pruned   int
	bindErrs int
	taken    int                     // CodeTaken calls
	sums     map[int64]tgbot.Summary // plan 419: /me data per user (else the default)
	sumErr   map[int64]error         // plan 442: Summary fails for these users
}

type fakeCode struct {
	user int64
	exp  time.Time // zero = no expiry in the fake
}

func newFakePanel() *fakePanel {
	return &fakePanel{codes: map[string]fakeCode{}, links: map[int64][]int64{}, relay: map[[2]int64]int64{}, prefs: map[int64]tgbot.Prefs{},
		users: map[int64]tgbot.Account{
			11: {UserID: 11, Name: "usb", Status: 1, ExpTime: time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC).UnixMilli()},
			12: {UserID: 12, Name: "usb2", Status: 1},
			13: {UserID: 13, Name: "wings", Status: 0},
		}}
}

func (p *fakePanel) addCode(userID int64) string {
	code, hash, _ := tgbot.NewUserCode()
	p.mu.Lock()
	p.codes[hash] = fakeCode{user: userID}
	p.mu.Unlock()
	return code
}

func (p *fakePanel) addUser(a tgbot.Account) {
	p.mu.Lock()
	p.users[a.UserID] = a
	p.mu.Unlock()
}

func (p *fakePanel) link(tg int64, ids ...int64) {
	p.mu.Lock()
	p.links[tg] = append(p.links[tg], ids...)
	p.mu.Unlock()
}

// dropOrphanLocked: a Telegram user without links loses relay rows (tg id
// → 0) and prefs, like repo.tgDropOrphansTx.
func (p *fakePanel) dropOrphanLocked(tg int64) {
	if len(p.links[tg]) > 0 {
		return
	}
	delete(p.links, tg)
	delete(p.prefs, tg)
	for k, v := range p.relay {
		if v == tg {
			p.relay[k] = 0
		}
	}
}

func (p *fakePanel) unlinkUserLocked(uid int64) {
	for tg, ids := range p.links {
		keep := ids[:0:0]
		for _, id := range ids {
			if id != uid {
				keep = append(keep, id)
			}
		}
		if len(keep) != len(ids) {
			p.links[tg] = keep
			p.dropOrphanLocked(tg)
		}
	}
}

// deleteUser = DeleteUserCascade; unlinkUser = 解绑 of one account.
func (p *fakePanel) deleteUser(uid int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.users, uid)
	p.unlinkUserLocked(uid)
}

func (p *fakePanel) unlinkUser(uid int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.unlinkUserLocked(uid)
}

func (p *fakePanel) setStatus(uid int64, status int, exp int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.users[uid]
	a.Status, a.ExpTime = status, exp
	p.users[uid] = a
}

func (p *fakePanel) pref(tg int64) tgbot.Prefs {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.prefs[tg]
}

func (p *fakePanel) Linked(tg int64) ([]tgbot.Account, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []tgbot.Account{}
	for _, id := range p.links[tg] {
		if a, ok := p.users[id]; ok {
			out = append(out, a)
		}
	}
	return out, nil
}

func (p *fakePanel) Bind(hash string, tg tgbot.User, now time.Time) (tgbot.Account, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	c, ok := p.codes[hash]
	if !ok {
		return tgbot.Account{}, false, nil
	}
	delete(p.codes, hash)
	if !c.exp.IsZero() && !now.Before(c.exp) {
		return tgbot.Account{}, false, nil
	}
	uid := c.user
	if _, ok := p.users[uid]; !ok {
		return tgbot.Account{}, false, nil
	}
	for _, id := range p.links[tg.ID] {
		if id == uid {
			return p.users[uid], true, nil
		}
	}
	p.unlinkUserLocked(uid)
	p.links[tg.ID] = append(p.links[tg.ID], uid)
	return p.users[uid], true, nil
}

func (p *fakePanel) UnbindTG(tg int64) (int64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := int64(len(p.links[tg]))
	p.links[tg] = nil
	p.dropOrphanLocked(tg)
	p.unbound = append(p.unbound, tg)
	return n, nil
}

func (p *fakePanel) Summary(uid int64, now time.Time) (tgbot.Summary, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.sumErr[uid]; err != nil {
		return tgbot.Summary{}, err
	}
	if s, ok := p.sums[uid]; ok {
		s.Account = p.users[uid]
		return s, nil
	}
	return tgbot.Summary{Account: p.users[uid], FlowGB: 200, UsedBytes: 50 << 30}, nil
}

func (p *fakePanel) Subscriptions(uid int64, origin string) ([]tgbot.Sub, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.subsOff {
		return nil, false, nil
	}
	return []tgbot.Sub{{Name: "主订阅", URL: origin + "/s/tok" + p.users[uid].Name}}, true, nil
}

func (p *fakePanel) Seen(tgbot.User, time.Time) { p.mu.Lock(); p.seen++; p.mu.Unlock() }

func (p *fakePanel) RelaySave(chat, msg, tg int64, now time.Time) error {
	p.mu.Lock()
	p.relay[[2]int64{chat, msg}] = tg
	p.mu.Unlock()
	return nil
}

func (p *fakePanel) RelayFind(chat, msg int64) (int64, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	tg, ok := p.relay[[2]int64{chat, msg}]
	return tg, ok, nil
}

func (p *fakePanel) Prune(time.Time) { p.mu.Lock(); p.pruned++; p.mu.Unlock() }

func (p *fakePanel) Recipient(tg int64, ids []int64) ([]tgbot.NoticeAccount, tgbot.Prefs, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	linked := map[int64]bool{}
	for _, id := range p.links[tg] {
		linked[id] = true
	}
	if ids == nil {
		ids = append([]int64(nil), p.links[tg]...)
	}
	out := []tgbot.NoticeAccount{}
	for _, id := range ids {
		a, ok := p.users[id]
		out = append(out, tgbot.NoticeAccount{UserID: id, Exists: ok, Linked: ok && linked[id], Status: a.Status, ExpTime: a.ExpTime})
	}
	return out, p.prefs[tg], nil
}

func (p *fakePanel) SetNotify(tg int64, on bool, now time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.links[tg]) == 0 {
		return nil
	}
	pr := p.prefs[tg]
	pr.NotifyOff = !on
	p.prefs[tg] = pr
	return nil
}

func (p *fakePanel) SetBlocked(tg int64, at int64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.links[tg]) == 0 {
		return nil
	}
	pr := p.prefs[tg]
	pr.BlockedAt = at
	p.prefs[tg] = pr
	return nil
}

func (p *fakePanel) CodeTaken(hash string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.taken++
	_, ok := p.codes[hash]
	return ok
}

type panelRig struct {
	m   *tgbot.Manager
	f   *tgtest.Fake
	st  *memStore
	p   *fakePanel
	clk *clock
	log *logSink
}

func newPanelRig(t *testing.T) *panelRig {
	t.Helper()
	f := tgtest.New(testToken)
	t.Cleanup(f.Close)
	st := newMem()
	clk := &clock{t: time.Unix(1_800_000_000, 0)}
	p := newFakePanel()
	logs := &logSink{}
	m := tgbot.New(st, tgbot.Hooks{Panel: p}, tgbot.Options{APIBase: f.URL(), Now: clk.Now, BackoffMin: 20 * time.Millisecond,
		BackoffMax: 40 * time.Millisecond, SendGap: -1, Logf: logs.Logf})
	t.Cleanup(m.Stop)
	if _, err := m.SaveToken(context.Background(), testToken); err != nil {
		t.Fatal(err)
	}
	m.Enable()
	return &panelRig{m: m, f: f, st: st, p: p, clk: clk, log: logs}
}

func (r *panelRig) on(t *testing.T) {
	t.Helper()
	if _, err := r.m.SaveWebApp(context.Background(), true, webAppURL); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "bot running", r.m.Running)
}

func (r *panelRig) addAdmin(t *testing.T, chat int64) {
	t.Helper()
	if _, err := r.st.TGBotAddChat(model.TGBotChat{ChatID: chat, Kind: "private", Title: "Owner"}, 5); err != nil {
		t.Fatal(err)
	}
	r.m.Reconcile()
}

func priv(id int64, username string) (tgbot.Chat, tgbot.User) {
	return tgbot.Chat{ID: id, Type: "private", FirstName: "U" + username}, tgbot.User{ID: id, FirstName: "U" + username, Username: username}
}

// sends: sendMessage texts to chat after the reset.
func sends(f *tgtest.Fake, chat int64) []tgtest.Call {
	var out []tgtest.Call
	for _, c := range f.Calls("sendMessage") {
		if c.Int("chat_id") == chat {
			out = append(out, c)
		}
	}
	return out
}

func waitSends(t *testing.T, f *tgtest.Fake, chat int64, n int) []tgtest.Call {
	t.Helper()
	waitFor(t, "sends", func() bool { return len(sends(f, chat)) >= n })
	return sends(f, chat)
}

func webAppButton(c tgtest.Call) string {
	raw, ok := c.Params["reply_markup"]
	if !ok {
		return ""
	}
	b, _ := json.Marshal(raw)
	var kb struct {
		Rows [][]tgbot.Button `json:"inline_keyboard"`
	}
	_ = json.Unmarshal(b, &kb)
	for _, row := range kb.Rows {
		for _, bt := range row {
			if bt.WebApp != nil {
				return bt.Text + "→" + bt.WebApp.URL
			}
		}
	}
	return ""
}

// ─── switch ──────────────────────────────────────────────────────────

func TestWebAppSwitchMenuAndCommands(t *testing.T) {
	r := newPanelRig(t)
	// Never switched on: no menu / command call at all, no goroutine.
	time.Sleep(50 * time.Millisecond)
	for _, m := range []string{"setChatMenuButton", "setMyCommands", "deleteMyCommands"} {
		if n := len(r.f.Calls(m)); n != 0 {
			t.Fatalf("%s called %d times while off", m, n)
		}
	}
	if r.m.Running() {
		t.Fatal("bot running with the switch off and no chats")
	}
	if _, err := r.m.SaveWebApp(context.Background(), true, "http://insecure.example.com"); err == nil {
		t.Fatal("http URL accepted")
	}
	r.on(t)
	mb := r.f.Calls("setChatMenuButton")
	if len(mb) != 1 {
		t.Fatalf("menu calls %d", len(mb))
	}
	btn, _ := json.Marshal(mb[0].Params["menu_button"])
	if !strings.Contains(string(btn), `"type":"web_app"`) || !strings.Contains(string(btn), `"text":"打开面板"`) || !strings.Contains(string(btn), webAppURL) {
		t.Fatalf("menu button %s", btn)
	}
	if _, ok := mb[0].Params["chat_id"]; ok {
		t.Fatal("menu button must be the default (no chat_id)")
	}
	cmds := r.f.Calls("setMyCommands")
	cj, _ := json.Marshal(cmds[0].Params)
	if len(cmds) != 1 || !strings.Contains(string(cj), `"all_private_chats"`) || !strings.Contains(string(cj), `"command":"me"`) || !strings.Contains(string(cj), `"command":"sub"`) {
		t.Fatalf("commands %s", cj)
	}
	st := r.m.Status()
	if !st.WebApp.Enabled || !st.WebApp.Synced || st.WebApp.URL != webAppURL {
		t.Fatalf("status %+v", st.WebApp)
	}
	// Saving again with the same state: no new calls.
	r.on(t)
	if len(r.f.Calls("setChatMenuButton")) != 1 {
		t.Fatal("re-sync without change")
	}
	// OFF: default menu + commands deleted.
	if _, err := r.m.SaveWebApp(context.Background(), false, ""); err != nil {
		t.Fatal(err)
	}
	mb = r.f.Calls("setChatMenuButton")
	off, _ := json.Marshal(mb[len(mb)-1].Params["menu_button"])
	if len(mb) != 2 || string(off) != `{"type":"default"}` || len(r.f.Calls("deleteMyCommands")) != 1 {
		t.Fatalf("off calls menu=%d %s delete=%d", len(mb), off, len(r.f.Calls("deleteMyCommands")))
	}
	waitFor(t, "bot stopped", func() bool { return !r.m.Running() })
	// A failed sync is retried by the loop.
	r.f.Fail("setChatMenuButton", 502, 502, "Bad Gateway", 0, 1)
	if _, err := r.m.SaveWebApp(context.Background(), true, ""); err != nil {
		t.Fatal(err)
	}
	st = r.m.Status()
	if st.WebApp.Synced || !strings.Contains(st.WebApp.SyncError, "设置菜单按钮失败") {
		t.Fatalf("after a failure %+v", st.WebApp)
	}
	r.clk.Set(r.clk.Now().Add(time.Minute)) // past the back-off
	waitFor(t, "menu retried", func() bool { return r.m.Status().WebApp.Synced })
	if strings.Contains(r.log.all(), testToken) {
		t.Fatal("token in logs")
	}
}

// ─── binding + commands ─────────────────────────────────────────────

func TestUserBindAndCommands(t *testing.T) {
	r := newPanelRig(t)
	r.addAdmin(t, 900) // keeps the bot polling while the switch is off
	waitFor(t, "running", r.m.Running)
	chat, from := priv(5001, "usb_tg")
	code := r.p.addCode(11)

	// Switch OFF: the user link and commands are ignored (today's bot).
	r.f.PushMessage(chat, from, "/start u_"+code)
	r.f.PushMessage(chat, from, "/me")
	waitFor(t, "consumed", func() bool { return r.f.Pending() == 0 })
	time.Sleep(60 * time.Millisecond)
	if n := len(sends(r.f, 5001)); n != 0 {
		t.Fatalf("switch off: %d replies", n)
	}
	r.p.mu.Lock()
	if len(r.p.links) != 0 {
		t.Fatal("bound while off")
	}
	r.p.mu.Unlock()

	r.on(t)
	// Group chat: user codes ignored.
	r.f.PushMessage(tgbot.Chat{ID: -100777, Type: "supergroup", Title: "G"}, from, "/start u_"+code)
	// Unbound user: one 「请先绑定」 per 10 min.
	r.f.PushMessage(chat, from, "/me")
	r.f.PushMessage(chat, from, "hello")
	got := waitSends(t, r.f, 5001, 1)
	time.Sleep(60 * time.Millisecond)
	if got = sends(r.f, 5001); len(got) != 1 || got[0].Str("text") != tgbot.TextUnbound {
		t.Fatalf("unbound replies %d %q", len(got), got[0].Str("text"))
	}
	if len(sends(r.f, -100777)) != 0 {
		t.Fatal("group got a reply")
	}
	// Bind.
	r.f.PushMessage(chat, from, "/start u_"+code)
	got = waitSends(t, r.f, 5001, 2)
	if txt := got[1].Str("text"); txt != "✅ <b>绑定成功</b>\n👋 你好，<b>usb</b>\n点下面的按钮查看 👇" || got[1].Str("parse_mode") != "HTML" || webAppButton(got[1]) != "📊 流量与订阅→https://panel.example.com/tg?tgapp=1" {
		t.Fatalf("welcome %q button %q", txt, webAppButton(got[1]))
	}
	// Reused code + garbage code.
	r.f.PushMessage(chat, from, "/start u_"+code)
	got = waitSends(t, r.f, 5001, 3)
	if got[2].Str("text") != tgbot.TextBadCode {
		t.Fatalf("reused %q", got[2].Str("text"))
	}
	r.clk.Set(r.clk.Now().Add(11 * time.Second))
	r.f.PushMessage(chat, from, "/start u_xx")
	got = waitSends(t, r.f, 5001, 4)
	if got[3].Str("text") != tgbot.TextBadCode {
		t.Fatalf("garbage %q", got[3].Str("text"))
	}
	// Second account on the same Telegram.
	code2 := r.p.addCode(12)
	r.f.PushMessage(chat, from, "/start u_"+code2)
	got = waitSends(t, r.f, 5001, 5)
	// The account just bound first, then the other one.
	if w := got[4].Str("text"); w != "✅ <b>绑定成功</b>\n👋 你好，<b>usb2</b>\u00a0· <b>usb</b>\n点下面的按钮查看 👇" {
		t.Fatalf("second %q", got[4].Str("text"))
	}
	// /me: one block per account.
	r.f.PushMessage(chat, from, "/me")
	got = waitSends(t, r.f, 5001, 6)
	me := got[5].Str("text")
	for _, want := range []string{"👤 <b>usb</b> · ", "📊 已用 <b>50.00</b> / 200 GB", "👤 <b>usb2</b> · 🟢 正常 · 永久有效"} {
		if !strings.Contains(me, want) {
			t.Fatalf("/me missing %q:\n%s", want, me)
		}
	}
	if webAppButton(got[5]) == "" {
		t.Fatal("/me without 打开面板")
	}
	// /sub with the panel origin.
	r.f.PushMessage(chat, from, "/sub@flvx_test_bot")
	got = waitSends(t, r.f, 5001, 7)
	if sub := got[6].Str("text"); !strings.Contains(sub, "https://panel.example.com/s/tokusb") || !strings.Contains(sub, "<code>https://panel.example.com/s/tokusb") || !strings.Contains(sub, "我的订阅</b> · <b>usb2</b>") {
		t.Fatalf("/sub %q", sub)
	}
	// Command for another bot: ignored.
	r.f.PushMessage(chat, from, "/me@other_bot")
	// /help
	r.f.PushMessage(chat, from, "/help")
	got = waitSends(t, r.f, 5001, 8)
	if !strings.Contains(got[7].Str("text"), "/unbind") {
		t.Fatalf("/help %q", got[7].Str("text"))
	}
	// /unbind → confirm → links gone.
	r.f.PushMessage(chat, from, "/unbind")
	got = waitSends(t, r.f, 5001, 9)
	btns := got[8].Buttons()
	if len(btns) != 1 || len(btns[0]) != 2 || btns[0][0].Data != "tgp:unbind" {
		t.Fatalf("unbind buttons %+v", btns)
	}
	// A press from someone else's chat is refused.
	r.f.PushCallback(tgbot.Chat{ID: 6001, Type: "private"}, tgbot.User{ID: 6002}, 1, "x", "tgp:unbind")
	r.f.PushCallback(chat, from, got[8].Int("message_id"), got[8].Str("text"), "tgp:unbind")
	waitFor(t, "unbound", func() bool { r.p.mu.Lock(); defer r.p.mu.Unlock(); return len(r.p.unbound) == 1 })
	r.p.mu.Lock()
	if r.p.unbound[0] != 5001 || len(r.p.links[5001]) != 0 {
		t.Fatalf("unbound %v", r.p.unbound)
	}
	r.p.mu.Unlock()
	// The legacy admin bind code still works with the switch on.
	code3, _, err := r.m.NewBindCode()
	if err != nil {
		t.Fatal(err)
	}
	r.f.PushMessage(tgbot.Chat{ID: 7001, Type: "private"}, tgbot.User{ID: 7001, FirstName: "Boss"}, "/start "+code3)
	waitFor(t, "admin bound", func() bool { return len(r.m.Status().Chats) == 2 })
	if strings.Contains(r.log.all(), code) || strings.Contains(r.log.all(), testToken) {
		t.Fatal("code or token in logs")
	}
}

// ─── relay ───────────────────────────────────────────────────────────

func TestRelayBothWays(t *testing.T) {
	r := newPanelRig(t)
	r.addAdmin(t, 900)
	r.on(t)
	chat, from := priv(5001, "usb_tg")
	r.p.mu.Lock()
	r.p.links[5001] = []int64{11, 12}
	r.p.mu.Unlock()

	// Text → one admin message with the header.
	r.f.PushMessage(chat, from, "节点连不上了")
	got := waitSends(t, r.f, 900, 1)
	if txt := got[0].Str("text"); txt != "💬 来自 usb、usb2（@usb_tg）\n节点连不上了" {
		t.Fatalf("relay text %q", txt)
	}
	waitFor(t, "user reaction", func() bool { return len(r.f.Calls("setMessageReaction")) == 1 })
	// The relay map points the admin message at the user.
	var adminMsg int64
	waitFor(t, "relay saved", func() bool {
		r.p.mu.Lock()
		defer r.p.mu.Unlock()
		for k, v := range r.p.relay {
			if k[0] == 900 && v == 5001 {
				adminMsg = k[1]
				return true
			}
		}
		return false
	})
	// Photo → copyMessage with the header as caption.
	r.f.PushUpdate(tgbot.Update{Message: &tgbot.Message{From: &from, Chat: chat, Caption: "截图", Photo: []tgbot.PhotoSize{{FileID: "p1", Width: 10, Height: 10}}}})
	waitFor(t, "copy", func() bool { return len(r.f.Calls("copyMessage")) == 1 })
	cp := r.f.Calls("copyMessage")[0]
	if cp.Int("chat_id") != 900 || cp.Int("from_chat_id") != 5001 || cp.Str("caption") != "💬 来自 usb、usb2（@usb_tg）\n截图" {
		t.Fatalf("copy %+v", cp.Params)
	}
	// Admin replies (Telegram reply) → copied to the user + 👌.
	owner := tgbot.User{ID: 900, FirstName: "Owner"}
	r.f.PushUpdate(tgbot.Update{Message: &tgbot.Message{From: &owner, Chat: tgbot.Chat{ID: 900, Type: "private"}, Text: "好的，马上看",
		ReplyTo: &tgbot.Message{MessageID: adminMsg, Chat: tgbot.Chat{ID: 900}}}})
	waitFor(t, "reply copied", func() bool { return len(r.f.Calls("copyMessage")) == 2 })
	back := r.f.Calls("copyMessage")[1]
	if back.Int("chat_id") != 5001 || back.Int("from_chat_id") != 900 {
		t.Fatalf("reply copy %+v", back.Params)
	}
	waitFor(t, "admin reaction", func() bool { return len(r.f.Calls("setMessageReaction")) == 3 }) // text + photo + admin reply
	// A non-reply message in the admin chat is not relayed anywhere.
	r.f.PushMessage(tgbot.Chat{ID: 900, Type: "private"}, owner, "随便说一句")
	// A reply to an unknown message: ignored.
	r.f.PushUpdate(tgbot.Update{Message: &tgbot.Message{From: &owner, Chat: tgbot.Chat{ID: 900, Type: "private"}, Text: "?",
		ReplyTo: &tgbot.Message{MessageID: 1, Chat: tgbot.Chat{ID: 900}}}})
	waitFor(t, "consumed", func() bool { return r.f.Pending() == 0 })
	time.Sleep(60 * time.Millisecond)
	if len(r.f.Calls("copyMessage")) != 2 || len(sends(r.f, 900)) != 1 {
		t.Fatalf("unexpected relay: copies=%d admin sends=%d", len(r.f.Calls("copyMessage")), len(sends(r.f, 900)))
	}
	// Reply to a user who blocked the bot → the admin is told.
	r.f.Fail("copyMessage", 403, 403, "Forbidden: bot was blocked by the user", 0, 1)
	r.f.PushUpdate(tgbot.Update{Message: &tgbot.Message{From: &owner, Chat: tgbot.Chat{ID: 900, Type: "private"}, Text: "在吗",
		ReplyTo: &tgbot.Message{MessageID: adminMsg, Chat: tgbot.Chat{ID: 900}}}})
	got = waitSends(t, r.f, 900, 2)
	if got[1].Str("text") != "没有发出去：对方已屏蔽机器人" {
		t.Fatalf("blocked %q", got[1].Str("text"))
	}
	// Unbound sender: 「请先绑定」, nothing relayed.
	c2, f2 := priv(5002, "stranger")
	r.f.PushMessage(c2, f2, "hi")
	got = waitSends(t, r.f, 5002, 1)
	if got[0].Str("text") != tgbot.TextUnbound || len(sends(r.f, 900)) != 2 {
		t.Fatalf("stranger %q admin=%d", got[0].Str("text"), len(sends(r.f, 900)))
	}
	// Relay budget: 20 per 10 min, then one 「消息太多」.
	before := len(sends(r.f, 900))
	for i := 0; i < 25; i++ {
		r.f.PushMessage(chat, from, "m")
	}
	waitFor(t, "consumed", func() bool { return r.f.Pending() == 0 })
	time.Sleep(100 * time.Millisecond)
	relayed := len(sends(r.f, 900)) - before
	if relayed != 18 { // 2 earlier relays (text + photo) count against the budget
		t.Fatalf("relayed %d", relayed)
	}
	var tooMany int
	for _, c := range sends(r.f, 5001) {
		if c.Str("text") == tgbot.TextTooMany {
			tooMany++
		}
	}
	if tooMany != 1 {
		t.Fatalf("too many notices %d", tooMany)
	}
}

// ─── broadcast ───────────────────────────────────────────────────────

func TestBroadcast(t *testing.T) {
	r := newPanelRig(t)
	targets := []tgbot.BroadcastTarget{{TGUserID: 1}, {TGUserID: 2}, {TGUserID: 3}}
	for i, tg := range []int64{1, 2, 3} {
		r.p.addUser(tgbot.Account{UserID: 100 + tg, Name: "u" + string(rune('a'+i)), Status: 1})
		r.p.link(tg, 100+tg)
	}
	if err := r.m.Broadcast(context.Background(), targets, "x", nil, tgbot.SendNotice, nil); err == nil {
		t.Fatal("broadcast with the switch off")
	}
	r.on(t)
	r.f.Reset()
	r.f.Fail("sendMessage", 429, 429, "Too Many Requests: retry after 1", 1, 1)
	var mu sync.Mutex
	results := map[int]tgbot.BroadcastResult{}
	on := func(i int, res tgbot.BroadcastResult) { mu.Lock(); results[i] = res; mu.Unlock() }
	start := time.Now()
	if err := r.m.Broadcast(context.Background(), targets[:2], "维护通知", nil, tgbot.SendNotice, on); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 900*time.Millisecond {
		t.Fatal("retry_after not honoured")
	}
	if !results[0].OK || !results[1].OK || len(r.f.Calls("sendMessage")) != 3 {
		t.Fatalf("results %+v calls %d", results, len(r.f.Calls("sendMessage")))
	}
	if webAppButton(r.f.Calls("sendMessage")[2]) == "" {
		t.Fatal("broadcast without 打开面板")
	}
	// Blocked bot: that target fails, the rest goes on; photo uploaded once.
	r.f.Reset()
	results = map[int]tgbot.BroadcastResult{}
	r.f.Fail("sendPhoto", 403, 403, "Forbidden: bot was blocked by the user", 0, 1)
	img := &tgbot.Photo{Name: "a.png", ContentType: "image/png", Data: []byte("\x89PNG\r\n\x1a\nfake")}
	if err := r.m.Broadcast(context.Background(), targets, "带图通知", img, tgbot.SendNotice, on); err != nil {
		t.Fatal(err)
	}
	if results[0].OK || results[0].Error != "对方已屏蔽机器人" || !results[1].OK || !results[2].OK {
		t.Fatalf("results %+v", results)
	}
	ph := r.f.Calls("sendPhoto")
	if len(ph) != 3 || ph[0].Int("photo_bytes") == 0 || ph[1].Int("photo_bytes") == 0 || ph[2].Str("photo") == "" || ph[2].Int("photo_bytes") != 0 {
		t.Fatalf("photo calls %d: %+v / %+v / %+v", len(ph), ph[0].Params, ph[1].Params, ph[2].Params)
	}
	if ph[1].Str("caption") != "带图通知" || ph[1].Int("chat_id") != 2 {
		t.Fatalf("caption %+v", ph[1].Params)
	}
}
