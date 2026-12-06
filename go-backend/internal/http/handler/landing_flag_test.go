package handler

import (
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"go-backend/internal/store/model"

	"gopkg.in/yaml.v3"
)

// Plan 406: a landing node's 国旗 in its links and in subscription names.

var flagFormats = []string{"clash", "singbox", "base64", "surge", "loon", "qx"}

// flagRenders pulls every format of each token (cache purged first) and the
// node's links; base64 bodies are decoded so names can be compared.
func flagRenders(t *testing.T, e *flowTestEnv, tokens []string, nodeID int64) map[string]string {
	t.Helper()
	e.h.subState().cache.purge(func(*subRender) bool { return true })
	out := map[string]string{}
	for _, token := range tokens {
		for i, f := range flagFormats {
			// A new client address per pull keeps the hourly pull cap away.
			w := subPull(e.h, token+"?t="+f, "flvx-test", "203.0.113."+string(rune('1'+i)))
			if w.Code != 200 {
				t.Fatalf("pull %s %s: %d %s", token, f, w.Code, w.Body.String())
			}
			body := w.Body.String()
			if f == "base64" {
				body = decodeB64(t, body)
			}
			out[token+"/"+f] = body
		}
	}
	links := layerCall(t, e.h, "/api/v1/landing/node/links", map[string]any{"id": nodeID}, 2, 1)
	if links.Code != 0 {
		t.Fatalf("links %+v", links)
	}
	raw, _ := json.Marshal(links.Data)
	out["links"] = string(raw)
	return out
}

// flagForms: every spelling of "<flag> " a render may use (raw, URI
// fragment / query, YAML double-quoted escape).
func flagForms(flag string) []string {
	esc := ""
	for _, r := range flag {
		esc += fmt.Sprintf("\\U%08X", r)
	}
	return []string{flag + " ", url.PathEscape(flag + " "), url.QueryEscape(flag + " "), esc + " "}
}

func hasFlag(s, flag string) bool {
	for _, form := range flagForms(flag) {
		if strings.Contains(s, form) {
			return true
		}
	}
	return false
}

// unflag removes the flag from a render.
func unflag(s, flag string) string {
	for _, form := range flagForms(flag) {
		s = strings.ReplaceAll(s, form, "")
	}
	return s
}

// sameButFlag: after removing the flag, got equals want byte for byte — or,
// for Clash YAML (the emoji makes the encoder quote a name), as YAML data.
func sameButFlag(key, got, want, flag string) bool {
	if unflag(got, flag) == want {
		return true
	}
	if !strings.HasSuffix(key, "/clash") {
		return false
	}
	var a, b any
	if yaml.Unmarshal([]byte(got), &a) != nil || yaml.Unmarshal([]byte(want), &b) != nil {
		return false
	}
	return reflect.DeepEqual(unflagData(a, flag), b)
}

func unflagData(v any, flag string) any {
	switch x := v.(type) {
	case string:
		return strings.ReplaceAll(x, flag+" ", "")
	case []any:
		for i := range x {
			x[i] = unflagData(x[i], flag)
		}
	case map[string]any:
		for k := range x {
			x[k] = unflagData(x[k], flag)
		}
	}
	return v
}

func TestLandingNameFlagLinksAndSubs(t *testing.T) {
	e := subEnv(t)
	seedSubPanel(t, e)
	items := []any{
		map[string]any{"kind": "forward_link", "forwardId": 901, "entry": "602|198.51.100.10"},
		map[string]any{"kind": "landing_direct", "landingId": 22},
	}
	named := dataMap(t, subCall(t, e.h, "create", map[string]any{"name": "s", "items": items}, 2, 1))
	fixed := dataMap(t, subCall(t, e.h, "create", map[string]any{"name": "f", "items": items, "entryNames": false}, 2, 1))
	tokens := []string{named["token"].(string), fixed["token"].(string)}

	base := flagRenders(t, e, tokens, 22)
	for k, v := range base {
		if hasFlag(v, "🇹🇼") {
			t.Fatalf("%s carries a flag before plan 406 is used: %s", k, v)
		}
	}
	if !strings.Contains(base[tokens[0]+"/clash"], "游戏加速 · 上海联通入口") || !strings.Contains(base[tokens[0]+"/clash"], "游戏加速（直连）") {
		t.Fatalf("seed names missing: %s", base[tokens[0]+"/clash"])
	}
	same := func(label string, got map[string]string) {
		t.Helper()
		for k, v := range base {
			if got[k] != v {
				t.Fatalf("%s: %s changed\nbefore %s\nafter  %s", label, k, v, got[k])
			}
		}
	}
	// Off (the column default) ignores the server's region.
	e.exec("UPDATE node SET region = 'TW' WHERE id = 601")
	same("off with region", flagRenders(t, e, tokens, 22))

	// 自动 on a server whose node has no region: nothing changes.
	e.exec("UPDATE node SET region = '' WHERE id = 601")
	out := layerCall(t, e.h, "/api/v1/landing/node/flag", map[string]any{"id": 22, "nameFlag": "auto"}, 2, 1)
	if out.Code != 0 {
		t.Fatalf("flag auto: %+v", out)
	}
	if v := dataMap(t, out); v["nameFlag"] != "auto" || v["nameFlagAuto"] != "" || v["nameFlagRegion"] != "" {
		t.Fatalf("auto without region view %v", v)
	}
	same("auto without region", flagRenders(t, e, tokens, 22))

	// 自动 with the server's region: 🇹🇼 before the 直连 name, the rule's name
	// (both naming modes) and every link of the node — nothing else changes.
	e.exec("UPDATE node SET region = 'tw' WHERE id = 601")
	tw := flagRenders(t, e, tokens, 22)
	for _, f := range flagFormats {
		for _, want := range []string{"游戏加速（直连）", "游戏加速 · 上海联通入口"} {
			if f != "base64" && !hasFlagged(tw[tokens[0]+"/"+f], "🇹🇼", want) {
				t.Fatalf("%s lacks %q: %s", f, want, tw[tokens[0]+"/"+f])
			}
		}
		if f != "base64" && !hasFlagged(tw[tokens[1]+"/"+f], "🇹🇼", "游戏加速") {
			t.Fatalf("fixed-name %s lacks the flag: %s", f, tw[tokens[1]+"/"+f])
		}
	}
	if b := tw[tokens[0]+"/base64"]; !strings.Contains(b, url.PathEscape("🇹🇼 游戏加速（直连）")) || !strings.Contains(b, url.PathEscape("🇹🇼 游戏加速 · 上海联通入口")) {
		t.Fatalf("base64 URIs lack the flag: %s", b)
	}
	if !strings.Contains(tw["links"], url.PathEscape("🇹🇼 游戏加速")) {
		t.Fatalf("links lack the flag: %s", tw["links"])
	}
	for k, v := range tw {
		if !sameButFlag(k, v, base[k], "🇹🇼") {
			t.Fatalf("%s: more than the names changed\nbefore %s\nafter  %s", k, base[k], v)
		}
	}
	list := layerCall(t, e.h, "/api/v1/landing/node/list", map[string]any{}, 2, 1)
	raw, _ := json.Marshal(list.Data)
	if !strings.Contains(string(raw), `"nameFlag":"auto","nameFlagAuto":"TW","nameFlagRegion":"TW"`) {
		t.Fatalf("list view %s", raw)
	}
	// The other user's node keeps its plain name (its owner left it off).
	other := subCall(t, e.h, "create", map[string]any{"name": "b", "items": []any{map[string]any{"kind": "landing_direct", "landingId": 23}}}, 3, 1)
	w := subPull(e.h, dataMap(t, other)["token"].(string)+"?t=clash", "flvx-test", "203.0.113.50")
	if strings.Contains(w.Body.String(), "🇹🇼") || !strings.Contains(w.Body.String(), "B（直连）") {
		t.Fatalf("user 3 sub %s", w.Body.String())
	}

	// A picked code wins over the server's region.
	if out := layerCall(t, e.h, "/api/v1/landing/node/flag", map[string]any{"id": 22, "nameFlag": "jp"}, 2, 1); out.Code != 0 || dataMap(t, out)["nameFlag"] != "JP" || dataMap(t, out)["nameFlagRegion"] != "JP" {
		t.Fatalf("manual JP %+v", out)
	}
	jp := flagRenders(t, e, tokens, 22)
	for k, v := range jp {
		if !sameButFlag(k, v, base[k], "🇯🇵") || !hasFlag(v, "🇯🇵") {
			t.Fatalf("manual JP %s: %s", k, v)
		}
	}

	// A name that already starts with a flag gets no second one; the rule
	// landing there still gets the node's flag (its own name has none).
	e.exec("UPDATE landing_node SET name = '🇨🇳 游戏加速' WHERE id = 22")
	cn := flagRenders(t, e, tokens, 22)
	if c := cn[tokens[0]+"/singbox"]; strings.Contains(c, "🇯🇵 🇨🇳") || !strings.Contains(c, `"🇨🇳 游戏加速（直连）"`) || !strings.Contains(c, `"🇯🇵 游戏加速 · 上海联通入口"`) {
		t.Fatalf("flagged name: %s", c)
	}
	if strings.Contains(cn["links"], url.PathEscape("🇯🇵")) {
		t.Fatalf("links got a second flag: %s", cn["links"])
	}
	view := dataMap(t, layerCall(t, e.h, "/api/v1/landing/node/flag", map[string]any{"id": 22, "nameFlag": "JP"}, 2, 1))
	if view["nameFlagRegion"] != "" {
		t.Fatalf("flag shown on a flagged name: %v", view)
	}
	e.exec("UPDATE landing_node SET name = '游戏加速' WHERE id = 22")

	// Off again: back to the very same bytes.
	if out := layerCall(t, e.h, "/api/v1/landing/node/flag", map[string]any{"id": 22, "nameFlag": "off"}, 2, 1); out.Code != 0 || dataMap(t, out)["nameFlag"] != "off" {
		t.Fatalf("off %+v", out)
	}
	same("off again", flagRenders(t, e, tokens, 22))
}

func TestLandingNameFlagAPIChecks(t *testing.T) {
	e := subEnv(t)
	seedSubPanel(t, e)
	e.exec("UPDATE node SET region = 'TW' WHERE id = 601")
	for _, bad := range []string{"ZZ", "EU", "TWN", "台湾", "🇹🇼", "on"} {
		if out := layerCall(t, e.h, "/api/v1/landing/node/flag", map[string]any{"id": 22, "nameFlag": bad}, 2, 1); out.Code == 0 {
			t.Fatalf("%q accepted", bad)
		}
	}
	if out := layerCall(t, e.h, "/api/v1/landing/node/flag", map[string]any{"id": 22}, 2, 1); out.Code == 0 {
		t.Fatal("missing nameFlag accepted")
	}
	// Another user's node: refused, nothing stored.
	if out := layerCall(t, e.h, "/api/v1/landing/node/flag", map[string]any{"id": 23, "nameFlag": "auto"}, 2, 1); out.Code == 0 {
		t.Fatalf("user 2 set user 3's flag: %+v", out)
	}
	var n model.LandingNode
	e.r.DB().First(&n, 23)
	if n.NameFlag != "" {
		t.Fatalf("stored %q", n.NameFlag)
	}
	// An admin may set it on any node.
	if out := layerCall(t, e.h, "/api/v1/landing/node/flag", map[string]any{"id": 23, "nameFlag": "auto"}, 1, 0); out.Code != 0 || dataMap(t, out)["nameFlagRegion"] != "TW" {
		t.Fatalf("admin %+v", out)
	}
	// Shared servers have no 自动 region.
	e.exec("UPDATE landing_server SET source = 'shared', node_id = 0 WHERE id = 11")
	if v := dataMap(t, layerCall(t, e.h, "/api/v1/landing/node/flag", map[string]any{"id": 23, "nameFlag": "auto"}, 1, 0)); v["nameFlagAuto"] != "" || v["nameFlagRegion"] != "" {
		t.Fatalf("shared auto %v", v)
	}
}

// hasFlagged: name appears with flag before it in any spelling.
func hasFlagged(s, flag, name string) bool {
	for _, form := range flagForms(flag) {
		if strings.Contains(s, form+name) || strings.Contains(s, form+url.PathEscape(name)) {
			return true
		}
	}
	return false
}
