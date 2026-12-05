package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"sort"
	"strconv"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
	"go-backend/internal/ws"
)

// Plan 396 — the agents' phone-access state (SetPhoneAccess) and the
// per-user view the plan / subscription use.

type plAgentUser struct {
	Tokens   []string          `json:"tokens"`
	Forwards map[string]string `json:"forwards"`
	RateMbps int               `json:"rateMbps,omitempty"`
}

type plAgentPayload struct {
	Port    int                    `json:"port"`
	Cert    string                 `json:"cert"`
	Key     string                 `json:"key"`
	Users   map[string]plAgentUser `json:"users"`
	IdleCap int                    `json:"idleCap"`
	HardCap int                    `json:"hardCap"`
	IdleS   int                    `json:"idleS"`
}

func plSig(v interface{}) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// plEntryReady: an entry the App may use — module entry row pushed OK,
// not excluded, a local node with an IP literal.
func plEntryReady(s plSettings, n model.Node, e *model.PhoneLocalEntry) bool {
	return e != nil && e.Port > 0 && e.Pin != "" && e.State == "ok" && !s.Exclude[n.ID] && n.IsRemote != 1 && plEntryHost(n) != ""
}

// phoneLocalReconcile — HOOK (c): runs in the warm-pool loop (every 30 s and
// ~1.5 s after any forward / tunnel / pause change or agent reconnect).
// Module off → nothing is sent, except ONE empty state to an agent whose
// phone-access listener still runs (switch turned off, or a panel restart).
func (h *Handler) phoneLocalReconcile() {
	if h == nil || h.repo == nil {
		return
	}
	st := h.pl()
	st.reconcile.Lock()
	defer st.reconcile.Unlock()
	sessions := h.plSessions()
	st.mu.Lock()
	for id := range st.lastSent {
		if _, ok := sessions[id]; !ok {
			delete(st.lastSent, id)
			delete(st.status, id)
		}
	}
	st.mu.Unlock()
	if len(sessions) == 0 {
		return
	}
	s := h.plSettings()
	desired := map[int64]*plAgentPayload{}
	if s.On {
		var err error
		desired, err = h.plDesired(s, sessions)
		if err != nil {
			log.Printf("[phone-local] desired state: %v", err)
			return
		}
	}
	ids := make([]int64, 0, len(sessions))
	for id := range sessions {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		sess := sessions[id]
		p := desired[id]
		st.mu.Lock()
		last, sent := st.lastSent[id]
		st.mu.Unlock()
		sameSession := sent && last.session.Equal(sess.Started)
		if p == nil {
			// Nothing for this agent: close its listener once if it runs.
			if (sameSession && last.sig != "") || (!sameSession && sess.On) {
				h.plPush(st, id, sess, nil)
			}
			continue
		}
		if sameSession && last.sig == plSig(p) {
			continue
		}
		h.plPush(st, id, sess, p)
	}
}

// plPush sends one agent its state (nil = empty / off) and records the reply.
func (h *Handler) plPush(st *phoneLocalState, nodeID int64, sess ws.PhoneAccessSession, p *plAgentPayload) {
	var data interface{} = map[string]interface{}{}
	sig := ""
	if p != nil {
		data, sig = p, plSig(p)
	}
	res, err := h.sendNodeCommandWithTimeout(nodeID, "SetPhoneAccess", data, plPushTimeout, false, false)
	status := plNodeStatus{Listening: asBool(res.Data["listening"], false), Port: asInt(res.Data["port"], 0),
		Idle: asInt(res.Data["idle"], 0), Active: asInt(res.Data["active"], 0), Users: asInt(res.Data["users"], 0), At: time.Now().UnixMilli()}
	if e, ok := res.Data["error"].(string); ok {
		status.Error = e
	}
	busy := asBool(res.Data["busy"], false)
	st.mu.Lock()
	st.status[nodeID] = status
	if err == nil {
		st.lastSent[nodeID] = plSent{sig: sig, session: sess.Started}
	} else if busy && p != nil {
		if st.busy[nodeID] == nil {
			st.busy[nodeID] = map[int]time.Time{}
		}
		st.busy[nodeID][p.Port] = time.Now()
	}
	st.mu.Unlock()
	if p == nil {
		return
	}
	e, _ := h.repo.GetPhoneLocalEntry(nodeID)
	if e == nil {
		return
	}
	state, lastErr := "ok", ""
	switch {
	case err != nil && busy:
		state, lastErr = "busy", "端口已被本机其他程序占用，自动换端口"
	case err != nil:
		state, lastErr = "error", status.Error
		if lastErr == "" {
			lastErr = "下发失败"
		}
	case !status.Listening:
		state, lastErr = "error", status.Error
	}
	if e.State != state || e.LastError != lastErr {
		e.State, e.LastError = state, lastErr
		if err := h.repo.SavePhoneLocalEntry(e); err != nil {
			log.Printf("[phone-local] node %d: save entry: %v", nodeID, err)
		}
		// Plans / subscriptions follow the entry state.
		h.subState().cache.purge(func(*subRender) bool { return true })
		if busy {
			h.warmPoolsChanged() // re-pick the port at the next pass
		}
	}
}

// plDesired: per connected capable node, the state to push (nil = none).
func (h *Handler) plDesired(s plSettings, sessions map[int64]ws.PhoneAccessSession) (map[int64]*plAgentPayload, error) {
	out := map[int64]*plAgentPayload{}
	rows, err := h.repo.ListPhoneLocalForwards(nil)
	if err != nil {
		return nil, err
	}
	allowed := map[int64]bool{}
	var users []int64
	for _, x := range rows {
		if _, seen := allowed[x.UserID]; !seen {
			allowed[x.UserID] = s.allowed(x.UserID)
			if allowed[x.UserID] {
				users = append(users, x.UserID)
			}
		}
	}
	if len(users) == 0 {
		return out, nil
	}
	devs, err := h.repo.ListPhoneLocalDevices(users)
	if err != nil {
		return nil, err
	}
	tokens := map[int64][]string{}
	for _, d := range devs {
		tokens[d.UserID] = append(tokens[d.UserID], plTokenHash(h.plToken(d.UserID, d.DeviceKey, d.Epoch)))
	}
	perNode := map[int64]map[int64]map[string]string{} // node → user → fid → service
	for _, x := range rows {
		if !allowed[x.UserID] || len(tokens[x.UserID]) == 0 || s.Exclude[x.NodeID] {
			continue
		}
		if _, ok := sessions[x.NodeID]; !ok {
			continue
		}
		if perNode[x.NodeID] == nil {
			perNode[x.NodeID] = map[int64]map[string]string{}
		}
		if perNode[x.NodeID][x.UserID] == nil {
			perNode[x.NodeID][x.UserID] = map[string]string{}
		}
		perNode[x.NodeID][x.UserID][strconv.FormatInt(x.ForwardID, 10)] =
			buildForwardServiceBaseWithResolvedUserTunnel(x.ForwardID, x.UserID, x.UserTunnelID) + "_tcp"
	}
	if len(perNode) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(perNode))
	for id := range perNode {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	nodes, err := h.repo.PhoneLocalNodes(ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		n, ok := nodes[id]
		if !ok || n.IsRemote == 1 || plEntryHost(n) == "" {
			continue
		}
		e, err := h.plEnsureEntry(id)
		if err != nil || e == nil || e.Port <= 0 {
			if err != nil {
				log.Printf("[phone-local] node %d: %v", id, err)
			}
			continue
		}
		var rates map[int64]int
		if h.entryRateTc(id) { // kernel limits skip phone streams: the agent applies 速率 itself
			rates, _ = h.repo.NodeUserRates(id)
		}
		p := &plAgentPayload{Port: e.Port, Cert: e.CertPEM, Key: e.KeyPEM, Users: map[string]plAgentUser{},
			IdleCap: s.Params.Ceil * 2, HardCap: plHardCap, IdleS: plIdleS}
		for uid, fw := range perNode[id] {
			toks := append([]string(nil), tokens[uid]...)
			sort.Strings(toks)
			p.Users[strconv.FormatInt(uid, 10)] = plAgentUser{Tokens: toks, Forwards: fw, RateMbps: rates[uid]}
		}
		out[id] = p
	}
	return out, nil
}

// plEnsureEntry gives the node its phone-access port + certificate: the first
// port of the node's forward range no allocator uses, that the agent finds
// free on the machine (TcpPing 127.0.0.1:<port>, plan 304) and that was not
// reported busy; an existing port moves only when something else took it.
func (h *Handler) plEnsureEntry(nodeID int64) (*model.PhoneLocalEntry, error) {
	e, err := h.repo.GetPhoneLocalEntry(nodeID)
	if err != nil {
		return nil, err
	}
	st := h.pl()
	st.mu.Lock()
	skip := map[int]bool{}
	for p, at := range st.busy[nodeID] {
		if time.Since(at) < plBusyFor {
			skip[p] = true
		} else {
			delete(st.busy[nodeID], p)
		}
	}
	st.mu.Unlock()
	if e != nil && e.Port > 0 && !skip[e.Port] && !h.repo.PhoneLocalPortInUse(nodeID, e.Port) {
		return e, nil
	}
	if e == nil {
		cert, key, pin, err := plNewCert()
		if err != nil {
			return nil, err
		}
		e = &model.PhoneLocalEntry{NodeID: nodeID, CertPEM: cert, KeyPEM: key, Pin: pin}
	}
	if e.Port > 0 {
		skip[e.Port] = true
	}
	e.Port = 0
	for i := 0; i < plProbeTries; i++ {
		p, err := h.repo.PhoneLocalFreePort(nodeID, skip)
		if err != nil {
			return nil, err
		}
		taken, ok := h.landingPortTaken(nodeID, p)
		if ok && taken {
			skip[p] = true
			st.mu.Lock()
			if st.busy[nodeID] == nil {
				st.busy[nodeID] = map[int]time.Time{}
			}
			st.busy[nodeID][p] = time.Now()
			st.mu.Unlock()
			continue
		}
		e.Port = p // probe unanswered (offline / old agent): the bind decides
		break
	}
	if e.Port == 0 {
		return nil, nil
	}
	e.State, e.LastError = "", ""
	if err := h.repo.SavePhoneLocalEntry(e); err != nil {
		return nil, err
	}
	return e, nil
}

// ---- per-user view (plan + subscription) ------------------------------------------

type plUserView struct {
	s       plSettings
	fwds    map[int64]*plFwd
	order   []int64
	fRows   map[int64]model.PhoneLocalPort
	kRows   map[int64]model.PhoneLocalPort
	nodes   map[int64]model.Node
	entries map[int64]*model.PhoneLocalEntry
	phone   map[int64]repo.PhoneLocalForwardRow // forward → the entry its phone stream uses
}

func (h *Handler) plView(uid int64, s plSettings) (*plUserView, error) {
	rows, err := h.repo.ListPhoneLocalForwards([]int64{uid})
	if err != nil {
		return nil, err
	}
	v := &plUserView{s: s, entries: map[int64]*model.PhoneLocalEntry{}, phone: map[int64]repo.PhoneLocalForwardRow{}}
	v.fwds, v.order = plGroupForwards(rows)
	if v.fRows, v.kRows, err = h.plEnsurePorts(uid, rows); err != nil {
		return nil, err
	}
	nodeSet := map[int64]bool{}
	for _, x := range rows {
		nodeSet[x.NodeID] = true
	}
	ids := make([]int64, 0, len(nodeSet))
	for id := range nodeSet {
		ids = append(ids, id)
	}
	if v.nodes, err = h.repo.PhoneLocalNodes(ids); err != nil {
		return nil, err
	}
	all, err := h.repo.ListPhoneLocalEntries()
	if err != nil {
		return nil, err
	}
	for i := range all {
		if nodeSet[all[i].NodeID] {
			v.entries[all[i].NodeID] = &all[i]
		}
	}
	for _, id := range v.order {
		for _, x := range v.fwds[id].entries {
			if plEntryReady(s, v.nodes[x.NodeID], v.entries[x.NodeID]) {
				v.phone[id] = x
				break
			}
		}
	}
	return v, nil
}

// plPlanFor: the device's plan (PhoneLocalPlan of the App bridge).
func (h *Handler) plPlanFor(uid int64, deviceKey, name string) (map[string]interface{}, error) {
	s := h.plSettings()
	now := time.Now().UnixMilli()
	if !s.allowed(uid) {
		return map[string]interface{}{"v": 1, "enabled": false, "updatedAt": now}, nil
	}
	if !plDeviceKeyRe.MatchString(deviceKey) {
		return nil, errInvalid("设备标识无效")
	}
	if r := []rune(name); len(r) > 32 {
		name = string(r[:32])
	}
	dev, err := h.repo.TouchPhoneLocalDevice(uid, deviceKey, name)
	if err != nil {
		return nil, err
	}
	if dev.CreatedTime == dev.LastSeenTime {
		h.warmPoolsChanged() // a new device: its token goes to the agents now
	}
	v, err := h.plView(uid, s)
	if err != nil {
		return nil, err
	}
	entries := []map[string]interface{}{}
	seenEntry := map[int64]bool{}
	forwards := []map[string]interface{}{}
	for _, id := range v.order {
		x, ok := v.phone[id]
		row, has := v.fRows[id]
		if !ok || !has {
			continue
		}
		if !seenEntry[x.NodeID] {
			seenEntry[x.NodeID] = true
			n, e := v.nodes[x.NodeID], v.entries[x.NodeID]
			entries = append(entries, map[string]interface{}{"nodeId": n.ID, "name": n.Name, "host": plEntryHost(n), "port": e.Port, "pin": e.Pin})
		}
		forwards = append(forwards, map[string]interface{}{"forwardId": id, "name": v.fwds[id].name, "nodeId": x.NodeID,
			"entryPort": x.Port, "localPort": row.LocalPort, "remapped": row.LocalPort != x.Port, "udp": true})
	}
	reserved := []int{}
	for _, k := range v.kRows {
		reserved = append(reserved, k.LocalPort)
	}
	sort.Ints(reserved)
	return map[string]interface{}{
		"v": 1, "enabled": true, "updatedAt": now, "token": h.plToken(uid, deviceKey, dev.Epoch),
		"params": map[string]int{"floor": s.Params.Floor, "ceil": s.Params.Ceil, "idleSleepS": s.Params.IdleSleepS,
			"ageMinS": plAgeMinS, "ageMaxS": plAgeMaxS, "maxDials": plMaxDials},
		"entries": entries, "forwards": forwards, "reserved": reserved,
	}, nil
}
