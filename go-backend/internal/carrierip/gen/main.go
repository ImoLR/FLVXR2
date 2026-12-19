// Command gen refreshes data/carrier_cidrs.txt from the china-operator-ip
// lists (github.com/gaoyifan/china-operator-ip, branch ip-lists): the BGP
// prefixes announced by China Telecom (chinanet), China Mobile (cmcc) and
// China Unicom (unicom), IPv4 and IPv6. Run rarely (go generate in
// internal/carrierip); the panel never downloads anything at runtime.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const sourceBase = "https://raw.githubusercontent.com/gaoyifan/china-operator-ip/ip-lists/"

var lists = []struct{ file, code string }{
	{"chinanet.txt", "ct"}, {"chinanet6.txt", "ct"},
	{"cmcc.txt", "cm"}, {"cmcc6.txt", "cm"},
	{"unicom.txt", "cu"}, {"unicom6.txt", "cu"},
}

type entry struct {
	code   string
	prefix netip.Prefix
}

func main() {
	output := flag.String("output", "data/carrier_cidrs.txt", "generated CIDR file")
	flag.Parse()

	client := &http.Client{Timeout: 30 * time.Second}
	var all []entry
	seen := map[string]bool{}
	for i, l := range lists {
		if i > 0 {
			time.Sleep(time.Second) // one request at a time, gently
		}
		resp, err := client.Get(sourceBase + l.file)
		if err != nil {
			fatalf("download %s: %v", l.file, err)
		}
		prefixes, err := parse(resp.Body)
		resp.Body.Close()
		if err != nil {
			fatalf("parse %s: %v", l.file, err)
		}
		if resp.StatusCode != http.StatusOK || len(prefixes) == 0 {
			fatalf("download %s: %s, %d prefixes", l.file, resp.Status, len(prefixes))
		}
		for _, p := range prefixes {
			key := l.code + " " + p.String()
			if !seen[key] {
				seen[key] = true
				all = append(all, entry{l.code, p})
			}
		}
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i].prefix, all[j].prefix
		if a.Addr().Is4() != b.Addr().Is4() {
			return a.Addr().Is4()
		}
		if c := a.Addr().Compare(b.Addr()); c != 0 {
			return c < 0
		}
		if a.Bits() != b.Bits() {
			return a.Bits() < b.Bits()
		}
		return all[i].code < all[j].code
	})

	if err := os.MkdirAll(filepath.Dir(*output), 0o755); err != nil {
		fatalf("create output directory: %v", err)
	}
	file, err := os.Create(*output)
	if err != nil {
		fatalf("create output: %v", err)
	}
	w := bufio.NewWriter(file)
	fmt.Fprintf(w, "# Generated from %s{chinanet,cmcc,unicom}{,6}.txt on %s\n", sourceBase, time.Now().UTC().Format("2006-01-02"))
	fmt.Fprintln(w, "# <carrier> <prefix>: ct = 电信, cm = 移动, cu = 联通 (most specific prefix wins; a prefix listed for two carriers = unknown)")
	for _, e := range all {
		fmt.Fprintf(w, "%s %s\n", e.code, e.prefix)
	}
	if err := w.Flush(); err != nil {
		fatalf("write output: %v", err)
	}
	if err := file.Close(); err != nil {
		fatalf("close output: %v", err)
	}
	fmt.Printf("wrote %d prefixes to %s\n", len(all), *output)
}

func parse(r io.Reader) ([]netip.Prefix, error) {
	var out []netip.Prefix
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p, err := netip.ParsePrefix(line)
		if err != nil {
			return nil, fmt.Errorf("bad prefix %q: %w", line, err)
		}
		if p.Addr().Is6() && p.Bits() > 64 {
			continue // the lookup keys IPv6 by its upper 64 bits
		}
		out = append(out, p.Masked())
	}
	return out, sc.Err()
}

func fatalf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
