package repo

import (
	"errors"
	"fmt"
	"strings"

	"go-backend/internal/store/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Plan 338: an admin removes a 妙妙屋 shared landing server row that is over —
// the share is revoked (by 妙妙屋, or it vanished from the share list) and
// nothing in FLVX uses it any more. Its grants and per-server user / egress
// rows go with it; traffic and scan history rows stay.

// protectedSharedLandingHosts / Names: live business shares that are never
// deleted, whatever their state (user 11-25: hands off Boil Hinet 158).
var (
	protectedSharedLandingHosts = []string{"boilhinet.imgamer.top"}
	protectedSharedLandingNames = []string{"Boil Hinet 158"}
)

// ErrSharedLandingNotFound: no landing server with that id.
var ErrSharedLandingNotFound = errors.New("落地服务器不存在")

func sharedLandingProtected(s model.LandingServer) bool {
	host := strings.ToLower(strings.Trim(strings.TrimSpace(s.PublicHost), "[]."))
	for _, h := range protectedSharedLandingHosts {
		if host == h {
			return true
		}
	}
	name := strings.TrimSpace(s.Name)
	for _, n := range protectedSharedLandingNames {
		if strings.EqualFold(name, n) {
			return true
		}
	}
	return false
}

// SharedLandingDeleteBlock says why a landing server cannot be deleted ("" =
// it may be): only a revoked shared server that nothing uses qualifies.
func (r *Repository) SharedLandingDeleteBlock(s model.LandingServer) (string, error) {
	return sharedLandingDeleteBlockTx(r.db, s)
}

func sharedLandingDeleteBlockTx(tx *gorm.DB, s model.LandingServer) (string, error) {
	switch {
	case s.Source != "shared":
		return "只能删除妙妙屋共享服务器", nil
	case sharedLandingProtected(s):
		return "这台共享服务器在跑业务，不能删除", nil
	case SharedLandingCaps(&s).Status != "revoked":
		return "妙妙屋那边的共享还在（未收回），不能删除", nil
	}
	refs := []struct {
		m      interface{}
		where  string
		args   []interface{}
		reason string
	}{
		// Every node counts, also one waiting for deletion: forwards and 利群
		// rules point at nodes, so no node means no forward / 利群 use either.
		{&model.LandingNode{}, "landing_server_id = ?", []interface{}{s.ID}, "服务器上还有落地节点，先删除节点"},
		{&model.ForwardChainNode{}, "landing_server_id = ?", []interface{}{s.ID}, "仍有链式转发用到这台服务器"},
	}
	for _, ref := range refs {
		var n int64
		if err := tx.Model(ref.m).Where(ref.where, ref.args...).Count(&n).Error; err != nil {
			return "", err
		}
		if n > 0 {
			return ref.reason, nil
		}
	}
	return "", nil
}

// SharedLandingDeleteResult is what DeleteUnusedSharedLandingServer removed.
type SharedLandingDeleteResult struct {
	Server      model.LandingServer `json:"-"`
	UserGrants  int64               `json:"userGrants"`
	GroupGrants int64               `json:"groupGrants"`
	Quotas      int64               `json:"quotas"`
	PoolMembers int64               `json:"poolMembers"`
	Warp        int64               `json:"warp"`
	Alerts      int64               `json:"alerts"`
}

// DeleteUnusedSharedLandingServer re-checks the server under a row lock and
// deletes it with its grants (landing_server_user, landing_server_user_group),
// per-server user rows (user_server_quota / user_traffic_pool_member of kind
// landing), WARP devices and rule-alert states. landing_scan_event,
// landing_scan_peak and traffic_daily rows are history and stay.
func (r *Repository) DeleteUnusedSharedLandingServer(id int64) (SharedLandingDeleteResult, error) {
	var out SharedLandingDeleteResult
	if r == nil || r.db == nil {
		return out, errors.New("repository not initialized")
	}
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var s model.LandingServer
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&s, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrSharedLandingNotFound
			}
			return err
		}
		reason, err := sharedLandingDeleteBlockTx(tx, s)
		if err != nil {
			return err
		}
		if reason != "" {
			return errors.New(reason)
		}
		del := func(m interface{}, n *int64, where string, args ...interface{}) error {
			res := tx.Where(where, args...).Delete(m)
			*n = res.RowsAffected
			return res.Error
		}
		if err := del(&model.LandingServerUser{}, &out.UserGrants, "landing_server_id = ?", s.ID); err != nil {
			return err
		}
		if err := del(&model.LandingServerUserGroup{}, &out.GroupGrants, "landing_server_id = ?", s.ID); err != nil {
			return err
		}
		if err := del(&model.UserServerQuota{}, &out.Quotas, "server_kind = ? AND server_ref_id = ?", "landing", s.ID); err != nil {
			return err
		}
		if err := del(&model.UserTrafficPoolMember{}, &out.PoolMembers, "server_kind = ? AND server_ref_id = ?", "landing", s.ID); err != nil {
			return err
		}
		if err := del(&model.LandingWarpAccount{}, &out.Warp, "landing_server_id = ?", s.ID); err != nil {
			return err
		}
		// Rule-alert states of the server (plan 337): gone with it, so no
		// 「已恢复」 notice is sent for a server that no longer exists.
		if err := del(&model.RuleAlertState{}, &out.Alerts, "subject = ?", fmt.Sprintf("ls:%d", s.ID)); err != nil {
			return err
		}
		res := tx.Where("id = ? AND source = ?", s.ID, "shared").Delete(&model.LandingServer{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errors.New("删除失败：服务器已变化，请刷新后重试")
		}
		out.Server = s
		return nil
	})
	return out, err
}

// LandingServerGrantCounts: direct user grants and user-group grants of a
// landing server (what the plan 338 confirm dialog names).
func (r *Repository) LandingServerGrantCounts(id int64) (users, groups int64, err error) {
	if err = r.db.Model(&model.LandingServerUser{}).Where("landing_server_id = ?", id).Count(&users).Error; err != nil {
		return
	}
	err = r.db.Model(&model.LandingServerUserGroup{}).Where("landing_server_id = ?", id).Count(&groups).Error
	return
}
