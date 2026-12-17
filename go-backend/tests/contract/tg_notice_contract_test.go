package contract_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"go-backend/internal/auth"
	httpserver "go-backend/internal/http"
	"go-backend/internal/http/handler"
	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/tgbot"
	"go-backend/internal/tgbot/tgtest"
)

// TestTelegramNoticeContract: plan 417 round 2 on SQLite and PostgreSQL with
// the real handler + repository and a fake Telegram — the 「接收通知」 switch
// (API + bot), typed 授权码, the send rules checked right before every
// single broadcast send (notify off / expired / 停用 / deleted — also
// DURING a broadcast — / unbound / blocked then back / multi-account /
// 「也发给已过期的用户」 / re-bound after delete), the user delete cascade
// in one transaction (links, 授权码, relay mappings, prefs), Mini App login
// and a Telegram-issued JWT after delete / 解绑, and the admin reply rules.
func TestTelegramNoticeContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := landingContractRepo(t, dialect)
			now := time.Now()
			ms := now.UnixMilli()
			day := int64(86400000)
			ensureContractUser(t, r, 1, 0)
			type acc struct {
				id     int64
				name   string
				status int
				exp    int64
				tg     int64 // 0 = never bound
			}
			accs := []acc{
				{21, "alive", 1, ms + 30*day, 8021},
				{22, "quiet", 1, ms + 30*day, 8022},   // 接收通知 off (API)
				{23, "expired", 1, ms - day, 8023},    // expired
				{24, "stopped", 0, ms + 30*day, 8024}, // 停用
				{25, "gone", 1, ms + 30*day, 8025},    // deleted (user delete API)
				{26, "multiexp", 1, ms - day, 8026},   // one TG, two accounts
				{27, "multiok", 1, 0, 8026},
				{28, "blocker", 1, 0, 8028},    // blocks the bot
				{29, "notg", 1, 0, 0},          // never bound
				{30, "middel", 1, 0, 8030},     // deleted during a broadcast
				{31, "botoff", 1, 0, 8031},     // 接收通知 off (bot /notify off)
				{32, "newacc", 1, 0, 0},        // re-bound later to 8025
				{33, "unb", 1, ms + day, 8033}, // 解绑 by the admin
			}
			for _, a := range accs {
				u := model.User{ID: a.id, User: a.name, Pwd: "x", RoleID: 1, Status: a.status, Flow: 100, Num: 10, CreatedTime: ms, ExpTime: a.exp}
				if err := r.DB().Create(&u).Error; err != nil {
					t.Fatal(err)
				}
			}
			fake := tgtest.New(tgContractToken)
			defer fake.Close()
			fake.Bot.Username = "Fxboard_bot"
			clk := &tgClock{t: now}
			logs := &tgLogs{}
			h := handler.New(r, probeSecret, "test")
			h.SetTelegramBotOptions(func(o *tgbot.Options) {
				o.APIBase, o.Now, o.Logf = fake.URL(), clk.Now, logs.Logf
				o.BackoffMin, o.BackoffMax, o.SendGap = 20*time.Millisecond, 40*time.Millisecond, -1
			})
			h.EnableTelegramBot()
			defer h.StopTelegramBot()
			router := httpserver.NewRouter(h, probeSecret, r)
			admin, _ := auth.GenerateToken(1, "admin", 0, probeSecret)
			pw := map[int64]string{}
			for _, a := range accs {
				pw[a.id], _ = auth.GenerateToken(a.id, a.name, 1, probeSecret)
			}
			do := func(path, token string, body interface{}) response.R {
				t.Helper()
				b, _ := json.Marshal(body)
				req := httptest.NewRequest(http.MethodPost, "/api/v1/"+path, bytes.NewReader(b))
				req.Header.Set("Content-Type", "application/json")
				if token != "" {
					req.Header.Set("Authorization", token)
				}
				req.RemoteAddr = "198.51.100.7:40000"
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				var out response.R
				if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
					t.Fatalf("%s: %v %s", path, err, w.Body.String())
				}
				return out
			}
			data := func(out response.R) map[string]interface{} {
				b, _ := json.Marshal(out.Data)
				m := map[string]interface{}{}
				_ = json.Unmarshal(b, &m)
				return m
			}
			chat := func(tg int64) (tgbot.Chat, tgbot.User) {
				return tgbot.Chat{ID: tg, Type: "private", FirstName: "T"}, tgbot.User{ID: tg, FirstName: "T", Username: "tgx"}
			}
			push := func(tg int64, text string) {
				c, u := chat(tg)
				fake.PushMessage(c, u, text)
			}
			miniLogin := func(tg, userID int64) response.R {
				init := tgbot.SignInitData(tgContractToken, tgbot.WebAppUser{ID: tg, FirstName: "T"}, clk.Now().Add(-time.Minute), nil)
				return do("tg/webapp/login", "", map[string]interface{}{"initData": init, "userId": userID})
			}
			sentTexts := func(tg int64) []string {
				var out []string
				for _, c := range fake.Calls("sendMessage") {
					if c.Int("chat_id") == tg {
						out = append(out, c.Str("text"))
					}
				}
				return out
			}
			chatsWithText := func(text string) []int64 {
				var out []int64
				for _, c := range fake.Calls("sendMessage") {
					if c.Str("text") == text {
						out = append(out, c.Int("chat_id"))
					}
				}
				sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
				return out
			}
			eq := func(a []int64, b ...int64) bool {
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

			// Switch on + an admin chat (900) via the existing bind code.
			if out := do("config/tgbot/token", admin, map[string]string{"token": tgContractToken}); out.Code != 0 {
				t.Fatalf("token %+v", out)
			}
			if out := do("config/tgbot/webapp", admin, map[string]interface{}{"enabled": true, "url": "https://panel.example.com"}); out.Code != 0 {
				t.Fatalf("switch on %+v", out)
			}
			bc := data(do("config/tgbot/bind-code", admin, nil))
			fake.PushMessage(tgbot.Chat{ID: 900, Type: "private", FirstName: "Owner"}, tgbot.User{ID: 900, FirstName: "Owner"}, "/start "+bc["code"].(string))
			waitTG(t, "admin chat", func() bool { return len(sentTexts(900)) == 1 })

			// Bind every account by its 授权码 in different typed forms.
			forms := []func(code string) string{
				func(c string) string { return c },                                          // ABCD-2345 as shown
				func(c string) string { return strings.ToLower(c) },                         // abcd-2345
				func(c string) string { return strings.ReplaceAll(c, "-", "") },             // ABCD2345
				func(c string) string { return "/bind " + c },                               // /bind
				func(c string) string { return "/start " + strings.ReplaceAll(c, "-", "") }, // /start CODE
			}
			for i, a := range accs {
				if a.tg == 0 {
					continue
				}
				out := do("tg/link/code", admin, map[string]int64{"userId": a.id})
				d := data(out)
				code, _ := d["code"].(string)
				if out.Code != 0 || len(code) != 9 || code[4] != '-' || !strings.Contains(d["text"].(string), code) ||
					!strings.HasSuffix(d["link"].(string), "?start=u_"+strings.ReplaceAll(code, "-", "")) {
					t.Fatalf("code view %+v", out)
				}
				before := len(sentTexts(a.tg))
				push(a.tg, forms[i%len(forms)](code))
				waitTG(t, "bound "+a.name, func() bool {
					s := sentTexts(a.tg)
					return len(s) > before && strings.Contains(s[len(s)-1], "✅ <b>绑定成功</b>\n👤 <b>"+a.name+"</b> · ")
				})
			}

			// 接收通知: off through the API (own account) and through the bot.
			if out := do("tg/notify", pw[22], map[string]bool{"on": false}); out.Code != 0 || data(out)["notify"] != false {
				t.Fatalf("notify off API %+v", out)
			}
			push(8031, "/notify off")
			waitTG(t, "bot notify off", func() bool {
				s := sentTexts(8031)
				return len(s) > 0 && s[len(s)-1] == tgbot.NotifyText(false)
			})
			var pref model.TGUserPref
			if err := r.DB().Where("tg_user_id = ?", 8031).First(&pref).Error; err != nil || !pref.NotifyOff {
				t.Fatalf("pref 8031 %+v %v", pref, err)
			}
			// Admins see it, cannot change it for others.
			if d := data(do("tg/link/status", admin, map[string]int64{"userId": 31})); d["notify"] != false || d["bound"] != true {
				t.Fatalf("admin view %+v", d)
			}
			// Only the caller's own Telegram: naming another user is refused.
			if out := do("tg/notify", pw[21], map[string]interface{}{"on": true, "userId": 31}); out.Code == 0 {
				t.Fatalf("user named another account %+v", out)
			}
			if out := do("tg/notify", pw[21], map[string]bool{"on": true}); out.Code != 0 || data(out)["userName"] != "alive" || data(out)["notify"] != true {
				t.Fatalf("own notify %+v", out)
			}
			if out := do("tg/notify", admin, map[string]interface{}{"on": true, "userId": 31}); out.Code == 0 {
				t.Fatal("admin changed another user's 接收通知")
			}
			if d := data(do("tg/link/status", admin, map[string]int64{"userId": 31})); d["notify"] != false {
				t.Fatal("31 changed by someone else")
			}
			if out := do("tg/notify", pw[29], map[string]bool{"on": false}); out.Code == 0 {
				t.Fatal("notify without Telegram")
			}

			// 我的状态.
			st := data(do("tg/status", pw[23], nil))
			if u := st["user"].(map[string]interface{}); u["name"] != "expired" || u["expired"] != true || st["admin"] != nil {
				t.Fatalf("status expired %+v", st)
			}
			if tg := st["tg"].(map[string]interface{}); tg["bound"] != true || tg["notify"] != true || tg["enabled"] != true {
				t.Fatalf("status tg %+v", st["tg"])
			}
			if st := data(do("tg/status", admin, nil)); st["admin"] == nil || st["admin"].(map[string]interface{})["people"].(float64) != 10 {
				t.Fatalf("admin status %+v", st["admin"])
			}

			// Mini App logins → Telegram tokens.
			tgTok := map[int64]string{}
			for _, id := range []int64{21, 25, 33} {
				out := miniLogin(map[int64]int64{21: 8021, 25: 8025, 33: 8033}[id], 0)
				d := data(out)
				tok, _ := d["token"].(string)
				claims, ok := auth.ValidateToken(tok, probeSecret)
				if out.Code != 0 || !ok || claims.TG != map[int64]int64{21: 8021, 25: 8025, 33: 8033}[id] {
					t.Fatalf("mini login %d %+v %+v", id, out, claims)
				}
				if out := do("tg/status", tok, nil); out.Code != 0 {
					t.Fatalf("tg token %d %+v", id, out)
				}
				tgTok[id] = tok
			}
			if claims, _ := auth.ValidateToken(pw[21], probeSecret); claims.TG != 0 {
				t.Fatal("password token has tg")
			}

			// Relay: expired, notify-off and 停用 users reach the admin.
			for _, m := range []struct {
				tg   int64
				text string
				head string
			}{{8025, "旧消息", "💬 来自 gone（@tgx）"}, {8023, "怎么续费", "💬 来自 expired（已过期）（@tgx）"},
				{8022, "节点慢", "💬 来自 quiet（@tgx）"}, {8024, "为什么停了", "💬 来自 stopped（已停用）（@tgx）"}} {
				push(m.tg, m.text)
				waitTG(t, "relay "+m.text, func() bool {
					s := sentTexts(900)
					return s[len(s)-1] == m.head+"\n"+m.text
				})
			}
			relayMsg := func(tg int64) int64 {
				var rm model.TGRelayMap
				if err := r.DB().Where("tg_user_id = ?", tg).Order("id DESC").First(&rm).Error; err != nil {
					t.Fatalf("relay row %d: %v", tg, err)
				}
				return rm.AdminMessageID
			}
			m25, m23, m22, m24 := relayMsg(8025), relayMsg(8023), relayMsg(8022), relayMsg(8024)
			owner := tgbot.User{ID: 900, FirstName: "Owner"}
			adminReply := func(to int64, text string) {
				before := len(fake.Calls("copyMessage")) + len(sentTexts(900))
				fake.PushUpdate(tgbot.Update{Message: &tgbot.Message{From: &owner, Chat: tgbot.Chat{ID: 900, Type: "private"}, Text: text,
					ReplyTo: &tgbot.Message{MessageID: to, Chat: tgbot.Chat{ID: 900}}}})
				waitTG(t, "admin reply "+text, func() bool { return len(fake.Calls("copyMessage"))+len(sentTexts(900)) > before })
			}
			copies := func(tg int64) int {
				n := 0
				for _, c := range fake.Calls("copyMessage") {
					if c.Int("chat_id") == tg {
						n++
					}
				}
				return n
			}
			adminReply(m23, "续费看面板")
			adminReply(m22, "我看看")
			if copies(8023) != 1 || copies(8022) != 1 {
				t.Fatalf("reply to expired / notify-off: %d %d", copies(8023), copies(8022))
			}
			adminReply(m24, "停用了")
			if copies(8024) != 0 || sentTexts(900)[len(sentTexts(900))-1] != tgbot.TextReplyDisabled {
				t.Fatalf("reply to 停用: %d %q", copies(8024), sentTexts(900))
			}

			// Preview (all bound): a reason for every skipped person.
			prev := data(do("tg/admin/recipients", admin, map[string]interface{}{"mode": "all"}))
			skip := map[int64]string{}
			for _, x := range prev["targets"].([]interface{}) {
				m := x.(map[string]interface{})
				s, _ := m["skip"].(string)
				skip[int64(m["tgUserId"].(float64))] = s
			}
			wantSkip := map[int64]string{8021: "", 8022: tgbot.SkipNotifyOff, 8023: tgbot.SkipExpired, 8024: tgbot.SkipDisabled, 8025: "",
				8026: "", 8028: "", 8030: "", 8031: tgbot.SkipNotifyOff, 8033: ""}
			if len(skip) != len(wantSkip) {
				t.Fatalf("preview targets %v", skip)
			}
			for tg, w := range wantSkip {
				if skip[tg] != w {
					t.Fatalf("preview %d: %q want %q", tg, skip[tg], w)
				}
			}
			if prev["send"].(float64) != 6 || prev["skip"].(float64) != 4 {
				t.Fatalf("totals send %v skip %v", prev["send"], prev["skip"])
			}
			man := data(do("tg/admin/recipients", admin, map[string]interface{}{"mode": "manual", "userIds": []int64{21, 29}}))
			if len(man["unbound"].([]interface{})) != 1 || man["send"].(float64) != 1 || man["skip"].(float64) != 1 {
				t.Fatalf("manual preview %+v", man)
			}
			inc := data(do("tg/admin/recipients", admin, map[string]interface{}{"mode": "all", "includeExpired": true}))
			for _, x := range inc["targets"].([]interface{}) {
				m := x.(map[string]interface{})
				if m["tgUserId"].(float64) == 8023 && m["skip"] != nil {
					t.Fatalf("expired still skipped with includeExpired %+v", m)
				}
			}

			// ── user delete: one transaction ──
			if out := do("user/delete", admin, map[string]int64{"id": 25}); out.Code != 0 {
				t.Fatalf("delete %+v", out)
			}
			var n int64
			r.DB().Model(&model.TGUserLink{}).Where("user_id = ? OR tg_user_id = ?", 25, 8025).Count(&n)
			if n != 0 {
				t.Fatalf("links left %d", n)
			}
			r.DB().Model(&model.TGUserBindCode{}).Where("user_id = ?", 25).Count(&n)
			if n != 0 {
				t.Fatal("bind code left")
			}
			r.DB().Model(&model.TGRelayMap{}).Where("tg_user_id = ?", 8025).Count(&n)
			if n != 0 {
				t.Fatal("relay mapping still points at the deleted user's Telegram")
			}
			r.DB().Model(&model.TGRelayMap{}).Where("admin_message_id = ? AND tg_user_id = 0", m25).Count(&n)
			if n != 1 {
				t.Fatal("relay row not cleared")
			}
			r.DB().Model(&model.TGUserPref{}).Where("tg_user_id = ?", 8025).Count(&n)
			if n != 0 {
				t.Fatal("pref left")
			}
			// Same as a deleted user's password token: 401.
			if out := do("tg/status", tgTok[25], nil); out.Code != 401 {
				t.Fatalf("tg token after delete %+v", out)
			}
			if out := do("tg/status", pw[25], nil); out.Code != 401 {
				t.Fatalf("password token after delete %+v", out)
			}
			if out := miniLogin(8025, 0); out.Code != 40410 {
				t.Fatalf("mini login after delete %+v", out)
			}
			before := len(sentTexts(8025))
			push(8025, "/me")
			waitTG(t, "/me unbound", func() bool { return len(sentTexts(8025)) > before })
			if s := sentTexts(8025); s[len(s)-1] != tgbot.TextUnbound {
				t.Fatalf("/me after delete %q", s[len(s)-1])
			}
			adminReply(m25, "还在吗")
			if copies(8025) != 0 || sentTexts(900)[len(sentTexts(900))-1] != tgbot.TextReplyGone {
				t.Fatalf("reply after delete: copies %d, admin %q", copies(8025), sentTexts(900)[len(sentTexts(900))-1])
			}

			// ── 解绑 (admin): Mini App token stops, the password token not ──
			if out := do("tg/link/unbind", admin, map[string]int64{"userId": 33}); out.Code != 0 {
				t.Fatalf("unbind %+v", out)
			}
			if out := do("tg/status", tgTok[33], nil); out.Code != 401 {
				t.Fatalf("tg token after 解绑 %+v", out)
			}
			if out := do("tg/status", pw[33], nil); out.Code != 0 {
				t.Fatalf("password token after 解绑 %+v", out)
			}
			if out := miniLogin(8033, 0); out.Code != 40410 {
				t.Fatalf("mini login after 解绑 %+v", out)
			}
			if out := do("tg/status", tgTok[21], nil); out.Code != 0 {
				t.Fatalf("an unrelated tg token stopped %+v", out)
			}

			// ── broadcast A: checked right before each send; 30 is deleted
			// while it runs (at the first send), 28 has blocked the bot ──
			fake.BlockChat(8028, true)
			var once sync.Once
			fake.OnCall(func(c tgtest.Call) {
				if c.Method == "sendMessage" && c.Str("text") == "维护通知 A" {
					once.Do(func() {
						if out := do("user/delete", admin, map[string]int64{"id": 30}); out.Code != 0 {
							t.Errorf("delete during broadcast %+v", out)
						}
					})
				}
			})
			broadcast := func(text string, fields map[string]string) map[string]interface{} {
				t.Helper()
				var body bytes.Buffer
				mw := multipart.NewWriter(&body)
				_ = mw.WriteField("text", text)
				for k, v := range fields {
					_ = mw.WriteField(k, v)
				}
				_ = mw.Close()
				req := httptest.NewRequest(http.MethodPost, "/api/v1/tg/admin/broadcast", &body)
				req.Header.Set("Content-Type", mw.FormDataContentType())
				req.Header.Set("Authorization", admin)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				var bo response.R
				_ = json.Unmarshal(w.Body.Bytes(), &bo)
				if bo.Code != 0 {
					t.Fatalf("broadcast %s: %+v", text, bo)
				}
				var lg map[string]interface{}
				waitTG(t, "broadcast "+text, func() bool {
					logs, _ := data(do("tg/admin/broadcast/list", admin, nil))["logs"].([]interface{})
					if len(logs) == 0 {
						return false
					}
					lg = logs[0].(map[string]interface{})
					return lg["text"] == text && lg["status"] == "done"
				})
				return lg
			}
			results := func(lg map[string]interface{}) map[int64][2]string {
				out := map[int64][2]string{}
				for _, x := range lg["results"].([]interface{}) {
					m := x.(map[string]interface{})
					e, _ := m["error"].(string)
					out[int64(m["tgUserId"].(float64))] = [2]string{m["state"].(string), e}
				}
				return out
			}
			lg := broadcast("维护通知 A", map[string]string{"mode": "all"})
			fake.OnCall(nil)
			if got := chatsWithText("维护通知 A"); !eq(got, 8021, 8026, 8028) {
				t.Fatalf("A went to %v, want [8021 8026 8028(refused)]", got)
			}
			wantA := map[int64][2]string{
				8021: {"sent", ""}, 8022: {"skipped", tgbot.SkipNotifyOff}, 8023: {"skipped", tgbot.SkipExpired},
				8024: {"skipped", tgbot.SkipDisabled}, 8026: {"sent", ""}, 8028: {"failed", "对方已屏蔽机器人"},
				8030: {"skipped", tgbot.SkipDeleted}, 8031: {"skipped", tgbot.SkipNotifyOff},
			}
			ra := results(lg)
			if len(ra) != len(wantA) {
				t.Fatalf("A results %v", ra)
			}
			for tg, w := range wantA {
				if ra[tg] != w {
					t.Fatalf("A %d: %v want %v", tg, ra[tg], w)
				}
			}
			if lg["sent"].(float64) != 2 || lg["failed"].(float64) != 1 || lg["skipped"].(float64) != 5 {
				t.Fatalf("A counts %v/%v/%v", lg["sent"], lg["failed"], lg["skipped"])
			}
			var blk model.TGUserPref
			if err := r.DB().Where("tg_user_id = ?", 8028).First(&blk).Error; err != nil || blk.BlockedAt == 0 {
				t.Fatalf("blocked not remembered %+v %v", blk, err)
			}

			// ── broadcast B: 「也发给已过期的用户」 ──
			lg = broadcast("续费 B", map[string]string{"mode": "all", "includeExpired": "1"})
			if got := chatsWithText("续费 B"); !eq(got, 8021, 8023, 8026) {
				t.Fatalf("B went to %v, want [8021 8023 8026]", got)
			}
			rb := results(lg)
			if rb[8024] != [2]string{"skipped", tgbot.SkipDisabled} || rb[8028] != [2]string{"skipped", tgbot.SkipBlocked} || lg["includeExpired"] != true {
				t.Fatalf("B %v", rb)
			}

			// ── 28 writes again → not blocked → C reaches him ──
			fake.BlockChat(8028, false)
			push(8028, "我回来了")
			waitTG(t, "unblocked", func() bool {
				var p model.TGUserPref
				return r.DB().Where("tg_user_id = ?", 8028).First(&p).Error == nil && p.BlockedAt == 0
			})
			broadcast("C", map[string]string{"mode": "manual", "userIds": "28"})
			if got := chatsWithText("C"); !eq(got, 8028) {
				t.Fatalf("C went to %v", got)
			}

			// ── re-bound after delete: 8025 binds the new account 32 ──
			code := data(do("tg/link/code", admin, map[string]int64{"userId": 32}))["code"].(string)
			before = len(sentTexts(8025))
			push(8025, code)
			waitTG(t, "re-bound", func() bool {
				s := sentTexts(8025)
				return len(s) > before && strings.Contains(s[len(s)-1], "✅ <b>绑定成功</b>\n👤 <b>newacc</b> · ")
			})
			if out := miniLogin(8025, 0); out.Code != 0 || data(out)["name"] != "newacc" {
				t.Fatalf("login after re-bind %+v", out)
			}
			broadcast("D", map[string]string{"mode": "manual", "userIds": "32,25"})
			if got := chatsWithText("D"); !eq(got, 8025) {
				t.Fatalf("D went to %v", got)
			}
			// The deleted account's old conversation stays closed.
			adminReply(m25, "旧对话")
			if copies(8025) != 0 || sentTexts(900)[len(sentTexts(900))-1] != tgbot.TextReplyGone {
				t.Fatal("old relay of a deleted account answered")
			}
			// Multi-account: deleting the ok one leaves only the expired one.
			if out := do("user/delete", admin, map[string]int64{"id": 27}); out.Code != 0 {
				t.Fatal(out)
			}
			lg = broadcast("E", map[string]string{"mode": "manual", "userIds": "21,26,27"})
			if got := chatsWithText("E"); !eq(got, 8021) || results(lg)[8026] != [2]string{"skipped", tgbot.SkipExpired} {
				t.Fatalf("E %v %v", chatsWithText("E"), results(lg))
			}
			if strings.Contains(logs.all(), tgContractToken) || strings.Contains(logs.all(), code) || strings.Contains(logs.all(), strings.ReplaceAll(code, "-", "")) {
				t.Fatal("secret in logs")
			}
		})
	}
}
