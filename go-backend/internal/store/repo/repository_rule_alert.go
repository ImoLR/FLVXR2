package repo

import (
	"errors"

	"go-backend/internal/store/model"

	"gorm.io/gorm"
)

// Plan 337: rule alerts → admin Telegram. The panel keeps one row per alert
// (rule_alert_state) so transitions survive restarts; these are its reads and
// writes plus the one forward query of a pass.

// ListRuleAlertStates returns every stored rule alert row.
func (r *Repository) ListRuleAlertStates() ([]model.RuleAlertState, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	rows := []model.RuleAlertState{}
	if err := r.db.Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// SaveRuleAlertStates writes the changed rows of one pass (ID 0 = new) and
// deletes the pruned ones, in one transaction.
func (r *Repository) SaveRuleAlertStates(rows []model.RuleAlertState, deleteIDs []int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if len(rows) == 0 && len(deleteIDs) == 0 {
		return nil
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		for i := range rows {
			row := rows[i]
			if row.ID == 0 {
				if err := tx.Create(&row).Error; err != nil {
					return err
				}
				continue
			}
			if err := tx.Model(&model.RuleAlertState{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
				"subject": row.Subject, "state": row.State, "label": row.Label, "first_seen_at": row.FirstSeenAt,
				"last_seen_at": row.LastSeenAt, "notice_at": row.NoticeAt, "updated_time": row.UpdatedTime,
			}).Error; err != nil {
				return err
			}
		}
		if len(deleteIDs) > 0 {
			if err := tx.Where("id IN ?", deleteIDs).Delete(&model.RuleAlertState{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// RuleAlertForward is the slice of a forward a rule-alert pass needs: names
// for the text, the mainland-landing flag and the 线路机 inputs.
type RuleAlertForward struct {
	ID              int64  `gorm:"column:id"`
	Name            string `gorm:"column:name"`
	UserID          int64  `gorm:"column:user_id"`
	UserName        string `gorm:"column:user_name"`
	TunnelID        int64  `gorm:"column:tunnel_id"`
	TunnelName      string `gorm:"column:tunnel_name"`
	RemoteAddr      string `gorm:"column:remote_addr"`
	Mode            string `gorm:"column:mode"`
	LandingNodeID   int64  `gorm:"column:landing_node_id"`
	Status          int    `gorm:"column:status"`
	CNBlocked       bool   `gorm:"column:cn_blocked"`
	CNBlockedReason string `gorm:"column:cn_blocked_reason"`
}

// RuleAlertForwards returns every forward with its tunnel name (one query).
func (r *Repository) RuleAlertForwards() ([]RuleAlertForward, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	rows := []RuleAlertForward{}
	err := r.db.Table("forward").
		Select("forward.id, forward.name, forward.user_id, forward.user_name, forward.tunnel_id, COALESCE(tunnel.name, '') AS tunnel_name, forward.remote_addr, forward.mode, forward.landing_node_id, forward.status, forward.cn_blocked, forward.cn_blocked_reason").
		Joins("LEFT JOIN tunnel ON tunnel.id = forward.tunnel_id").
		Order("forward.id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}
