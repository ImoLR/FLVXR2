package repo

import (
	"database/sql"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

// Plan 425: the monthly user reset is skipped only for a real purchase / renewal on the
// reset day itself (panel local day); admin edits (updated_time) never suppress it.

func flowResetLoc(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load Asia/Shanghai: %v", err)
	}
	return loc
}

func flowResetUser(id int64, resetDay int, updatedMs int64) *model.User {
	return &model.User{
		ID: id, User: "u" + string(rune('a'+id)), Pwd: "x", RoleID: 1, Status: 1,
		ExpTime: 2727251700000, Flow: 100, InFlow: 1000 + id, OutFlow: 2000 + id,
		FlowResetTime: int64(resetDay), Num: 10, CreatedTime: 1,
		UpdatedTime: sql.NullInt64{Int64: updatedMs, Valid: true},
	}
}

func flowResetIDs(snaps []model.UserFlowSnapshot) map[int64]bool {
	out := map[int64]bool{}
	for _, s := range snaps {
		out[s.UserID] = true
	}
	return out
}

func flowResetInOf(t *testing.T, r *Repository, id int64) int64 {
	t.Helper()
	var u model.User
	if err := r.db.Select("in_flow", "out_flow").Where("id = ?", id).First(&u).Error; err != nil {
		t.Fatalf("load user %d: %v", id, err)
	}
	return u.InFlow + u.OutFlow
}

func TestLocalDayStartUsesLocationNotUTC(t *testing.T) {
	loc := flowResetLoc(t)
	now := time.Date(2026, 12, 18, 0, 0, 5, 0, loc)
	if got, want := LocalDayStart(now), time.Date(2026, 12, 18, 0, 0, 0, 0, loc); !got.Equal(want) {
		t.Fatalf("LocalDayStart = %v, want %v", got, want)
	}
	// The old cut-off: UTC truncation lands on 08:00 TW of the previous day.
	if old := now.Truncate(24 * time.Hour); !old.Equal(time.Date(2026, 12, 17, 8, 0, 0, 0, loc)) {
		t.Fatalf("unexpected UTC truncation %v", old.In(loc))
	}
	// Same instant viewed from UTC is a different calendar day — the location decides.
	if got := LocalDayStart(now.In(time.UTC)); !got.Equal(time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("LocalDayStart(UTC) = %v", got)
	}
}

func TestResetUserMonthlyFlowLocalDayPurchaseRule(t *testing.T) {
	loc := flowResetLoc(t)
	at := func(d, h, m, s int) time.Time { return time.Date(2026, 12, d, h, m, s, 0, loc) }
	now := at(18, 0, 0, 5) // daily job, reset day 18
	ms := func(tt time.Time) int64 { return tt.UnixMilli() }

	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := orphanTestRepo(t, dialect)
			orphanSeed(t, r,
				flowResetUser(2, 18, ms(at(17, 16, 0, 0))),  // admin edit 16:00 TW the day before → reset
				flowResetUser(3, 18, ms(at(18, 0, 0, 2))),   // bought traffic today → kept
				flowResetUser(4, 18, ms(at(18, 0, 0, 1))),   // renewed today → kept
				flowResetUser(5, 18, ms(at(18, 0, 0, 3))),   // package opened today → kept
				flowResetUser(6, 18, ms(at(18, 0, 0, 4))),   // paid store order today → kept
				flowResetUser(7, 18, ms(at(18, 0, 0, 4))),   // unpaid order today → reset
				flowResetUser(8, 18, ms(at(17, 23, 59, 59))), // bought yesterday 23:59:59 → reset
				flowResetUser(9, 19, ms(at(10, 0, 0, 0))),   // not due
				flowResetUser(10, 18, ms(at(18, 0, 0, 4))),  // edited today (no purchase) → reset
				&model.UserTrafficBuyLog{UserID: 3, UserName: "u3", BuyAmount: 10, BuyPrice: 1, BuyTime: ms(at(18, 0, 0, 2)), Reason: "自动购买流量"},
				&model.UserTrafficBuyLog{UserID: 8, UserName: "u8", BuyAmount: 10, BuyPrice: 1, BuyTime: ms(at(17, 23, 59, 59)), Reason: "自动购买流量"},
				&model.UserRenewalLog{UserID: 4, UserName: "u4", RenewalAmount: 1, RenewalTime: ms(at(18, 0, 0, 1)), Reason: "自动续费"},
				&model.PackageSubscription{UserID: 5, PackageID: 1, StartAt: ms(at(18, 0, 0, 3)), ExpireAt: ms(at(18, 0, 0, 3)) + 86400000, Status: 1, CreatedAt: ms(at(18, 0, 0, 3)), UpdatedAt: ms(at(18, 0, 0, 3))},
				&model.Order{OrderNo: "o6", UserID: 6, UserName: "u6", ProductType: "package", Amount: 1, Status: 1, PayTime: at(18, 0, 0, 4).Unix(), CreatedAt: at(18, 0, 0, 4).Unix(), UpdatedAt: at(18, 0, 0, 4).Unix()},
				&model.Order{OrderNo: "o7", UserID: 7, UserName: "u7", ProductType: "package", Amount: 1, Status: 0, CreatedAt: at(18, 0, 0, 4).Unix(), UpdatedAt: at(18, 0, 0, 4).Unix()},
			)

			snaps, err := r.ResetUserMonthlyFlow(18, 31, now)
			if err != nil {
				t.Fatalf("reset: %v", err)
			}
			got := flowResetIDs(snaps)
			for id, wantReset := range map[int64]bool{2: true, 3: false, 4: false, 5: false, 6: false, 7: true, 8: true, 9: false, 10: true} {
				if got[id] != wantReset {
					t.Fatalf("user %d reset=%v, want %v (snapshots %+v)", id, got[id], wantReset, snaps)
				}
				if left := flowResetInOf(t, r, id); (left == 0) != wantReset {
					t.Fatalf("user %d flow left %d, want reset=%v", id, left, wantReset)
				}
			}
			if len(snaps) != 4 {
				t.Fatalf("expected 4 snapshots, got %+v", snaps)
			}
		})
	}
}

func TestResetUserMonthlyFlowLastDayOfShortMonth(t *testing.T) {
	loc := flowResetLoc(t)
	now := time.Date(2026, 11, 30, 0, 0, 5, 0, loc) // November has 30 days
	edited := time.Date(2026, 11, 29, 16, 0, 0, 0, loc).UnixMilli()

	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := orphanTestRepo(t, dialect)
			orphanSeed(t, r,
				flowResetUser(2, 30, edited), // reset day 30 → reset
				flowResetUser(3, 31, edited), // reset day 31 in a 30-day month → reset on the 30th
				flowResetUser(4, 29, edited), // reset day 29 → not due
				flowResetUser(5, 31, edited), // day 31 but renewed today → kept
				&model.UserRenewalLog{UserID: 5, UserName: "u5", RenewalAmount: 1, RenewalTime: now.Add(-2 * time.Second).UnixMilli(), Reason: "自动续费"},
			)
			snaps, err := r.ResetUserMonthlyFlow(30, 30, now)
			if err != nil {
				t.Fatalf("reset: %v", err)
			}
			got := flowResetIDs(snaps)
			for id, want := range map[int64]bool{2: true, 3: true, 4: false, 5: false} {
				if got[id] != want {
					t.Fatalf("user %d reset=%v, want %v (snapshots %+v)", id, got[id], want, snaps)
				}
			}
		})
	}
}
