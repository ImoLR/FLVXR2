package ddns

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

// Plan 370: one opt-in check of the 利群 entry name record against the REAL
// Cloudflare API and the zone's REAL authoritative servers (skipped unless
// FLVX_CF_E2E_TOKEN is set). It creates ONE record flvxtest370-<random>.<zone>
// (comment flvx-user leikwan-entry, TTL 60) as a CNAME to TARGET1, re-points
// it to TARGET2, changes it to an A record (IP), deletes it — each step read
// back through the API and waited for on every authoritative server. The
// name is never looked up through a public resolver.
//
//	FLVX_CF_E2E_TOKEN=… FLVX_CF_E2E_ZONE=imgamer.top FLVX_CF_E2E_TARGET1=baidu-gz.imgamer.top \
//	FLVX_CF_E2E_TARGET2=aliyun-gz.imgamer.top FLVX_CF_E2E_IP=8.134.172.154 \
//	go test ./internal/ddns -run TestCloudflareEntryRecordE2E -v
func TestCloudflareEntryRecordE2E(t *testing.T) {
	token := os.Getenv("FLVX_CF_E2E_TOKEN")
	if token == "" {
		t.Skip("set FLVX_CF_E2E_TOKEN to run against the real Cloudflare API")
	}
	zoneName, t1, t2, ip := os.Getenv("FLVX_CF_E2E_ZONE"), os.Getenv("FLVX_CF_E2E_TARGET1"), os.Getenv("FLVX_CF_E2E_TARGET2"), os.Getenv("FLVX_CF_E2E_IP")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	c := NewCloudflare(token)
	zones, err := c.ListZones(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var zoneID string
	var ns []string
	for _, z := range zones {
		if strings.EqualFold(z.Name, zoneName) {
			zoneID, ns = z.ID, z.NameServers
		}
	}
	if zoneID == "" || len(ns) == 0 {
		t.Fatalf("zone %s not visible / no name servers", zoneName)
	}
	servers := []string{}
	for _, n := range ns {
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, n)
		if err != nil {
			t.Fatalf("ns %s: %v", n, err)
		}
		for _, a := range ips {
			if a.IP.To4() != nil {
				servers = append(servers, net.JoinHostPort(a.IP.String(), "53"))
				break
			}
		}
	}
	before, _, err := c.ZoneRecords(ctx, zoneID)
	if err != nil {
		t.Fatal(err)
	}
	var rb [5]byte
	_, _ = rand.Read(rb[:])
	name := fmt.Sprintf("flvxtest370-%x.%s", rb, zoneName)
	for _, r := range before {
		if r.Name == name {
			t.Fatalf("%s already exists", name)
		}
	}
	t.Logf("zone %s: %d records, auth servers %v, test name %s", zoneName, len(before), servers, name)
	wait := func(step, qtype, want string) {
		t.Helper()
		start := time.Now()
		for {
			ok := true
			for _, s := range servers {
				got, err := AuthoritativeAnswer(ctx, s, name, qtype)
				if err != nil || len(got) != 1 || got[0] != want {
					ok = false
					break
				}
			}
			if ok {
				t.Logf("%s: every authoritative server answers %s %s after %v", step, qtype, want, time.Since(start).Round(100*time.Millisecond))
				return
			}
			if time.Since(start) > 90*time.Second {
				t.Fatalf("%s: authoritative servers do not answer %s %s after 90 s", step, qtype, want)
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
	rec, err := c.CreateEntryRecord(ctx, zoneID, "CNAME", name, t1)
	if err != nil {
		t.Fatal(err)
	}
	deleted := false
	defer func() {
		if !deleted {
			_ = c.DeleteRecord(context.Background(), zoneID, rec.ID)
			t.Logf("cleanup: deleted %s", name)
		}
	}()
	got, err := c.GetRecord(ctx, zoneID, rec.ID)
	if err != nil || got.Type != "CNAME" || got.Content != t1 || got.Proxied || got.TTL != EntryRecordTTL || !IsEntryRecord(got) || !IsUserRecord(got) {
		t.Fatalf("created record: %+v %v", got, err)
	}
	t.Logf("created %s CNAME %s (ttl %d, proxied %v, comment %q)", got.Name, got.Content, got.TTL, got.Proxied, got.Comment)
	wait("create", "CNAME", t1)
	if _, err := c.UpdateEntryRecord(ctx, zoneID, rec.ID, "CNAME", name, t2); err != nil {
		t.Fatalf("re-point: %v", err)
	}
	wait("re-point", "CNAME", t2)
	if ip != "" {
		if _, err := c.UpdateEntryRecord(ctx, zoneID, rec.ID, "A", name, ip); err != nil {
			t.Logf("type change CNAME → A refused by PUT (the panel then replaces the record): %v", err)
		} else {
			got, err := c.GetRecord(ctx, zoneID, rec.ID)
			if err != nil || got.Type != "A" || got.Content != ip {
				t.Fatalf("type change read-back: %+v %v", got, err)
			}
			wait("type change", "A", ip)
		}
	}
	if err := c.DeleteEntryRecord(ctx, zoneID, rec.ID, name); err != nil {
		t.Fatalf("delete: %v", err)
	}
	deleted = true
	if _, err := c.GetRecord(ctx, zoneID, rec.ID); !IsNotFound(err) {
		t.Fatalf("still there after delete: %v", err)
	}
	start := time.Now()
	for {
		gone := true
		for _, s := range servers {
			for _, qt := range []string{"CNAME", "A"} {
				if v, err := AuthoritativeAnswer(ctx, s, name, qt); err != nil || len(v) != 0 {
					gone = false
				}
			}
		}
		if gone {
			t.Logf("delete: authoritative servers answer NXDOMAIN after %v", time.Since(start).Round(100*time.Millisecond))
			break
		}
		if time.Since(start) > 90*time.Second {
			t.Fatal("authoritative servers still answer after delete")
		}
		time.Sleep(500 * time.Millisecond)
	}
	after, _, err := c.ZoneRecords(ctx, zoneID)
	if err != nil || len(after) != len(before) {
		t.Fatalf("record count %d → %d (%v)", len(before), len(after), err)
	}
	// A record the panel did not write is refused (read-back only).
	for _, r := range after {
		if strings.EqualFold(r.Name, t1) {
			if err := c.DeleteEntryRecord(ctx, zoneID, r.ID, t1); !errors.Is(err, ErrNotEntryRecord) {
				t.Fatalf("DeleteEntryRecord on %s: %v", t1, err)
			}
			t.Logf("foreign %s %s refused, untouched", t1, r.Type)
		}
	}
	t.Logf("deleted %s; zone back to %d records", name, len(after))
}
