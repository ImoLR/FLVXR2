package tgbot

// Plan 417 round 2: who may get a message from the bot. ONE function
// (CheckSend) decides it for every send path — the 「发送通知」 preview, each
// single broadcast send (checked again right before it), an admin's reply to
// a relayed message and any later automatic user notice — so the rules
// cannot drift apart.

import "time"

// SendPolicy is the kind of message about to go out.
type SendPolicy int

const (
	// SendNotice: 发送通知 and automatic notices (default rules).
	SendNotice SendPolicy = iota
	// SendNoticeExpired: 发送通知 with 「也发给已过期的用户」 (renewal-type
	// notices). 停用 and deleted accounts are still never included.
	SendNoticeExpired
	// SendReply: an admin's 1-to-1 answer to a message the user sent. Not a
	// notice: 接收通知 and expiry do not matter, 停用 / deleted / unbound do.
	SendReply
)

// Skip reasons (shown to the admin in the preview and the result list).
const (
	SkipNotifyOff = "已关闭通知"
	SkipExpired   = "已过期"
	SkipDisabled  = "已停用"
	SkipDeleted   = "已删除"
	SkipUnbound   = "未绑定"
	SkipBlocked   = "已屏蔽机器人"
)

// NoticeAccount is one panel account a message is addressed to, as it is
// right now.
type NoticeAccount struct {
	UserID  int64
	Exists  bool  // false = the panel user was deleted
	Linked  bool  // still linked to this Telegram user
	Status  int   // 0 = 停用
	ExpTime int64 // ms; ≤ 0 = no expiry
}

// Prefs are a Telegram user's settings (one person, all his accounts).
type Prefs struct {
	NotifyOff bool  // 接收通知 switched off (default on)
	BlockedAt int64 // ms the bot was last refused with 「blocked」; 0 = not
}

// accountReason: "" = this account qualifies under pol.
func accountReason(a NoticeAccount, pol SendPolicy, nowMs int64) string {
	switch {
	case !a.Exists:
		return SkipDeleted
	case !a.Linked:
		return SkipUnbound
	case a.Status == 0:
		return SkipDisabled
	case pol == SendNotice && a.ExpTime > 0 && a.ExpTime <= nowMs:
		return SkipExpired
	}
	return ""
}

// reasonRank: when no account qualifies, the reason closest to 「would
// get it」 is shown (an expired account says more than a deleted one).
var reasonRank = map[string]int{SkipExpired: 1, SkipDisabled: 2, SkipUnbound: 3, SkipDeleted: 4}

// CheckSend decides one message to one Telegram user: "" = send it, else
// the skip reason. accs = the accounts the message is addressed to (for a
// notice: the selected accounts of this person; for a reply: his linked
// accounts). The person gets it once when ANY of them qualifies:
//   - exists (not deleted) and is still linked to this Telegram user,
//   - not 停用,
//   - not expired (exp_time > now or no expiry) — unless the policy
//     includes expired accounts or it is a reply;
//
// and, for notices only, his 接收通知 is on and he has not blocked the bot.
func CheckSend(accs []NoticeAccount, p Prefs, pol SendPolicy, now time.Time) string {
	nowMs := now.UnixMilli()
	best, ok := "", false
	for _, a := range accs {
		r := accountReason(a, pol, nowMs)
		if r == "" {
			ok = true
			break
		}
		if best == "" || reasonRank[r] < reasonRank[best] {
			best = r
		}
	}
	if !ok {
		if best == "" {
			best = SkipUnbound // nobody addressed at all
		}
		return best
	}
	if pol == SendReply {
		return ""
	}
	if p.NotifyOff {
		return SkipNotifyOff
	}
	if p.BlockedAt > 0 {
		return SkipBlocked
	}
	return ""
}
