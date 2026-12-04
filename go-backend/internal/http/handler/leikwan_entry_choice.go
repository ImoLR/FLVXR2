package handler

// Plan 376 r3 (user 12-03): users switch their own 主入口 among the entries
// the admin allowed (same flow as the admin's 换主入口: entry name re-point →
// old entry open → drain → close), and the grant's own 利群流量 / 到期 are
// back (whichever limit comes first applies — the account's or the grant's).
// Ordinary users never get an entry IP from these views.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
)

// lkSwitchCooldown: a user's own switches are at least this far apart (each
// one pushes every 利群入口 host and may re-point a DNS record).
const lkSwitchCooldown = 30 * time.Second

// lkParseAllowed reads the stored allowed-entry set (empty / bad = none).
func lkParseAllowed(raw string) []int64 {
	if raw == "" {
		return nil
	}
	var ids []int64
	if json.Unmarshal([]byte(raw), &ids) != nil {
		return nil
	}
	return lkNormIDs(ids, 0)
}

// lkNormIDs: positive, unique, sorted; plus `with` when > 0.
func lkNormIDs(ids []int64, with int64) []int64 {
	seen := map[int64]bool{}
	out := []int64{}
	for _, id := range append(append([]int64{}, ids...), with) {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// lkAllowedString stores a set for a grant whose 主入口 is main: exactly
// {main} is stored empty (the default: the set follows the 主入口).
func lkAllowedString(ids []int64, main int64) string {
	ids = lkNormIDs(ids, main)
	if len(ids) <= 1 {
		return ""
	}
	raw, _ := json.Marshal(ids)
	return string(raw)
}

// lkGrantAllowed: the entries the grant's user may pick (the 主入口 always in).
func lkGrantAllowed(g model.LeiKwanGrant) []int64 {
	return lkNormIDs(lkParseAllowed(g.AllowedEntries), g.MainEntryNodeID)
}

func lkIDIn(ids []int64, id int64) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// lkSwitchEntry moves g's 主入口 to `to` with the rules of plans 272 / 364 /
// 370 / 376 (old entry kept, re-point wait for named grants, an earlier old
// entry still open drains). Shared by the admin's grant/save and the user's
// own entry-switch; `who` is appended to the log line.
func (h *Handler) lkSwitchEntry(g *model.LeiKwanGrant, to int64, entries []leiKwanEntryNode, who string) {
	prevEntry := g.MainEntryNodeID
	// Plan 376: an old entry still open from an earlier change keeps its
	// established connections (draining) instead of being cut by this one.
	oldPrev := int64(0)
	if lkGraceOpen(*g) {
		oldPrev = g.PrevEntryNodeID
	}
	g.MainEntryNodeID = to
	if prevEntry == to {
		return
	}
	// Plan 272: the old 主入口 stays open until the user refreshes a
	// subscription (or 3 min, plan 364); only the entry right before this change.
	g.PrevEntryNodeID, g.EntryChangedAt, g.EntryDNSWait = prevEntry, time.Now().UnixMilli(), 0
	if prevEntry <= 0 {
		g.PrevEntryNodeID = 0
	}
	// Plan 370: the owner's clients dial the fixed entry name — the entry
	// that stays open is the one its DNS answers now, and only from the
	// moment the name answers the new 主入口 do the 3 min run.
	named := false
	// Plan 381: a 「国内入口：不用域名」 主入口 takes no name — the name pauses
	// at the next pass, so this switch runs the IP-sub path (no DNS wait).
	toNoDomain, _ := h.repo.NodeNoDomain(to)
	if d := h.lkEntryDomainOf(g.UserID); d != nil && d.HandedOut() && !toNoDomain {
		named = true
		switch live := d.DNSNodeID; {
		case live > 0 && live != g.MainEntryNodeID:
			g.PrevEntryNodeID, g.EntryDNSWait = live, 1
		case live == g.MainEntryNodeID && g.PrevEntryNodeID > 0:
			// switched back before the re-point finished: the name never
			// left this entry; the one just left keeps the plain 3 min
		}
	}
	caps := h.leiKwanDrainCaps()
	add := int64(0)
	// Plan 376: an earlier old entry still open drains (named grants only;
	// r2: an IP-sub grant's earlier old entry is closed, as before 376).
	if oldPrev > 0 && caps[oldPrev] && named {
		add = oldPrev
	}
	drains, dropped := lkDrainsAdd(lkParseDrains(g.EntryDrains), add, time.Now().UnixMilli(), g.MainEntryNodeID, g.PrevEntryNodeID)
	g.EntryDrains = lkDrainsString(drains)
	msg := fmt.Sprintf("利群：用户 %d 主入口 %s → %s", g.UserID, lkEntryName(entries, prevEntry), lkEntryName(entries, g.MainEntryNodeID))
	if g.PrevEntryNodeID > 0 {
		msg += "，旧入口 " + lkEntryName(entries, g.PrevEntryNodeID) + " 保留中"
	}
	if add > 0 && add != g.MainEntryNodeID && add != g.PrevEntryNodeID {
		msg += "，更早的旧入口 " + lkEntryName(entries, add) + " 改为只保留已有连接"
	}
	for _, d := range dropped {
		msg += "，旧入口 " + lkEntryName(entries, d) + " 停用（同时收尾的旧入口超过 3 个）"
	}
	log.Print(msg + who)
}

// lkUserSwitchCheck: why the grant's own user may not move to `to` now ("" = ok).
func lkUserSwitchCheck(g *model.LeiKwanGrant, to int64, entries []leiKwanEntryNode, now time.Time) error {
	if err := leiKwanGrantUsable(g); err != nil {
		return err
	}
	if to <= 0 {
		return errors.New("请选择入口")
	}
	if g.MainEntryNodeID == to {
		return errors.New("这已经是你的主入口")
	}
	if !lkIDIn(lkGrantAllowed(*g), to) {
		return errors.New("只能换到管理员给你的入口")
	}
	e := leiKwanEntryByID(entries, to)
	if e == nil {
		return errors.New("这个入口已经不能用了，请联系管理员")
	}
	if !e.Online {
		return fmt.Errorf("入口 %s 离线，现在不能换过去", e.Name)
	}
	if g.EntryDNSWait == 1 && lkGraceOpen(*g) {
		return errors.New("入口域名还在改指到上次换的入口（约 1 分钟），改好后再换")
	}
	if g.EntryChangedAt > 0 && now.UnixMilli()-g.EntryChangedAt < lkSwitchCooldown.Milliseconds() {
		return fmt.Errorf("刚换过主入口，%d 秒后再换", int((lkSwitchCooldown.Milliseconds()-(now.UnixMilli()-g.EntryChangedAt))/1000)+1)
	}
	return nil
}

// leikwanRuleEntrySwitch (POST /api/v1/leikwan-rule/entry-switch): the
// caller's own grant only (no user id is read) — admins change any grant
// through grant/save.
func (h *Handler) leikwanRuleEntrySwitch(w http.ResponseWriter, r *http.Request) {
	uid, role, _ := userRoleFromRequest(r)
	var req struct {
		MainEntryNodeID int64 `json:"mainEntryNodeId"`
	}
	if err := leiKwanDecode(r, &req); err != nil {
		leiKwanError(w, err)
		return
	}
	setting, err := h.repo.GetLeiKwanSetting()
	if err != nil || setting == nil || setting.EntryGroupID <= 0 {
		leiKwanError(w, errors.New("利群入口还没设置，请联系管理员"))
		return
	}
	entries := h.leiKwanEntryNodes(setting.EntryGroupID)
	leiKwanRuleMu.Lock()
	defer leiKwanRuleMu.Unlock()
	g, err := h.repo.GetLeiKwanGrant(uid)
	if err != nil {
		leiKwanError(w, errors.New("读取授权失败"))
		return
	}
	if err := lkUserSwitchCheck(g, req.MainEntryNodeID, entries, time.Now()); err != nil {
		leiKwanError(w, err)
		return
	}
	h.lkSwitchEntry(g, req.MainEntryNodeID, entries, "（用户自己换）")
	if err := h.repo.SaveLeiKwanGrant(g); err != nil {
		leiKwanError(w, errors.New("保存失败"))
		return
	}
	// The same follow-ups as the admin's switch: subs carry the new entry,
	// the fixed name is re-pointed, the hosts follow (lkMutatingPath).
	h.leiKwanSubsChanged(g.UserID)
	h.lkEntryDomainKick()
	n, _ := h.repo.CountLeiKwanRules(g.UserID)
	vc := h.lkGrantViewLoad(nil)
	gv := h.leiKwanGrantViewCtx(*g, entries, n, "", vc)
	if role != 0 {
		h.lkGrantViewForUser(gv, *g, entries, vc.caps)
	}
	response.WriteJSON(w, response.OK(map[string]interface{}{"grant": gv, "movedRules": n}))
}

// lkGrantLimit: what a grant adds to the block decision (plan 276 off +
// r3 own 到期 / 利群流量).
type lkGrantLimit struct {
	Off    bool
	Exp    int64 // ms, 0 = none
	FlowGB int64 // 0 = 不限
	Used   int64 // bytes: the user's 利群 rules since his reset
}

// lkRulesUsed: billed 利群 bytes per user (rules' in + out since the reset).
func lkRulesUsed(rules []model.LeiKwanRule) map[int64]int64 {
	out := map[int64]int64{}
	for _, x := range rules {
		out[x.UserID] += x.InFlow + x.OutFlow
	}
	return out
}

// lkExpiry: the 到期 that applies — the earlier of the account's and the
// grant's (「先碰到哪个用哪个」); by = "account" | "grant" | "" (none).
func lkExpiry(userExp, grantExp int64) (int64, string) {
	switch {
	case userExp > 0 && (grantExp <= 0 || userExp <= grantExp):
		return userExp, "account"
	case grantExp > 0:
		return grantExp, "grant"
	}
	return 0, ""
}

// lkGrantLimitsView adds the grant's 利群流量 / 到期 to a grant view.
func lkGrantLimitsView(v map[string]interface{}, g model.LeiKwanGrant, u *model.User, used int64) {
	v["flowLimitGb"], v["expireAt"], v["flowUsed"] = g.FlowGB, g.ExpTime, used
	userExp, resetDay := int64(0), int64(0)
	if u != nil {
		userExp, resetDay = u.ExpTime, u.FlowResetTime
	}
	// r4: 利群流量 resets with the user's own traffic (day of month, 0 = never)
	// — the 「周期」 line of the user's 流量 card.
	v["flowResetDay"] = resetDay
	at, by := lkExpiry(userExp, g.ExpTime)
	ex := map[string]interface{}{"at": at, "by": by}
	if at > 0 && at <= time.Now().UnixMilli() {
		ex["expired"] = true
	}
	v["expiry"] = ex
}

// lkAllowedView: the entries the user may pick, by name (no address) —
// the 主入口 first-class even when it left the entry group.
func lkAllowedView(g model.LeiKwanGrant, entries []leiKwanEntryNode) []map[string]interface{} {
	out := []map[string]interface{}{}
	for _, id := range lkGrantAllowed(g) {
		e := leiKwanEntryByID(entries, id)
		if e == nil {
			continue
		}
		v := map[string]interface{}{"id": e.ID, "name": e.Name, "online": e.Online, "main": e.ID == g.MainEntryNodeID}
		if e.OfflineSince > 0 {
			v["offlineSince"] = e.OfflineSince
		}
		if e.EntryLabel != nil {
			v["entryLabel"] = e.EntryLabel
		}
		out = append(out, v)
	}
	return out
}
