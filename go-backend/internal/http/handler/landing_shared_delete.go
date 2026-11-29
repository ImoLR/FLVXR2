package handler

import (
	"errors"
	"net/http"

	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// Plan 338: admin-only delete of a 妙妙屋 shared landing server that is over
// (share revoked / gone) and unused (no landing node, no chain forward).
func (h *Handler) registerLandingSharedDelete(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/landing/server/delete", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			response.WriteJSON(w, response.Err(405, "仅支持 POST"))
			return
		}
		if _, _, err := userRoleFromRequest(r); err != nil {
			response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
			return
		}
		h.limitMutation(mutationLanding, h.landingServerDelete)(w, r)
	})
}

// landingSharedDeletable: the admin card's 「删除」 shows only for a server
// the delete would accept.
func (h *Handler) landingSharedDeletable(s model.LandingServer) bool {
	if s.Source != "shared" || repo.SharedLandingCaps(&s).Status != "revoked" {
		return false
	}
	reason, err := h.repo.SharedLandingDeleteBlock(s)
	return err == nil && reason == ""
}

func (h *Handler) landingServerDelete(w http.ResponseWriter, r *http.Request) {
	if !h.ensureAdminAccess(w, r) {
		return
	}
	var req struct {
		ID      int64 `json:"id"`
		Confirm bool  `json:"confirm"`
	}
	if err := landingDecode(r, &req); err != nil || req.ID <= 0 {
		response.WriteJSON(w, response.ErrDefault("请求参数错误"))
		return
	}
	if !req.Confirm {
		response.WriteJSON(w, response.ErrDefault("请确认删除"))
		return
	}
	res, err := h.repo.DeleteUnusedSharedLandingServer(req.ID)
	if err != nil {
		if errors.Is(err, repo.ErrSharedLandingNotFound) {
			response.WriteJSON(w, response.ErrDefault(err.Error()))
			return
		}
		landingError(w, err)
		return
	}
	response.WriteJSON(w, response.OK(map[string]any{
		"id": res.Server.ID, "name": res.Server.Name,
		"userGrants": res.UserGrants, "groupGrants": res.GroupGrants,
		"quotas": res.Quotas, "poolMembers": res.PoolMembers, "warp": res.Warp, "alerts": res.Alerts,
	}))
}
