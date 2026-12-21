package handler

// Plan 417 round 2: 「我的状态」 — the light page the Mini App opens first
// (route /tg). ONE call with everything the page shows, built only from
// data the panel already has (no probes, no Telegram call).

import (
	"net/http"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
)

type tgStatusUser struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	RoleID   int    `json:"roleId"`
	Status   int    `json:"status"`
	ExpTime  int64  `json:"expTime"`
	Expired  bool   `json:"expired"`
	FlowGB   int64  `json:"flowGb"` // 99999 = 无限制
	InFlow   int64  `json:"inFlow"`
	OutFlow  int64  `json:"outFlow"`
	ResetDay int    `json:"resetDay"` // day of month, 0 = 不归零
}

type tgStatusSub struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Token  string `json:"token"`
	Format string `json:"format"`
}

type tgStatusTG struct {
	Enabled     bool   `json:"enabled"` // the Mini App switch
	BotUsername string `json:"botUsername"`
	Bound       bool   `json:"bound"`
	TGUsername  string `json:"tgUsername,omitempty"`
	TGName      string `json:"tgName,omitempty"`
	Notify      bool   `json:"notify"`
	Blocked     bool   `json:"blocked,omitempty"`
}

type tgStatusAdmin struct {
	BoundAccounts int `json:"boundAccounts"`
	People        int `json:"people"` // distinct Telegram users
	NotifyOff     int `json:"notifyOff"`
	Blocked       int `json:"blocked"`
}

type tgStatusView struct {
	User       tgStatusUser   `json:"user"`
	Traffic    tgTraffic      `json:"traffic"` // plan 419
	SubEnabled bool           `json:"subEnabled"`
	Subs       []tgStatusSub  `json:"subs"`
	Forwards   tgForwardCount `json:"forwards"`
	Landings   tgLandingCount `json:"landings"`
	TG         tgStatusTG     `json:"tg"`
	Admin      *tgStatusAdmin `json:"admin,omitempty"`
}

type tgForwardCount struct {
	Total    int `json:"total"`
	Running  int `json:"running"`  // 运行中 with an entry node online
	Offline  int `json:"offline"`  // 运行中 but no entry node online
	Paused   int `json:"paused"`   // 已暂停
	Abnormal int `json:"abnormal"` // 异常
}

type tgLandingCount struct {
	Total    int `json:"total"`
	Online   int `json:"online"`
	Offline  int `json:"offline"`
	Disabled int `json:"disabled"`
}

// tgStatusCore is what 我的状态 (/tg) and the bot's /me share: account,
// 流量 (总 / 入口 / 落地 → 节点) and the forward / landing node counts. One
// builder, so the page and the chat always show the same numbers.
type tgStatusCore struct {
	User     tgStatusUser
	Traffic  tgTraffic
	Forwards tgForwardCount
	Landings tgLandingCount
}

func (h *Handler) tgStatusCoreOf(u *model.User, now time.Time) (tgStatusCore, error) {
	c := tgStatusCore{User: tgStatusUser{ID: u.ID, Name: u.User, RoleID: u.RoleID, Status: u.Status, ExpTime: u.ExpTime,
		Expired: u.ExpTime > 0 && u.ExpTime <= now.UnixMilli(), FlowGB: u.Flow, InFlow: u.InFlow, OutFlow: u.OutFlow,
		ResetDay: int(u.FlowResetTime)}}
	fc, err := h.repo.TGForwardCounts(u.ID)
	if err != nil {
		return c, err
	}
	c.Forwards = tgForwardCount{Total: fc.Total, Running: fc.Running, Offline: fc.Offline, Paused: fc.Paused, Abnormal: fc.Abnormal}
	// Landing nodes: the same online rule as the 落地 page (its monitor
	// snapshot of the user's own servers and nodes; nothing is probed). An
	// admin's own nodes may sit on any server: read the admin scope and keep
	// only his nodes (his 我的节点), never other users'.
	admin := u.RoleID == 0
	data, err := h.repo.LandingMonitorSnapshot(u.ID, admin, now)
	if err != nil {
		data = nil
	} else {
		if admin {
			own := make([]model.LandingNode, 0, 8)
			for _, n := range data.Nodes {
				if n.UserID == u.ID {
					own = append(own, n)
				}
			}
			data.Nodes = own
		}
		view := buildLandingMonitorView(data, false, h.landingRateTracker(), now, h.sharedHealth())
		for _, s := range view.Servers {
			c.Landings.Total += s.NodeCount
			c.Landings.Disabled += s.NodeCount - s.ActiveNodeCount
			if s.Online && s.Status == "active" {
				c.Landings.Online += s.ActiveNodeCount
			} else {
				c.Landings.Offline += s.ActiveNodeCount
			}
		}
	}
	if c.Traffic, err = h.tgTrafficOf(u.ID, data, now); err != nil {
		return c, err
	}
	return c, nil
}

// tgStatusViewOf builds 我的状态 of one account (everything but the admin's
// own 管理 block): the caller's page and the admin's read-only view (plan 445)
// share it. Reads only. msg != "" = the error to show.
func (h *Handler) tgStatusViewOf(u *model.User, now time.Time) (tgStatusView, string) {
	core, err := h.tgStatusCoreOf(u, now)
	if err != nil {
		return tgStatusView{}, "读取状态失败"
	}
	v := tgStatusView{User: core.User, Traffic: core.Traffic, Forwards: core.Forwards, Landings: core.Landings, Subs: []tgStatusSub{}}
	if v.SubEnabled = h.subLinkEnabled(); v.SubEnabled {
		subs, err := h.repo.ListSubscriptions(u.ID)
		if err != nil {
			return tgStatusView{}, "读取订阅失败"
		}
		for _, s := range subs {
			v.Subs = append(v.Subs, tgStatusSub{ID: s.ID, Name: s.Name, Token: s.Token, Format: s.Format})
		}
	}
	mgr := h.tgBot()
	v.TG = tgStatusTG{Enabled: mgr.PanelEnabled(), BotUsername: mgr.BotUsername()}
	if l, err := h.repo.TGLinkForUser(u.ID); err == nil && l != nil {
		v.TG.Bound, v.TG.TGUsername, v.TG.TGName = true, l.TGUsername, l.TGName
		if pref, err := h.repo.TGPrefGet(l.TGUserID); err == nil {
			v.TG.Notify, v.TG.Blocked = !pref.NotifyOff, pref.BlockedAt > 0
		}
	}
	return v, ""
}

// tgStatus: POST (or GET) /api/v1/tg/status — the caller's own account.
func (h *Handler) tgStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	callerID, role, err := userRoleFromRequest(r)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}
	u, err := h.repo.GetUserByID(callerID)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, "读取用户失败"))
		return
	}
	if u == nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}
	v, msg := h.tgStatusViewOf(u, time.Now())
	if msg != "" {
		response.WriteJSON(w, response.Err(-2, msg))
		return
	}
	if role == 0 {
		links, err := h.repo.TGListLinks()
		if err == nil {
			prefs, _ := h.repo.TGPrefsAll()
			a := &tgStatusAdmin{BoundAccounts: len(links)}
			people := map[int64]bool{}
			for _, l := range links {
				if people[l.TGUserID] {
					continue
				}
				people[l.TGUserID] = true
				if p := prefs[l.TGUserID]; p.NotifyOff {
					a.NotifyOff++
				}
				if p := prefs[l.TGUserID]; p.BlockedAt > 0 {
					a.Blocked++
				}
			}
			a.People = len(people)
			v.Admin = a
		}
	}
	response.WriteJSON(w, response.OK(v))
}
