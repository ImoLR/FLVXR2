package model

// Plan 396 「手机本地」 for FLVX forwards (hot-pluggable module, master switch
// vite_config phone_local_enabled). Own tables only; removing the module =
// dropping these three tables and the phone_local_* vite_config keys.

// PhoneLocalEntry: one entry node's phone-access port (one per node, not per
// forward) and its TLS identity (the App pins the certificate).
type PhoneLocalEntry struct {
	ID     int64 `gorm:"primaryKey;autoIncrement" json:"id"`
	NodeID int64 `gorm:"not null;uniqueIndex" json:"nodeId"`
	Port   int   `gorm:"not null;default:0" json:"port"`
	// CertPEM / KeyPEM: self-signed ECDSA P-256, made by the panel; Pin =
	// hex SHA-256 of the certificate DER.
	CertPEM string `gorm:"type:text;not null;default:''" json:"-"`
	KeyPEM  string `gorm:"type:text;not null;default:''" json:"-"`
	Pin     string `gorm:"type:varchar(64);not null;default:''" json:"pin"`
	// State: "" (not pushed yet) | ok | busy (port taken on the host) | error.
	State       string `gorm:"type:varchar(16);not null;default:''" json:"state"`
	LastError   string `gorm:"type:varchar(255);not null;default:''" json:"lastError"`
	CreatedTime int64  `gorm:"not null;default:0" json:"createdTime"`
	UpdatedTime int64  `gorm:"not null;default:0" json:"updatedTime"`
}

func (PhoneLocalEntry) TableName() string { return "phone_local_entry" }

// PhoneLocalDevice: one App installation of a user. The credential is
// derived (HMAC of the panel secret, user, device and Epoch), never stored;
// bumping Epoch revokes it.
type PhoneLocalDevice struct {
	ID           int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID       int64  `gorm:"not null;index;uniqueIndex:idx_phone_local_device_user_key,priority:1" json:"userId"`
	DeviceKey    string `gorm:"type:varchar(64);not null;uniqueIndex:idx_phone_local_device_user_key,priority:2" json:"-"`
	Name         string `gorm:"type:varchar(64);not null;default:''" json:"name"`
	Epoch        int    `gorm:"not null;default:1" json:"-"`
	CreatedTime  int64  `gorm:"not null;default:0" json:"createdTime"`
	LastSeenTime int64  `gorm:"not null;default:0" json:"lastSeenTime"`
}

func (PhoneLocalDevice) TableName() string { return "phone_local_device" }

// Port book kinds.
const (
	PhoneLocalPortForward = "f" // an FLVX forward of the user
	PhoneLocalPortLeiKwan = "k" // a 利群 rule (vendor port, reserved, never moved)
)

// PhoneLocalPort: the user's port book — which 127.0.0.1 port a forward (or a
// 利群 rule) has on the user's phones. Stable once assigned.
type PhoneLocalPort struct {
	ID          int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID      int64  `gorm:"not null;index;uniqueIndex:idx_phone_local_port_ref,priority:1;uniqueIndex:idx_phone_local_port_port,priority:1" json:"userId"`
	Kind        string `gorm:"type:varchar(1);not null;uniqueIndex:idx_phone_local_port_ref,priority:2" json:"kind"`
	RefID       int64  `gorm:"not null;uniqueIndex:idx_phone_local_port_ref,priority:3" json:"refId"`
	LocalPort   int    `gorm:"not null;uniqueIndex:idx_phone_local_port_port,priority:2" json:"localPort"`
	Remapped    bool   `gorm:"not null;default:false" json:"remapped"`
	CreatedTime int64  `gorm:"not null;default:0" json:"createdTime"`
	UpdatedTime int64  `gorm:"not null;default:0" json:"updatedTime"`
}

func (PhoneLocalPort) TableName() string { return "phone_local_port" }
