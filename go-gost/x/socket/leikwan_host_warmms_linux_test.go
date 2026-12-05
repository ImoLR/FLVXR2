package socket

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Plan 395: the agent passes the -warmms front's stats file on (one small
// read per tick, no dial); stale / foreign / broken files and older fronts
// leave forwards[].warm empty; the values never make a report due by
// themselves.
func TestLeiKwanHostReadWarmMs(t *testing.T) {
	m := lkFixture(t, "aliyun-gz")
	now := m.now()
	file := filepath.Join(m.root, "run", "leikwan-front-test", "warm-ms.json")
	write := func(at time.Time, body string) {
		t.Helper()
		os.MkdirAll(filepath.Dir(file), 0o755)
		doc := `{"v":1,"build":"x-warmms","at":` + itoa(at.Unix()) + `,"windowS":3600,"forwards":` + body + `}`
		if err := os.WriteFile(file, []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	byID := func(st LKHostState) map[int64]LKForward {
		out := map[int64]LKForward{}
		for _, f := range st.Forwards {
			out[f.ForwardID] = f
		}
		return out
	}
	// No file (older front): capability still says the agent understands it.
	_, st := m.read()
	if st.WarmMs != lkWarmMsVersion || byID(st)[263].Warm != nil {
		t.Fatalf("%d %+v", st.WarmMs, byID(st)[263].Warm)
	}
	good := `{"263":{"size":10,"warmN":120,"missN":2,"deadN":1,"takeMs":0.4,"lostMs":812,"coldN":9,"coldMs":24,"windowS":3600},` +
		`"264":{"size":4,"warmN":-1,"missN":0,"deadN":0,"takeMs":0,"lostMs":0,"coldN":0,"coldMs":0,"windowS":3600},` +
		`"999":{"size":4,"warmN":1,"missN":0,"deadN":0,"takeMs":0,"lostMs":0,"coldN":1,"coldMs":20,"windowS":3600}}`
	write(now.Add(-70*time.Second), good)
	_, st = m.read()
	by := byID(st)
	w := by[263].Warm
	if w == nil || w.Size != 10 || w.WarmN != 120 || w.MissN != 2 || w.DeadN != 1 || w.TakeMs != 0.4 || w.LostMs != 812 || w.ColdN != 9 || w.ColdMs != 24 || w.WindowS != 3600 {
		t.Fatalf("263 %+v", w)
	}
	if by[264].Warm != nil { // negative counter: dropped
		t.Fatalf("264 %+v", by[264].Warm)
	}
	if by[280].Warm != nil {
		t.Fatal("280 has no entry")
	}
	raw, _ := json.Marshal(by[263])
	if !strings.Contains(string(raw), `"warm":{"size":10,"warmN":120`) {
		t.Fatal(string(raw))
	}
	// Report key: the stats alone never make a report due.
	key := lkReportKey(&LeiKwanHostReport{V: leiKwanHostVersion, State: st})
	write(now, strings.Replace(good, `"warmN":120`, `"warmN":121`, 1))
	_, st2 := m.read()
	if byID(st2)[263].Warm.WarmN != 121 || lkReportKey(&LeiKwanHostReport{V: leiKwanHostVersion, State: st2}) != key {
		t.Fatal("warm stats moved the report key")
	}
	// Stale (front stopped), from the future, other version, broken: ignored.
	for name, set := range map[string]func(){
		"stale":  func() { write(now.Add(-4*time.Minute), good) },
		"future": func() { write(now.Add(5*time.Minute), good) },
		"v2":     func() { os.WriteFile(file, []byte(`{"v":2,"at":`+itoa(now.Unix())+`,"forwards":`+good+`}`), 0o644) },
		"broken": func() { os.WriteFile(file, []byte(`{"v":1,`), 0o644) },
	} {
		set()
		if _, st := m.read(); byID(st)[263].Warm != nil {
			t.Fatalf("%s: %+v", name, byID(st)[263].Warm)
		}
	}
	// The unit can move the file or turn it off.
	unit := filepath.Join(m.root, "etc", "systemd", "system", "leikwan-front-relay-test.service")
	text, _ := os.ReadFile(unit)
	alt := filepath.Join(m.root, "var", "warm-ms.json")
	os.MkdirAll(filepath.Dir(alt), 0o755)
	write(now, good)
	os.Rename(file, alt)
	os.WriteFile(unit, []byte(strings.Replace(string(text), "[Service]", "[Service]\nEnvironment=LEIKWAN_FRONT_WARM_MS_FILE=/var/warm-ms.json", 1)), 0o644)
	if _, st := m.read(); byID(st)[263].Warm == nil {
		t.Fatal("unit path not followed")
	}
	os.WriteFile(unit, []byte(strings.Replace(string(text), "[Service]", "[Service]\nEnvironment=LEIKWAN_FRONT_WARM_MS_FILE=off", 1)), 0o644)
	if _, st := m.read(); byID(st)[263].Warm != nil {
		t.Fatal("off not followed")
	}
}

func itoa(v int64) string { b, _ := json.Marshal(v); return string(b) }
