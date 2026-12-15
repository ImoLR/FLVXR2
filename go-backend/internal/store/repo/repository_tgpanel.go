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
	ID     int64  `gorm:"column:id" json:"id"`
	Name   string `gorm:"column:name" json:"name"`
	RoleID int    `gorm:"column:role_id" json:"roleId"`
	Status int    `gorm:"column:status" json:"status"`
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
		userID = c.UserID
		return nil
	})
	return userID, err
}

// TGUnlinkUser removes one panel user's link.
func (r *Repository) TGUnlinkUser(userID int64) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("repository not initialized")
	}
	res := r.db.Where("user_id = ?", userID).Delete(&model.TGUserLink{})
	return res.RowsAffected > 0, res.Error
}

// TGUnlinkTG removes every link of one Telegram user (bot /unbind).
func (r *Repository) TGUnlinkTG(tgUserID int64) (int64, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("repository not initialized")
	}
	res := r.db.Where("tg_user_id = ?", tgUserID).Delete(&model.TGUserLink{})
	return res.RowsAffected, res.Error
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

// TGRelayFind: the Telegram user behind an admin-side message (0 = none).
func (r *Repository) TGRelayFind(adminChatID, adminMessageID int64) (int64, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("repository not initialized")
	}
	var m model.TGRelayMap
	err := r.db.Where("admin_chat_id = ? AND admin_message_id = ?", adminChatID, adminMessageID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return m.TGUserID, nil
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
	err := r.db.Model(&model.User{}).Select(`id, "user" AS name, role_id, status`).Order("id ASC").Scan(&out).Error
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
		"status": l.Status, "sent": l.Sent, "failed": l.Failed, "results": l.Results, "finished_at": l.FinishedAt,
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
