package contract_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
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

// TestTelegramPanelContract: plan 417 「TG 面板」 on SQLite and PostgreSQL with
// a fake Telegram — switch off = no Mini App login and no binding; bind
// links (admin for anyone, users only for themselves, hashed + single use,
// expired refused); Mini App login with real initData verification (0 / 1 /
// several links, the picker, a disabled account, forged data, rate limit);
// the JWT is the password login's; 「发送通知」 dedupes per Telegram user and
// lists the unbound; deleting a user drops its link.
func TestTelegramPanelContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := landingContractRepo(t, dialect)
			now := time.Now().UnixMilli()
			ensureContractUser(t, r, 1, 0)
			for _, u := range []model.User{
				{ID: 11, User: "usb", Pwd: "x", RoleID: 1, Status: 1, Flow: 200, InFlow: 1 << 30, Num: 10, FlowResetTime: 1, CreatedTime: now, ExpTime: now + 86400000},
				{ID: 12, User: "usb2", Pwd: "x", RoleID: 1, Status: 1, Flow: 100, Num: 10, CreatedTime: now},
				{ID: 13, User: "wings", Pwd: "x", RoleID: 1, Status: 0, Flow: 100, Num: 10, CreatedTime: now},
				{ID: 14, User: "solo", Pwd: "x", RoleID: 1, Status: 1, Flow: 100, Num: 10, CreatedTime: now},
			} {
				u := u
				if err := r.DB().Create(&u).Error; err != nil {
					t.Fatal(err)
				}
			}
			ls := model.LandingServer{ID: 158, Name: "158 Hinet", PublicHost: "203.0.113.158"}
			if err := r.DB().Create(&ls).Error; err != nil {
				t.Fatal(err)
			}
			if err := r.DB().Create(&model.LandingNode{ID: 701, UserID: 14, LandingServerID: 158, Name: "solo-158", Protocol: "ss2022", Port: 30001, InboundTag: "in-701"}).Error; err != nil {
				t.Fatal(err)
			}

			fake := tgtest.New(tgContractToken)
			defer fake.Close()
			fake.Bot.Username = "Fxboard_bot"
			clk := &tgClock{t: time.Now()}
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
			usb, _ := auth.GenerateToken(11, "usb", 1, probeSecret)

			do := func(path, token string, body interface{}, ip string) (response.R, *http.Response) {
				t.Helper()
				b, _ := json.Marshal(body)
				req := httptest.NewRequest(http.MethodPost, "/api/v1/"+path, bytes.NewReader(b))
				req.Header.Set("Content-Type", "application/json")
				if token != "" {
					req.Header.Set("Authorization", token)
				}
				if ip != "" {
					req.RemoteAddr = ip + ":40000"
				}
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				raw := w.Body.Bytes()
				if strings.Contains(string(raw), tgContractToken) {
					t.Fatalf("%s returned the bot token", path)
				}
				var out response.R
				if err := json.Unmarshal(raw, &out); err != nil {
					t.Fatalf("%s: %v %s", path, err, raw)
				}
				return out, w.Result()
			}
			data := func(out response.R) map[string]interface{} {
				b, _ := json.Marshal(out.Data)
				m := map[string]interface{}{}
				_ = json.Unmarshal(b, &m)
				return m
			}
			tgA := tgbot.WebAppUser{ID: 5550001, FirstName: "Usb", Username: "usb_tg"}
			initData := func(u tgbot.WebAppUser) string {
				return tgbot.SignInitData(tgContractToken, u, clk.Now().Add(-time.Minute), map[string]string{"query_id": "AAQ"})
			}
			login := func(u tgbot.WebAppUser, userID int64) (response.R, *http.Response) {
				return do("tg/webapp/login", "", map[string]interface{}{"initData": initData(u), "userId": userID}, "198.51.100.7")
			}

			// Token first (getMe on the fake), switch still off.
			if out, _ := do("config/tgbot/token", admin, map[string]string{"token": tgContractToken}, ""); out.Code != 0 {
				t.Fatalf("token %+v", out)
			}
			if out, _ := login(tgA, 0); out.Code == 0 || !strings.Contains(out.Msg, "没有开启") {
				t.Fatalf("login with the switch off %+v", out)
			}
			if out, _ := do("tg/link/code", admin, map[string]int64{"userId": 11}, ""); out.Code == 0 {
				t.Fatal("bind link with the switch off")
			}
			if len(fake.Calls("setChatMenuButton")) != 0 {
				t.Fatal("menu touched while off")
			}
			// Switch on (a plain user may not).
			if out, _ := do("config/tgbot/webapp", usb, map[string]interface{}{"enabled": true, "url": "https://panel.example.com"}, ""); out.Code == 0 {
				t.Fatal("user switched the Mini App on")
			}
			out, _ := do("config/tgbot/webapp", admin, map[string]interface{}{"enabled": true, "url": "https://panel.example.com"}, "")
			if out.Code != 0 {
				t.Fatalf("switch on %+v", out)
			}
			wa, _ := data(out)["webApp"].(map[string]interface{})
			if wa["enabled"] != true || wa["url"] != "https://panel.example.com/?tgapp=1" || wa["synced"] != true {
				t.Fatalf("webApp %+v", wa)
			}
			if out, _ := do("tg/feature", usb, nil, ""); data(out)["enabled"] != true || data(out)["botUsername"] != "Fxboard_bot" {
				t.Fatalf("feature %+v", out)
			}
			// Bind links: users only for themselves.
			if out, _ := do("tg/link/code", usb, map[string]int64{"userId": 12}, ""); out.Code != 403 {
				t.Fatalf("user made a link for another user %+v", out)
			}
			out, _ = do("tg/link/code", usb, nil, "")
			link, _ := data(out)["link"].(string)
			if out.Code != 0 || !strings.HasPrefix(link, "https://t.me/Fxboard_bot?start=u_") || !strings.Contains(data(out)["text"].(string), "按「开始」") {
				t.Fatalf("own link %+v", out)
			}
			code := strings.TrimPrefix(link, "https://t.me/Fxboard_bot?start=u_")
			var stored model.TGUserBindCode
			if err := r.DB().Where("user_id = ?", 11).First(&stored).Error; err != nil || stored.CodeHash == code || strings.Contains(stored.CodeHash, code) {
				t.Fatalf("code stored in clear: %+v %v", stored, err)
			}
			// Regenerating revokes the old link.
			out, _ = do("tg/link/code", admin, map[string]int64{"userId": 11}, "")
			link2, _ := data(out)["link"].(string)
			code2 := strings.TrimPrefix(link2, "https://t.me/Fxboard_bot?start=u_")
			chatA := tgbot.Chat{ID: tgA.ID, Type: "private", FirstName: "Usb"}
			fromA := tgbot.User{ID: tgA.ID, FirstName: "Usb", Username: "usb_tg"}
			fake.PushMessage(chatA, fromA, "/start u_"+code)
			waitTG(t, "old code refused", func() bool { return lastText(fake, tgA.ID) == tgbot.TextBadCode })
			clk.Set(clk.Now().Add(11 * time.Second)) // past the bad-code reply gap
			fake.PushMessage(chatA, fromA, "/start u_"+code2)
			waitTG(t, "bound", func() bool { return strings.Contains(lastText(fake, tgA.ID), "✅ <b>绑定成功</b>\n👤 <b>usb</b> · ") })
			// Single use.
			clk.Set(clk.Now().Add(11 * time.Second))
			fake.PushMessage(chatA, fromA, "/start u_"+code2)
			waitTG(t, "reuse refused", func() bool { return lastText(fake, tgA.ID) == tgbot.TextBadCode })
			// Expired link.
			ecode, ehash, _ := tgbot.NewUserCode()
			if err := r.TGSetBindCode(model.TGUserBindCode{CodeHash: ehash, UserID: 12, ExpiresAt: clk.Now().Add(-time.Minute).UnixMilli()}); err != nil {
				t.Fatal(err)
			}
			clk.Set(clk.Now().Add(11 * time.Second))
			before := len(fake.Calls("sendMessage"))
			fake.PushMessage(chatA, fromA, "/start u_"+ecode)
			waitTG(t, "expired answer", func() bool { return len(fake.Calls("sendMessage")) > before })
			if lastText(fake, tgA.ID) != tgbot.TextBadCode {
				t.Fatalf("expired code: %q", lastText(fake, tgA.ID))
			}
			// Status views.
			out, _ = do("tg/link/status", usb, nil, "")
			if d := data(out); d["bound"] != true || d["tgUsername"] != "usb_tg" {
				t.Fatalf("status %+v", out)
			}

			// Login: unknown Telegram user.
			out, _ = login(tgbot.WebAppUser{ID: 999, FirstName: "Nobody"}, 0)
			if out.Code != 40410 || out.Msg != "这个 Telegram 还没绑定面板账号：在网页面板「个人中心 → Telegram」生成授权码发给 bot，或找管理员要绑定链接" {
				t.Fatalf("unbound login %+v", out)
			}
			// One link: the password login's token.
			out, resp := login(tgA, 0)
			d := data(out)
			if out.Code != 0 || d["state"] != "ok" || d["name"] != "usb" || d["role_id"].(float64) != 1 {
				t.Fatalf("login %+v", out)
			}
			claims, ok := auth.ValidateToken(d["token"].(string), probeSecret)
			if !ok || claims.Sub != "11" || claims.RoleID != 1 {
				t.Fatalf("token claims %+v %v", claims, ok)
			}
			cookie := false
			for _, c := range resp.Cookies() {
				cookie = cookie || (c.Name == "flvx_session" && c.Value == d["token"])
			}
			if !cookie {
				t.Fatal("no session cookie")
			}
			if out, _ := do("user/package", d["token"].(string), nil, ""); out.Code != 0 {
				t.Fatalf("token not accepted %+v", out)
			}
			var l model.TGUserLink
			_ = r.DB().Where("user_id = ?", 11).First(&l).Error
			if l.LastSeen == 0 || l.TGUserID != tgA.ID {
				t.Fatalf("link %+v", l)
			}
			// Second and third account on the same Telegram (usb2, disabled wings).
			for _, uid := range []int64{12, 13} {
				out, _ = do("tg/link/code", admin, map[string]int64{"userId": uid}, "")
				lk, _ := data(out)["link"].(string)
				clk.Set(clk.Now().Add(11 * time.Second))
				before := len(fake.Calls("sendMessage"))
				fake.PushMessage(chatA, fromA, "/start u_"+strings.TrimPrefix(lk, "https://t.me/Fxboard_bot?start=u_"))
				waitTG(t, "bound", func() bool { return len(fake.Calls("sendMessage")) > before })
			}
			out, _ = login(tgA, 0)
			d = data(out)
			accs, _ := d["accounts"].([]interface{})
			if out.Code != 0 || d["state"] != "pick" || len(accs) != 3 || d["token"] != nil {
				t.Fatalf("picker %+v", out)
			}
			out, _ = login(tgA, 12)
			if d = data(out); out.Code != 0 || d["name"] != "usb2" {
				t.Fatalf("pick usb2 %+v", out)
			}
			if out, _ = login(tgA, 14); data(out)["state"] != "pick" {
				t.Fatalf("not linked account must give the picker %+v", out)
			}
			if out, _ = login(tgA, 13); out.Code == 0 || out.Msg != "账号被停用" {
				t.Fatalf("disabled %+v", out)
			}
			// Forged initData + rate limit (failures count per address).
			forged := initData(tgA) + "x"
			var last response.R
			for i := 0; i < 25; i++ {
				last, _ = do("tg/webapp/login", "", map[string]string{"initData": forged}, "198.51.100.99")
				if i == 0 && (last.Code == 0 || !strings.Contains(last.Msg, "校验失败")) {
					t.Fatalf("forged %+v", last)
				}
			}
			if last.Code != 429 {
				t.Fatalf("no rate limit %+v", last)
			}
			vals, _ := url.ParseQuery(initData(tgA))
			vals.Set("user", `{"id":1,"first_name":"Admin"}`)
			if out, _ = do("tg/webapp/login", "", map[string]string{"initData": vals.Encode()}, "198.51.100.8"); out.Code == 0 {
				t.Fatal("tampered user accepted")
			}

			// 「发送通知」: usb + usb2 = one Telegram user = one message; solo
			// (on landing server 158) is listed as unbound.
			out, _ = do("tg/admin/recipients", admin, map[string]interface{}{"mode": "manual", "userIds": []int64{11, 12, 14}}, "")
			d = data(out)
			if tg, _ := d["targets"].([]interface{}); len(tg) != 1 {
				t.Fatalf("targets %+v", out)
			}
			if ub, _ := d["unbound"].([]interface{}); len(ub) != 1 {
				t.Fatalf("unbound %+v", out)
			}
			out, _ = do("tg/admin/recipients", admin, map[string]interface{}{"mode": "servers", "serverIds": []int64{158}}, "")
			if d = data(out); len(d["targets"].([]interface{})) != 0 || len(d["unbound"].([]interface{})) != 1 {
				t.Fatalf("by server %+v", out)
			}
			if out, _ = do("tg/admin/recipients", usb, map[string]interface{}{"mode": "all"}, ""); out.Code == 0 {
				t.Fatal("user listed recipients")
			}
			var body bytes.Buffer
			mw := multipart.NewWriter(&body)
			_ = mw.WriteField("text", "12/17 维护通知")
			_ = mw.WriteField("mode", "all")
			_ = mw.Close()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/tg/admin/broadcast", &body)
			req.Header.Set("Content-Type", mw.FormDataContentType())
			req.Header.Set("Authorization", admin)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			var bo response.R
			_ = json.Unmarshal(w.Body.Bytes(), &bo)
			if bo.Code != 0 {
				t.Fatalf("broadcast %+v", bo)
			}
			waitTG(t, "broadcast done", func() bool {
				out, _ := do("tg/admin/broadcast/list", admin, nil, "")
				logs, _ := data(out)["logs"].([]interface{})
				if len(logs) == 0 {
					return false
				}
				lg := logs[0].(map[string]interface{})
				return lg["status"] == "done" && lg["sent"].(float64) == 1 && lg["total"].(float64) == 1
			})
			if lastText(fake, tgA.ID) != "12/17 维护通知" {
				t.Fatalf("broadcast text %q", lastText(fake, tgA.ID))
			}

			// Unbind + delete cascade.
			if out, _ = do("tg/link/unbind", admin, map[string]int64{"userId": 12}, ""); out.Code != 0 || data(out)["bound"] != false {
				t.Fatalf("unbind %+v", out)
			}
			if err := r.DeleteUserCascade(11); err != nil {
				t.Fatal(err)
			}
			var n int64
			r.DB().Model(&model.TGUserLink{}).Where("user_id IN ?", []int64{11, 12}).Count(&n)
			if n != 0 {
				t.Fatalf("links left %d", n)
			}
			if strings.Contains(logs.all(), tgContractToken) || strings.Contains(logs.all(), code2) || strings.Contains(logs.all(), "hash=") {
				t.Fatal("secret in logs")
			}
		})
	}
}

func lastText(f *tgtest.Fake, chat int64) string {
	calls := f.Calls("sendMessage")
	for i := len(calls) - 1; i >= 0; i-- {
		if calls[i].Int("chat_id") == chat {
			return calls[i].Str("text")
		}
	}
	return ""
}

func waitTG(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
