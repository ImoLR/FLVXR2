package handler

import (
	"errors"
	"sort"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// Plan 396 ports.
//
// Phone port book (table phone_local_port, per user): forward → 127.0.0.1
// port on the user's phones. Default = the forward's entry port (like 利群, no
// offset). A port this user already uses on the phone (another forward on
// another entry, or a 利群 rule's vendor port, kept as reserved `k` rows) →
// the first free port of the phone range. Stable once assigned: the row never
// changes by itself (only a 利群 port appearing on it, or the App reporting
// the port busy, moves it).

const (
	plRangeMin = 42000
	plRangeMax = 42999
)

// plClientPorts: ports phone proxy clients / common apps use themselves.
var plClientPorts = map[int]bool{53: true, 80: true, 443: true, 1080: true, 1081: true, 2080: true, 2081: true, 5353: true,
	7890: true, 7891: true, 7892: true, 7893: true, 8080: true, 8888: true, 9090: true, 9091: true, 10808: true, 10809: true,
	10810: true, 16756: true, 20170: true, 20171: true, 20172: true}

// plFwd: one forward of a user with its entries in order.
type plFwd struct {
	id      int64
	name    string
	tunnel  int64
	userTun int64
	entries []repo.PhoneLocalForwardRow
}

func plGroupForwards(rows []repo.PhoneLocalForwardRow) (map[int64]*plFwd, []int64) {
	out := map[int64]*plFwd{}
	var order []int64
	for _, x := range rows {
		f := out[x.ForwardID]
		if f == nil {
			f = &plFwd{id: x.ForwardID, name: x.Name, tunnel: x.TunnelID, userTun: x.UserTunnelID}
			out[x.ForwardID] = f
			order = append(order, x.ForwardID)
		}
		f.entries = append(f.entries, x)
	}
	return out, order
}

// plEnsurePorts brings a user's book up to date with their running forwards
// and 利群 rules and returns it (forward id → row, 利群 rule id → row).
func (h *Handler) plEnsurePorts(uid int64, rows []repo.PhoneLocalForwardRow) (map[int64]model.PhoneLocalPort, map[int64]model.PhoneLocalPort, error) {
	book, err := h.repo.ListPhoneLocalPorts(uid)
	if err != nil {
		return nil, nil, err
	}
	lk, err := h.repo.PhoneLocalLeiKwanPorts(uid)
	if err != nil {
		return nil, nil, err
	}
	fwds, order := plGroupForwards(rows)
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })

	fRows := map[int64]model.PhoneLocalPort{}
	kRows := map[int64]model.PhoneLocalPort{}
	var upsert []model.PhoneLocalPort
	var del []int64
	taken := map[int]bool{}
	// 利群 first: vendor-given, they never move.
	for _, b := range book {
		if b.Kind != model.PhoneLocalPortLeiKwan {
			continue
		}
		if p, ok := lk[b.RefID]; ok {
			if p != b.LocalPort {
				b.LocalPort = p
				upsert = append(upsert, b)
			}
			kRows[b.RefID] = b
			taken[p] = true
		} else {
			del = append(del, b.ID)
		}
	}
	lkIDs := make([]int64, 0, len(lk))
	for id := range lk {
		lkIDs = append(lkIDs, id)
	}
	sort.Slice(lkIDs, func(i, j int) bool { return lkIDs[i] < lkIDs[j] })
	for _, id := range lkIDs {
		if _, ok := kRows[id]; !ok {
			row := model.PhoneLocalPort{Kind: model.PhoneLocalPortLeiKwan, RefID: id, LocalPort: lk[id]}
			kRows[id] = row
			upsert = append(upsert, row)
			taken[lk[id]] = true
		}
	}
	busy := h.plUserBusy(uid)
	// Existing forward rows stay (unless a 利群 port landed on them).
	var moved []model.PhoneLocalPort
	for _, b := range book {
		if b.Kind != model.PhoneLocalPortForward {
			continue
		}
		if fwds[b.RefID] == nil {
			del = append(del, b.ID)
			continue
		}
		if taken[b.LocalPort] {
			moved = append(moved, b)
			continue
		}
		taken[b.LocalPort] = true
		fRows[b.RefID] = b
	}
	next := func() int {
		for p := plRangeMin; p <= plRangeMax; p++ {
			if !taken[p] && !plClientPorts[p] && !busy[p] {
				return p
			}
		}
		return 0
	}
	for _, b := range moved {
		p := next()
		if p == 0 {
			del = append(del, b.ID)
			continue
		}
		b.LocalPort, b.Remapped = p, true
		taken[p] = true
		fRows[b.RefID] = b
		upsert = append(upsert, b)
	}
	for _, id := range order {
		if _, ok := fRows[id]; ok {
			continue
		}
		want := fwds[id].entries[0].Port
		row := model.PhoneLocalPort{Kind: model.PhoneLocalPortForward, RefID: id, LocalPort: want}
		if want <= 0 || taken[want] || busy[want] {
			row.LocalPort, row.Remapped = next(), true
		}
		if row.LocalPort == 0 {
			continue
		}
		taken[row.LocalPort] = true
		fRows[id] = row
		upsert = append(upsert, row)
	}
	if err := h.repo.SavePhoneLocalPorts(uid, upsert, del); err != nil {
		return nil, nil, err
	}
	if len(upsert) > 0 || len(del) > 0 {
		// Re-read for the ids (rows written as delete + create).
		book, err = h.repo.ListPhoneLocalPorts(uid)
		if err != nil {
			return nil, nil, err
		}
		fRows, kRows = map[int64]model.PhoneLocalPort{}, map[int64]model.PhoneLocalPort{}
		for _, b := range book {
			if b.Kind == model.PhoneLocalPortLeiKwan {
				kRows[b.RefID] = b
			} else {
				fRows[b.RefID] = b
			}
		}
		h.subState().cache.purgeUser(uid)
	}
	return fRows, kRows, nil
}

func (h *Handler) plUserBusy(uid int64) map[int]bool {
	st := h.pl()
	st.mu.Lock()
	defer st.mu.Unlock()
	out := map[int]bool{}
	for p := range st.userBusy[uid] {
		out[p] = true
	}
	return out
}

// plPortBusy: the App reported the forward's phone port busy on a phone.
func (h *Handler) plPortBusy(uid, forwardID int64, port int) (bool, int, error) {
	if forwardID <= 0 || port <= 0 || port > 65535 {
		return false, 0, errors.New("请求参数错误")
	}
	rows, err := h.repo.ListPhoneLocalForwards([]int64{uid})
	if err != nil {
		return false, 0, err
	}
	fRows, _, err := h.plEnsurePorts(uid, rows)
	if err != nil {
		return false, 0, err
	}
	row, ok := fRows[forwardID]
	if !ok {
		return false, 0, errors.New("转发不存在")
	}
	st := h.pl()
	st.mu.Lock()
	if st.userBusy[uid] == nil {
		st.userBusy[uid] = map[int]bool{}
	}
	if len(st.userBusy[uid]) < 256 {
		st.userBusy[uid][port] = true
	}
	st.mu.Unlock()
	if row.LocalPort != port {
		return false, row.LocalPort, nil // already moved (another device reported it)
	}
	// Free the row: ensure assigns the next free port of the phone range.
	if err := h.repo.SavePhoneLocalPorts(uid, nil, []int64{row.ID}); err != nil {
		return false, 0, err
	}
	fRows, _, err = h.plEnsurePorts(uid, rows)
	if err != nil {
		return false, 0, err
	}
	h.subState().cache.purgeUser(uid)
	return true, fRows[forwardID].LocalPort, nil
}

// phoneLocalPickForwardPort — HOOK (a), pick side: the AUTO port of a new
// forward. Module on + owner allowed → also avoid every port the owner uses
// on the phone (other entries' forwards, 利群 ports, remapped ports), so the
// new forward's phone port can stay its entry port. Off → pickTunnelPort.
func (h *Handler) phoneLocalPickForwardPort(userID, tunnelID int64, entryNodes []int64) int {
	s := h.plSettings()
	if !s.allowed(userID) {
		return h.pickTunnelPort(tunnelID, entryNodes)
	}
	avoid := map[int]bool{}
	if rows, err := h.repo.ListPhoneLocalForwards([]int64{userID}); err == nil {
		for _, x := range rows {
			avoid[x.Port] = true
		}
	}
	if book, err := h.repo.ListPhoneLocalPorts(userID); err == nil {
		for _, b := range book {
			avoid[b.LocalPort] = true
		}
	}
	if lk, err := h.repo.PhoneLocalLeiKwanPorts(userID); err == nil {
		for _, p := range lk {
			avoid[p] = true
		}
	}
	if len(entryNodes) == 0 {
		return h.pickTunnelPort(tunnelID, entryNodes)
	}
	if p := h.pickTunnelPortAvoid(entryNodes, avoid); p != 10000 || !avoid[10000] {
		return p
	}
	// Every free port is one of the owner's phone ports: fall back (the phone
	// then gets a remapped port, the server pick is never blocked).
	return h.pickTunnelPort(tunnelID, entryNodes)
}
