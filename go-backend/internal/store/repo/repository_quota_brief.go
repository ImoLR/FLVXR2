package repo

// Plan 445: the admin's at-a-glance quota of many users at once — the 主页
// 「流量排行」 row tags and the Telegram 「查看用户」 list. The numbers are the
// ones each user's own TG 「我的状态」 shows (总流量 = in + out against the
// account's GB; a server counts as used up when 我的状态 shows it red: 已用完
// or 流量池已用完). A fixed number of small queries for any number of users;
// only users who really have something used up get their related servers read
// (so the marker never disagrees with the user's own page).

import (
	"errors"
	"fmt"
	"time"

	"go-backend/internal/store/model"
)

// UserQuotaBrief is one user's account total and the number of his server
// quotas (or 流量池) that are used up right now.
type UserQuotaBrief struct {
	FlowGB    int64 `json:"flowGb"`              // 99999 = 不限
	Used      int64 `json:"used"`                // in + out bytes (the account counter)
	ResetDay  int64 `json:"resetDay"`            // day of month, 0 = 不归零
	Exhausted int   `json:"exhausted,omitempty"` // servers shown 已用完 / 流量池已用完
}

// UserQuotaBriefs returns the brief of every listed user (unknown ids are
// left out). Admin accounts get their total only (they have no server quotas).
func (r *Repository) UserQuotaBriefs(userIDs []int64, now time.Time) (map[int64]UserQuotaBrief, error) {
	out := map[int64]UserQuotaBrief{}
	if r == nil || r.db == nil {
		return out, errors.New("repository not initialized")
	}
	if len(userIDs) == 0 {
		return out, nil
	}
	var users []model.User
	if err := r.db.Select("id", "role_id", "flow", "in_flow", "out_flow", "flow_reset_time").
		Where("id IN ?", userIDs).Find(&users).Error; err != nil {
		return nil, err
	}
	periods := map[int64]int64{}
	ids := make([]int64, 0, len(users))
	for _, u := range users {
		out[u.ID] = UserQuotaBrief{FlowGB: u.Flow, Used: u.InFlow + u.OutFlow, ResetDay: u.FlowResetTime}
		if u.RoleID != 0 {
			periods[u.ID] = LandingPeriodKey(u.FlowResetTime, now)
			ids = append(ids, u.ID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	// Only a (user, server) with a quota row or a 流量池 can be used up.
	var keys []ServerQuotaKey
	seen := map[ServerQuotaKey]bool{}
	add := func(rows []ServerQuotaKey) {
		for _, k := range rows {
			if !seen[k] && k.RefID > 0 {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	var quotaKeys, poolKeys []ServerQuotaKey
	if err := r.db.Model(&model.UserServerQuota{}).Select("user_id, server_kind AS kind, server_ref_id AS ref_id").
		Where("user_id IN ?", ids).Scan(&quotaKeys).Error; err != nil {
		return nil, err
	}
	add(quotaKeys)
	if err := r.db.Model(&model.UserTrafficPoolMember{}).Select("user_id, server_kind AS kind, server_ref_id AS ref_id").
		Where("user_id IN ?", ids).Scan(&poolKeys).Error; err != nil {
		return nil, err
	}
	add(poolKeys)
	rows, err := r.serverTrafficOf(keys, periods)
	if err != nil {
		return nil, err
	}
	used := map[int64][]ServerQuotaKey{}
	for _, k := range keys {
		if row := rows[k]; row.Exhausted || row.PoolPaused {
			used[k.UserID] = append(used[k.UserID], k)
		}
	}
	// 我的状态 lists the user's related servers only (UserServerTraffic): a
	// used-up quota left on a server he no longer has is not shown there.
	for uid, list := range used {
		related, err := r.UserRelatedServers(uid)
		if err != nil {
			return nil, err
		}
		have := make(map[string]bool, len(related))
		for _, s := range related {
			have[fmt.Sprintf("%s:%d", s.ServerKind, s.ServerRefID)] = true
		}
		b := out[uid]
		for _, k := range list {
			if have[fmt.Sprintf("%s:%d", k.Kind, k.RefID)] {
				b.Exhausted++
			}
		}
		out[uid] = b
	}
	return out, nil
}

// UserLastActiveDays returns, per user, the latest day (YYYYMMDD, UTC+8) with
// billed traffic in the daily rollup (users without any are left out).
func (r *Repository) UserLastActiveDays() (map[int64]int64, error) {
	out := map[int64]int64{}
	if r == nil || r.db == nil {
		return out, errors.New("repository not initialized")
	}
	var rows []struct {
		UserID int64
		Day    int64
	}
	if err := r.db.Model(&model.TrafficDaily{}).Select("user_id, MAX(day) AS day").
		Where("server_kind = ? AND in_bytes + out_bytes > 0", TrafficKindTotal).
		Group("user_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.UserID] = row.Day
	}
	return out, nil
}
