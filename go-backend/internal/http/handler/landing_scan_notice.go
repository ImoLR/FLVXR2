package handler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"go-backend/internal/landingegress"
	"go-backend/internal/store/repo"
	"go-backend/internal/tgbot"
)

// Plan 402 (user 2026-12-06: 「直接禁用也可以，但是 TG 上必须要先通知管理员」):
// the admin Telegram notice of a node disabled by 禁止端口扫描 / 单目标洪水 is
// never lost. The block events are the outbox (landing_scan_event.notice_at
// = 0 until the notice went out):
//   - user correction 2026-12-06 ~17:00 TW 「优先处理了，然后后面要通知一下
//     TG」: the block is handled first (node disabled, agent seen mark,
//     forwards paused at once), then the notice is sent — right after the
//     pause pass, or after scanNoticePauseWait if that pass is slow; the TG
//     send never delays the block;
//   - a failed send is logged at warn and retried (scanNoticeBackoff), and the
//     5-minute rule-alert pass re-checks (panel restarts, a bot bound later);
//   - only open blocks of the last day are (re)sent; a late one says 「补发」.
// The landing Core itself blocks the node the moment the count is reached
// (that stops the flood at once); the panel learns it within one agent tick.

const (
	scanNoticeSendTimeout = 5 * time.Second
	scanNoticeLookback    = 24 * time.Hour
	// scanNoticeLate: a notice sent this long after the block says 「补发」.
	scanNoticeLate = 2 * time.Minute
)

// scanNoticePauseWait: the longest a block notice waits for the forwards
// pause pass (a slow or stuck agent push never holds the notice back).
var scanNoticePauseWait = 10 * time.Second

// scanNoticeBackoff: retry delays after a failed send (the last one repeats).
var scanNoticeBackoff = []time.Duration{15 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute}

// scanBlockNotifier serialises the notice passes and holds the retry timer.
type scanBlockNotifier struct {
	sendMu sync.Mutex // one pass at a time: nothing is sent twice
	mu     sync.Mutex
	timer  *time.Timer
	fails  int
}

// notifyScanBlocks sends the pending block notices now and schedules a
// retry when the send failed.
func (h *Handler) notifyScanBlocks() {
	if h == nil || h.repo == nil {
		return
	}
	err := h.sendScanBlockNotices(time.Now())
	st := &h.scanBlockNote
	st.mu.Lock()
	defer st.mu.Unlock()
	if err == nil {
		st.fails = 0
		return
	}
	if errors.Is(err, tgbot.ErrNoToken) || errors.Is(err, tgbot.ErrNoChats) || st.timer != nil {
		return // no bot / chat: the 5-minute pass re-checks; or a retry is due
	}
	wait := scanNoticeBackoff[len(scanNoticeBackoff)-1]
	if st.fails < len(scanNoticeBackoff) {
		wait = scanNoticeBackoff[st.fails]
	}
	if ra := tgbot.RetryAfter(err); ra > wait {
		wait = ra // Telegram flood control asked for longer
	}
	st.fails++
	st.timer = time.AfterFunc(wait, func() {
		st.mu.Lock()
		st.timer = nil
		st.mu.Unlock()
		h.notifyScanBlocks()
	})
}

// sendScanBlockNotices sends every open block of the last day the admin was
// not told about yet, as one message, and marks them; nil = nothing pending
// or sent.
func (h *Handler) sendScanBlockNotices(now time.Time) error {
	st := &h.scanBlockNote
	st.sendMu.Lock()
	defer st.sendMu.Unlock()
	pending, err := h.repo.PendingLandingScanNotices(now.Add(-scanNoticeLookback))
	if err != nil {
		log.Printf("[landing-scan] WARN pending admin notices not read: %v", err)
		return err
	}
	if len(pending) == 0 {
		return nil
	}
	text, ids := h.scanBlockNoticeText(pending, now)
	ctx, cancel := context.WithTimeout(context.Background(), scanNoticeSendTimeout)
	defer cancel()
	if _, err := h.tgBot().SendNotice(ctx, text); err != nil {
		why := err.Error()
		switch {
		case errors.Is(err, tgbot.ErrNoToken):
			why = "no Telegram bot token set"
		case errors.Is(err, tgbot.ErrNoChats):
			why = "no Telegram chat bound"
		}
		log.Printf("[landing-scan] WARN admin Telegram notice of %d disabled node(s) not sent, will retry: %s", len(pending), why)
		return err
	}
	if err := h.repo.MarkLandingScanNoticed(ids, time.Now()); err != nil {
		log.Printf("[landing-scan] WARN admin notice sent but not marked (may repeat): %v", err)
	}
	log.Printf("[landing-scan] admin Telegram notice sent: %d disabled node(s): %q", len(pending), text)
	return nil
}

// scanBlockNoticeText: the plan-202 / 330 message (≤ 10 nodes listed, the
// rest counted); 「（补发）」 when a block is older than scanNoticeLate.
func (h *Handler) scanBlockNoticeText(pending []repo.LandingScanPendingNotice, now time.Time) (string, []int64) {
	userIDs := make([]int64, 0, len(pending))
	for _, p := range pending {
		userIDs = append(userIDs, p.UserID)
	}
	names, _ := h.repo.UserNamesByIDs(userIDs)
	lines := make([]string, 0, len(pending))
	ids := make([]int64, 0, len(pending))
	floods, late := 0, false
	for _, p := range pending {
		lines = append(lines, landingScanNoticeLine(p.LandingScanNotice, names))
		ids = append(ids, p.EventID)
		if p.Block.Type == landingegress.ScanFlood {
			floods++
		}
		if now.Sub(time.UnixMilli(p.CreatedTime)) > scanNoticeLate {
			late = true
		}
	}
	text := landingScanNoticeText(lines)
	if floods > 0 {
		text = landingScanFloodBlockText(lines)
	}
	if late {
		head, rest, _ := strings.Cut(text, "\n")
		text = fmt.Sprintf("%s（补发）\n%s", head, rest)
	}
	return text, ids
}
