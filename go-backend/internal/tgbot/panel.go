package tgbot

// Plan 417 「TG 面板」 on the bot side: user binding (/start u_<code>), quick
// commands (/start /me /sub /help /unbind), the two-way relay (user → admin
// chats, an admin's Telegram reply → the user) and 「发送通知」. Everything
// here only runs while the Mini App switch is on; with it off the bot
// behaves exactly as before plan 417.

import (
	"context"
	"crypto/subtle"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Panel is what the bot needs from the panel (the handler implements it).
type Panel interface {
	// Linked: the panel accounts bound to a Telegram user (oldest first).
	Linked(tgUserID int64) ([]Account, error)
	// Bind consumes a user bind code (by hash) and links its panel user to
	// tg; ok=false for an unknown / expired / used code.
	Bind(codeHash string, tg User, now time.Time) (Account, bool, error)
	// UnbindTG removes every link of a Telegram user.
	UnbindTG(tgUserID int64) (int64, error)
	// Summary: the /me numbers of one panel user.
	Summary(userID int64, now time.Time) (Summary, error)
	// Subscriptions: name + URL of the user's subscription links (origin =
	// the panel's public origin); enabled=false when 订阅 is switched off.
	Subscriptions(userID int64, origin string) ([]Sub, bool, error)
	// Seen refreshes last_seen and the Telegram name of the links.
	Seen(tg User, now time.Time)
	RelaySave(adminChat, adminMsg, tgUserID int64, now time.Time) error
	// RelayFind: the Telegram user behind an admin-side message. found = it
	// was a relayed message; tgUserID 0 = that person was deleted / unbound
	// since (the mapping was cleared in the same transaction).
	RelayFind(adminChat, adminMsg int64) (tgUserID int64, found bool, err error)
	// Prune drops relay rows older than 30 days and expired bind codes.
	Prune(now time.Time)

	// Round 2.
	// Recipient: the accounts a message to tgUserID is addressed to, as they
	// are right now (userIDs nil = every account linked to him), and his
	// prefs. Input of CheckSend.
	Recipient(tgUserID int64, userIDs []int64) ([]NoticeAccount, Prefs, error)
	// SetNotify switches 接收通知 of a Telegram user (all his accounts).
	SetNotify(tgUserID int64, on bool, now time.Time) error
	// SetBlocked remembers (at > 0) or forgets (0) that he blocked the bot.
	SetBlocked(tgUserID int64, at int64) error
	// CodeTaken: a pending 授权码 with this hash exists.
	CodeTaken(hash string) bool
}

// Account is one panel user bound to a Telegram user.
type Account struct {
	UserID  int64
	Name    string
	RoleID  int
	Status  int
	ExpTime int64 // ms, 0 = 永久
}

// Summary is what /me shows for one account. Round 3: only the short block
// (state + 到期 + 总流量 used / total); the details are on the Mini App pages.
type Summary struct {
	Account
	FlowGB    int64 // 99999 = 无限制
	UsedBytes int64 // in + out, the number 我的状态 shows
}

// Sub is one subscription link.
type Sub struct {
	Name string
	URL  string
}

// Limits of the bot-side panel features.
const (
	codeTryWindow    = 10 * time.Minute
	codeTriesPerChat = 5  // wrong 授权码 per Telegram chat and window
	codeTriesGlobal  = 60 // wrong 授权码 of everybody together per window
	maxCodeTypedLen  = 24 // a plain message longer than this is never a code
	relayKeep        = 30 * 24 * time.Hour
	noticeEvery      = 10 * time.Minute // 「请先绑定」 etc. per chat
	contactEvery     = 10 * time.Second // 💬 联系管理员 hint per chat (plan 442 r2)
	relayWindow      = 10 * time.Minute
	relayPerWindow   = 20 // relayed messages per Telegram user and window
	seenEvery        = 5 * time.Minute
	pruneEvery       = 6 * time.Hour
	maxNoticeKeys    = 4000
	maxMessageRunes  = 3800
	maxCaptionRunes  = 1000
	broadcastMaxWait = 60 * time.Second // longest 429 retry_after honoured
)

// Texts (简体). Plan 419: the user-facing ones are parse_mode=HTML (icon +
// bold title, short); the admin-side refusals stay plain.
const (
	TextUnbound      = "🔑 <b>还没有绑定面板账号</b>\n把 <b>授权码</b> 直接发过来（在网页面板「个人中心 → Telegram」自己生成，或找管理员要），或者点绑定链接。"
	TextBadCode      = "❌ <b>授权码不对或已过期</b>\n请核对后再发，或在网页面板「个人中心 → Telegram」重新生成一个（也可以找管理员要）。"
	TextTooManyTries = "⏳ <b>尝试太多</b>\n10 分钟后再试。"
	TextCodeFormat   = "🔑 授权码是 <b>8 位字母和数字</b>，例如 <code>ABCD-2345</code>，直接发给我就行。"
	TextTooMany      = "⏳ <b>消息太多了</b>，请稍后再发。"
	TextNoAdmin      = "⚠️ <b>管理员暂时收不到消息</b>\n请直接联系管理员。"
	TextBindError    = "⚠️ <b>绑定失败</b>，请稍后再试。"
	TextSetFailed    = "⚠️ <b>设置失败</b>，请稍后再试。"
	TextReadFailed   = "⚠️ <b>暂时读不到</b>，请稍后再试。"
	TextNotifyUsage  = "🔔 用法：<code>/notify on</code> 开启 · <code>/notify off</code> 关闭 · <code>/notify</code> 查看"
	TextSubOff       = "📎 <b>订阅功能已关闭</b>"
	TextUnbindDone   = "✅ <b>已解除绑定</b>\n以后要用：在网页面板「个人中心 → Telegram」生成授权码发给我，或找管理员要一个。"
	TextUnbindCancel = "↩️ <b>已取消</b>，绑定不变。"
	// Plan 442 r2: the 💬 联系管理员 button (nothing goes to the admins).
	TextContact = "💬 <b>联系管理员</b>\n直接在这里发消息给我（文字、图片、语音都行），我会转给管理员。\n管理员的回复也会发到这里。"
	// Admin side: a reply to a relayed message that may not go out.
	TextReplyGone     = "该用户已删除或已解绑，未发送"
	TextReplyDisabled = "该用户已停用，未发送"
)

// Inline buttons (plan 419: with icons) and the Mini App paths. The chat
// menu button keeps MenuText. /start, /me and the welcome end with
// 📊 流量与订阅 (→ 我的状态) · 🛰 线路状态 (→ the new page) · 📎 订阅
// (= /sub here) · 📱 完整面板 · 💬 联系管理员 (plan 442 r2: rows 1 / 2 / 2).
const (
	OpenButtonText    = "📱 打开面板"
	StatusButtonText  = "📊 流量与订阅"
	LinesButtonText   = "🛰 线路状态"
	FullButtonText    = "📱 完整面板"
	SubButtonText     = "📎 订阅"
	ContactButtonText = "💬 联系管理员"
	StatusPath        = "/tg"
	LinesPath         = "/tg/lines"
	FullPath          = "/dashboard"
)

// PrivateCommands is the command menu of private chats while the switch is on.
var PrivateCommands = []BotCommand{
	{Command: "start", Description: "打开面板"},
	{Command: "me", Description: "已用流量和到期时间"},
	{Command: "sub", Description: "我的订阅链接"},
	{Command: "notify", Description: "通知开关"},
	{Command: "help", Description: "帮助"},
}

// callback data of the /unbind confirmation and the /notify buttons (own
// chat only).
const (
	cbUnbind    = "tgp:unbind"
	cbCancel    = "tgp:cancel"
	cbNotifyOn  = "tgp:notify:on"
	cbNotifyOff = "tgp:notify:off"
	// plan 419: the quick buttons under /start, the welcome and /me.
	cbMe     = "tgp:me"
	cbSub    = "tgp:sub"
	cbNotify = "tgp:notify"
	// plan 442 r2: 💬 联系管理员 = how to reach the admin (relay hint).
	cbContact = "tgp:contact"
)

func truncRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "…"
}

// panelOnLocked: the switch is on and the panel is wired.
func (m *Manager) panelOnLocked() bool {
	return m.webapp.Enabled && m.webapp.URL != "" && m.hooks.Panel != nil
}

func (m *Manager) panelOn() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.panelOnLocked()
}

// openButton: the inline 「📱 打开面板」 Mini App button.
func (m *Manager) openButton() [][]Button {
	m.mu.Lock()
	u := m.webapp.URL
	m.mu.Unlock()
	if u == "" {
		return nil
	}
	return [][]Button{{{Text: OpenButtonText, WebApp: &WebAppInfo{URL: u}}}}
}

// mainButtons under /start, /me and the welcome (plan 442 r2: rows 1 / 2 / 2):
//
//	[        📊 流量与订阅        ]
//	[ 🛰 线路状态 ] [ 📎 订阅 ]
//	[ 📱 完整面板 ] [ 💬 联系管理员 ]
//
// 📊 / 🛰 / 📱 open the Mini App pages, 📎 订阅 = /sub here, 💬 = the relay
// hint. Without a usable Mini App URL: 「📱 打开面板」 / 📎 订阅 · 💬.
func (m *Manager) mainButtons() [][]Button {
	m.mu.Lock()
	w := m.webapp
	m.mu.Unlock()
	sub := Button{Text: SubButtonText, Data: cbSub}
	contact := Button{Text: ContactButtonText, Data: cbContact}
	st, lines, full := w.PathURL(StatusPath), w.PathURL(LinesPath), w.PathURL(FullPath)
	if st == "" || lines == "" || full == "" {
		return append(m.openButton(), []Button{sub, contact})
	}
	return [][]Button{
		{{Text: StatusButtonText, WebApp: &WebAppInfo{URL: st}}},
		{{Text: LinesButtonText, WebApp: &WebAppInfo{URL: lines}}, sub},
		{{Text: FullButtonText, WebApp: &WebAppInfo{URL: full}}, contact},
	}
}

// noticeAllowed: at most one notice of kind per chat per every.
func (m *Manager) noticeAllowed(kind string, chat int64, every time.Duration, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.notices == nil {
		m.notices = map[string]time.Time{}
	}
	key := kind + ":" + strconv.FormatInt(chat, 10)
	if at, ok := m.notices[key]; ok && now.Sub(at) < every {
		return false
	}
	if len(m.notices) >= maxNoticeKeys {
		for k, at := range m.notices {
			if now.Sub(at) >= noticeEvery {
				delete(m.notices, k)
			}
		}
		if len(m.notices) >= maxNoticeKeys {
			m.notices = map[string]time.Time{}
		}
	}
	m.notices[key] = now
	return true
}

// relayAllowed: per Telegram user budget of relayed messages.
func (m *Manager) relayAllowed(tgUser int64, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.relayBudget == nil {
		m.relayBudget = map[int64]relayWindowState{}
	}
	st := m.relayBudget[tgUser]
	if now.Sub(st.start) >= relayWindow {
		st = relayWindowState{start: now}
	}
	if st.count >= relayPerWindow {
		m.relayBudget[tgUser] = st
		return false
	}
	st.count++
	if len(m.relayBudget) >= maxNoticeKeys {
		m.relayBudget = map[int64]relayWindowState{}
	}
	m.relayBudget[tgUser] = st
	return true
}

type relayWindowState struct {
	start time.Time
	count int
}

// codeTryAllowed: the chat may try a 授权码 now (≤ 5 wrong per chat and
// ≤ 60 wrong overall in the last 10 minutes).
func (m *Manager) codeTryAllowed(chat int64, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if now.Sub(m.codeGlobal.start) < codeTryWindow && m.codeGlobal.count >= codeTriesGlobal {
		return false
	}
	recent := 0
	for _, at := range m.codeFails[chat] {
		if now.Sub(at) < codeTryWindow {
			recent++
		}
	}
	return recent < codeTriesPerChat
}

// noteCodeFail counts one wrong 授权码 (bounded maps).
func (m *Manager) noteCodeFail(chat int64, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if now.Sub(m.codeGlobal.start) >= codeTryWindow {
		m.codeGlobal = relayWindowState{start: now}
	}
	m.codeGlobal.count++
	if m.codeFails == nil {
		m.codeFails = map[int64][]time.Time{}
	}
	keep := make([]time.Time, 0, codeTriesPerChat)
	for _, at := range m.codeFails[chat] {
		if now.Sub(at) < codeTryWindow {
			keep = append(keep, at)
		}
	}
	keep = append(keep, now)
	if len(keep) > codeTriesPerChat {
		keep = keep[len(keep)-codeTriesPerChat:]
	}
	if _, ok := m.codeFails[chat]; !ok && len(m.codeFails) >= maxNoticeKeys {
		for k, v := range m.codeFails {
			if len(v) == 0 || now.Sub(v[len(v)-1]) >= codeTryWindow {
				delete(m.codeFails, k)
			}
		}
		if len(m.codeFails) >= maxNoticeKeys {
			m.codeFails = map[int64][]time.Time{}
		}
	}
	m.codeFails[chat] = keep
}

// IsPendingAdminCode: s is the admin-chat bind code waiting right now (the
// legacy `/start <CODE>` of 设置 → Telegram 通知).
func (m *Manager) IsPendingAdminCode(s string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.code == "" || !m.opt.Now().Before(m.codeExp) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(strings.ToUpper(strings.TrimSpace(s))), []byte(m.code)) == 1
}

// parseCommand: "/me@bot arg" → ("me", "arg"). forOther = a command addressed
// to another bot.
func parseCommand(text, botUsername string) (cmd, arg string, isCmd, forOther bool) {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "/") {
		return "", "", false, false
	}
	fields := strings.Fields(t)
	c := fields[0][1:]
	if i := strings.IndexByte(c, '@'); i >= 0 {
		if botUsername == "" || !strings.EqualFold(c[i+1:], botUsername) {
			return "", "", true, true
		}
		c = c[:i]
	}
	if len(fields) > 1 {
		arg = strings.Join(fields[1:], " ")
	}
	return strings.ToLower(c), arg, true, false
}

// reply sends a user-facing panel message: parse_mode=HTML (every dynamic
// value escaped by the text builders), visible length capped, plain-text
// fallback when Telegram refuses the markup.
func (m *Manager) reply(ctx context.Context, client *Client, chat int64, text string, buttons [][]Button) (int64, error) {
	cctx, cancel := context.WithTimeout(ctx, m.opt.CallTimeout)
	defer cancel()
	id, err := client.SendHTML(cctx, chat, CapHTML(text, maxMessageRunes), buttons)
	if err != nil {
		m.noteErr("reply", err)
		return 0, err
	}
	m.mu.Lock()
	m.stats.Sends++
	m.mu.Unlock()
	return id, nil
}

func accountNames(accs []Account) string {
	names := make([]string, 0, len(accs))
	for _, a := range accs {
		names = append(names, oneLine(a.Name, 40))
	}
	return strings.Join(names, "、")
}

// accountNamesHTML: the names escaped and bold, 「、」 between.
func accountNamesHTML(accs []Account) string {
	names := make([]string, 0, len(accs))
	for _, a := range accs {
		names = append(names, Bold(EscLine(a.Name, 40)))
	}
	return strings.Join(names, "、")
}

func (m *Manager) touchSeen(tg User, now time.Time) {
	p := m.hooks.Panel
	if p == nil {
		return
	}
	m.mu.Lock()
	if m.seenAt == nil {
		m.seenAt = map[int64]time.Time{}
	}
	if at, ok := m.seenAt[tg.ID]; ok && now.Sub(at) < seenEvery {
		m.mu.Unlock()
		return
	}
	if len(m.seenAt) >= maxNoticeKeys {
		m.seenAt = map[int64]time.Time{}
	}
	m.seenAt[tg.ID] = now
	m.mu.Unlock()
	p.Seen(tg, now)
}

// handlePanelPrivate: a message in a private chat while the switch is on.
// false = not ours (e.g. the admin bind code /start ABCD2345), the legacy
// handler gets it.
//
// 授权码 (round 2): the same code works in the link (/start u_ABCD2345)
// and typed: `ABCD2345`, `abcd-2345`, `/bind ABCD2345`, `/start ABCD2345`.
// `/start X` is first compared with the admin chat code that is pending
// right now (they can never be equal, see NewBindCode / the link handler).
func (m *Manager) handlePanelPrivate(ctx context.Context, client *Client, msg Message) bool {
	if msg.Chat.Type != "private" || msg.From == nil || msg.From.IsBot || msg.From.ID != msg.Chat.ID || !m.panelOn() {
		return false
	}
	p := m.hooks.Panel
	m.mu.Lock()
	username := m.profile.Username
	adminChat := m.chats[msg.Chat.ID]
	m.mu.Unlock()
	now := m.opt.Now()
	// He wrote to the bot: not blocking it (any more).
	m.clearBlocked(msg.From.ID)
	cmd, arg, isCmd, forOther := parseCommand(msg.Text, username)
	if forOther {
		return true
	}
	if isCmd && (cmd == "start" || cmd == "bind") && arg != "" {
		link := strings.HasPrefix(arg, UserCodePrefix)
		if cmd == "start" && !link && m.IsPendingAdminCode(arg) {
			return false // admin chat bind code
		}
		code := NormalizeUserCode(arg)
		if code == "" {
			if cmd == "start" && !link {
				return false // not a code of ours (legacy: ignored)
			}
			if m.noticeAllowed("codefmt", msg.Chat.ID, 10*time.Second, now) {
				text := TextCodeFormat
				if link {
					text = TextBadCode
				}
				_, _ = m.reply(ctx, client, msg.Chat.ID, text, nil)
			}
			return true
		}
		m.bindUser(ctx, client, msg, code, now)
		return true
	}
	if isCmd && cmd == "bind" {
		_, _ = m.reply(ctx, client, msg.Chat.ID, TextCodeFormat, nil)
		return true
	}
	if !isCmd && utf8.RuneCountInString(strings.TrimSpace(msg.Text)) <= maxCodeTypedLen {
		if code := NormalizeUserCode(msg.Text); code != "" {
			m.bindUser(ctx, client, msg, code, now)
			return true
		}
	}
	accs, err := p.Linked(msg.From.ID)
	if err != nil {
		m.noteErr("load links", err)
		return true
	}
	if len(accs) == 0 {
		switch {
		case isCmd && cmd == "start":
			// Asked on purpose: always answer (a little spacing only).
			if m.noticeAllowed("start", msg.Chat.ID, 5*time.Second, now) {
				_, _ = m.reply(ctx, client, msg.Chat.ID, TextUnbound, nil)
			}
		case isCmd || !adminChat:
			if m.noticeAllowed("unbound", msg.Chat.ID, noticeEvery, now) {
				_, _ = m.reply(ctx, client, msg.Chat.ID, TextUnbound, nil)
			}
		}
		return true
	}
	m.touchSeen(*msg.From, now)
	if !isCmd {
		if adminChat {
			return false // never relay an admin chat to itself
		}
		m.relayToAdmins(ctx, client, msg, accs, now)
		return true
	}
	switch cmd {
	case "start":
		_, _ = m.reply(ctx, client, msg.Chat.ID, StartText(m.greetSummaries(accs, now), now), m.mainButtons())
	case "me":
		m.sendMe(ctx, client, msg.Chat.ID, accs, now)
	case "sub":
		m.sendSubs(ctx, client, msg.Chat.ID, accs)
	case "notify":
		m.handleNotify(ctx, client, msg.Chat.ID, msg.From.ID, arg, now)
	case "unbind":
		_, _ = m.reply(ctx, client, msg.Chat.ID, UnbindAskText(accs), [][]Button{{{Text: "🔓 确定解除", Data: cbUnbind}, {Text: "↩️ 取消", Data: cbCancel}}})
	default:
		_, _ = m.reply(ctx, client, msg.Chat.ID, HelpText(), nil)
	}
	return true
}

// clearBlocked: the user talked to the bot, so a remembered 「已屏蔽机器人」
// no longer holds.
func (m *Manager) clearBlocked(tgUserID int64) {
	if p := m.hooks.Panel; p != nil {
		if err := p.SetBlocked(tgUserID, 0); err != nil {
			m.noteErr("unblock", err)
		}
	}
}

// bindUser: one 授权码 try (already normalized). The limiter is checked
// before the code, so the 6th try of a chat is refused even when right.
func (m *Manager) bindUser(ctx context.Context, client *Client, msg Message, code string, now time.Time) {
	p := m.hooks.Panel
	if !m.codeTryAllowed(msg.Chat.ID, now) {
		if m.noticeAllowed("tries", msg.Chat.ID, time.Minute, now) {
			_, _ = m.reply(ctx, client, msg.Chat.ID, TextTooManyTries, nil)
		}
		return
	}
	acc, ok, err := p.Bind(HashUserCode(code), *msg.From, now)
	if err != nil {
		m.noteErr("bind user", err)
		_, _ = m.reply(ctx, client, msg.Chat.ID, TextBindError, nil)
		return
	}
	if !ok {
		m.noteCodeFail(msg.Chat.ID, now)
		_, _ = m.reply(ctx, client, msg.Chat.ID, TextBadCode, nil)
		return
	}
	m.opt.Logf("[tgbot] panel user %d bound to Telegram", acc.UserID)
	accs, err := p.Linked(msg.From.ID)
	if err != nil || len(accs) == 0 {
		accs = []Account{acc}
	}
	// The account just bound first, then the others of this Telegram.
	ordered := append(make([]Account, 0, len(accs)), acc)
	for _, a := range accs {
		if a.UserID != acc.UserID {
			ordered = append(ordered, a)
		}
	}
	_, _ = m.reply(ctx, client, msg.Chat.ID, WelcomeText(m.greetSummaries(ordered, now), now), m.mainButtons())
}

// notifyState: 接收通知 of a Telegram user (true = on).
func (m *Manager) notifyState(tgUserID int64) (on bool, blocked bool, err error) {
	_, pr, err := m.hooks.Panel.Recipient(tgUserID, nil)
	if err != nil {
		return false, false, err
	}
	return !pr.NotifyOff, pr.BlockedAt > 0, nil
}

// handleNotify: /notify on|off|status (no argument = status) + a button.
func (m *Manager) handleNotify(ctx context.Context, client *Client, chat, tgUserID int64, arg string, now time.Time) {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "on", "开", "开启", "打开":
		if err := m.hooks.Panel.SetNotify(tgUserID, true, now); err != nil {
			m.noteErr("notify", err)
			_, _ = m.reply(ctx, client, chat, TextSetFailed, nil)
			return
		}
	case "off", "关", "关闭":
		if err := m.hooks.Panel.SetNotify(tgUserID, false, now); err != nil {
			m.noteErr("notify", err)
			_, _ = m.reply(ctx, client, chat, TextSetFailed, nil)
			return
		}
	case "", "status", "状态":
	default:
		_, _ = m.reply(ctx, client, chat, TextNotifyUsage, nil)
		return
	}
	on, _, err := m.notifyState(tgUserID)
	if err != nil {
		m.noteErr("notify", err)
		_, _ = m.reply(ctx, client, chat, TextReadFailed, nil)
		return
	}
	_, _ = m.reply(ctx, client, chat, NotifyText(on), notifyButtons(on))
}

func notifyButtons(on bool) [][]Button {
	if on {
		return [][]Button{{{Text: "🔕 关闭通知", Data: cbNotifyOff}}}
	}
	return [][]Button{{{Text: "🔔 开启通知", Data: cbNotifyOn}}}
}

// greetSummaries (plan 442): the Summary of every linked account for the
// /start greeting — the same one read per account /me does. A failed read
// keeps the account (name, 停用 / 到期 from the link) without flow, so the
// greeting and the buttons always go out.
func (m *Manager) greetSummaries(accs []Account, now time.Time) []Summary {
	p := m.hooks.Panel
	out := make([]Summary, 0, len(accs))
	for _, a := range accs {
		s, err := p.Summary(a.UserID, now)
		if err != nil {
			m.noteErr("summary", err)
			s = Summary{Account: a}
		}
		out = append(out, s)
	}
	return out
}

// shortBody (round 3): the 2-line block of every linked account (/me).
func (m *Manager) shortBody(accs []Account, now time.Time) string {
	p := m.hooks.Panel
	blocks := make([]string, 0, len(accs))
	for _, a := range accs {
		s, err := p.Summary(a.UserID, now)
		if err != nil {
			m.noteErr("summary", err)
			blocks = append(blocks, "👤 "+Bold(EscLine(a.Name, 40))+"\n"+TextReadFailed)
			continue
		}
		blocks = append(blocks, MeText(s, now))
	}
	return joinShort(blocks)
}

func (m *Manager) sendMe(ctx context.Context, client *Client, chat int64, accs []Account, now time.Time) {
	_, _ = m.reply(ctx, client, chat, m.shortBody(accs, now), m.mainButtons())
}

func (m *Manager) sendSubs(ctx context.Context, client *Client, chat int64, accs []Account) {
	p := m.hooks.Panel
	m.mu.Lock()
	origin := m.webapp.Origin()
	m.mu.Unlock()
	blocks := make([]string, 0, len(accs))
	links := 0
	for _, a := range accs {
		subs, enabled, err := p.Subscriptions(a.UserID, origin)
		if err != nil {
			m.noteErr("subscriptions", err)
			blocks = append(blocks, "📎 "+Bold(EscLine(a.Name, 40))+"\n"+TextReadFailed)
			continue
		}
		if !enabled {
			_, _ = m.reply(ctx, client, chat, TextSubOff, nil)
			return
		}
		links += len(subs)
		blocks = append(blocks, SubText(a, subs, len(accs) > 1))
	}
	text := joinAccounts(blocks)
	if links > 0 {
		text += "\n\n" + SubCopyHint
	}
	_, _ = m.reply(ctx, client, chat, text, nil)
}

// handlePanelCallback: the /unbind confirmation buttons (the presser's own
// private chat only).
func (m *Manager) handlePanelCallback(ctx context.Context, client *Client, cq CallbackQuery) {
	cctx, cancel := context.WithTimeout(ctx, 2*m.opt.CallTimeout)
	defer cancel()
	if cq.Message == nil || cq.Message.Chat.Type != "private" || cq.Message.Chat.ID != cq.From.ID || !m.panelOn() {
		_ = client.AnswerCallback(cctx, cq.ID, "这个按钮已失效")
		return
	}
	m.clearBlocked(cq.From.ID)
	switch cq.Data {
	case cbContact:
		m.contactCallback(ctx, client, cq)
	case cbMe, cbSub, cbNotify:
		// Plan 419 quick buttons: the same answer as the command, as a new
		// message in this chat.
		accs, err := m.hooks.Panel.Linked(cq.From.ID)
		if err != nil || len(accs) == 0 {
			_ = client.AnswerCallback(cctx, cq.ID, "还没有绑定面板账号")
			return
		}
		_ = client.AnswerCallback(cctx, cq.ID, "")
		chat, now := cq.Message.Chat.ID, m.opt.Now()
		switch cq.Data {
		case cbMe:
			m.sendMe(ctx, client, chat, accs, now)
		case cbSub:
			m.sendSubs(ctx, client, chat, accs)
		default:
			m.handleNotify(ctx, client, chat, cq.From.ID, "", now)
		}
	case cbNotifyOn, cbNotifyOff:
		accs, err := m.hooks.Panel.Linked(cq.From.ID)
		if err != nil || len(accs) == 0 {
			_ = client.AnswerCallback(cctx, cq.ID, "还没有绑定面板账号")
			return
		}
		on := cq.Data == cbNotifyOn
		if err := m.hooks.Panel.SetNotify(cq.From.ID, on, m.opt.Now()); err != nil {
			m.noteErr("notify", err)
			_ = client.AnswerCallback(cctx, cq.ID, "设置失败，请稍后再试")
			return
		}
		_ = client.EditHTML(cctx, cq.Message.Chat.ID, cq.Message.MessageID, NotifyText(on), notifyButtons(on))
		if on {
			_ = client.AnswerCallback(cctx, cq.ID, "已开启通知")
		} else {
			_ = client.AnswerCallback(cctx, cq.ID, "已关闭通知")
		}
	case cbUnbind:
		n, err := m.hooks.Panel.UnbindTG(cq.From.ID)
		if err != nil {
			m.noteErr("unbind user", err)
			_ = client.AnswerCallback(cctx, cq.ID, "解除失败，请稍后再试")
			return
		}
		_ = client.EditHTML(cctx, cq.Message.Chat.ID, cq.Message.MessageID, TextUnbindDone, nil)
		_ = client.AnswerCallback(cctx, cq.ID, "已解除")
		m.opt.Logf("[tgbot] Telegram user unbound itself (%d accounts)", n)
	default:
		_ = client.EditHTML(cctx, cq.Message.Chat.ID, cq.Message.MessageID, TextUnbindCancel, nil)
		_ = client.AnswerCallback(cctx, cq.ID, "")
	}
}

// contactCallback (plan 442 r2): 💬 联系管理员 → one short hint in this chat
// that a message typed here goes to the admins. Unbound → the same toast as
// the other quick buttons; no admin chat to relay to → TextNoAdmin; the chat
// is itself an admin chat (its messages are never relayed) → a toast only.
// Repeated taps within contactEvery only stop the spinner.
func (m *Manager) contactCallback(ctx context.Context, client *Client, cq CallbackQuery) {
	cctx, cancel := context.WithTimeout(ctx, 2*m.opt.CallTimeout)
	defer cancel()
	accs, err := m.hooks.Panel.Linked(cq.From.ID)
	if err != nil || len(accs) == 0 {
		_ = client.AnswerCallback(cctx, cq.ID, "还没有绑定面板账号")
		return
	}
	chat, now := cq.Message.Chat.ID, m.opt.Now()
	m.mu.Lock()
	adminChat := m.chats[chat]
	m.mu.Unlock()
	if adminChat {
		_ = client.AnswerCallback(cctx, cq.ID, "你就是管理员：这里发的消息不会转发（用户点这个按钮会看到转发说明）")
		return
	}
	_ = client.AnswerCallback(cctx, cq.ID, "")
	if !m.noticeAllowed("contact", chat, contactEvery, now) {
		return
	}
	text := TextContact
	if !m.relayTargets(chat) {
		text = TextNoAdmin
	}
	_, _ = m.reply(ctx, client, chat, text, nil)
}

// relayTargets: an admin chat other than chat exists (a relay could go out).
// A failed read counts as yes — the relay itself then tells the user.
func (m *Manager) relayTargets(chat int64) bool {
	chats, err := m.store.TGBotListChats()
	if err != nil {
		m.noteErr("relay", err)
		return true
	}
	for _, c := range chats {
		if c.ChatID != chat {
			return true
		}
	}
	return false
}

// relayable: message kinds copied to the admins.
func relayKind(msg Message) (ok, captionable bool) {
	switch {
	case len(msg.Photo) > 0, len(msg.Document) > 0, len(msg.Video) > 0, len(msg.Audio) > 0, len(msg.Voice) > 0, len(msg.Animation) > 0:
		return true, true
	case len(msg.Sticker) > 0, len(msg.VideoNote) > 0:
		return true, false
	case strings.TrimSpace(msg.Text) != "":
		return true, false
	}
	return false, false
}

// RelayHeader: 「💬 来自 usb、usb2（@name）」; an expired / 停用 account
// is marked for the admin: 「usb（已过期）」.
func RelayHeader(accs []Account, tg User, now time.Time) string {
	who := "@" + tg.Username
	if tg.Username == "" {
		who = oneLine(tg.DisplayName(), 40)
	}
	names := make([]string, 0, len(accs))
	for _, a := range accs {
		n := oneLine(a.Name, 40)
		switch {
		case a.Status == 0:
			n += "（已停用）"
		case a.ExpTime > 0 && a.ExpTime <= now.UnixMilli():
			n += "（已过期）"
		}
		names = append(names, n)
	}
	return "💬 来自 " + strings.Join(names, "、") + "（" + who + "）"
}

func (m *Manager) relayToAdmins(ctx context.Context, client *Client, msg Message, accs []Account, now time.Time) {
	ok, captionable := relayKind(msg)
	if !ok {
		return
	}
	if !m.relayAllowed(msg.From.ID, now) {
		if m.noticeAllowed("toomany", msg.Chat.ID, noticeEvery, now) {
			_, _ = m.reply(ctx, client, msg.Chat.ID, TextTooMany, nil)
		}
		return
	}
	chats, err := m.store.TGBotListChats()
	if err != nil {
		m.noteErr("relay", err)
		return
	}
	header := RelayHeader(accs, *msg.From, now)
	p := m.hooks.Panel
	delivered := 0
	for i, c := range chats {
		if c.ChatID == msg.Chat.ID {
			continue
		}
		if i > 0 && !sleepCtx(ctx, m.opt.SendGap/4) {
			return
		}
		cctx, cancel := context.WithTimeout(ctx, m.opt.CallTimeout)
		var ids []int64
		var err error
		switch {
		case captionable:
			caption := header
			if strings.TrimSpace(msg.Caption) != "" {
				caption += "\n" + msg.Caption
			}
			caption = truncRunes(caption, maxCaptionRunes)
			var id int64
			id, err = client.CopyMessage(cctx, c.ChatID, msg.Chat.ID, msg.MessageID, &caption, 0)
			ids = append(ids, id)
		case len(msg.Sticker) == 0 && len(msg.VideoNote) == 0:
			// Plain text: one message, header + text.
			var id int64
			id, err = client.SendMessage(cctx, c.ChatID, truncRunes(header+"\n"+msg.Text, maxMessageRunes), nil)
			ids = append(ids, id)
		default:
			// Stickers / video notes cannot carry a caption: header first.
			var hid, id int64
			hid, err = client.SendMessage(cctx, c.ChatID, header, nil)
			if err == nil {
				ids = append(ids, hid)
				id, err = client.CopyMessage(cctx, c.ChatID, msg.Chat.ID, msg.MessageID, nil, hid)
				ids = append(ids, id)
			}
		}
		cancel()
		if err != nil {
			m.noteErr("relay", err)
			continue
		}
		delivered++
		m.mu.Lock()
		m.stats.Relayed++
		m.mu.Unlock()
		for _, id := range ids {
			if id <= 0 {
				continue
			}
			if err := p.RelaySave(c.ChatID, id, msg.From.ID, now); err != nil {
				m.noteErr("save relay", err)
			}
		}
	}
	cctx, cancel := context.WithTimeout(ctx, m.opt.CallTimeout)
	defer cancel()
	if delivered == 0 {
		if m.noticeAllowed("noadmin", msg.Chat.ID, noticeEvery, now) {
			_, _ = client.SendHTML(cctx, msg.Chat.ID, TextNoAdmin, nil)
		}
		return
	}
	// A small 👌 on the user's message = 「已转给管理员」.
	_ = client.React(cctx, msg.Chat.ID, msg.MessageID, "👌")
}

// handleAdminReply: a Telegram reply in an admin chat to a relayed message
// goes back to that user. false = not a reply to a relayed message.
func (m *Manager) handleAdminReply(ctx context.Context, client *Client, msg Message) bool {
	if msg.ReplyTo == nil || msg.From == nil || msg.From.IsBot || !m.panelOn() {
		return false
	}
	m.mu.Lock()
	admin := m.chats[msg.Chat.ID]
	m.mu.Unlock()
	if !admin {
		return false
	}
	p := m.hooks.Panel
	tgUser, found, err := p.RelayFind(msg.Chat.ID, msg.ReplyTo.MessageID)
	if err != nil {
		m.noteErr("relay lookup", err)
		return true
	}
	if !found {
		return false
	}
	cctx, cancel := context.WithTimeout(ctx, 2*m.opt.CallTimeout)
	defer cancel()
	// A 1-to-1 answer: only while he is still bound and not 停用 (the same
	// CheckSend as every other send; 接收通知 / expiry do not matter here).
	reason := SkipUnbound
	if tgUser != 0 {
		accs, pr, err := p.Recipient(tgUser, nil)
		if err != nil {
			m.noteErr("relay reply", err)
			_, _ = client.SendMessage(cctx, msg.Chat.ID, "没有发出去：暂时读不到用户，请稍后再试", nil)
			return true
		}
		reason = CheckSend(accs, pr, SendReply, m.opt.Now())
	}
	if reason != "" {
		text := TextReplyGone
		if reason == SkipDisabled {
			text = TextReplyDisabled
		}
		_, _ = client.SendMessage(cctx, msg.Chat.ID, text, nil)
		return true
	}
	if _, err := client.CopyMessage(cctx, tgUser, msg.Chat.ID, msg.MessageID, nil, 0); err != nil {
		if IsBlockedErr(err) {
			if e := p.SetBlocked(tgUser, m.opt.Now().UnixMilli()); e != nil {
				m.noteErr("blocked", e)
			}
		}
		m.noteErr("relay reply", err)
		_, _ = client.SendMessage(cctx, msg.Chat.ID, "没有发出去："+SendFailReason(err, m.redact), nil)
		return true
	}
	m.mu.Lock()
	m.stats.Relayed++
	m.mu.Unlock()
	if err := client.React(cctx, msg.Chat.ID, msg.MessageID, "👌"); err != nil {
		_, _ = client.SendMessage(cctx, msg.Chat.ID, "已发送", nil)
	}
	return true
}

// SendFailReason: a short 简体 reason for a failed send to a user.
func SendFailReason(err error, redact func(string) string) string {
	var ae *APIError
	if errors.As(err, &ae) {
		d := strings.ToLower(ae.Desc)
		switch {
		case strings.Contains(d, "blocked"):
			return "对方已屏蔽机器人"
		case strings.Contains(d, "deactivated"):
			return "对方的 Telegram 账号已注销"
		case strings.Contains(d, "chat not found"), strings.Contains(d, "user not found"):
			return "对方还没有和机器人说过话"
		case ae.RetryAfter > 0:
			return "Telegram 限流，稍后再试"
		}
		if redact != nil {
			return oneLine(redact(ae.Error()), 120)
		}
		return oneLine(ae.Error(), 120)
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "连接 Telegram 超时"
	}
	return "连接 Telegram 失败"
}

// IsBlockedErr: Telegram refused because the user blocked the bot.
func IsBlockedErr(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && strings.Contains(strings.ToLower(ae.Desc), "blocked")
}

// ─── texts ───────────────────────────────────────────────────────────

// ─── 发送通知 ────────────────────────────────────────────────────────

// BroadcastTarget is one Telegram user (one message even with several
// linked accounts) and the panel accounts the notice was addressed to.
type BroadcastTarget struct {
	TGUserID int64
	UserIDs  []int64 // nil = every account linked to him
}

// BroadcastResult is the outcome for one target: sent (OK), skipped by
// CheckSend right before the send (Skipped + Error = reason) or failed.
type BroadcastResult struct {
	OK      bool
	Skipped bool
	Error   string
	At      int64
}

// ErrNoPanel: the Mini App switch is off.
var ErrNoPanel = errors.New("TG 面板没有打开")

// CheckRecipient runs CheckSend on fresh data for one Telegram user: ""
// = may send. Used by the 发送通知 preview, every broadcast send and any
// automatic user notice.
func (m *Manager) CheckRecipient(tgUserID int64, userIDs []int64, pol SendPolicy) (string, error) {
	p := m.hooks.Panel
	if p == nil {
		return "", ErrNoPanel
	}
	accs, pr, err := p.Recipient(tgUserID, userIDs)
	if err != nil {
		return "", err
	}
	return CheckSend(accs, pr, pol, m.opt.Now()), nil
}

// Broadcast sends text (+ an optional photo, uploaded once and then re-sent
// by file id) to the targets one by one. Right before EACH send the target
// is checked again with CheckSend (pol): a user deleted, unbound, 停用,
// expired, with 接收通知 off or known to block the bot meanwhile is skipped.
// SendGap between sends, a 429 retry_after is honoured (≤ 60 s, two
// retries), a blocked bot / unknown chat fails that target only (blocked is
// remembered). onResult is called after every target.
func (m *Manager) Broadcast(ctx context.Context, targets []BroadcastTarget, text string, photo *Photo, pol SendPolicy, onResult func(i int, r BroadcastResult)) error {
	m.Reconcile()
	m.mu.Lock()
	token := m.token
	on := m.panelOnLocked()
	m.mu.Unlock()
	if token == "" {
		return ErrNoToken
	}
	if !on {
		return ErrNoPanel
	}
	if pol == SendReply {
		pol = SendNotice // a broadcast is never a reply
	}
	client := NewClient(m.opt.APIBase, token, m.opt.HTTPClient)
	buttons := m.openButton()
	text = truncRunes(strings.TrimSpace(text), maxMessageRunes)
	var ph Photo
	if photo != nil {
		ph = *photo
	}
	sendOne := func(chat int64) error {
		cctx, cancel := context.WithTimeout(ctx, 4*m.opt.CallTimeout)
		defer cancel()
		if photo == nil {
			_, err := client.SendMessage(cctx, chat, text, buttons)
			return err
		}
		caption := ""
		if utf8.RuneCountInString(text) <= maxCaptionRunes {
			caption = text
		}
		pbtn := buttons
		if caption == "" {
			pbtn = nil
		}
		_, fileID, err := client.SendPhoto(cctx, chat, ph, caption, pbtn)
		if err != nil {
			return err
		}
		if fileID != "" && ph.FileID == "" {
			ph.FileID, ph.Data = fileID, nil
		}
		if caption == "" && text != "" {
			if !sleepCtx(ctx, m.opt.SendGap) {
				return ctx.Err()
			}
			_, err = client.SendMessage(cctx, chat, text, buttons)
		}
		return err
	}
	var lastSend time.Time // real time: SendGap counts from the last send
	for i, t := range targets {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !lastSend.IsZero() {
			if wait := m.opt.SendGap - time.Since(lastSend); wait > 0 && !sleepCtx(ctx, wait) {
				return ctx.Err()
			}
		}
		// Checked again right before this single send.
		reason, err := m.CheckRecipient(t.TGUserID, t.UserIDs, pol)
		if err != nil || reason != "" {
			r := BroadcastResult{Skipped: err == nil, Error: reason, At: m.opt.Now().UnixMilli()}
			if err != nil {
				m.noteErr("broadcast check", err)
				r.Error = "读取用户失败"
			}
			if onResult != nil {
				onResult(i, r)
			}
			continue
		}
		for attempt := 0; ; attempt++ {
			err = sendOne(t.TGUserID)
			if err == nil || ctx.Err() != nil {
				break
			}
			ra := RetryAfter(err)
			if ra > 0 && ra <= broadcastMaxWait && attempt < 2 {
				if !sleepCtx(ctx, ra) {
					return ctx.Err()
				}
				continue
			}
			if ra == 0 && !IsPermanent(err) && !Unauthorized(err) && attempt < 1 {
				if !sleepCtx(ctx, 3*m.opt.SendGap) {
					return ctx.Err()
				}
				continue
			}
			break
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		lastSend = time.Now()
		r := BroadcastResult{OK: err == nil, At: m.opt.Now().UnixMilli()}
		if err != nil {
			r.Error = SendFailReason(err, m.redact)
			if IsBlockedErr(err) {
				// Remembered: skipped (已屏蔽机器人) until he writes again.
				if e := m.hooks.Panel.SetBlocked(t.TGUserID, r.At); e != nil {
					m.noteErr("blocked", e)
				}
			}
		} else {
			m.mu.Lock()
			m.stats.Sends++
			m.mu.Unlock()
		}
		if onResult != nil {
			onResult(i, r)
		}
	}
	return nil
}

// ─── menu button + commands sync ─────────────────────────────────────

// syncMenu tells Telegram the menu button / commands of the current switch
// state; the result is stored (Synced) so it happens once per change.
func (m *Manager) syncMenu(ctx context.Context, client *Client) error {
	m.syncMu.Lock()
	defer m.syncMu.Unlock()
	m.mu.Lock()
	w := m.webapp
	m.mu.Unlock()
	if w.InSync() {
		return nil
	}
	want := w.Want()
	cctx, cancel := context.WithTimeout(ctx, 2*m.opt.CallTimeout)
	defer cancel()
	var err error
	if w.Enabled && w.URL != "" {
		if err = client.SetMenuWebApp(cctx, MenuText, w.URL); err == nil {
			err = client.SetPrivateCommands(cctx, PrivateCommands)
		}
	} else {
		if err = client.ResetMenu(cctx); err == nil {
			err = client.DeletePrivateCommands(cctx)
		}
	}
	now := m.opt.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		m.menuErr = "设置菜单按钮失败：" + oneLine(Redact(err.Error(), m.token), 160)
		m.menuBackoff = nextBackoff(m.menuBackoff, m.opt.BackoffMin, m.opt.BackoffMax)
		m.menuRetryAt = now.Add(m.menuBackoff)
		return err
	}
	m.menuErr, m.menuBackoff, m.menuRetryAt = "", 0, time.Time{}
	// Only record it when the setting did not change meanwhile.
	if m.webapp.Want() == want {
		m.webapp.Synced = want
		if err := m.store.UpsertConfig(KeyWebApp, m.webapp.JSON(), now.UnixMilli()); err != nil {
			m.menuErr = "保存菜单状态失败"
		}
	}
	return nil
}

// maybeSyncMenu: in the poll loop, retry a failed sync with back-off.
func (m *Manager) maybeSyncMenu(ctx context.Context, client *Client, now time.Time) {
	m.mu.Lock()
	need := !m.webapp.InSync() && !now.Before(m.menuRetryAt)
	m.mu.Unlock()
	if need {
		if err := m.syncMenu(ctx, client); err != nil {
			m.noteErr("menu", err)
		}
	}
}

// maybePrune: relay rows > 30 days and expired bind codes, every 6 h.
func (m *Manager) maybePrune(now time.Time) {
	p := m.hooks.Panel
	if p == nil {
		return
	}
	m.mu.Lock()
	due := now.Sub(m.prunedAt) >= pruneEvery
	if due {
		m.prunedAt = now
	}
	m.mu.Unlock()
	if due {
		p.Prune(now)
	}
}

// SaveWebApp stores the Mini App switch / URL and tells Telegram at once
// (menu button + commands); a failed call is retried by the poll loop. The
// returned error is only about saving; the Telegram result is in Status.
func (m *Manager) SaveWebApp(ctx context.Context, enabled bool, rawURL string) (WebApp, error) {
	cfg, err := m.store.GetConfigsByNames([]string{KeyWebApp, KeyToken})
	if err != nil {
		return WebApp{}, err
	}
	w := ParseWebApp(cfg[KeyWebApp])
	if strings.TrimSpace(rawURL) != "" {
		u, err := NormalizeWebAppURL(rawURL)
		if err != nil {
			return w, err
		}
		w.URL = u
	}
	if enabled {
		if strings.TrimSpace(cfg[KeyToken]) == "" {
			return w, ErrNoToken
		}
		if w.URL == "" {
			return w, ErrWebAppURL
		}
	}
	w.Enabled = enabled
	if err := m.store.UpsertConfig(KeyWebApp, w.JSON(), m.opt.Now().UnixMilli()); err != nil {
		return w, err
	}
	m.mu.Lock()
	m.menuRetryAt, m.menuBackoff = time.Time{}, 0
	m.mu.Unlock()
	m.Reconcile()
	m.mu.Lock()
	token := m.token
	m.mu.Unlock()
	if token != "" {
		_ = m.syncMenu(ctx, NewClient(m.opt.APIBase, token, m.opt.HTTPClient))
	}
	m.mu.Lock()
	w = m.webapp
	m.mu.Unlock()
	return w, nil
}

// VerifyWebApp checks Mini App initData with the bot token (switch must be
// on). Local only.
func (m *Manager) VerifyWebApp(initData string) (WebAppUser, error) {
	m.Reconcile()
	m.mu.Lock()
	token, on := m.token, m.panelOnLocked()
	now := m.opt.Now()
	m.mu.Unlock()
	if !on || token == "" {
		return WebAppUser{}, ErrNoPanel
	}
	return VerifyInitData(token, initData, now)
}

// WebAppState: the switch as stored + Telegram sync state.
type WebAppState struct {
	Enabled   bool   `json:"enabled"`
	URL       string `json:"url"`
	Synced    bool   `json:"synced"`
	SyncError string `json:"syncError,omitempty"`
}

// PanelEnabled reports whether the Mini App switch is on (with a token).
func (m *Manager) PanelEnabled() bool {
	m.Reconcile()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.token != "" && m.panelOnLocked()
}

// WebAppURL: the Mini App URL ("" when unset).
func (m *Manager) WebAppURL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.webapp.URL
}

// BotUsername: the bot's @username from getMe.
func (m *Manager) BotUsername() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.profile.Username
}
