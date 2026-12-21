package handler

// Plan 445: the admin looks at any user's Telegram pages 「我的状态」 /
// 「线路状态」 read-only (owner 12-21 「A + B 只读查看」).
//   POST /api/v1/tg/admin/view/users            — the 「查看用户」 list
//   POST /api/v1/tg/admin/view/status {userId}  — that user's 我的状态
//   POST /api/v1/tg/admin/view/lines  {userId}  — that user's 线路状态
// Admin (role 0) only; anyone else gets 403. The answers come from the same
// builders as the user's own pages. Nothing is written: no token is minted
// or reused, the user's Telegram link / prefs are only read, and 诊断 is never
// offered (every line diag=false; /tg/lines/diagnose stays the caller's own
// lines only), so viewing opens no connection on the user's nodes.

import (
	"net/http"
	"sort"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// tgViewTarget: admin check + the viewed user from {userId}.
func (h *Handler) tgViewTarget(w http.ResponseWriter, r *http.Request) (*model.User, bool) {
	if !requireAdminRequest(w, r) {
		return nil, false
	}
	var req struct {
		UserID int64 `json:"userId"`
	}
	if err := decodeJSON(r.Body, &req); err != nil || req.UserID <= 0 {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return nil, false
	}
	u, err := h.repo.GetUserByID(req.UserID)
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

// tgAdminViewStatus: the user's 我的状态, exactly as he sees it (no 管理).
func (h *Handler) tgAdminViewStatus(w http.ResponseWriter, r *http.Request) {
	u, ok := h.tgViewTarget(w, r)
	if !ok {
		return
	}
	v, msg := h.tgStatusViewOf(u, time.Now())
	if msg != "" {
		response.WriteJSON(w, response.Err(-2, msg))
		return
	}
	response.WriteJSON(w, response.OK(v))
}

// tgAdminViewLines: the user's 线路状态 without 诊断.
func (h *Handler) tgAdminViewLines(w http.ResponseWriter, r *http.Request) {
	u, ok := h.tgViewTarget(w, r)
	if !ok {
		return
	}
	v, err := h.tgLinesOf(u, time.Now())
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取线路失败"))
		return
	}
	for i := range v.Lines {
		v.Lines[i].Diag = false
	}
	response.WriteJSON(w, response.OK(tgViewLines{tgLinesView: v, User: tgViewWho{ID: u.ID, Name: u.User}}))
}

// tgViewLines: 线路状态 + who it belongs to (the page header / banner).
type tgViewLines struct {
	tgLinesView
	User tgViewWho `json:"user"`
}

type tgViewWho struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// tgViewUser: one row of the 「查看用户」 list.
type tgViewUser struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"` // login name
	Status  int    `json:"status"`
	ExpTime int64  `json:"expTime"`
	repo.UserQuotaBrief
	// LastDay: the latest day with traffic (YYYYMMDD, UTC+8; 0 = none kept).
	LastDay int64 `json:"lastDay,omitempty"`
}

// tgQuotaUsedUp: the account total or a server quota is used up (the red
// dot of the list; the same rule as the page: 99999 GB = 不限).
func tgQuotaUsedUp(b repo.UserQuotaBrief) bool {
	return b.Exhausted > 0 || (b.FlowGB > 0 && b.FlowGB < 99999 && b.Used >= b.FlowGB<<30)
}

// tgAdminViewUsers: every non-admin user with his 总额 and used-up servers
// (the same batched read as the 主页 ranking tags), most recently active first.
func (h *Handler) tgAdminViewUsers(w http.ResponseWriter, r *http.Request) {
	if !requireAdminRequest(w, r) {
		return
	}
	users, err := h.repo.TGUserDirectory()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取用户失败"))
		return
	}
	ids := make([]int64, 0, len(users))
	for _, u := range users {
		if u.RoleID != 0 {
			ids = append(ids, u.ID)
		}
	}
	briefs, err := h.repo.UserQuotaBriefs(ids, time.Now())
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取流量失败"))
		return
	}
	last, err := h.repo.UserLastActiveDays()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取流量失败"))
		return
	}
	out := make([]tgViewUser, 0, len(ids))
	for _, u := range users {
		if u.RoleID == 0 {
			continue
		}
		out = append(out, tgViewUser{ID: u.ID, Name: u.Name, Status: u.Status, ExpTime: u.ExpTime, UserQuotaBrief: briefs[u.ID], LastDay: last[u.ID]})
	}
	// Most recently active first; the same day: something used up first,
	// then the most used.
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.LastDay != b.LastDay {
			return a.LastDay > b.LastDay
		}
		if ua, ub := tgQuotaUsedUp(a.UserQuotaBrief), tgQuotaUsedUp(b.UserQuotaBrief); ua != ub {
			return ua
		}
		if a.Used != b.Used {
			return a.Used > b.Used
		}
		return a.ID > b.ID
	})
	response.WriteJSON(w, response.OK(map[string]interface{}{"users": out}))
}
