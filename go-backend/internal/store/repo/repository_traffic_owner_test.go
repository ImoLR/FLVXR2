package repo

import (
	"testing"
	"time"

	"go-backend/internal/store/model"
)

// Plan 339 r3: the 我的节点 traffic bar. A user's 「服务器流量」 rows carry the
// 流量池 numbers of the pool the server is in; the admin 「全部用户」 read gives
// every non-admin owner the same numbers on each landing server they have
// nodes on (native = node:<node id>, shared = landing:<id>), admins none.
func TestLandingOwnersTrafficMatchesUserCard(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := poolRepoFixture(t, dialect)
			ms := time.Now().UnixMilli()
			now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.Local)
			period := LandingPeriodKey(1, now)
			orphanSeed(t, r,
				&model.LandingServer{ID: 5, NodeID: 5, Source: "native", Name: "US-native", Status: "active"},
				&model.LandingServer{ID: 7, Source: "shared", RemoteServerID: 16, Name: "PQS-TW", Status: "active", DefaultUserQuotaBytes: 1000},
				&model.LandingServerUser{LandingServerID: 5, UserID: 2, CreatedTime: ms},
				&model.LandingServerUser{LandingServerID: 7, UserID: 2, CreatedTime: ms},
				&model.LandingServerUser{LandingServerID: 7, UserID: 3, CreatedTime: ms},
				// alice: two nodes on 5, one on 7; bob: one on 7; root (admin): one on 5.
				&model.LandingNode{ID: 1, UserID: 2, LandingServerID: 5, Name: "a1", Protocol: "ss2022", Port: 30001, Status: "active"},
				&model.LandingNode{ID: 2, UserID: 2, LandingServerID: 5, Name: "a2", Protocol: "ss2022", Port: 30002, Status: "active"},
				&model.LandingNode{ID: 3, UserID: 2, LandingServerID: 7, Name: "a3", Protocol: "ss2022", Port: 30003, Status: "active"},
				&model.LandingNode{ID: 4, UserID: 3, LandingServerID: 7, Name: "b1", Protocol: "ss2022", Port: 30004, Status: "active"},
				&model.LandingNode{ID: 5, UserID: 9, LandingServerID: 5, Name: "r1", Protocol: "ss2022", Port: 30005, Status: "active"},
				// alice's pool holds the native server (this period, paused);
				// bob's pool is from an elapsed period (reads 0, not paused).
				&model.UserTrafficPool{ID: 1, UserID: 2, Name: "家宽池", LimitBytes: 800, UsedIn: 500, UsedOut: 300, PeriodKey: period, Paused: true, CreatedTime: ms, UpdatedTime: ms},
				&model.UserTrafficPoolMember{PoolID: 1, UserID: 2, ServerKind: "node", ServerRefID: 5},
				&model.UserTrafficPool{ID: 2, UserID: 3, Name: "old", LimitBytes: 50, UsedIn: 40, UsedOut: 40, PeriodKey: period - 1, Paused: true, CreatedTime: ms, UpdatedTime: ms},
				&model.UserTrafficPoolMember{PoolID: 2, UserID: 3, ServerKind: "landing", ServerRefID: 7},
			)
			apply := func(key ServerQuotaKey, in, out int64) {
				t.Helper()
				if _, err := r.ApplyFlowBatch(FlowBatch{ServerQuotas: map[ServerQuotaKey]FlowCounterDelta{key: {In: in, Out: out}}}, now); err != nil {
					t.Fatal(err)
				}
			}
			apply(ServerQuotaKey{2, "node", 5}, 40, 2)
			apply(ServerQuotaKey{2, "landing", 7}, 100, 50)
			apply(ServerQuotaKey{3, "landing", 7}, 7, 3)

			card, err := r.UserServerTraffic(2, now)
			if err != nil {
				t.Fatal(err)
			}
			mine := map[string]ServerTrafficRow{}
			for _, s := range card.Servers {
				mine[s.ServerKind+":"+i64s(s.ServerRefID)] = s
			}
			if p := mine["node:5"]; p.PoolName != "家宽池" || p.PoolLimitBytes != 800 || p.PoolUsedIn+p.PoolUsedOut != 800 || !p.PoolPaused || p.UsedIn+p.UsedOut != 42 {
				t.Fatalf("pool row %+v", p)
			}
			if s := mine["landing:7"]; s.PoolName != "" || s.PoolLimitBytes != 0 || s.LimitBytes != 1000 || s.UsedIn+s.UsedOut != 150 {
				t.Fatalf("shared row %+v", s)
			}

			rows, err := r.LandingOwnersTraffic(now)
			if err != nil {
				t.Fatal(err)
			}
			type want struct {
				kind        string
				ref         int64
				used, limit int64
				pool        string
				poolUsed    int64
			}
			wants := map[[2]int64]want{
				{2, 5}: {"node", 5, 42, 0, "家宽池", 800},
				{2, 7}: {"landing", 7, 150, 1000, "", 0},
				{3, 7}: {"landing", 7, 10, 1000, "old", 0},
			}
			if len(rows) != len(wants) {
				t.Fatalf("rows %+v", rows)
			}
			for _, row := range rows {
				w, ok := wants[[2]int64{row.UserID, row.LandingServerID}]
				if !ok || row.ServerKind != w.kind || row.ServerRefID != w.ref || row.UsedIn+row.UsedOut != w.used || row.LimitBytes != w.limit ||
					row.PoolName != w.pool || row.PoolUsedIn+row.PoolUsedOut != w.poolUsed || !row.Landing {
					t.Fatalf("row %+v want %+v", row, w)
				}
				if row.UserID == 3 && row.PoolPaused {
					t.Fatalf("elapsed pool still paused %+v", row)
				}
				// Same numbers as the owner's own card.
				if row.UserID == 2 {
					c := mine[row.ServerKind+":"+i64s(row.ServerRefID)]
					if c.UsedIn != row.UsedIn || c.UsedOut != row.UsedOut || c.LimitBytes != row.LimitBytes || c.PoolLimitBytes != row.PoolLimitBytes {
						t.Fatalf("owner row %+v != card %+v", row, c)
					}
				}
			}
		})
	}
}
