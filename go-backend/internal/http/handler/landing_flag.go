package handler

import (
	"errors"
	"net/http"

	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// Plan 406 「国旗」: a landing node's flag mode and what its name shows.

// landingNodeFlagView adds the node's flag to its view: nameFlag (off / auto
// / code), nameFlagAuto (what 自动 means on its server, "" = no region) and
// nameFlagRegion (the flag its links and subscription names really carry,
// "" = none — off, no region, or the name already starts with a flag).
func landingNodeFlagView(v map[string]interface{}, n model.LandingNode, auto string) {
	v["nameFlag"] = repo.LandingNameFlagMode(n.NameFlag)
	v["nameFlagAuto"] = auto
	v["nameFlagRegion"] = repo.LandingNodeFlagShown(n, auto)
}

func (h *Handler) registerLandingNameFlag(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/landing/node/flag", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			response.WriteJSON(w, response.Err(405, "仅支持 POST"))
			return
		}
		if _, _, err := userRoleFromRequest(r); err != nil {
			response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
			return
		}
		h.limitMutation(mutationLanding, h.landingNodeFlagSave)(w, r)
	})
}

// landingNodeFlagSave — POST /api/v1/landing/node/flag {id, nameFlag}: the
// owner (or an admin) sets a node's 国旗. One column write: the flag only
// names links and subscription nodes, nothing is pushed to the agent.
func (h *Handler) landingNodeFlagSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID       int64   `json:"id"`
		NameFlag *string `json:"nameFlag"`
	}
	if err := landingDecode(r, &req); err != nil {
		landingError(w, err)
		return
	}
	if req.NameFlag == nil {
		landingError(w, errors.New("请求参数错误"))
		return
	}
	n, err := h.landingOwnedNode(r, req.ID)
	if err != nil {
		landingError(w, err)
		return
	}
	stored, err := repo.NormalizeLandingNameFlag(*req.NameFlag)
	if err != nil {
		landingError(w, err)
		return
	}
	if stored != n.NameFlag {
		if err := h.repo.SetLandingNodeNameFlag(n.ID, stored); err != nil {
			landingError(w, err)
			return
		}
		n.NameFlag = stored
		// Subscriptions show the new names at once (like plan 256 renames).
		h.subState().cache.purgeUser(n.UserID)
	}
	view := h.landingNodeView(*n)
	if _, role, _ := userRoleFromRequest(r); role != 0 {
		hideLandingNodeEgressInternals(view)
	}
	response.WriteJSON(w, response.OK(view))
}
