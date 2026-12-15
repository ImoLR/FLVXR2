package tgbot

// Plan 417 「TG 面板」 on the bot side: user binding (/start u_<code>), quick
// commands (/start /me /sub /help /unbind), the two-way relay (user → admin
// chats, an admin's Telegram reply → the user) and 「发送通知」. Everything
// here only runs while the Mini App switch is on; with it off the bot
// behaves exactly as before plan 417.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go-backend/internal/renewal"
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
	RelayFind(adminChat, adminMsg int64) (int64, error)
	// Prune drops relay rows older than 30 days and expired bind codes.
	Prune(now time.Time)
}

// Account is one panel user bound to a Telegram user.
type Account struct {
	UserID  int64
	Name    string
	RoleID  int
	Status  int
	ExpTime int64 // ms, 0 = 永久
}

// Summary is what /me shows for one account.
type Summary struct {
	Account
	FlowGB    int64 // 99999 = 无限制
	UsedBytes int64
	ResetDay  int // day of month, 0 = 不归零
	Forwards  int64
	Landings  int64
}

// Sub is one subscription link.
type Sub struct {
	Name string
	URL  string
}

// Limits of the bot-side panel features.
const (
	relayKeep        = 30 * 24 * time.Hour
	noticeEvery      = 10 * time.Minute // 「请先绑定」 etc. per chat
	relayWindow      = 10 * time.Minute
	relayPerWindow   = 20 // relayed messages per Telegram user and window
	seenEvery        = 5 * time.Minute
	pruneEvery       = 6 * time.Hour
	maxNoticeKeys    = 4000
	maxMessageRunes  = 3800
	maxCaptionRunes  = 1000
	broadcastMaxWait = 60 * time.Second // longest 429 retry_after honoured
)

// Texts (简体).
const (
	TextUnbound   = "请先绑定：找管理员要绑定链接"
	TextBadCode   = "链接无效或已过期，请找管理员重新要一个"
	TextTooMany   = "消息太多了，请稍后再发"
	TextNoAdmin   = "管理员暂时收不到消息，请直接联系管理员"
	TextBindError = "绑定失败，请稍后再试"
)

// PrivateCommands is the command menu of private chats while the switch is on.
var PrivateCommands = []BotCommand{
	{Command: "start", Description: "打开面板"},
	{Command: "me", Description: "已用流量和到期时间"},
	{Command: "sub", Description: "我的订阅链接"},
	{Command: "help", Description: "帮助"},
}

// callback data of the /unbind confirmation (own chat only).
const (
	cbUnbind = "tgp:unbind"
	cbCancel = "tgp:cancel"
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

// openButton: the inline 「打开面板」 Mini App button.
func (m *Manager) openButton() [][]Button {
	m.mu.Lock()
	u := m.webapp.URL
	m.mu.Unlock()
	if u == "" {
		return nil
	}
	return [][]Button{{{Text: MenuText, WebApp: &WebAppInfo{URL: u}}}}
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
		arg = fields[1]
	}
	return strings.ToLower(c), arg, true, false
}

func (m *Manager) reply(ctx context.Context, client *Client, chat int64, text string, buttons [][]Button) (int64, error) {
	cctx, cancel := context.WithTimeout(ctx, m.opt.CallTimeout)
	defer cancel()
	id, err := client.SendMessage(cctx, chat, text, buttons)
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
	cmd, arg, isCmd, forOther := parseCommand(msg.Text, username)
	if forOther {
		return true
	}
	if isCmd && cmd == "start" && arg != "" && !strings.HasPrefix(arg, UserCodePrefix) {
		return false // admin chat bind code
	}
	if isCmd && cmd == "start" && arg != "" {
		m.bindUser(ctx, client, msg, strings.TrimPrefix(arg, UserCodePrefix), now)
		return true
	}
	accs, err := p.Linked(msg.From.ID)
	if err != nil {
		m.noteErr("load links", err)
		return true
	}
	if len(accs) == 0 {
		if isCmd || !adminChat {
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
		_, _ = m.reply(ctx, client, msg.Chat.ID, StartText(accs), m.openButton())
	case "me":
		m.sendMe(ctx, client, msg.Chat.ID, accs, now)
	case "sub":
		m.sendSubs(ctx, client, msg.Chat.ID, accs)
	case "unbind":
		_, _ = m.reply(ctx, client, msg.Chat.ID, UnbindAskText(accs), [][]Button{{{Text: "确定解除", Data: cbUnbind}, {Text: "取消", Data: cbCancel}}})
	default:
		_, _ = m.reply(ctx, client, msg.Chat.ID, HelpText(), nil)
	}
	return true
}

func (m *Manager) bindUser(ctx context.Context, client *Client, msg Message, code string, now time.Time) {
	p := m.hooks.Panel
	hash := HashUserCode(code)
	if hash == "" {
		if m.noticeAllowed("badcode", msg.Chat.ID, 10*time.Second, now) {
			_, _ = m.reply(ctx, client, msg.Chat.ID, TextBadCode, nil)
		}
		return
	}
	acc, ok, err := p.Bind(hash, *msg.From, now)
	if err != nil {
		m.noteErr("bind user", err)
		_, _ = m.reply(ctx, client, msg.Chat.ID, TextBindError, nil)
		return
	}
	if !ok {
		if m.noticeAllowed("badcode", msg.Chat.ID, 10*time.Second, now) {
			_, _ = m.reply(ctx, client, msg.Chat.ID, TextBadCode, nil)
		}
		return
	}
	m.opt.Logf("[tgbot] panel user %d bound to Telegram", acc.UserID)
	accs, err := p.Linked(msg.From.ID)
	if err != nil || len(accs) == 0 {
		accs = []Account{acc}
	}
	_, _ = m.reply(ctx, client, msg.Chat.ID, WelcomeText(acc, accs), m.openButton())
}

func (m *Manager) sendMe(ctx context.Context, client *Client, chat int64, accs []Account, now time.Time) {
	p := m.hooks.Panel
	blocks := make([]string, 0, len(accs))
	for _, a := range accs {
		s, err := p.Summary(a.UserID, now)
		if err != nil {
			m.noteErr("summary", err)
			blocks = append(blocks, "👤 "+oneLine(a.Name, 40)+"\n暂时读不到，请稍后再试")
			continue
		}
		blocks = append(blocks, MeText(s, now))
	}
	_, _ = m.reply(ctx, client, chat, truncRunes(strings.Join(blocks, "\n\n"), maxMessageRunes), m.openButton())
}

func (m *Manager) sendSubs(ctx context.Context, client *Client, chat int64, accs []Account) {
	p := m.hooks.Panel
	m.mu.Lock()
	origin := m.webapp.Origin()
	m.mu.Unlock()
	blocks := make([]string, 0, len(accs))
	for _, a := range accs {
		subs, enabled, err := p.Subscriptions(a.UserID, origin)
		if err != nil {
			m.noteErr("subscriptions", err)
			blocks = append(blocks, "📎 "+oneLine(a.Name, 40)+"\n暂时读不到，请稍后再试")
			continue
		}
		if !enabled {
			_, _ = m.reply(ctx, client, chat, "订阅功能已关闭", nil)
			return
		}
		blocks = append(blocks, SubText(a, subs, len(accs) > 1))
	}
	_, _ = m.reply(ctx, client, chat, truncRunes(strings.Join(blocks, "\n\n"), maxMessageRunes), nil)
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
	switch cq.Data {
	case cbUnbind:
		n, err := m.hooks.Panel.UnbindTG(cq.From.ID)
		if err != nil {
			m.noteErr("unbind user", err)
			_ = client.AnswerCallback(cctx, cq.ID, "解除失败，请稍后再试")
			return
		}
		_ = client.EditMessage(cctx, cq.Message.Chat.ID, cq.Message.MessageID, "已解除绑定。以后要用请找管理员重新要绑定链接。", nil)
		_ = client.AnswerCallback(cctx, cq.ID, "已解除")
		m.opt.Logf("[tgbot] Telegram user unbound itself (%d accounts)", n)
	default:
		_ = client.EditMessage(cctx, cq.Message.Chat.ID, cq.Message.MessageID, "已取消，绑定不变。", nil)
		_ = client.AnswerCallback(cctx, cq.ID, "")
	}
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

// RelayHeader: 「💬 来自 usb、usb2（@name）」.
func RelayHeader(accs []Account, tg User) string {
	who := "@" + tg.Username
	if tg.Username == "" {
		who = oneLine(tg.DisplayName(), 40)
	}
	return "💬 来自 " + accountNames(accs) + "（" + who + "）"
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
	header := RelayHeader(accs, *msg.From)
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
			_, _ = client.SendMessage(cctx, msg.Chat.ID, TextNoAdmin, nil)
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
	tgUser, err := m.hooks.Panel.RelayFind(msg.Chat.ID, msg.ReplyTo.MessageID)
	if err != nil {
		m.noteErr("relay lookup", err)
		return true
	}
	if tgUser == 0 {
		return false
	}
	cctx, cancel := context.WithTimeout(ctx, 2*m.opt.CallTimeout)
	defer cancel()
	if _, err := client.CopyMessage(cctx, tgUser, msg.Chat.ID, msg.MessageID, nil, 0); err != nil {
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

// ─── texts ───────────────────────────────────────────────────────────

// WelcomeText: after a successful /start u_<code>.
func WelcomeText(acc Account, accs []Account) string {
	var b strings.Builder
	b.WriteString("✅ 绑定好了：" + oneLine(acc.Name, 40))
	if len(accs) > 1 {
		b.WriteString(fmt.Sprintf("（这个 Telegram 现在绑定了 %d 个账号：%s）", len(accs), accountNames(accs)))
	}
	b.WriteString("\n以后点下面的「打开面板」，或聊天框旁边的「打开面板」按钮，就能直接在 Telegram 里用面板。")
	b.WriteString("\n\n/me 看流量和到期 · /sub 订阅链接 · /help 帮助")
	return b.String()
}

// StartText: /start of a bound user.
func StartText(accs []Account) string {
	return "👋 " + accountNames(accs) + "，点下面的「打开面板」就能在 Telegram 里用面板。\n\n/me 看流量和到期 · /sub 订阅链接 · /help 帮助"
}

// HelpText: /help of a bound user.
func HelpText() string {
	return "可用命令：\n/me — 已用流量、到期时间\n/sub — 我的订阅链接\n/unbind — 解除 Telegram 绑定\n\n直接发文字、图片或文件给我，会转给管理员；管理员的回复也会发到这里。"
}

// UnbindAskText: the /unbind confirmation.
func UnbindAskText(accs []Account) string {
	return "确定要解除这个 Telegram 和面板账号（" + accountNames(accs) + "）的绑定吗？解除后要找管理员重新要绑定链接。"
}

func gbText(bytes int64) string {
	gb := float64(bytes) / (1024 * 1024 * 1024)
	return strconv.FormatFloat(gb, 'f', 2, 64) + " GB"
}

// MeText: one account's /me block.
func MeText(s Summary, now time.Time) string {
	var b strings.Builder
	b.WriteString("👤 " + oneLine(s.Name, 40))
	if s.Status == 0 {
		b.WriteString("（已停用）")
	}
	b.WriteString("\n已用 " + gbText(s.UsedBytes) + " / ")
	if s.FlowGB == 99999 {
		b.WriteString("无限制")
	} else {
		b.WriteString(strconv.FormatInt(s.FlowGB, 10) + " GB")
		if s.FlowGB > 0 {
			pct := float64(s.UsedBytes) / (float64(s.FlowGB) * 1024 * 1024 * 1024) * 100
			b.WriteString("（" + strconv.FormatFloat(pct, 'f', 1, 64) + "%）")
		}
	}
	b.WriteString("\n到期：")
	if s.ExpTime <= 0 {
		b.WriteString("永久")
	} else {
		b.WriteString(time.UnixMilli(s.ExpTime).In(renewal.Zone).Format("2006-01-02"))
		if s.ExpTime < now.UnixMilli() {
			b.WriteString("（已过期）")
		}
	}
	b.WriteString("\n重置日：")
	if s.ResetDay <= 0 {
		b.WriteString("不归零")
	} else {
		b.WriteString("每月 " + strconv.Itoa(s.ResetDay) + " 号")
	}
	b.WriteString(fmt.Sprintf("\n转发规则：%d 条 · 落地节点：%d 个", s.Forwards, s.Landings))
	return b.String()
}

// SubText: one account's /sub block.
func SubText(a Account, subs []Sub, named bool) string {
	var b strings.Builder
	b.WriteString("📎 我的订阅")
	if named {
		b.WriteString("（" + oneLine(a.Name, 40) + "）")
	}
	if len(subs) == 0 {
		b.WriteString("\n还没有订阅链接，可以在面板「订阅」页生成。")
		return b.String()
	}
	for _, s := range subs {
		name := oneLine(s.Name, 40)
		if name == "" {
			name = "订阅"
		}
		b.WriteString("\n· " + name + "\n" + s.URL)
	}
	return b.String()
}

// ─── 发送通知 ────────────────────────────────────────────────────────

// BroadcastTarget is one Telegram user (one message even with several
// linked accounts).
type BroadcastTarget struct {
	TGUserID int64
}

// BroadcastResult is the outcome for one target.
type BroadcastResult struct {
	OK    bool
	Error string
	At    int64
}

// ErrNoPanel: the Mini App switch is off.
var ErrNoPanel = errors.New("TG 面板没有打开")

// Broadcast sends text (+ an optional photo, uploaded once and then re-sent
// by file id) to every target one by one: SendGap between sends, a 429
// retry_after is honoured (≤ 60 s, two retries), a blocked bot / unknown
// chat fails that target only. onResult is called after every target.
func (m *Manager) Broadcast(ctx context.Context, targets []BroadcastTarget, text string, photo *Photo, onResult func(i int, r BroadcastResult)) error {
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
	for i, t := range targets {
		if i > 0 && !sleepCtx(ctx, m.opt.SendGap) {
			return ctx.Err()
		}
		var err error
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
		r := BroadcastResult{OK: err == nil, At: m.opt.Now().UnixMilli()}
		if err != nil {
			r.Error = SendFailReason(err, m.redact)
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
