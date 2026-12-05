package handler

// Plan 396 「手机本地」 for FLVX forwards — a hot-pluggable module.
//
// The im.gamer App runs a 127.0.0.1 listener per forward and a small warm
// pool of authenticated connections to the entry's ONE phone-access port
// (agent package x/phoneaccess); a stream names the forward and the entry
// hands it to that forward's own service (counted / limited like a direct
// client, with the phone's real address).
//
// Master switch vite_config `phone_local_enabled` (default ON since plan 397
// — absent = on, "false" = off; 系统设置 quick switch). Off = no UI, no runtime effect: the three hooks into existing code
// return their input unchanged —
//   (a) ports: phoneLocalReservedPortsTx in landingPortsOnNode (repo) and
//       phoneLocalPickForwardPort at the new-forward AUTO pick;
//   (b) subscription: phoneLocalSubNodes in subRenderFor (entry_mode local);
//   (c) agent push: phoneLocalReconcile in the warm-pool loop.
// Everything else lives in phone_local*.go, repo/repository_phone_local.go,
// model/phone_local.go and the module's own tables. Removing the module =
// deleting those files, the three hook lines, the route line, the WS
// capability lines and dropping the phone_local_* tables / vite_config keys.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/ws"
)

const (
	plKeyUsers   = "phone_local_users"   // "" / "all" = every user (default, plan 397) | "admins" | "1,5,9"
	plKeyExclude = "phone_local_exclude" // entry node ids never used ("23,2")
	plKeyParams  = "phone_local_params"  // {"floor":2,"ceil":8,"idleSleepS":300}

	plDefaultFloor = 2
	plDefaultCeil  = 8
	plDefaultSleep = 300
	plAgeMinS      = 90
	plAgeMaxS      = 110
	plMaxDials     = 4
	plIdleS        = 130 // agent drops an idle phone conn after this
	plHardCap      = 256 // idle phone conns per entry
	plPushTimeout  = 10 * time.Second
	plBusyFor      = 24 * time.Hour
	plProbeTries   = 4
)

type plParams struct {
	Floor      int `json:"floor"`
	Ceil       int `json:"ceil"`
	IdleSleepS int `json:"idleSleepS"`
}

func (p plParams) norm() plParams {
	if p.Floor < 1 || p.Floor > 16 {
		p.Floor = plDefaultFloor
	}
	if p.Ceil < p.Floor || p.Ceil > 32 {
		p.Ceil = plDefaultCeil
		if p.Ceil < p.Floor {
			p.Ceil = p.Floor
		}
	}
	if p.IdleSleepS < 30 || p.IdleSleepS > 7200 {
		p.IdleSleepS = plDefaultSleep
	}
	return p
}

// plSettings: the module's settings (vite_config).
type plSettings struct {
	On      bool
	Mode    string // admins | all | list
	UserIDs map[int64]bool
	Exclude map[int64]bool
	Params  plParams
	Admins  map[int64]bool
}

func parseIDList(s string) map[int64]bool {
	out := map[int64]bool{}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if id, err := strconv.ParseInt(strings.TrimSpace(f), 10, 64); err == nil && id > 0 {
			out[id] = true
		}
	}
	return out
}

func idListString(m map[int64]bool) string {
	ids := make([]int64, 0, len(m))
	for id, ok := range m {
		if ok {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ",")
}

func (h *Handler) plSettings() plSettings {
	s := plSettings{Mode: "all", UserIDs: map[int64]bool{}, Exclude: map[int64]bool{}, Admins: map[int64]bool{}}
	if h == nil || h.repo == nil {
		return s
	}
	s.On = h.repo.PhoneLocalOn()
	if !s.On {
		return s
	}
	v := h.repo.PhoneLocalViteConfig(plKeyUsers, plKeyExclude, plKeyParams)
	switch u := strings.TrimSpace(v[plKeyUsers]); u {
	case "", "all": // plan 397: default = every user
	case "admins":
		s.Mode = "admins"
	default:
		s.Mode = "list"
		s.UserIDs = parseIDList(u)
	}
	s.Exclude = parseIDList(v[plKeyExclude])
	_ = json.Unmarshal([]byte(v[plKeyParams]), &s.Params)
	s.Params = s.Params.norm()
	if ids, err := h.repo.PhoneLocalAdminIDs(); err == nil {
		for _, id := range ids {
			s.Admins[id] = true
		}
	}
	return s
}

// allowed: admins always; else by the allowlist mode.
func (s plSettings) allowed(uid int64) bool {
	if !s.On || uid <= 0 {
		return false
	}
	switch {
	case s.Admins[uid]:
		return true
	case s.Mode == "all":
		return true
	case s.Mode == "list":
		return s.UserIDs[uid]
	}
	return false
}

// ---- in-memory state ---------------------------------------------------------

type plSent struct {
	sig     string
	session time.Time
}

type plNodeStatus struct {
	Listening bool   `json:"listening"`
	Port      int    `json:"port"`
	Error     string `json:"error,omitempty"`
	Idle      int    `json:"idle"`
	Active    int    `json:"active"`
	Users     int    `json:"users"`
	At        int64  `json:"at"`
}

type phoneLocalState struct {
	reconcile sync.Mutex // one reconcile at a time
	mu        sync.Mutex
	lastSent  map[int64]plSent
	status    map[int64]plNodeStatus
	busy      map[int64]map[int]time.Time // node → ports taken on the host
	userBusy  map[int64]map[int]bool      // user → phone ports another app holds
}

var phoneLocalStates sync.Map // *Handler → *phoneLocalState (module-local, no Handler field)

func (h *Handler) pl() *phoneLocalState {
	if v, ok := phoneLocalStates.Load(h); ok {
		return v.(*phoneLocalState)
	}
	v, _ := phoneLocalStates.LoadOrStore(h, &phoneLocalState{lastSent: map[int64]plSent{}, status: map[int64]plNodeStatus{},
		busy: map[int64]map[int]time.Time{}, userBusy: map[int64]map[int]bool{}})
	return v.(*phoneLocalState)
}

// plSessions: connected agents that take SetPhoneAccess (tests replace it).
var plSessionsFn func(h *Handler) map[int64]ws.PhoneAccessSession

func (h *Handler) plSessions() map[int64]ws.PhoneAccessSession {
	if plSessionsFn != nil {
		return plSessionsFn(h)
	}
	if h.wsServer == nil {
		return map[int64]ws.PhoneAccessSession{}
	}
	return h.wsServer.PhoneAccessNodes()
}

// ---- keys ----------------------------------------------------------------------

// plToken: a device's credential, derived (never stored): HMAC of the panel
// secret over user | device | epoch. 43 base64url chars.
func (h *Handler) plToken(uid int64, deviceKey string, epoch int) string {
	k := sha256.Sum256([]byte("flvx-phone-local/v1/" + h.jwtSecret))
	m := hmac.New(sha256.New, k[:])
	m.Write([]byte("fpa1|" + strconv.FormatInt(uid, 10) + "|" + deviceKey + "|" + strconv.Itoa(epoch)))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func plTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// plNewCert: a self-signed ECDSA P-256 certificate for one entry (the App
// pins its SHA-256; no names, 10 years).
func plNewCert() (certPEM, keyPEM, pin string, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		return "", "", "", err
	}
	tpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "pa-" + serial.Text(36)},
		NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return "", "", "", err
	}
	kd, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return "", "", "", err
	}
	sum := sha256.Sum256(der)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd})), hex.EncodeToString(sum[:]), nil
}

// plEntryHost: the IP literal the App dials for a node (IPv4 first; no DNS
// ever — a node known only by a name has no phone access).
func plEntryHost(n model.Node) string {
	cands := []string{}
	if n.ServerIPV4.Valid {
		cands = append(cands, n.ServerIPV4.String)
	}
	cands = append(cands, n.ServerIP)
	if n.ServerIPV6.Valid {
		cands = append(cands, n.ServerIPV6.String)
	}
	for _, c := range cands {
		c = strings.Trim(strings.TrimSpace(c), "[]")
		if ip := net.ParseIP(c); ip != nil && !ip.IsLoopback() && !ip.IsUnspecified() {
			if v4 := ip.To4(); v4 != nil {
				return v4.String()
			}
			return ip.String()
		}
	}
	return ""
}

// ---- routes ----------------------------------------------------------------------

func (h *Handler) registerPhoneLocal(mux *http.ServeMux) {
	for path, fn := range map[string]func(w http.ResponseWriter, r *http.Request, uid int64, role int){
		"state":      h.plStateAPI,
		"plan":       h.plPlanAPI,
		"port-busy":  h.plPortBusyAPI,
		"sub":        h.plSubAPI,
		"admin/get":  h.plAdminGetAPI,
		"admin/save": h.plAdminSaveAPI,
	} {
		fn := fn
		adminOnly := strings.HasPrefix(path, "admin/")
		mux.HandleFunc("/api/v1/phone-local/"+path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				response.WriteJSON(w, response.Err(405, "仅支持 POST"))
				return
			}
			uid, role, err := userRoleFromRequest(r)
			if err != nil {
				response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
				return
			}
			if adminOnly && role != 0 {
				response.WriteJSON(w, response.Err(403, "仅管理员可用"))
				return
			}
			fn(w, r, uid, role)
		})
	}
}

func plDecode(r *http.Request, v interface{}) error {
	if r.ContentLength == 0 {
		return nil
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<10)).Decode(v); err != nil {
		return errors.New("请求参数错误")
	}
	return nil
}

// plStateAPI: is the module on for me (the page decides App UI on it).
func (h *Handler) plStateAPI(w http.ResponseWriter, r *http.Request, uid int64, role int) {
	s := h.plSettings()
	response.WriteJSON(w, response.OK(map[string]interface{}{"enabled": s.allowed(uid), "module": s.On, "admin": role == 0,
		"params": s.Params}))
}

var plDeviceKeyRe = regexp.MustCompile(`^[0-9A-Za-z_-]{16,64}$`)

// plPlanAPI: the App's device registers (or refreshes) and gets its plan.
func (h *Handler) plPlanAPI(w http.ResponseWriter, r *http.Request, uid int64, _ int) {
	var req struct {
		DeviceID   string `json:"deviceId"`
		DeviceName string `json:"deviceName"`
	}
	if err := plDecode(r, &req); err != nil {
		subFail(w, err)
		return
	}
	plan, err := h.plPlanFor(uid, strings.TrimSpace(req.DeviceID), strings.TrimSpace(req.DeviceName))
	if err != nil {
		subFail(w, err)
		return
	}
	if plan["enabled"] == true && h.subLinkEnabled() {
		// The 手机本地转发 subscription follows the forwards (new ones too).
		_, _ = h.plSyncSub(r, uid, h.plSettings(), false)
	}
	response.WriteJSON(w, response.OK(plan))
}

// plPortBusyAPI: the App could not bind a forward's phone port (another app
// holds it) → the next free one of the phone range; the App gets the new plan.
func (h *Handler) plPortBusyAPI(w http.ResponseWriter, r *http.Request, uid int64, _ int) {
	var req struct {
		DeviceID   string `json:"deviceId"`
		DeviceName string `json:"deviceName"`
		ForwardID  int64  `json:"forwardId"`
		Port       int    `json:"port"`
	}
	if err := plDecode(r, &req); err != nil {
		subFail(w, err)
		return
	}
	s := h.plSettings()
	if !s.allowed(uid) {
		subFail(w, errors.New("手机本地未开启"))
		return
	}
	moved, newPort, err := h.plPortBusy(uid, req.ForwardID, req.Port)
	if err != nil {
		subFail(w, err)
		return
	}
	plan, err := h.plPlanFor(uid, strings.TrimSpace(req.DeviceID), strings.TrimSpace(req.DeviceName))
	if err != nil {
		subFail(w, err)
		return
	}
	response.WriteJSON(w, response.OK(map[string]interface{}{"moved": moved, "port": newPort, "plan": plan}))
}

// ---- admin ---------------------------------------------------------------------------

func (h *Handler) plAdminGetAPI(w http.ResponseWriter, _ *http.Request, _ int64, _ int) {
	s := h.plSettings()
	v := h.repo.PhoneLocalViteConfig(plKeyUsers, plKeyExclude, plKeyParams)
	var params plParams
	_ = json.Unmarshal([]byte(v[plKeyParams]), &params)
	out := map[string]interface{}{"enabled": s.On, "users": idListString(parseIDList(v[plKeyUsers])), "mode": "all",
		"exclude": idListString(parseIDList(v[plKeyExclude])), "params": params.norm(), "entries": []interface{}{}, "candidates": []interface{}{},
		"userNames": map[string]string{}, "devices": 0}
	switch strings.TrimSpace(v[plKeyUsers]) {
	case "", "all":
	case "admins":
		out["mode"] = "admins"
	default:
		out["mode"] = "list"
	}
	if names, err := h.repo.PhoneLocalUserNames(); err == nil {
		m := map[string]string{}
		for id, n := range names {
			m[strconv.FormatInt(id, 10)] = n
		}
		out["userNames"] = m
	}
	// Entry nodes of every running forward (the exclude list picks from
	// these) with the module's per-entry state.
	rows, _ := h.repo.ListPhoneLocalForwards(nil)
	perNode := map[int64]int{}
	for _, x := range rows {
		perNode[x.NodeID]++
	}
	ids := make([]int64, 0, len(perNode))
	for id := range perNode {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	nodes, _ := h.repo.PhoneLocalNodes(ids)
	entries, _ := h.repo.ListPhoneLocalEntries()
	byNode := map[int64]model.PhoneLocalEntry{}
	for _, e := range entries {
		byNode[e.NodeID] = e
	}
	sessions := h.plSessions()
	st := h.pl()
	st.mu.Lock()
	status := map[int64]plNodeStatus{}
	for k, v := range st.status {
		status[k] = v
	}
	st.mu.Unlock()
	cands := []map[string]interface{}{}
	for _, id := range ids {
		n := nodes[id]
		_, capable := sessions[id]
		row := map[string]interface{}{"nodeId": id, "name": n.Name, "forwards": perNode[id], "capable": capable,
			"excluded": s.Exclude[id], "remote": n.IsRemote == 1, "host": plEntryHost(n) != ""}
		if e, ok := byNode[id]; ok {
			row["port"], row["state"], row["lastError"] = e.Port, e.State, e.LastError
		}
		if x, ok := status[id]; ok {
			row["listening"], row["idle"], row["active"] = x.Listening, x.Idle, x.Active
		}
		cands = append(cands, row)
	}
	out["entries"] = cands
	if devs, err := h.repo.ListPhoneLocalDevices(nil); err == nil {
		out["devices"] = len(devs)
	}
	response.WriteJSON(w, response.OK(out))
}

// plAdminSaveAPI: the settings below the 系统设置 switch (+ the switch itself,
// so the card can turn the module on / off and push at once).
func (h *Handler) plAdminSaveAPI(w http.ResponseWriter, r *http.Request, _ int64, _ int) {
	var req struct {
		Enabled *bool     `json:"enabled"`
		Mode    *string   `json:"mode"`
		Users   *string   `json:"users"`
		Exclude *string   `json:"exclude"`
		Params  *plParams `json:"params"`
		Apply   bool      `json:"apply"` // only kick the push (the switch was saved by the config page)
	}
	if err := plDecode(r, &req); err != nil {
		subFail(w, err)
		return
	}
	now := time.Now().UnixMilli()
	set := func(k, v string) error { return h.repo.UpsertConfig(k, v, now) }
	var err error
	if req.Enabled != nil {
		v := "false"
		if *req.Enabled {
			v = "true"
		}
		err = set(repo.PhoneLocalSwitchKey, v)
	}
	if err == nil && req.Mode != nil {
		switch *req.Mode {
		case "admins":
			err = set(plKeyUsers, "admins")
		case "all":
			err = set(plKeyUsers, "all")
		case "list":
			list := ""
			if req.Users != nil {
				list = idListString(parseIDList(*req.Users))
			}
			if list == "" { // an empty list = nobody but the admins
				err = set(plKeyUsers, "admins")
			} else {
				err = set(plKeyUsers, list)
			}
		default:
			err = errors.New("使用范围只能是仅管理员、所有用户或指定用户")
		}
	}
	if err == nil && req.Exclude != nil {
		err = set(plKeyExclude, idListString(parseIDList(*req.Exclude)))
	}
	if err == nil && req.Params != nil {
		b, _ := json.Marshal(req.Params.norm())
		err = set(plKeyParams, string(b))
	}
	if err != nil {
		subFail(w, err)
		return
	}
	h.plChanged(0)
	response.WriteJSON(w, response.OK(map[string]interface{}{"saved": true}))
}

// plChanged: settings / ports / devices changed — subscriptions render again
// (uid 0 = every user) and the agents get their state (debounced warm loop).
func (h *Handler) plChanged(uid int64) {
	if uid > 0 {
		h.subState().cache.purgeUser(uid)
	} else {
		h.subState().cache.purge(func(*subRender) bool { return true })
	}
	h.warmPoolsChanged()
}
