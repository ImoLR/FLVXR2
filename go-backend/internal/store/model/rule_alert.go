package model

// RuleAlertState (plan 337) is one rule alert the panel tracks for the admin
// Telegram notices: a 服务器 card ⚠ reason tied to a rule (出站与路由 失败,
// 禁止端口扫描 未生效, 厂商官网 未设置, Reality 防盗 …), a forward paused by the
// mainland-landing rule or a 线路机不合规 forward. One row per alert key; the
// row survives panel restarts so a notice already sent is never sent again.
//
// State: pending (seen, not told yet) | sent (told) | cleared (gone; the row
// keeps NoticeAt so a flapping alert waits out the hourly gap). The reserved
// key RuleAlertInitKey marks that the first pass ran (first-run summary).
type RuleAlertState struct {
	ID       int64  `gorm:"primaryKey;autoIncrement" json:"-"`
	AlertKey string `gorm:"column:alert_key;type:varchar(128);not null;uniqueIndex:idx_rule_alert_state_key" json:"key"`
	// Subject: the server / forward the alert is about ("ls:12", "fw:34").
	Subject string `gorm:"column:subject;type:varchar(32);not null;default:''" json:"subject"`
	State   string `gorm:"column:state;type:varchar(16);not null;default:''" json:"state"`
	// Label: the short name of the alert last seen (the recovery line).
	Label       string `gorm:"column:label;type:text;not null;default:''" json:"label"`
	FirstSeenAt int64  `gorm:"column:first_seen_at;not null;default:0" json:"firstSeenAt"`
	LastSeenAt  int64  `gorm:"column:last_seen_at;not null;default:0" json:"lastSeenAt"`
	NoticeAt    int64  `gorm:"column:notice_at;not null;default:0" json:"noticeAt"`
	UpdatedTime int64  `gorm:"column:updated_time;not null;default:0" json:"-"`
}

func (RuleAlertState) TableName() string { return "rule_alert_state" }

// RuleAlertInitKey is the marker row of the first rule-alert pass.
const RuleAlertInitKey = "~init"
