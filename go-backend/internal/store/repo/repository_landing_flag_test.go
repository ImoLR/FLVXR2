package repo

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"go-backend/internal/store/model"

	"gorm.io/gorm"
)

func TestNormalizeLandingNameFlag(t *testing.T) {
	for in, want := range map[string]string{"": "", " off ": "", "OFF": "", "auto": "auto", "Auto": "auto", "tw": "TW", " JP ": "JP", "de": "DE"} {
		got, err := NormalizeLandingNameFlag(in)
		if err != nil || got != want {
			t.Fatalf("%q = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"ZZ", "EU", "UK", "T", "TWN", "1A", "台湾", "🇹🇼", "on", "none"} {
		if got, err := NormalizeLandingNameFlag(bad); err == nil {
			t.Fatalf("%q accepted as %q", bad, got)
		}
	}
	for stored, mode := range map[string]string{"": "off", "auto": "auto", "TW": "TW"} {
		if got := LandingNameFlagMode(stored); got != mode {
			t.Fatalf("mode of %q = %q", stored, got)
		}
	}
}

func TestLandingFlagName(t *testing.T) {
	cases := []struct{ name, code, want string }{
		{"Boil Hinet ss2022", "TW", "🇹🇼 Boil Hinet ss2022"},
		{"Boil Hinet ss2022", "", "Boil Hinet ss2022"},
		{"Boil Hinet ss2022", "tw", "🇹🇼 Boil Hinet ss2022"},
		{"🇨🇳 HiNet", "TW", "🇨🇳 HiNet"},  // already flagged: never two
		{"🇨🇳HiNet", "TW", "🇨🇳HiNet"},    // also without a space
		{"🇨 HiNet", "TW", "🇹🇼 🇨 HiNet"}, // one regional indicator is no flag
		{"🌏 亚洲", "JP", "🇯🇵 🌏 亚洲"},       // other emoji are no flag
		{"", "TW", ""},
		{"x", "T", "x"},
	}
	for _, c := range cases {
		if got := LandingFlagName(c.name, c.code); got != c.want {
			t.Fatalf("LandingFlagName(%q, %q) = %q, want %q", c.name, c.code, got, c.want)
		}
	}
	if RegionFlagEmoji("de") != "🇩🇪" || RegionFlagEmoji("D1") != "" || RegionFlagEmoji("DEU") != "" {
		t.Fatal("RegionFlagEmoji")
	}
}

func TestLandingFlagAutoRegion(t *testing.T) {
	native := &model.LandingServer{Source: "native", NodeID: 62}
	shared := &model.LandingServer{Source: "shared", NodeID: 0, RegionOverride: "TW"}
	cases := []struct {
		s          *model.LandingServer
		nodeRegion string
		want       string
	}{
		{native, "TW", "TW"},
		{native, " tw ", "TW"},
		{native, "", ""},
		{native, "XX", ""},
		{&model.LandingServer{Source: "native", NodeID: 62, RegionOverride: "jp"}, "TW", "JP"}, // admin's 显示地区 wins
		{&model.LandingServer{Source: "native", NodeID: 0}, "TW", ""},
		{shared, "TW", ""}, // 妙妙屋 shares: no auto flag
		{nil, "TW", ""},
	}
	for i, c := range cases {
		if got := LandingFlagAutoRegion(c.s, c.nodeRegion); got != c.want {
			t.Fatalf("case %d = %q, want %q", i, got, c.want)
		}
	}
	n := model.LandingNode{Name: "a", NameFlag: "auto"}
	if LandingNodeFlagShown(n, "TW") != "TW" || LandingNodeFlagShown(n, "") != "" {
		t.Fatal("auto shown")
	}
	n.NameFlag = "JP"
	if LandingNodeFlagShown(n, "TW") != "JP" {
		t.Fatal("manual shown")
	}
	n.NameFlag = ""
	if LandingNodeFlagShown(n, "TW") != "" {
		t.Fatal("off shown")
	}
	n.Name, n.NameFlag = "🇭🇰 a", "auto"
	if LandingNodeFlagShown(n, "TW") != "" {
		t.Fatal("flagged name shown")
	}
}

// The Go list mirrors the picker's list (vite-frontend/src/utils/region.ts).
func TestLandingFlagCodesMirrorFrontend(t *testing.T) {
	raw, err := os.ReadFile("../../../../vite-frontend/src/utils/region.ts")
	if err != nil {
		t.Skipf("frontend source not available: %v", err)
	}
	m := regexp.MustCompile(`REGION_CODES =\s*"([A-Z ]+)"`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("REGION_CODES not found in region.ts")
	}
	front := strings.Fields(string(m[1]))
	back := make([]string, 0, len(landingFlagRegionCodes))
	for c := range landingFlagRegionCodes {
		back = append(back, c)
	}
	sort.Strings(front)
	sort.Strings(back)
	if strings.Join(front, " ") != strings.Join(back, " ") {
		t.Fatalf("region lists differ:\nfront %v\nback  %v", front, back)
	}
}

func TestLandingNameFlagRegionsQueries(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "flag.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	if err := r.DB().Create(&model.Node{ID: 62, Name: "马年", Secret: "s", ServerIP: "203.0.113.62", Region: "TW"}).Error; err != nil {
		t.Fatal(err)
	}
	servers := map[int64]*model.LandingServer{
		14: {ID: 14, Source: "native", NodeID: 62},
		7:  {ID: 7, Source: "shared"},
	}
	nodes := []model.LandingNode{
		{ID: 267, LandingServerID: 14, Name: "Boil Hinet ss2022", NameFlag: "auto"},
		{ID: 268, LandingServerID: 14, Name: "Boil Hinet vless直连"},
		{ID: 270, LandingServerID: 7, Name: "158", NameFlag: "auto"},
		{ID: 271, LandingServerID: 7, Name: "158 b", NameFlag: "HK"},
		{ID: 105, LandingServerID: 14, Name: "🇨🇳 HiNet", NameFlag: "auto"},
	}
	got, err := r.LandingNameFlagRegions(nodes, servers)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]string{267: "TW", 271: "HK", 105: "TW"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for id, code := range want {
		if got[id] != code {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	// Only off / manual nodes: no query at all.
	queries := 0
	if err := r.DB().Callback().Query().Before("gorm:query").Register("flag-count", func(*gorm.DB) { queries++ }); err != nil {
		t.Fatal(err)
	}
	if _, err := r.LandingNameFlagRegions(nodes[1:2], servers); err != nil || queries != 0 {
		t.Fatalf("off nodes ran %d queries (%v)", queries, err)
	}
}
