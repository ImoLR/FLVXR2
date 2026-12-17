package repo

// Plan 419 round 4b: 「我的节点」 on the Telegram 「线路状态」 page marks the
// nodes a client in mainland China cannot use directly (「仅中转」): plan
// 149's 「禁止大陆直连」 — an enabled 封锁 rule for source geoip:cn whose
// 节点协议 covers the node (the seeded one: SS nodes). The rule may sit in
// any layer the node gets: 全局·强制 / 全局·默认, the 路由方案 of its server
// (or the node's own override) or the owner's node rules. Nothing else is
// guessed from names or protocols.

import (
	"encoding/json"

	"go-backend/internal/landingegress"
	"go-backend/internal/store/model"
)

// TGUserHasLandingNode: whether the user owns any landing node (one indexed
// probe), so 「线路状态」 skips the 落地 snapshot for users without lines to
// a panel landing and without nodes.
func (r *Repository) TGUserHasLandingNode(userID int64) (bool, error) {
	if r == nil || r.db == nil {
		return false, nil
	}
	ids := []int64{}
	err := r.db.Model(&model.LandingNode{}).Where("user_id = ?", userID).Limit(1).Pluck("id", &ids).Error
	return len(ids) > 0, err
}

// landingCNSource is the source matcher of 「禁止大陆直连」.
const landingCNSource = "geoip:cn"

// BlocksCNDirect reports an enabled 封锁 rule for mainland-China sources that
// covers a node of this protocol.
func BlocksCNDirect(rules []landingegress.Rule, protocol string) bool {
	for _, r := range rules {
		if !r.Enabled || r.Action != landingegress.ActionBlock || !landingegress.RuleAppliesTo(r, protocol) {
			continue
		}
		for _, s := range r.SourceIPs {
			if s == landingCNSource {
				return true
			}
		}
	}
	return false
}

type tgNodeRouteRow struct {
	ID              int64  `gorm:"column:id"`
	Protocol        string `gorm:"column:protocol"`
	LandingServerID int64  `gorm:"column:landing_server_id"`
	RouteProfileID  *int64 `gorm:"column:route_profile_id"`
	RouteRules      string `gorm:"column:route_rules"`
	RouteRuleCount  int    `gorm:"column:route_rule_count"`
}

// TGNodesRelayOnly returns the ids (of nodeIDs) a mainland client cannot
// reach directly. serverProfile = landing server id → its 路由方案 (the
// servers the caller already loaded). Reads: the global rules (1 query), the
// nodes' route columns (1 query) and the profiles only when one is in use.
func (r *Repository) TGNodesRelayOnly(nodeIDs []int64, serverProfile map[int64]int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if r == nil || r.db == nil || len(nodeIDs) == 0 {
		return out, nil
	}
	global, _, _, err := landingSettings(r.db)
	if err != nil {
		return nil, err
	}
	rows := []tgNodeRouteRow{}
	if err := r.db.Model(&model.LandingNode{}).Select("id, protocol, landing_server_id, route_profile_id, route_rules, route_rule_count").
		Where("id IN ?", nodeIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	profileOf := func(n tgNodeRouteRow) int64 {
		return landingegress.EffectiveProfile(serverProfile[n.LandingServerID], n.RouteProfileID)
	}
	profiles := map[int64]landingegress.Profile{}
	for _, n := range rows {
		if profileOf(n) > 0 {
			list, err := r.ListLandingRouteProfiles()
			if err != nil {
				return nil, err
			}
			for _, m := range list {
				profiles[m.ID] = ProfileFromModel(m)
			}
			break
		}
	}
	for _, n := range rows {
		blocked := BlocksCNDirect(global.Forced, n.Protocol) || BlocksCNDirect(global.Default, n.Protocol)
		if !blocked {
			if p, ok := profiles[profileOf(n)]; ok {
				blocked = BlocksCNDirect(p.Rules, n.Protocol)
			}
		}
		if !blocked && n.RouteRuleCount > 0 {
			var own []landingegress.Rule
			if json.Unmarshal([]byte(n.RouteRules), &own) == nil {
				blocked = BlocksCNDirect(own, n.Protocol)
			}
		}
		if blocked {
			out[n.ID] = true
		}
	}
	return out, nil
}
