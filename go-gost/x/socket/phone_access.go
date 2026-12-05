package socket

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/go-gost/x/phoneaccess"
)

// Plan 396 (手机本地): the panel's full phone-access state of this agent —
// one TLS port where the App's 手机预热池 connects; streams are handed to the
// user's forward services. In memory only, applied live; an empty state
// closes the listener and every phone connection.
func handleSetPhoneAccess(data interface{}) (interface{}, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("序列化数据失败: %v", err)
	}
	var cfg phoneaccess.Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("解析请求失败: %v", err)
	}
	st, err := phoneaccess.Default.SetConfig(cfg)
	if err != nil {
		// The status rides along (busy port → the panel picks another one).
		return st, err
	}
	return st, nil
}

// phoneAccessQuery is the handshake part: the capability, and `pa=1` while
// the listener runs (so a panel with the module off closes it at once).
func phoneAccessQuery() string {
	q := "&phoneAccess=" + strconv.Itoa(phoneaccess.CapVersion)
	if phoneaccess.Default.Active() {
		q += "&pa=1"
	}
	return q
}
