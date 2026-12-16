package model

// Plan 417 「TG 面板」: panel users bound to Telegram users (Mini App login,
// bot quick commands, two-way relay, 发送通知). The bot token stays in
// vite_config (tg_bot_*); these tables hold links, single-use bind codes
// (hashed), the relay map and the small broadcast log.

// TGUserLink binds one panel user to one Telegram user. A panel user has at
// most one Telegram user (unique user_id); one Telegram user may own several
// panel users (e.g. usb + usb2).
type TGUserLink struct {
	ID         int64  `gorm:"primaryKey;autoIncrement" json:"-"`
	UserID     int64  `gorm:"column:user_id;not null;uniqueIndex:idx_tg_user_link_user" json:"userId"`
	TGUserID   int64  `gorm:"column:tg_user_id;not null;index:idx_tg_user_link_tg" json:"tgUserId"`
	TGUsername string `gorm:"column:tg_username;type:varchar(64);not null;default:''" json:"tgUsername"`
	TGName     string `gorm:"column:tg_name;type:varchar(128);not null;default:''" json:"tgName"`
	BoundTime  int64  `gorm:"column:bound_time;not null;default:0" json:"boundTime"`
	LastSeen   int64  `gorm:"column:last_seen;not null;default:0" json:"lastSeen"`
}

func (TGUserLink) TableName() string { return "tg_user_link" }

// TGUserBindCode is the one pending bind link of a panel user: only the
// SHA-256 of the code is stored; single use, regenerating replaces it.
type TGUserBindCode struct {
	ID          int64  `gorm:"primaryKey;autoIncrement" json:"-"`
	CodeHash    string `gorm:"column:code_hash;type:varchar(64);not null;uniqueIndex:idx_tg_user_bind_code_hash" json:"-"`
	UserID      int64  `gorm:"column:user_id;not null;uniqueIndex:idx_tg_user_bind_code_user" json:"userId"`
	ExpiresAt   int64  `gorm:"column:expires_at;not null;default:0" json:"expiresAt"`
	CreatedBy   int64  `gorm:"column:created_by;not null;default:0" json:"createdBy"`
	CreatedTime int64  `gorm:"column:created_time;not null;default:0" json:"createdTime"`
}

func (TGUserBindCode) TableName() string { return "tg_user_bind_code" }

// TGRelayMap remembers which Telegram user a relayed message in an admin chat
// came from, so an admin's reply goes back to that user (pruned after 30 days).
type TGRelayMap struct {
	ID             int64 `gorm:"primaryKey;autoIncrement" json:"-"`
	AdminChatID    int64 `gorm:"column:admin_chat_id;not null;uniqueIndex:idx_tg_relay_map_msg,priority:1" json:"adminChatId"`
	AdminMessageID int64 `gorm:"column:admin_message_id;not null;uniqueIndex:idx_tg_relay_map_msg,priority:2" json:"adminMessageId"`
	TGUserID       int64 `gorm:"column:tg_user_id;not null" json:"tgUserId"`
	CreatedTime    int64 `gorm:"column:created_time;not null;default:0;index:idx_tg_relay_map_time" json:"createdTime"`
}

func (TGRelayMap) TableName() string { return "tg_relay_map" }

// TGBroadcastLog is one 「发送通知」 run (the admin card shows the last 20).
// Results is a JSON list of per-recipient outcomes (one per Telegram user).
type TGBroadcastLog struct {
	ID          int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedTime int64  `gorm:"column:created_time;not null;default:0" json:"createdTime"`
	FinishedAt  int64  `gorm:"column:finished_at;not null;default:0" json:"finishedAt"`
	CreatedBy   string `gorm:"column:created_by;type:varchar(100);not null;default:''" json:"createdBy"`
	Mode        string `gorm:"column:mode;type:varchar(16);not null;default:''" json:"mode"`
	Text        string `gorm:"column:text;type:text;not null" json:"text"`
	HasImage    bool   `gorm:"column:has_image;not null;default:false" json:"hasImage"`
	Status      string `gorm:"column:status;type:varchar(16);not null;default:''" json:"status"`
	Total       int    `gorm:"column:total;not null;default:0" json:"total"`
	Sent        int    `gorm:"column:sent;not null;default:0" json:"sent"`
	Failed      int    `gorm:"column:failed;not null;default:0" json:"failed"`
	// Round 2: skipped by the send rules right before the send.
	Skipped        int    `gorm:"column:skipped;not null;default:0" json:"skipped"`
	IncludeExpired bool   `gorm:"column:include_expired;not null;default:false" json:"includeExpired"`
	Results        string `gorm:"column:results;type:text;not null" json:"-"`
}

func (TGBroadcastLog) TableName() string { return "tg_broadcast_log" }

// TGUserPref (round 2) holds one Telegram user's settings — one person,
// whatever number of panel accounts he has: 接收通知 (no row = on) and
// whether the bot was refused with 「blocked」 (kept until he writes to the
// bot again). Deleted with his last link.
type TGUserPref struct {
	ID          int64 `gorm:"primaryKey;autoIncrement" json:"-"`
	TGUserID    int64 `gorm:"column:tg_user_id;not null;uniqueIndex:idx_tg_user_pref_tg" json:"tgUserId"`
	NotifyOff   bool  `gorm:"column:notify_off;not null;default:false" json:"notifyOff"`
	BlockedAt   int64 `gorm:"column:blocked_at;not null;default:0" json:"blockedAt"`
	UpdatedTime int64 `gorm:"column:updated_time;not null;default:0" json:"updatedTime"`
}

func (TGUserPref) TableName() string { return "tg_user_pref" }
