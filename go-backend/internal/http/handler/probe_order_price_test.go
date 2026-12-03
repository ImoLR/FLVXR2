package handler

import (
	"testing"

	"go-backend/internal/store/repo"
)

// Plan 378: 「机器排序」 keeps members once each in the admin's order (救命版
// members as negative ids); non-members and duplicates are dropped.
func TestNormalizeProbeGroupOrder(t *testing.T) {
	known := map[int64]bool{1: true, 2: true, 3: true}
	knownOld := map[int64]bool{5: true}
	got, err := normalizeProbeGroups(probeGroupsFromAPI([]probeGroup{
		{ID: 4, Name: "IEPL", Nodes: []int64{1, 2, 3, -5}, Order: []int64{3, -5, 9, 3, 1}},
		{ID: 6, Name: "空排序", Nodes: []int64{1}, Order: []int64{2}},
	}), known, knownOld)
	if err != nil {
		t.Fatal(err)
	}
	if o := got[0].Order; len(o) != 3 || o[0] != 3 || o[1] != -5 || o[2] != 1 {
		t.Fatalf("order %v", o)
	}
	if len(got[0].Old) != 1 || got[0].Old[0] != 5 {
		t.Fatalf("old members %v", got[0].Old)
	}
	if got[1].Order != nil {
		t.Fatalf("order of non-members kept: %v", got[1].Order)
	}
	// Stored row round trip (generic config API path, no existence check).
	v, err := normalizeProbeConfigValue(probeGroupsKey, `[{"id":2,"name":"IXP","nodes":[1,2],"order":[2,1,7]}]`)
	if err != nil || v != `[{"id":2,"name":"IXP","nodes":[1,2],"order":[2,1]}]` {
		t.Fatalf("generic value %q %v", v, err)
	}
	for in, want := range map[string]string{"": "", " 12 ": "12"} {
		if got, err := normalizeAndValidateConfigValue(probeDefaultGroupKey, in); err != nil || got != want {
			t.Fatalf("default group %q → %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"0", "-3", "abc", "1.5"} {
		if _, err := normalizeAndValidateConfigValue(probeDefaultGroupKey, bad); err == nil {
			t.Fatalf("default group %q accepted", bad)
		}
	}
}

// Plan 378: 价格 / 币种 / 皇冠 from the node edit request.
func TestNodePriceFromRequest(t *testing.T) {
	cur := repo.NodePrice{Cents: 80000, Currency: "CNY", Crown: true}
	if got, set, err := nodePriceFromRequest(map[string]interface{}{"name": "x"}, cur); err != nil || set || got != cur {
		t.Fatalf("absent keys changed the price: %+v %v %v", got, set, err)
	}
	got, set, err := nodePriceFromRequest(map[string]interface{}{"priceCents": float64(450), "priceCurrency": "usd", "crown": false}, cur)
	if err != nil || !set || got != (repo.NodePrice{Cents: 450, Currency: "USD"}) {
		t.Fatalf("update %+v %v %v", got, set, err)
	}
	got, _, err = nodePriceFromRequest(map[string]interface{}{"priceCents": float64(0), "priceCurrency": "USD"}, cur)
	if err != nil || got.Cents != 0 || got.Currency != "" || !got.Crown {
		t.Fatalf("clear price %+v %v", got, err)
	}
	got, _, err = nodePriceFromRequest(map[string]interface{}{"priceCents": "3990"}, repo.NodePrice{})
	if err != nil || got != (repo.NodePrice{Cents: 3990, Currency: "CNY"}) {
		t.Fatalf("default currency %+v %v", got, err)
	}
	for name, req := range map[string]map[string]interface{}{
		"fraction cents": {"priceCents": 12.5},
		"negative":       {"priceCents": float64(-1)},
		"too big":        {"priceCents": float64(nodePriceMaxCents + 1)},
		"text":           {"priceCents": "12元"},
		"currency":       {"priceCents": float64(100), "priceCurrency": "EUR"},
		"bool":           {"priceCents": true},
	} {
		if _, _, err := nodePriceFromRequest(req, repo.NodePrice{}); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}
