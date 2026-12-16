package repo

// Plan 417 「TG 面板」: panel user ↔ Telegram user links, single-use bind
// codes (stored hashed), the relay map and the 「发送通知」 log.

import (
	"errors"

	"gorm.io/gorm"

	"go-backend/internal/store/model"
)

// TGLinkedUser is a link plus the panel user it belongs to.
type TGLinkedUser struct {
	model.TGUserLink
	Name    string `gorm:"column:name" json:"name"`
	RoleID  int    `gorm:"column:role_id" json:"roleId"`
	Status  int    `gorm:"column:status" json:"status"`
	ExpTime int64  `gorm:"column:exp_time" json:"expTime"`
}

// TGUserDirEntry is one panel user for the 「发送通知」 picker.
type TGUserDirEntry struct {
	ID      int64  `gorm:"column:id" json:"id"`
	Name    string `gorm:"column:name" json:"name"`
	RoleID  int    `gorm:"column:role_id" json:"roleId"`
	Status  int    `gorm:"column:status" json:"status"`
	ExpTime int64  `gorm:"column:exp_time" json:"expTime"`
}

// maxBroadcastLogs: the admin sees the last 20 sends.
const maxBroadcastLogs = 20

func (r *Repository) tgLinkedQuery() *gorm.DB {
	return r.db.Table("tg_user_link AS l").
		Select(`l.id, l.user_id, l.tg_user_id, l.tg_username, l.tg_name, l.bound_time, l.last_seen, u."user" AS name, u.role_id, u.status, u.exp_time`).
		Joins(`JOIN "user" AS u ON u.id = l.user_id`)
}

// TGLinksByTG: the panel users linked to one Telegram user (deleted users
// are skipped), oldest link first.
func (r *Repository) TGLinksByTG(tgUserID int64) ([]TGLinkedUser, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	out := []TGLinkedUser{}
	err := r.tgLinkedQuery().Where("l.tg_user_id = ?", tgUserID).Order("l.user_id ASC").Scan(&out).Error
	return out, err
}

// TGListLinks: every link of an existing user.
func (r *Repository) TGListLinks() ([]TGLinkedUser, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	out := []TGLinkedUser{}
	err := r.tgLinkedQuery().Order("l.user_id ASC").Scan(&out).Error
	return out, err
}

// TGLinkForUser: the user's link, nil when not bound.
func (r *Repository) TGLinkForUser(userID int64) (*model.TGUserLink, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var l model.TGUserLink
	err := r.db.Where("user_id = ?", userID).First(&l).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

// TGSetBindCode stores the user's one pending bind code (hash only),
// replacing (= revoking) any older one.
func (r *Repository) TGSetBindCode(c model.TGUserBindCode) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", c.UserID).Delete(&model.TGUserBindCode{}).Error; err != nil {
			return err
		}
		c.ID = 0
		return tx.Create(&c).Error
	})
}

// TGBindCodeFor: the user's pending bind code row (no code, only its
// expiry), nil when none.
func (r *Repository) TGBindCodeFor(userID int64) (*model.TGUserBindCode, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var c model.TGUserBindCode
	err := r.db.Where("user_id = ?", userID).First(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// TGBindCodeExists: a pending 授权码 with this hash exists.
func (r *Repository) TGBindCodeExists(hash string) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("repository not initialized")
	}
	var n int64
	err := r.db.Model(&model.TGUserBindCode{}).Where("code_hash = ?", hash).Count(&n).Error
	return n > 0, err
}

// TGLinkTGIDs: the Telegram users a panel user is linked to (≤ 1; the
// JWT check of Mini App tokens).
func (r *Repository) TGLinkTGIDs(userID int64) ([]int64, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var ids []int64
	err := r.db.Model(&model.TGUserLink{}).Where("user_id = ?", userID).Pluck("tg_user_id", &ids).Error
	return ids, err
}

// TGRevokeBindCode drops the user's pending bind code.
func (r *Repository) TGRevokeBindCode(userID int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Where("user_id = ?", userID).Delete(&model.TGUserBindCode{}).Error
}

// TGBindWithCode consumes the code (any outcome deletes the row: single
// use) and, when it was valid, links the panel user to the Telegram user
// (replacing the user's earlier link). userID 0 = invalid / expired / used.
func (r *Repository) TGBindWithCode(codeHash string, link model.TGUserLink, now int64) (int64, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("repository not initialized")
	}
	var userID int64
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var c model.TGUserBindCode
		err := tx.Where("code_hash = ?", codeHash).First(&c).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		res := tx.Where("id = ?", c.ID).Delete(&model.TGUserBindCode{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 || c.ExpiresAt <= now {
			return nil
		}
		var n int64
		if err := tx.Model(&model.User{}).Where("id = ?", c.UserID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		var old []int64
		if err := tx.Model(&model.TGUserLink{}).Where("user_id = ?", c.UserID).Pluck("tg_user_id", &old).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", c.UserID).Delete(&model.TGUserLink{}).Error; err != nil {
			return err
		}
		link.ID = 0
		link.UserID = c.UserID
		link.BoundTime = now
		link.LastSeen = now
		if err := tx.Create(&link).Error; err != nil {
			return err
		}
		// Re-bound to another Telegram user: the old one may have no link left.
		if err := tgDropOrphansTx(tx, old); err != nil {
			return err
		}
		userID = c.UserID
		return nil
	})
	return userID, err
}

// tgDropOrphansTx: a Telegram user that has no link left loses his relay
// mappings (the rows keep only a 0 Telegram id, so an admin reply to them
// is refused 「该用户已删除或已解绑」) and his prefs.
func tgDropOrphansTx(tx *gorm.DB, tgIDs []int64) error {
	seen := map[int64]bool{}
	for _, id := range tgIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		var n int64
		if err := tx.Model(&model.TGUserLink{}).Where("tg_user_id = ?", id).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if err := tx.Model(&model.TGRelayMap{}).Where("tg_user_id = ?", id).Update("tg_user_id", 0).Error; err != nil {
			return err
		}
		if err := tx.Where("tg_user_id = ?", id).Delete(&model.TGUserPref{}).Error; err != nil {
			return err
		}
	}
	return nil
}

// tgUnlinkUserTx: one panel user's link + pending 授权码 go, and a Telegram
// user left without links loses relay mappings and prefs (user delete and
// 解绑 use it inside their transaction).
func tgUnlinkUserTx(tx *gorm.DB, userID int64) error {
	var tgIDs []int64
	if err := tx.Model(&model.TGUserLink{}).Where("user_id = ?", userID).Pluck("tg_user_id", &tgIDs).Error; err != nil {
		return err
	}
	if err := tx.Where("user_id = ?", userID).Delete(&model.TGUserLink{}).Error; err != nil {
		return err
	}
	if err := tx.Where("user_id = ?", userID).Delete(&model.TGUserBindCode{}).Error; err != nil {
		return err
	}
	return tgDropOrphansTx(tx, tgIDs)
}

// TGUnlinkUser removes one panel user's link and pending 授权码 (admin /
// 个人中心 解绑), in one transaction with the orphan cleanup.
func (r *Repository) TGUnlinkUser(userID int64) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("repository not initialized")
	}
	var had int64
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.TGUserLink{}).Where("user_id = ?", userID).Count(&had).Error; err != nil {
			return err
		}
		return tgUnlinkUserTx(tx, userID)
	})
	return had > 0, err
}

// TGUnlinkTG removes every link of one Telegram user (bot /unbind) with his
// relay mappings and prefs, in one transaction.
func (r *Repository) TGUnlinkTG(tgUserID int64) (int64, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("repository not initialized")
	}
	var n int64
	err := r.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Where("tg_user_id = ?", tgUserID).Delete(&model.TGUserLink{})
		if res.Error != nil {
			return res.Error
		}
		n = res.RowsAffected
		return tgDropOrphansTx(tx, []int64{tgUserID})
	})
	return n, err
}

// TGLinkedUserIDs: panel users linked to a Telegram user (raw links).
func (r *Repository) TGLinkedUserIDs(tgUserID int64) ([]int64, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var ids []int64
	err := r.db.Model(&model.TGUserLink{}).Where("tg_user_id = ?", tgUserID).Order("user_id ASC").Pluck("user_id", &ids).Error
	return ids, err
}

// TGUserState is what the send rules need of one panel user.
type TGUserState struct {
	ID      int64 `gorm:"column:id"`
	Status  int   `gorm:"column:status"`
	ExpTime int64 `gorm:"column:exp_time"`
}

// TGUserStates: existing users among ids (a missing id = deleted).
func (r *Repository) TGUserStates(ids []int64) (map[int64]TGUserState, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	out := map[int64]TGUserState{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []TGUserState
	if err := r.db.Model(&model.User{}).Select("id, status, exp_time").Where("id IN ?", ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, u := range rows {
		out[u.ID] = u
	}
	return out, nil
}

// TGPrefGet: a Telegram user's prefs (no row = defaults: 接收通知 on).
func (r *Repository) TGPrefGet(tgUserID int64) (model.TGUserPref, error) {
	if r == nil || r.db == nil {
		return model.TGUserPref{}, errors.New("repository not initialized")
	}
	var p model.TGUserPref
	err := r.db.Where("tg_user_id = ?", tgUserID).Limit(1).Find(&p).Error
	p.TGUserID = tgUserID
	return p, err
}

// TGPrefsAll: every stored pref by Telegram user (directory / preview).
func (r *Repository) TGPrefsAll() (map[int64]model.TGUserPref, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var rows []model.TGUserPref
	if err := r.db.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[int64]model.TGUserPref, len(rows))
	for _, p := range rows {
		out[p.TGUserID] = p
	}
	return out, nil
}

// tgPrefUpsert writes one pref column for a Telegram user that still has a
// link (none = nothing to remember, no row).
func (r *Repository) tgPrefUpsert(tgUserID int64, col string, val interface{}, now int64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&model.TGUserLink{}).Where("tg_user_id = ?", tgUserID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		res := tx.Model(&model.TGUserPref{}).Where("tg_user_id = ?", tgUserID).Updates(map[string]interface{}{col: val, "updated_time": now})
		if res.Error != nil || res.RowsAffected > 0 {
			return res.Error
		}
		row := map[string]interface{}{"tg_user_id": tgUserID, "notify_off": false, "blocked_at": int64(0), "updated_time": now}
		row[col] = val
		return tx.Model(&model.TGUserPref{}).Create(row).Error
	})
}

// TGPrefSetNotify switches 接收通知 (on = default).
func (r *Repository) TGPrefSetNotify(tgUserID int64, on bool, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.tgPrefUpsert(tgUserID, "notify_off", !on, now)
}

// TGPrefSetBlocked remembers (at > 0) that the bot was blocked, or forgets
// it (0; a read first, so the common case writes nothing).
func (r *Repository) TGPrefSetBlocked(tgUserID int64, at int64, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if at <= 0 {
		var blocked []int64
		if err := r.db.Model(&model.TGUserPref{}).Where("tg_user_id = ? AND blocked_at > 0", tgUserID).Limit(1).Pluck("id", &blocked).Error; err != nil || len(blocked) == 0 {
			return err
		}
		return r.db.Model(&model.TGUserPref{}).Where("tg_user_id = ?", tgUserID).Updates(map[string]interface{}{"blocked_at": int64(0), "updated_time": now}).Error
	}
	return r.tgPrefUpsert(tgUserID, "blocked_at", at, now)
}

// TGTouchLinks refreshes last_seen (and the Telegram name when given).
func (r *Repository) TGTouchLinks(tgUserID int64, username, name string, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	upd := map[string]interface{}{"last_seen": now}
	if username != "" || name != "" {
		upd["tg_username"] = username
		upd["tg_name"] = name
	}
	return r.db.Model(&model.TGUserLink{}).Where("tg_user_id = ?", tgUserID).Updates(upd).Error
}

// TGRelaySave remembers an admin-side relayed message.
func (r *Repository) TGRelaySave(m model.TGRelayMap) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	m.ID = 0
	return r.db.Create(&m).Error
}

// TGRelayFind: the Telegram user behind an admin-side message. found =
// it is a relayed message; tgUserID 0 = that user was deleted / unbound
// since (mapping cleared).
func (r *Repository) TGRelayFind(adminChatID, adminMessageID int64) (int64, bool, error) {
	if r == nil || r.db == nil {
		return 0, false, errors.New("repository not initialized")
	}
	var m model.TGRelayMap
	err := r.db.Where("admin_chat_id = ? AND admin_message_id = ?", adminChatID, adminMessageID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return m.TGUserID, true, nil
}

// TGRelayPrune drops relay rows older than before (ms) and expired bind codes.
func (r *Repository) TGRelayPrune(before, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if err := r.db.Where("created_time < ?", before).Delete(&model.TGRelayMap{}).Error; err != nil {
		return err
	}
	return r.db.Where("expires_at <= ?", now).Delete(&model.TGUserBindCode{}).Error
}

// TGUserCounts: the user's forwards and live landing nodes (bot /me).
func (r *Repository) TGUserCounts(userID int64) (forwards int64, landings int64, err error) {
	if r == nil || r.db == nil {
		return 0, 0, errors.New("repository not initialized")
	}
	if err = r.db.Model(&model.Forward{}).Where("user_id = ?", userID).Count(&forwards).Error; err != nil {
		return
	}
	err = r.db.Model(&model.LandingNode{}).Where("user_id = ? AND delete_pending = ?", userID, false).Count(&landings).Error
	return
}

// TGUsersOnLandingServers: users with a landing node on one of the servers
// or a forward that ends at such a node (「发送通知」 by 落地服务器).
func (r *Repository) TGUsersOnLandingServers(serverIDs []int64) ([]int64, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	if len(serverIDs) == 0 {
		return []int64{}, nil
	}
	var a, b []int64
	if err := r.db.Model(&model.LandingNode{}).Distinct("user_id").Where("landing_server_id IN ?", serverIDs).Pluck("user_id", &a).Error; err != nil {
		return nil, err
	}
	nodes := r.db.Model(&model.LandingNode{}).Select("id").Where("landing_server_id IN ?", serverIDs)
	if err := r.db.Model(&model.Forward{}).Distinct("user_id").Where("landing_node_id > 0 AND landing_node_id IN (?)", nodes).Pluck("user_id", &b).Error; err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	out := make([]int64, 0, len(a)+len(b))
	for _, id := range append(a, b...) {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

// TGUserDirectory: every panel user (id, name, role, status) for the picker.
func (r *Repository) TGUserDirectory() ([]TGUserDirEntry, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	out := []TGUserDirEntry{}
	err := r.db.Model(&model.User{}).Select(`id, "user" AS name, role_id, status, exp_time`).Order("id ASC").Scan(&out).Error
	return out, err
}

// TGBroadcastCreate stores a new send log row and keeps only the newest 20.
func (r *Repository) TGBroadcastCreate(l *model.TGBroadcastLog) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	l.ID = 0
	if err := r.db.Create(l).Error; err != nil {
		return err
	}
	var keep []int64
	if err := r.db.Model(&model.TGBroadcastLog{}).Order("id DESC").Limit(maxBroadcastLogs).Pluck("id", &keep).Error; err != nil {
		return err
	}
	if len(keep) < maxBroadcastLogs {
		return nil
	}
	return r.db.Where("id NOT IN ?", keep).Delete(&model.TGBroadcastLog{}).Error
}

// TGBroadcastSave updates the progress of a send.
func (r *Repository) TGBroadcastSave(l *model.TGBroadcastLog) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.TGBroadcastLog{}).Where("id = ?", l.ID).Updates(map[string]interface{}{
		"status": l.Status, "sent": l.Sent, "failed": l.Failed, "skipped": l.Skipped, "results": l.Results, "finished_at": l.FinishedAt,
	}).Error
}

// TGBroadcastList: the newest sends first.
func (r *Repository) TGBroadcastList() ([]model.TGBroadcastLog, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	out := []model.TGBroadcastLog{}
	err := r.db.Order("id DESC").Limit(maxBroadcastLogs).Find(&out).Error
	return out, err
}

// TGBroadcastFailStale marks sends left 「sending」 by a restart as stopped.
func (r *Repository) TGBroadcastFailStale(now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.TGBroadcastLog{}).Where("status = ?", "sending").Updates(map[string]interface{}{"status": "stopped", "finished_at": now}).Error
}

// TGForwardCounts: the user's forwards by state for 「我的状态」 — status 1
// with at least one entry node online = running, status 1 with every entry
// node offline = offline, 0 = paused, anything else = abnormal. Entry
// nodes = chain_tunnel rows of type 1 (a tunnel without any counts as
// running: nothing says otherwise). Three small queries, no N+1.
type TGForwardCount struct {
	Total, Running, Offline, Paused, Abnormal int
}

func (r *Repository) TGForwardCounts(userID int64) (TGForwardCount, error) {
	var out TGForwardCount
	if r == nil || r.db == nil {
		return out, errors.New("repository not initialized")
	}
	var fw []struct {
		TunnelID int64 `gorm:"column:tunnel_id"`
		Status   int   `gorm:"column:status"`
	}
	if err := r.db.Model(&model.Forward{}).Select("tunnel_id, status").Where("user_id = ?", userID).Scan(&fw).Error; err != nil {
		return out, err
	}
	tunnels := map[int64]bool{}
	for _, f := range fw {
		if f.Status == 1 {
			tunnels[f.TunnelID] = true
		}
	}
	// tunnel → (has entries, any entry online)
	type entryState struct{ any, online bool }
	entries := map[int64]entryState{}
	if len(tunnels) > 0 {
		ids := make([]int64, 0, len(tunnels))
		for id := range tunnels {
			ids = append(ids, id)
		}
		var rows []struct {
			TunnelID int64 `gorm:"column:tunnel_id"`
			Status   int   `gorm:"column:status"`
		}
		if err := r.db.Table("chain_tunnel AS ct").Select("ct.tunnel_id, n.status").
			Joins("JOIN node AS n ON n.id = ct.node_id").
			Where("ct.tunnel_id IN ? AND ct.chain_type = ?", ids, "1").Scan(&rows).Error; err != nil {
			return out, err
		}
		for _, e := range rows {
			st := entries[e.TunnelID]
			st.any = true
			st.online = st.online || e.Status == 1
			entries[e.TunnelID] = st
		}
	}
	for _, f := range fw {
		out.Total++
		switch f.Status {
		case 1:
			if st, ok := entries[f.TunnelID]; ok && st.any && !st.online {
				out.Offline++
			} else {
				out.Running++
			}
		case 0:
			out.Paused++
		default:
			out.Abnormal++
		}
	}
	return out, nil
}
