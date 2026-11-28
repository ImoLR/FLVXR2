package contract_test

import (
	"testing"
	"time"

	"go-backend/internal/landingegress"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

// Plan 330 「单目标洪水」 on SQLite and PostgreSQL: flood settings persist
// (0 / '' = defaults), a 仅告警 notice is recorded as an observe event and
// moves the seen mark without disabling the node or restricting the owner,
// hits and notices share the seq counter, the flood state is kept when not
// reported, daily peaks only ever rise (conditional upsert), are pruned after
// 30 days and the 7-day view takes each node's maximum.
func TestLandingScanFloodContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			r := landingContractRepo(t, dialect)
			db := r.DB()
			now := time.Now()
			for _, v := range []interface{}{
				&model.User{ID: 2, User: "alice", Pwd: "x", RoleID: 1, Status: 1, Flow: -1},
				&model.LandingServer{ID: 1, NodeID: 9, Source: "native", Name: "Breadcloud JP", PublicHost: "203.0.113.2", PortMin: 30000, PortMax: 30010, FlowType: 2, TrafficRatio: 1, Status: "active", Protocols: `["ss2022"]`, CreatedTime: 1, UpdatedTime: 1},
				&model.LandingNode{ID: 21, UserID: 2, LandingServerID: 1, Name: "jp-1", Protocol: "ss2022", Port: 30001, InboundTag: "flvxl-21", Status: "active", CreatedTime: 1, UpdatedTime: 1},
				&model.LandingNode{ID: 22, UserID: 2, LandingServerID: 1, Name: "jp-2", Protocol: "ss2022", Port: 30002, InboundTag: "flvxl-22", Status: "active", CreatedTime: 1, UpdatedTime: 1},
			} {
				if err := db.Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}
			// Settings: defaults, persisted values, invalid values refused.
			g, _ := r.GetLandingScanGuard()
			if g.Flood != 200 || g.FloodWindowS != 10 || g.FloodMode != landingegress.FloodObserve {
				t.Fatalf("defaults %+v", g)
			}
			g.FloodMode = "kick"
			if err := r.SaveLandingScanGuard(g); err == nil {
				t.Fatal("mode kick saved")
			}
			g.FloodMode, g.Flood, g.FloodWindowS = landingegress.FloodOff, 500, 30
			if err := r.SaveLandingScanGuard(g); err != nil {
				t.Fatal(err)
			}
			if got, _ := r.GetLandingScanGuard(); got != g || got.FloodActive() {
				t.Fatalf("saved %+v", got)
			}

			// A notice and a hit in one report (shared seq counter).
			const seq = int64(1795877484312097)
			fs := "on"
			notice := repo.LandingScanHit{InboundTag: "flvxl-21", Type: "flood", Count: 200, Port: 443, Host: "203.0.113.80", WindowS: 10, At: now, Seq: seq}
			hit := repo.LandingScanHit{InboundTag: "flvxl-22", Type: "flood", Count: 200, Port: 8080, Host: "203.0.113.81", WindowS: 10, At: now, Seq: seq + 1}
			blocked, observed, advanced, err := r.RecordLandingScanReport(1, repo.LandingScanReport{State: "on", FloodState: &fs, Hits: []repo.LandingScanHit{hit}, Notices: []repo.LandingScanHit{notice}}, now)
			if err != nil || !advanced || len(blocked) != 1 || blocked[0].NodeID != 22 || len(observed) != 1 || observed[0].NodeID != 21 || !observed[0].Observe {
				t.Fatalf("report: blocked %+v observed %+v advanced %v err %v", blocked, observed, advanced, err)
			}
			s, _ := r.GetLandingServer(1)
			if s.ScanSeenSeq != seq+1 || s.ScanFloodState != "on" {
				t.Fatalf("server %+v", s)
			}
			if n, _ := r.GetLandingNode(21); n.Status != "active" || n.ScanBlockedAt != 0 {
				t.Fatalf("observe disabled node 21 %+v", n)
			}
			if n, _ := r.GetLandingNode(22); n.Status != "disabled" || n.ScanBlockedAt == 0 {
				t.Fatalf("block did not disable node 22 %+v", n)
			}
			events, total, _ := r.ListLandingScanEvents(0, 10)
			if total != 2 {
				t.Fatalf("events %d", total)
			}
			for _, e := range events {
				if e.LandingNodeID == 21 && (!e.Observe || e.Blocked || e.TypeLabel != "单目标洪水·仅告警") {
					t.Fatalf("observe event %+v", e)
				}
				if e.LandingNodeID == 22 && (e.Observe || !e.Blocked || e.TypeLabel != "单目标洪水") {
					t.Fatalf("block event %+v", e)
				}
			}
			if n, latest, err := r.LandingScanObserveSince(now.Add(-time.Hour).UnixMilli()); err != nil || n != 1 || latest == nil || latest.LandingNodeID != 21 || latest.ServerName != "Breadcloud JP" || latest.UserName != "alice" {
				t.Fatalf("observe since: %d %+v %v", n, latest, err)
			}
			// The same report again records nothing; a report without the
			// flood state keeps it.
			if _, observed, advanced, _ := r.RecordLandingScanReport(1, repo.LandingScanReport{State: "on", Notices: []repo.LandingScanHit{notice}}, now); advanced || len(observed) != 0 {
				t.Fatal("repeated notice recorded again")
			}
			if s, _ := r.GetLandingServer(1); s.ScanFloodState != "on" {
				t.Fatalf("flood state lost: %q", s.ScanFloodState)
			}
			// 解除禁用 of node 22 leaves the observe event alone.
			if _, err := r.LiftLandingScanBlock(22, "admin", true, now); err != nil {
				t.Fatal(err)
			}
			if b, _ := r.LandingScanUserBlock(2); b != nil {
				t.Fatalf("owner still restricted %+v", b)
			}

			// Peaks: insert, lower ignored, higher raises, per-node 7-day max.
			day := func(d int) string { return repo.LandingScanDay(now.AddDate(0, 0, -d)) }
			peak := func(tag, d string, count int, host string) repo.LandingFloodPeak {
				return repo.LandingFloodPeak{InboundTag: tag, Day: d, Count: count, Host: host, Port: 443, WindowS: 10, At: now}
			}
			if err := r.RecordLandingScanPeaks(1, []repo.LandingFloodPeak{peak("flvxl-21", day(0), 80, "1.1.1.1"), peak("flvxl-21", day(3), 150, "1.1.1.2"), peak("flvxl-22", day(0), 40, "2.2.2.2"), peak("flvxl-404", day(0), 999, "9.9.9.9")}, now); err != nil {
				t.Fatal(err)
			}
			if err := r.RecordLandingScanPeaks(1, []repo.LandingFloodPeak{peak("flvxl-21", day(0), 60, "1.1.1.3"), peak("flvxl-22", day(0), 70, "2.2.2.3")}, now); err != nil {
				t.Fatal(err)
			}
			var rows []model.LandingScanPeak
			db.Order("landing_node_id, day").Find(&rows)
			if len(rows) != 3 {
				t.Fatalf("peak rows %+v", rows)
			}
			for _, p := range rows {
				switch {
				case p.LandingNodeID == 21 && p.Day == day(0) && (p.Count != 80 || p.Host != "1.1.1.1"):
					t.Fatalf("lower peak replaced the max %+v", p)
				case p.LandingNodeID == 22 && (p.Count != 70 || p.Host != "2.2.2.3"):
					t.Fatalf("higher peak not stored %+v", p)
				}
			}
			view, err := r.LandingScanPeaks(now, repo.LandingScanPeakViewDays, 20)
			if err != nil || len(view) != 2 || view[0].LandingNodeID != 21 || view[0].Count != 150 || view[0].Target != "1.1.1.2:443" || view[0].NodeName != "jp-1" || view[0].ServerName != "Breadcloud JP" || view[0].UserName != "alice" || view[1].Count != 70 {
				t.Fatalf("7-day view %+v %v", view, err)
			}
			// Older than 7 days: not in the view; older than 30 days: pruned.
			if err := r.RecordLandingScanPeaks(1, []repo.LandingFloodPeak{peak("flvxl-22", day(10), 900, "3.3.3.3"), peak("flvxl-22", day(40), 901, "3.3.3.4")}, now); err != nil {
				t.Fatal(err)
			}
			if view, _ := r.LandingScanPeaks(now, repo.LandingScanPeakViewDays, 20); view[0].Count != 150 {
				t.Fatalf("old peak in the 7-day view %+v", view)
			}
			var old int64
			db.Model(&model.LandingScanPeak{}).Where("day = ?", day(40)).Count(&old)
			var kept int64
			db.Model(&model.LandingScanPeak{}).Where("day = ?", day(10)).Count(&kept)
			if old != 0 || kept != 1 {
				t.Fatalf("retention: 40 days %d, 10 days %d", old, kept)
			}
		})
	}
}
