package handler

import (
	"database/sql"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// Plan 364 fixture: 「只开主入口」 on, 利群入口 百度云广州 58 / 阿里广州 60 /
// 火山上海 61; alice (user 2) moved 58 → 60, the admin (user 1) sits on 58.
// alice rule 1 (port 20001) is held to her 主入口, alice rule 2 (20002) has
// 「所有利群入口都可用」, admin rule 3 (20003) is never held (plan 297).
func lkGraceFixture(t *testing.T) (*Handler, *repo.Repository) {
	t.Helper()
	r, err := repo.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	h := &Handler{repo: r}
	db := r.DB()
	now := time.Now().UnixMilli()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	grp := sql.NullInt64{Int64: 7, Valid: true}
	for _, n := range []model.Node{
		{ID: 58, Name: "百度云广州", ServerIP: "106.13.17.23"},
		{ID: 60, Name: "阿里广州", ServerIP: "8.134.172.154"},
		{ID: 61, Name: "火山上海", ServerIP: "14.103.34.108"},
	} {
		n.Secret, n.Port, n.CreatedTime, n.Status, n.LeiKwanStatus, n.GroupID = "s", "1-65535", now, 1, "running", grp
		must(db.Create(&n).Error)
	}
	// User 1 = the admin the repo seeds on open.
	if admins, err := r.AdminUserIDs(); err != nil || !admins[1] {
		t.Fatalf("seeded admin 1: %v %v", admins, err)
	}
	must(db.Create(&model.User{ID: 2, User: "alice", Pwd: "x", RoleID: 1, Status: 1, Flow: 999, ExpTime: now + 86_400_000, CreatedTime: now}).Error)
	must(db.Create(&model.LeiKwanSetting{ID: 1, AccountID: 1, EntryGroupID: 7, Global: `{"entryLock":true}`}).Error)
	must(db.Create(&model.LeiKwanLine{ID: 1, AccountID: 1, RouteID: 21, Name: "利群·广港", Status: 1}).Error)
	must(db.Create(&model.LeiKwanRule{ID: 1, UserID: 2, LineID: 1, ForwardID: 701, Name: "alice 广港", ListenPort: 20001, Status: 1}).Error)
	must(db.Create(&model.LeiKwanRule{ID: 2, UserID: 2, LineID: 1, ForwardID: 702, Name: "alice 所有入口", ListenPort: 20002, Status: 1}).Error)
	must(db.Create(&model.LeiKwanRule{ID: 3, UserID: 1, LineID: 1, ForwardID: 703, Name: "admin 广港", ListenPort: 20003, Status: 1}).Error)
	must(r.SetLeiKwanRuleAllEntries(2, true))
	must(db.Create(&model.LeiKwanGrant{UserID: 1, MainEntryNodeID: 58, BackupLine: 0, Status: 1}).Error)
	must(db.Create(&model.LeiKwanGrant{UserID: 2, MainEntryNodeID: 60, PrevEntryNodeID: 58, EntryChangedAt: now - 2*60_000, BackupLine: 0, Status: 1}).Error)
	return h, r
}

func lkGraceBlocks(t *testing.T, h *Handler, node int64) map[int]bool {
	t.Helper()
	ports, err := h.LeiKwanHostBlockPorts(node)
	if err != nil {
		t.Fatal(err)
	}
	out := map[int]bool{}
	for _, p := range ports {
		out[p] = true
	}
	return out
}

func lkGraceSet(t *testing.T, r *repo.Repository, changedAt int64) {
	t.Helper()
	if err := r.DB().Model(&model.LeiKwanGrant{}).Where("user_id = ?", 2).
		UpdateColumns(map[string]interface{}{"prev_entry_node_id": 58, "entry_changed_at": changedAt}).Error; err != nil {
		t.Fatal(err)
	}
}

func lkGracePrev(t *testing.T, r *repo.Repository) int64 {
	t.Helper()
	g, err := r.GetLeiKwanGrant(2)
	if err != nil || g == nil {
		t.Fatalf("grant: %v", err)
	}
	return g.PrevEntryNodeID
}

func TestLeiKwanEntryGraceIsThreeMinutes(t *testing.T) {
	if lkEntryGrace != 3*time.Minute {
		t.Fatalf("lkEntryGrace = %v, want 3m (plan 364)", lkEntryGrace)
	}
	if lkBlockEvery > time.Minute {
		t.Fatalf("light pass every %v: a grace would close more than a minute late", lkBlockEvery)
	}
}

// Plan 364: the 1-min light pass ends a grace older than 3 min, closes the old
// entry and pushes the hosts at once; before that the old entry stays open;
// idle passes push nothing; admin rules and 「所有利群入口都可用」 rules are
// never held.
func TestLeiKwanGraceLightPass(t *testing.T) {
	h, r := lkGraceFixture(t)
	pushes := 0
	old := lkPushEntryHosts
	lkPushEntryHosts = func(*Handler) { pushes++ }
	t.Cleanup(func() { lkPushEntryHosts = old })

	// 2 min after the change: old entry 58 still open for alice, 61 closed.
	if b := lkGraceBlocks(t, h, 58); b[20001] || b[20002] || b[20003] {
		t.Fatalf("58 during the grace: %v", b)
	}
	if b := lkGraceBlocks(t, h, 61); !b[20001] || b[20002] || b[20003] {
		t.Fatalf("61 (never alice's entry): %v", b)
	}
	if b := lkGraceBlocks(t, h, 60); b[20001] || b[20002] || b[20003] {
		t.Fatalf("new 主入口 60: %v", b)
	}
	if h.leiKwanLightPass(time.Now()) || pushes != 0 || lkGracePrev(t, r) != 58 {
		t.Fatalf("pass inside the grace: pushes %d prev %d", pushes, lkGracePrev(t, r))
	}

	// 3 min + 1 s after the change: the next light pass ends it and pushes.
	lkGraceSet(t, r, time.Now().Add(-lkEntryGrace-time.Second).UnixMilli())
	if b := lkGraceBlocks(t, h, 58); !b[20001] {
		t.Fatalf("58 after 3 min (gen view): %v", b)
	}
	if !h.leiKwanLightPass(time.Now()) || pushes != 1 || lkGracePrev(t, r) != 0 {
		t.Fatalf("pass after 3 min: pushes %d prev %d", pushes, lkGracePrev(t, r))
	}
	if b := lkGraceBlocks(t, h, 58); !b[20001] || b[20002] || b[20003] {
		t.Fatalf("58 after the grace: %v", b)
	}
	// Idle: nothing left to expire → no push.
	if h.leiKwanLightPass(time.Now()) || pushes != 1 {
		t.Fatalf("idle pass pushed: %d", pushes)
	}

	// The light pass with a later clock (no DB edit) ends a fresh grace too.
	lkGraceSet(t, r, time.Now().UnixMilli())
	if h.leiKwanLightPass(time.Now().Add(2*time.Minute)) || lkGracePrev(t, r) != 58 {
		t.Fatal("grace ended before 3 min")
	}
	if !h.leiKwanLightPass(time.Now().Add(lkEntryGrace+time.Minute)) || pushes != 2 || lkGracePrev(t, r) != 0 {
		t.Fatalf("grace not ended 1 min after 3 min: pushes %d prev %d", pushes, lkGracePrev(t, r))
	}
}

// Plan 364 keeps the early end: a sub pull after the change ends the grace
// at once; a pull from before the change does not.
func TestLeiKwanGraceSubPullEndsEarly(t *testing.T) {
	h, r := lkGraceFixture(t)
	changed := time.Now().Add(-10 * time.Second)
	lkGraceSet(t, r, changed.UnixMilli())
	h.leiKwanSubPulled(2, changed.Add(-time.Second))
	if lkGracePrev(t, r) != 58 {
		t.Fatal("a pull from before the change ended the grace")
	}
	// The per-user throttle is 1 min: the next pull is 2 min later.
	h.leiKwanSubPulled(2, changed.Add(2*time.Minute))
	if lkGracePrev(t, r) != 0 {
		t.Fatal("a pull after the change did not end the grace")
	}
	if b := lkGraceBlocks(t, h, 58); !b[20001] || b[20002] || b[20003] {
		t.Fatalf("58 after the pull: %v", b)
	}
}
