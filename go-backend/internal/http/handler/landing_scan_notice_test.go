package handler

import (
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/tgbot"
	"go-backend/internal/tgbot/tgtest"
)

// TestScanBlockNoticeNeverLost (plan 402): a 单目标洪水 block is told to the
// admin over Telegram; a failed send is retried until it goes out (once), a
// panel restart picks up what was not sent (「补发」), and lifted, observe-only
// or day-old rows are never sent.
func TestScanBlockNoticeNeverLost(t *testing.T) {
	old := scanNoticeBackoff
	scanNoticeBackoff = []time.Duration{50 * time.Millisecond}
	defer func() { scanNoticeBackoff = old }()

	e := newRuleAlertTestEnv(t)
	now := time.Now()
	// Rows that must never be sent: lifted, observe-only, older than a day.
	for _, ev := range []model.LandingScanEvent{
		{LandingServerID: 1, Seq: 1, LandingNodeID: 4, UserID: 2, NodeName: "us-ss", Type: "flood", Count: 400, Port: 443, Host: "198.51.100.9", WindowS: 10, Blocked: true, UnblockedAt: now.UnixMilli(), CreatedTime: now.UnixMilli()},
		{LandingServerID: 1, Seq: 2, LandingNodeID: 4, UserID: 2, NodeName: "us-ss", Type: "flood", Count: 400, Port: 443, Host: "198.51.100.9", WindowS: 10, Observe: true, CreatedTime: now.UnixMilli()},
		{LandingServerID: 1, Seq: 3, LandingNodeID: 4, UserID: 2, NodeName: "us-ss", Type: "flood", Count: 400, Port: 443, Host: "198.51.100.9", WindowS: 10, Blocked: true, CreatedTime: now.Add(-25 * time.Hour).UnixMilli()},
	} {
		ev := ev
		if err := e.r.DB().Create(&ev).Error; err != nil {
			t.Fatal(err)
		}
	}

	fake := tgtest.New("7012345678:AAContractTokenForScanNotice0000000000")
	defer fake.Close()
	e.h.SetTelegramBotOptions(func(o *tgbot.Options) { o.APIBase, o.SendGap = fake.URL(), -1 })
	// No bot yet: nothing sent, nothing marked, no fast retry timer.
	e.exec("INSERT INTO landing_scan_event (landing_server_id, seq, landing_node_id, user_id, node_name, type, count, port, host, window_s, hit_at, blocked, unblocked_at, unblocked_by, observe, notice_at, created_time) VALUES (1, 10, 4, 2, 'us-ss', 'flood', 312, 8443, '203.0.113.50', 10, ?, ?, 0, '', ?, 0, ?)",
		now.UnixMilli(), true, false, now.UnixMilli())
	e.h.notifyScanBlocks()
	e.h.scanBlockNote.mu.Lock()
	timer := e.h.scanBlockNote.timer
	e.h.scanBlockNote.mu.Unlock()
	if timer != nil {
		t.Fatal("retry timer set although no bot is configured")
	}

	if err := e.r.UpsertConfig(tgbot.KeyToken, "7012345678:AAContractTokenForScanNotice0000000000", time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.r.TGBotAddChat(model.TGBotChat{ChatID: -100888, Kind: "supergroup", Title: "运维群"}, 5); err != nil {
		t.Fatal(err)
	}

	// The first two sends fail (Telegram 502, then a dropped connection):
	// retried, then sent once.
	fake.Fail("sendMessage", 502, 502, "Bad Gateway", 0, 1)
	fake.Fail("sendMessage", 0, 0, "", 0, 1)
	e.h.notifyScanBlocks()
	calls := fake.WaitCalls("sendMessage", 3, 5*time.Second)
	if len(calls) != 3 {
		t.Fatalf("want 2 failed + 1 sent, got %d calls", len(calls))
	}
	want := "⚠️ 落地节点因「禁止端口扫描」规则已被禁用\n· us-ss（用户 usb2，服务器 Bestvm US）\n  同一目标 203.0.113.50:8443 在 10 秒内被连接了 312 次，"
	if got := calls[2].Str("text"); !strings.HasPrefix(got, want) || !strings.HasSuffix(got, "在面板「落地」页的节点卡片上点「解除禁用」可恢复。") || strings.Contains(got, "补发") {
		t.Fatalf("notice text:\n%s", got)
	}
	var marked int64
	e.r.DB().Model(&model.LandingScanEvent{}).Where("notice_at > 0").Count(&marked)
	if marked != 1 {
		t.Fatalf("marked rows = %d, want only the open block", marked)
	}

	// Sent once: later passes (retry timer, 5-minute pass) send nothing.
	e.h.notifyScanBlocks()
	e.h.evaluateRuleAlerts(time.Now())
	time.Sleep(150 * time.Millisecond)
	if n := len(fake.Calls("sendMessage")); n != 3 {
		t.Fatalf("notice repeated: %d calls", n)
	}

	// A block recorded before a restart and never sent: the next pass (a new
	// handler on the same DB) sends it as 「补发」.
	e.exec("INSERT INTO landing_scan_event (landing_server_id, seq, landing_node_id, user_id, node_name, type, count, port, host, window_s, hit_at, blocked, unblocked_at, unblocked_by, observe, notice_at, created_time) VALUES (1, 11, 4, 2, 'us-ss', 'horizontal', 100, 22, '', 60, ?, ?, 0, '', ?, 0, ?)",
		now.UnixMilli(), true, false, now.Add(-10*time.Minute).UnixMilli())
	h2 := &Handler{repo: e.r}
	h2.SetTelegramBotOptions(func(o *tgbot.Options) { o.APIBase, o.SendGap = fake.URL(), -1 })
	h2.notifyScanBlocks()
	calls = fake.WaitCalls("sendMessage", 4, 3*time.Second)
	if len(calls) != 4 || !strings.HasPrefix(calls[3].Str("text"), "⚠️ 落地节点因端口扫描已被禁用（补发）\n· us-ss（用户 usb2，服务器 Bestvm US）\n  同一端口 22 在 60 秒内连接了 100 个不同 IP") {
		t.Fatalf("restart re-send: %+v", calls)
	}
}
