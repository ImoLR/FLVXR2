package handler

import (
	"testing"
	"time"

	"go-backend/internal/store/model"
)

// Plan 370: the grace of a grant whose owner's entry name is being
// re-pointed is held (old entry open, light pass does not end it) and runs
// its 3 min only after the release.
func TestLeiKwanEntryDNSWaitHoldsGrace(t *testing.T) {
	h, r := lkGraceFixture(t)
	old := time.Now().Add(-30 * time.Minute).UnixMilli()
	if err := r.DB().Model(&model.LeiKwanGrant{}).Where("user_id = ?", 2).
		UpdateColumns(map[string]interface{}{"entry_changed_at": old, "entry_dns_wait": 1}).Error; err != nil {
		t.Fatal(err)
	}
	pushed := 0
	lkPushEntryHosts = func(*Handler) { pushed++ }
	t.Cleanup(func() { lkPushEntryHosts = (*Handler).leiKwanPushEntryHosts })
	if h.leiKwanLightPass(time.Now()) || pushed != 0 {
		t.Fatal("light pass ended a held grace")
	}
	if b := lkGraceBlocks(t, h, 58); b[20001] {
		t.Fatal("held grace: old entry 58 must stay open for alice")
	}
	// A sub pull does not end it either (the repo guard).
	if ended, err := r.EndLeiKwanGrantGrace(2, time.Now().UnixMilli()); err != nil || ended {
		t.Fatalf("sub pull ended a held grace: %v %v", ended, err)
	}
	// Released now → the 3 min run from now; then the light pass ends it.
	if ok, err := r.ReleaseLeiKwanEntryDNSWait(2, 60, time.Now().UnixMilli()); err != nil || !ok {
		t.Fatalf("release: %v %v", ok, err)
	}
	if h.leiKwanLightPass(time.Now()) {
		t.Fatal("grace ended right after the release")
	}
	if h.leiKwanLightPass(time.Now().Add(lkEntryGrace + time.Second)) == false || pushed != 1 {
		t.Fatalf("grace not ended 3 min after the release (pushed %d)", pushed)
	}
	if b := lkGraceBlocks(t, h, 58); !b[20001] {
		t.Fatal("old entry still open after the grace")
	}
}

// Plan 376: the phase pass ends a grace (by the clock or by traffic), so a
// set previous entry other than the 主入口 is open.
func TestLkGraceOpen(t *testing.T) {
	now := time.Now()
	g := model.LeiKwanGrant{MainEntryNodeID: 60, PrevEntryNodeID: 58, EntryChangedAt: now.Add(-time.Hour).UnixMilli()}
	if !lkGraceOpen(g) {
		t.Fatal("grace with a previous entry closed (the pass ends it)")
	}
	g.EntryDNSWait = 1
	if !lkGraceOpen(g) {
		t.Fatal("held grace closed")
	}
	g.PrevEntryNodeID = 60
	if lkGraceOpen(g) {
		t.Fatal("previous entry = 主入口: no grace")
	}
	g.PrevEntryNodeID = 0
	if lkGraceOpen(g) {
		t.Fatal("no prev entry: no grace")
	}
}

func TestLkDomainLifecycle(t *testing.T) {
	now := time.Now().UnixMilli()
	g := &model.LeiKwanGrant{Status: 1}
	u := &model.User{Status: 1, ExpTime: now + 1000}
	cases := []struct {
		g      *model.LeiKwanGrant
		u      *model.User
		state  string
		reason string
	}{
		{g, u, "active", ""},
		{g, nil, "retired", "user_deleted"},
		{nil, u, "retired", "grant_deleted"},
		{&model.LeiKwanGrant{Status: 0}, u, "paused", "grant_off"},
		{g, &model.User{Status: 0}, "paused", "disabled"},
		{g, &model.User{Status: 1, ExpTime: now - 1}, "paused", "expired"},
		{g, &model.User{Status: 1}, "active", ""},
	}
	for i, c := range cases {
		if s, r := lkDomainLifecycle(c.g, c.u, now); s != c.state || r != c.reason {
			t.Fatalf("case %d: %s %s", i, s, r)
		}
	}
}
