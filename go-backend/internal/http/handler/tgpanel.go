package handler

// Plan 417 「TG 面板」: Mini App login (Telegram initData → the same JWT as the
// password login), user ↔ Telegram binding (admin 用户 page + 个人中心), the
// Mini App switch on the Telegram card and 「发送通知」. The bot side lives in
// internal/tgbot (panel.go); this file is its glue to the database.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/clientip"
	"go-backend/internal/http/middleware"
	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/tgbot"
)

// Response codes of the Mini App login the frontend tells apart.
const (
	tgLoginUnbound = 40410 // this Telegram user has no panel account
)

const (
	tgBroadcastMaxImage = 5 << 20
	tgBroadcastMaxText  = 3500
	tgBroadcastMaxBody  = tgBroadcastMaxImage + 256<<10
	tgRelayKeep         = 30 * 24 * time.Hour
)

// tgPanel implements tgbot.Panel with the repository.
type tgPanel struct{ h *Handler }

func toAccount(l repo.TGLinkedUser) tgbot.Account {
	return tgbot.Account{UserID: l.UserID, Name: l.Name, RoleID: l.RoleID, Status: l.Status, ExpTime: l.ExpTime}
}

func (p tgPanel) Linked(tgUserID int64) ([]tgbot.Account, error) {
	rows, err := p.h.repo.TGLinksByTG(tgUserID)
	if err != nil {
		return nil, err
	}
	out := make([]tgbot.Account, 0, len(rows))
	for _, r := range rows {
		out = append(out, toAccount(r))
	}
	return out, nil
}

func (p tgPanel) Bind(codeHash string, tg tgbot.User, now time.Time) (tgbot.Account, bool, error) {
	link := model.TGUserLink{TGUserID: tg.ID, TGUsername: oneLineCap(tg.Username, 64), TGName: oneLineCap(tg.DisplayName(), 128)}
	userID, err := p.h.repo.TGBindWithCode(codeHash, link, now.UnixMilli())
	if err != nil || userID == 0 {
		return tgbot.Account{}, false, err
	}
	u, err := p.h.repo.GetUserByID(userID)
	if err != nil || u == nil {
		return tgbot.Account{UserID: userID}, true, err
	}
	return tgbot.Account{UserID: u.ID, Name: u.User, RoleID: u.RoleID, Status: u.Status, ExpTime: u.ExpTime}, true, nil
}

func (p tgPanel) UnbindTG(tgUserID int64) (int64, error) { return p.h.repo.TGUnlinkTG(tgUserID) }

func (p tgPanel) Summary(userID int64, now time.Time) (tgbot.Summary, error) {
	u, err := p.h.repo.GetUserByID(userID)
	if err != nil {
		return tgbot.Summary{}, err
	}
	if u == nil {
		return tgbot.Summary{}, errors.New("user not found")
	}
	fw, ln, err := p.h.repo.TGUserCounts(userID)
	if err != nil {
		return tgbot.Summary{}, err
	}
	return tgbot.Summary{
		Account:   tgbot.Account{UserID: u.ID, Name: u.User, RoleID: u.RoleID, Status: u.Status, ExpTime: u.ExpTime},
		FlowGB:    u.Flow,
		UsedBytes: u.InFlow + u.OutFlow,
		ResetDay:  int(u.FlowResetTime),
		Forwards:  fw,
		Landings:  ln,
	}, nil
}

func (p tgPanel) Subscriptions(userID int64, origin string) ([]tgbot.Sub, bool, error) {
	if !p.h.subLinkEnabled() {
		return nil, false, nil
	}
	rows, err := p.h.repo.ListSubscriptions(userID)
	if err != nil {
		return nil, true, err
	}
	out := make([]tgbot.Sub, 0, len(rows))
	for _, s := range rows {
		out = append(out, tgbot.Sub{Name: s.Name, URL: origin + "/s/" + s.Token})
	}
	return out, true, nil
}

func (p tgPanel) Seen(tg tgbot.User, now time.Time) {
	if err := p.h.repo.TGTouchLinks(tg.ID, oneLineCap(tg.Username, 64), oneLineCap(tg.DisplayName(), 128), now.UnixMilli()); err != nil {
		log.Printf("[tgbot] last seen: %v", err)
	}
}

func (p tgPanel) RelaySave(adminChat, adminMsg, tgUserID int64, now time.Time) error {
	return p.h.repo.TGRelaySave(model.TGRelayMap{AdminChatID: adminChat, AdminMessageID: adminMsg, TGUserID: tgUserID, CreatedTime: now.UnixMilli()})
}

func (p tgPanel) RelayFind(adminChat, adminMsg int64) (int64, error) {
	return p.h.repo.TGRelayFind(adminChat, adminMsg)
}

func (p tgPanel) Prune(now time.Time) {
	if err := p.h.repo.TGRelayPrune(now.Add(-tgRelayKeep).UnixMilli(), now.UnixMilli()); err != nil {
		log.Printf("[tgbot] prune relay map: %v", err)
	}
}

func oneLineCap(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > max {
		return string(r[:max])
	}
	return s
}

// ─── Mini App login ──────────────────────────────────────────────────

type tgAccountView struct {
	UserID int64  `json:"userId"`
	Name   string `json:"name"`
	RoleID int    `json:"roleId"`
	Status int    `json:"status"`
}

// tgWebAppLogin: POST /api/v1/tg/webapp/login {initData, userId?}. The
// signed initData is the identity, so no Turnstile here; failures count
// against the caller's address like wrong passwords.
func (h *Handler) tgWebAppLogin(w http.ResponseWriter, r *http.Request) {
	middleware.SuppressRequestLog(w)
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	var req struct {
		InitData string `json:"initData"`
		UserID   int64  `json:"userId"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.Err(500, "请求参数错误"))
		return
	}
	ipKey := clientip.LimitKey(r)
	if !h.auth.byIP.Take(ipKey) {
		h.auth.refusals.Note("tg_webapp")
		writeLoginRefused(w)
		return
	}
	mgr := h.tgBot()
	tgUser, err := mgr.VerifyWebApp(req.InitData)
	if errors.Is(err, tgbot.ErrNoPanel) {
		h.auth.byIP.Refund(ipKey)
		response.WriteJSON(w, response.ErrDefault("TG 面板没有开启，请用浏览器登录"))
		return
	}
	if err != nil {
		response.WriteJSON(w, response.ErrDefault(tgbot.ErrInitData.Error()))
		return
	}
	// A genuine Telegram user: the try is given back whatever follows.
	h.auth.byIP.Refund(ipKey)
	links, err := h.repo.TGLinksByTG(tgUser.ID)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取绑定失败"))
		return
	}
	if len(links) == 0 {
		response.WriteJSON(w, response.Err(tgLoginUnbound, "这个 Telegram 还没绑定面板账号，请找管理员要绑定链接"))
		return
	}
	accounts := make([]tgAccountView, 0, len(links))
	var pick *repo.TGLinkedUser
	for i := range links {
		accounts = append(accounts, tgAccountView{UserID: links[i].UserID, Name: links[i].Name, RoleID: links[i].RoleID, Status: links[i].Status})
		if req.UserID > 0 && links[i].UserID == req.UserID {
			pick = &links[i]
		}
	}
	if pick == nil {
		if req.UserID > 0 || len(links) > 1 {
			response.WriteJSON(w, response.OK(map[string]interface{}{"state": "pick", "accounts": accounts}))
			return
		}
		pick = &links[0]
	}
	user, err := h.repo.GetUserByID(pick.UserID)
	if err != nil || user == nil {
		response.WriteJSON(w, response.Err(-2, "账号不存在"))
		return
	}
	if user.Status == 0 {
		response.WriteJSON(w, response.ErrDefault("账号被停用"))
		return
	}
	restricted := user.ExpTime > 0 && user.ExpTime < time.Now().UnixMilli()
	token, err := auth.GenerateToken(user.ID, user.User, user.RoleID, h.jwtSecret)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "登录失败"))
		return
	}
	setSessionCookie(w, r, token)
	now := time.Now().UnixMilli()
	if err := h.repo.TGTouchLinks(tgUser.ID, oneLineCap(tgUser.Username, 64), oneLineCap(tgUser.DisplayName(), 128), now); err != nil {
		log.Printf("[tgbot] last seen: %v", err)
	}
	// token: Telegram Web shows the Mini App in a cross-site iframe where
	// the (SameSite=Lax) cookie is not sent; the TG frontend keeps it in
	// sessionStorage for the Authorization header.
	response.WriteJSON(w, response.OK(map[string]interface{}{
		"state":                 "ok",
		"token":                 token,
		"user_id":               user.ID,
		"name":                  user.User,
		"role_id":               user.RoleID,
		"restricted":            restricted,
		"requirePasswordChange": false,
		"accounts":              accounts,
	}))
}

// ─── binding (admin 用户 page + 个人中心) ─────────────────────────────

type tgLinkView struct {
	Enabled     bool   `json:"enabled"`
	BotUsername string `json:"botUsername"`
	UserID      int64  `json:"userId"`
	UserName    string `json:"userName"`
	Bound       bool   `json:"bound"`
	TGUsername  string `json:"tgUsername,omitempty"`
	TGName      string `json:"tgName,omitempty"`
	BoundTime   int64  `json:"boundTime,omitempty"`
	LastSeen    int64  `json:"lastSeen,omitempty"`
	// A pending link exists (its code is never shown again).
	CodeExpiresAt int64 `json:"codeExpiresAt,omitempty"`
}

// tgLinkTarget: the user a link request is about — admins may name any
// user, everybody else only themselves.
func (h *Handler) tgLinkTarget(w http.ResponseWriter, r *http.Request) (*model.User, bool) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return nil, false
	}
	callerID, role, err := userRoleFromRequest(r)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return nil, false
	}
	var req struct {
		UserID int64 `json:"userId"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(r.Body, &req); err != nil {
			response.WriteJSON(w, response.ErrDefault("请求参数错误"))
			return nil, false
		}
	}
	target := callerID
	if req.UserID > 0 && req.UserID != callerID {
		if role != 0 {
			response.WriteJSON(w, response.Err(403, "权限不足，仅管理员可操作"))
			return nil, false
		}
		target = req.UserID
	}
	u, err := h.repo.GetUserByID(target)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取用户失败"))
		return nil, false
	}
	if u == nil {
		response.WriteJSON(w, response.ErrDefault("用户不存在"))
		return nil, false
	}
	return u, true
}

func (h *Handler) tgLinkViewFor(u *model.User) (tgLinkView, error) {
	mgr := h.tgBot()
	v := tgLinkView{Enabled: mgr.PanelEnabled(), BotUsername: mgr.BotUsername(), UserID: u.ID, UserName: u.User}
	l, err := h.repo.TGLinkForUser(u.ID)
	if err != nil {
		return v, err
	}
	if l != nil {
		v.Bound, v.TGUsername, v.TGName, v.BoundTime, v.LastSeen = true, l.TGUsername, l.TGName, l.BoundTime, l.LastSeen
	}
	c, err := h.repo.TGBindCodeFor(u.ID)
	if err != nil {
		return v, err
	}
	if c != nil && c.ExpiresAt > time.Now().UnixMilli() {
		v.CodeExpiresAt = c.ExpiresAt
	}
	return v, nil
}

func (h *Handler) tgLinkStatus(w http.ResponseWriter, r *http.Request) {
	u, ok := h.tgLinkTarget(w, r)
	if !ok {
		return
	}
	v, err := h.tgLinkViewFor(u)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取绑定失败"))
		return
	}
	response.WriteJSON(w, response.OK(v))
}

// tgLinkCode makes a new single-use bind link (7 days); the old one stops
// working. The code is only in this answer (the database keeps its hash).
func (h *Handler) tgLinkCode(w http.ResponseWriter, r *http.Request) {
	u, ok := h.tgLinkTarget(w, r)
	if !ok {
		return
	}
	mgr := h.tgBot()
	if !mgr.PanelEnabled() {
		response.WriteJSON(w, response.ErrDefault("TG 面板没有开启（设置 → Telegram 通知）"))
		return
	}
	bot := mgr.BotUsername()
	if bot == "" {
		response.WriteJSON(w, response.ErrDefault("还不知道机器人的用户名，请在 设置 → Telegram 通知 重新保存 token"))
		return
	}
	callerID, _, _ := userRoleFromRequest(r)
	code, hash, err := tgbot.NewUserCode()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "生成失败"))
		return
	}
	now := time.Now()
	exp := now.Add(tgbot.UserCodeTTL)
	if err := h.repo.TGSetBindCode(model.TGUserBindCode{CodeHash: hash, UserID: u.ID, ExpiresAt: exp.UnixMilli(), CreatedBy: callerID, CreatedTime: now.UnixMilli()}); err != nil {
		response.WriteJSON(w, response.Err(-2, "生成失败"))
		return
	}
	link := tgbot.UserBindLink(bot, code)
	response.WriteJSON(w, response.OK(map[string]interface{}{
		"link":      link,
		"expiresAt": exp.UnixMilli(),
		"text":      "点这个链接，在 Telegram 里按「开始」就绑定好了，以后在 TG 里直接打开面板：\n" + link,
	}))
}

func (h *Handler) tgLinkUnbind(w http.ResponseWriter, r *http.Request) {
	u, ok := h.tgLinkTarget(w, r)
	if !ok {
		return
	}
	if _, err := h.repo.TGUnlinkUser(u.ID); err != nil {
		response.WriteJSON(w, response.Err(-2, "解除失败"))
		return
	}
	_ = h.repo.TGRevokeBindCode(u.ID)
	v, _ := h.tgLinkViewFor(u)
	response.WriteJSON(w, response.OK(v))
}

// tgFeature: whether the TG 面板 is on (cards / menu items show only then).
func (h *Handler) tgFeature(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	mgr := h.tgBot()
	response.WriteJSON(w, response.OK(map[string]interface{}{"enabled": mgr.PanelEnabled(), "botUsername": mgr.BotUsername()}))
}

// ─── admin: switch, directory, 发送通知 ───────────────────────────────

func (h *Handler) tgAdminWebApp(w http.ResponseWriter, r *http.Request) {
	if !requireAdminRequest(w, r) {
		return
	}
	var req struct {
		Enabled bool   `json:"enabled"`
		URL     string `json:"url"`
	}
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	if _, err := h.tgBot().SaveWebApp(ctx, req.Enabled, req.URL); err != nil {
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(h.tgAdminView()))
}

type tgDirUser struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	RoleID     int    `json:"roleId"`
	Status     int    `json:"status"`
	Bound      bool   `json:"bound"`
	TGUserID   int64  `json:"tgUserId,omitempty"`
	TGUsername string `json:"tgUsername,omitempty"`
	TGName     string `json:"tgName,omitempty"`
	BoundTime  int64  `json:"boundTime,omitempty"`
	LastSeen   int64  `json:"lastSeen,omitempty"`
}

func (h *Handler) tgDirectory() ([]tgDirUser, map[int64]tgDirUser, error) {
	users, err := h.repo.TGUserDirectory()
	if err != nil {
		return nil, nil, err
	}
	links, err := h.repo.TGListLinks()
	if err != nil {
		return nil, nil, err
	}
	byUser := make(map[int64]repo.TGLinkedUser, len(links))
	for _, l := range links {
		byUser[l.UserID] = l
	}
	out := make([]tgDirUser, 0, len(users))
	idx := make(map[int64]tgDirUser, len(users))
	for _, u := range users {
		d := tgDirUser{ID: u.ID, Name: u.Name, RoleID: u.RoleID, Status: u.Status}
		if l, ok := byUser[u.ID]; ok {
			d.Bound, d.TGUserID, d.TGUsername, d.TGName, d.BoundTime, d.LastSeen = true, l.TGUserID, l.TGUsername, l.TGName, l.BoundTime, l.LastSeen
		}
		out = append(out, d)
		idx[u.ID] = d
	}
	return out, idx, nil
}

func (h *Handler) tgAdminDirectory(w http.ResponseWriter, r *http.Request) {
	if !requireAdminRequest(w, r) {
		return
	}
	users, _, err := h.tgDirectory()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取用户失败"))
		return
	}
	servers, err := h.repo.ListLandingServers(0, true)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取落地服务器失败"))
		return
	}
	sv := make([]map[string]interface{}, 0, len(servers))
	for _, s := range servers {
		sv = append(sv, map[string]interface{}{"id": s.ID, "name": s.Name})
	}
	mgr := h.tgBot()
	response.WriteJSON(w, response.OK(map[string]interface{}{"users": users, "servers": sv, "enabled": mgr.PanelEnabled(), "botUsername": mgr.BotUsername()}))
}

type tgRecipientsReq struct {
	Mode      string  `json:"mode"` // all | servers | manual
	ServerIDs []int64 `json:"serverIds"`
	UserIDs   []int64 `json:"userIds"`
}

type tgTarget struct {
	TGUserID   int64       `json:"tgUserId"`
	TGUsername string      `json:"tgUsername"`
	TGName     string      `json:"tgName"`
	Users      []tgDirUser `json:"users"`
}

type tgRecipients struct {
	Targets []tgTarget  `json:"targets"`
	Unbound []tgDirUser `json:"unbound"`
}

// tgResolve: the panel users of the request → one target per Telegram user
// (several accounts of one person = one message) + the users without TG.
func (h *Handler) tgResolve(req tgRecipientsReq) (tgRecipients, error) {
	out := tgRecipients{Targets: []tgTarget{}, Unbound: []tgDirUser{}}
	users, idx, err := h.tgDirectory()
	if err != nil {
		return out, err
	}
	var ids []int64
	switch req.Mode {
	case "all":
		for _, u := range users {
			if u.Bound {
				ids = append(ids, u.ID)
			}
		}
	case "servers":
		if len(req.ServerIDs) == 0 {
			return out, errors.New("请选择落地服务器")
		}
		if ids, err = h.repo.TGUsersOnLandingServers(req.ServerIDs); err != nil {
			return out, err
		}
	case "manual":
		ids = req.UserIDs
	default:
		return out, errors.New("请选择收件人")
	}
	byTG := map[int64]int{}
	seen := map[int64]bool{}
	for _, id := range ids {
		u, ok := idx[id]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		if !u.Bound {
			out.Unbound = append(out.Unbound, u)
			continue
		}
		if i, ok := byTG[u.TGUserID]; ok {
			out.Targets[i].Users = append(out.Targets[i].Users, u)
			continue
		}
		byTG[u.TGUserID] = len(out.Targets)
		out.Targets = append(out.Targets, tgTarget{TGUserID: u.TGUserID, TGUsername: u.TGUsername, TGName: u.TGName, Users: []tgDirUser{u}})
	}
	sort.SliceStable(out.Unbound, func(i, j int) bool { return out.Unbound[i].ID < out.Unbound[j].ID })
	return out, nil
}

func (h *Handler) tgAdminRecipients(w http.ResponseWriter, r *http.Request) {
	if !requireAdminRequest(w, r) {
		return
	}
	var req tgRecipientsReq
	if err := decodeJSON(r.Body, &req); err != nil {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	rc, err := h.tgResolve(req)
	if err != nil {
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(rc))
}

// tgBroadcastResult is one row of a send log.
type tgBroadcastResult struct {
	TGUserID   int64    `json:"tgUserId"`
	TGUsername string   `json:"tgUsername"`
	TGName     string   `json:"tgName"`
	Users      []string `json:"users"`
	State      string   `json:"state"` // pending | sent | failed
	Error      string   `json:"error,omitempty"`
	At         int64    `json:"at,omitempty"`
}

type tgBroadcastState struct {
	mu      sync.Mutex
	running bool
}

func tgParseIDList(s string) []int64 {
	var out []int64
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		if id, err := strconv.ParseInt(f, 10, 64); err == nil && id > 0 {
			out = append(out, id)
		}
	}
	return out
}

// tgAdminBroadcast: multipart text (+ image ≤ 5 MB jpg/png) to the resolved
// recipients; sent in the background one by one, the log row shows progress.
func (h *Handler) tgAdminBroadcast(w http.ResponseWriter, r *http.Request) {
	if !requireAdminRequest(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, tgBroadcastMaxBody)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		response.WriteJSON(w, response.ErrDefault("图片不能超过 5 MB"))
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()
	text := strings.TrimSpace(strings.ReplaceAll(r.FormValue("text"), "\r\n", "\n"))
	if text == "" {
		response.WriteJSON(w, response.ErrDefault("请填写通知内容"))
		return
	}
	if len([]rune(text)) > tgBroadcastMaxText {
		response.WriteJSON(w, response.ErrDefault("通知内容最多 3500 字"))
		return
	}
	var photo *tgbot.Photo
	if f, hdr, err := r.FormFile("image"); err == nil {
		data, err := io.ReadAll(io.LimitReader(f, tgBroadcastMaxImage+1))
		_ = f.Close()
		if err != nil || len(data) == 0 {
			response.WriteJSON(w, response.ErrDefault("读取图片失败"))
			return
		}
		if len(data) > tgBroadcastMaxImage {
			response.WriteJSON(w, response.ErrDefault("图片不能超过 5 MB"))
			return
		}
		ct := http.DetectContentType(data)
		if ct != "image/jpeg" && ct != "image/png" {
			response.WriteJSON(w, response.ErrDefault("图片只支持 jpg / png"))
			return
		}
		name := "image.jpg"
		if ct == "image/png" {
			name = "image.png"
		}
		_ = hdr
		photo = &tgbot.Photo{Name: name, ContentType: ct, Data: data}
	}
	req := tgRecipientsReq{Mode: r.FormValue("mode"), ServerIDs: tgParseIDList(r.FormValue("serverIds")), UserIDs: tgParseIDList(r.FormValue("userIds"))}
	rc, err := h.tgResolve(req)
	if err != nil {
		response.WriteJSON(w, response.ErrDefault(err.Error()))
		return
	}
	if len(rc.Targets) == 0 {
		response.WriteJSON(w, response.ErrDefault("没有已绑定 Telegram 的收件人"))
		return
	}
	mgr := h.tgBot()
	if !mgr.PanelEnabled() {
		response.WriteJSON(w, response.ErrDefault("TG 面板没有开启"))
		return
	}
	st := &h.tgBroadcast
	st.mu.Lock()
	if st.running {
		st.mu.Unlock()
		response.WriteJSON(w, response.ErrDefault("上一条通知还在发送，请等它发完"))
		return
	}
	st.running = true
	st.mu.Unlock()

	results := make([]tgBroadcastResult, 0, len(rc.Targets))
	targets := make([]tgbot.BroadcastTarget, 0, len(rc.Targets))
	for _, t := range rc.Targets {
		names := make([]string, 0, len(t.Users))
		for _, u := range t.Users {
			names = append(names, u.Name)
		}
		results = append(results, tgBroadcastResult{TGUserID: t.TGUserID, TGUsername: t.TGUsername, TGName: t.TGName, Users: names, State: "pending"})
		targets = append(targets, tgbot.BroadcastTarget{TGUserID: t.TGUserID})
	}
	by := ""
	if callerID, _, err := userRoleFromRequest(r); err == nil {
		if u, _ := h.repo.GetUserByID(callerID); u != nil {
			by = u.User
		}
	}
	rj, _ := json.Marshal(results)
	row := &model.TGBroadcastLog{CreatedTime: time.Now().UnixMilli(), CreatedBy: by, Mode: req.Mode, Text: text, HasImage: photo != nil,
		Status: "sending", Total: len(targets), Results: string(rj)}
	if err := h.repo.TGBroadcastCreate(row); err != nil {
		st.mu.Lock()
		st.running = false
		st.mu.Unlock()
		response.WriteJSON(w, response.Err(-2, "保存发送记录失败"))
		return
	}
	go h.runBroadcast(row, results, targets, text, photo)
	response.WriteJSON(w, response.OK(map[string]interface{}{"id": row.ID, "total": len(targets), "unbound": rc.Unbound}))
}

func (h *Handler) runBroadcast(row *model.TGBroadcastLog, results []tgBroadcastResult, targets []tgbot.BroadcastTarget, text string, photo *tgbot.Photo) {
	st := &h.tgBroadcast
	defer func() {
		st.mu.Lock()
		st.running = false
		st.mu.Unlock()
	}()
	// Hard cap: ~1 msg/s plus retries.
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(len(targets))*10*time.Second+2*time.Minute)
	defer cancel()
	save := func() {
		b, _ := json.Marshal(results)
		row.Results = string(b)
		if err := h.repo.TGBroadcastSave(row); err != nil {
			log.Printf("[tgbot] save broadcast: %v", err)
		}
	}
	err := h.tgBot().Broadcast(ctx, targets, text, photo, func(i int, res tgbot.BroadcastResult) {
		if i < 0 || i >= len(results) {
			return
		}
		results[i].At = res.At
		if res.OK {
			results[i].State = "sent"
			row.Sent++
		} else {
			results[i].State, results[i].Error = "failed", res.Error
			row.Failed++
		}
		save()
	})
	row.Status, row.FinishedAt = "done", time.Now().UnixMilli()
	if err != nil {
		row.Status = "stopped"
		msg := "发送中断"
		if errors.Is(err, tgbot.ErrNoPanel) || errors.Is(err, tgbot.ErrNoToken) {
			msg = err.Error()
		}
		for i := range results {
			if results[i].State == "pending" {
				results[i].State, results[i].Error = "failed", msg
				row.Failed++
			}
		}
	}
	save()
	log.Printf("[tgbot] broadcast #%d: %d sent, %d failed", row.ID, row.Sent, row.Failed)
}

func (h *Handler) tgAdminBroadcastList(w http.ResponseWriter, r *http.Request) {
	if !requireAdminRequest(w, r) {
		return
	}
	st := &h.tgBroadcast
	st.mu.Lock()
	running := st.running
	st.mu.Unlock()
	if !running {
		_ = h.repo.TGBroadcastFailStale(time.Now().UnixMilli())
	}
	rows, err := h.repo.TGBroadcastList()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取发送记录失败"))
		return
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		var res []tgBroadcastResult
		_ = json.Unmarshal([]byte(row.Results), &res)
		if res == nil {
			res = []tgBroadcastResult{}
		}
		out = append(out, map[string]interface{}{"id": row.ID, "createdTime": row.CreatedTime, "finishedAt": row.FinishedAt, "createdBy": row.CreatedBy,
			"mode": row.Mode, "text": row.Text, "hasImage": row.HasImage, "status": row.Status, "total": row.Total, "sent": row.Sent, "failed": row.Failed,
			"results": res})
	}
	response.WriteJSON(w, response.OK(map[string]interface{}{"logs": out, "running": running}))
}

func (h *Handler) registerTelegramPanel(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/tg/webapp/login", h.tgWebAppLogin)
	mux.HandleFunc("/api/v1/tg/feature", h.tgFeature)
	mux.HandleFunc("/api/v1/tg/link/status", h.tgLinkStatus)
	mux.HandleFunc("/api/v1/tg/link/code", h.tgLinkCode)
	mux.HandleFunc("/api/v1/tg/link/unbind", h.tgLinkUnbind)
	mux.HandleFunc("/api/v1/config/tgbot/webapp", h.tgAdminWebApp)
	mux.HandleFunc("/api/v1/tg/admin/directory", h.tgAdminDirectory)
	mux.HandleFunc("/api/v1/tg/admin/recipients", h.tgAdminRecipients)
	mux.HandleFunc("/api/v1/tg/admin/broadcast", h.tgAdminBroadcast)
	mux.HandleFunc("/api/v1/tg/admin/broadcast/list", h.tgAdminBroadcastList)
}
