// Package carrierip tells which mainland carrier announces an IP address
// (plan 437): 电信 / 移动 / 联通 from the china-operator-ip BGP prefix lists
// embedded in the panel binary (data/carrier_cidrs.txt, refreshed rarely with
// go generate). Offline only: no lookup ever leaves the panel.
//
// Memory: the ~6.7k prefixes are parsed once, on first use, into one sorted
// slice per (family, prefix length) — about 60 KB. A lookup walks the
// lengths from the most specific down with a binary search in each.
package carrierip

import (
	_ "embed"
	"encoding/binary"
	"net/netip"
	"sort"
	"strings"
	"sync"
)

//go:generate go run ./gen -output data/carrier_cidrs.txt

//go:embed data/carrier_cidrs.txt
var embedded string

// Carrier codes.
const (
	CT = "ct" // 中国电信
	CM = "cm" // 中国移动
	CU = "cu" // 中国联通
)

// Label: ct → 电信, cm → 移动, cu → 联通, anything else → "".
func Label(code string) string {
	switch code {
	case CT:
		return "电信"
	case CM:
		return "移动"
	case CU:
		return "联通"
	}
	return ""
}

const ambiguous = 0xff

var codeOf = map[string]uint8{CT: 1, CM: 2, CU: 3}
var codeName = [...]string{"", CT, CM, CU}

// bucket holds the network keys of one prefix length, sorted, with the
// carrier of each (ambiguous when two carriers list the same prefix).
type bucket struct {
	bits  int
	keys  []uint64
	codes []uint8
}

type table struct {
	v4, v6 []bucket // most specific length first
}

var (
	loadOnce sync.Once
	loaded   *table
)

func get() *table {
	loadOnce.Do(func() { loaded = parse(embedded) })
	return loaded
}

// key4 / key6: the address bits a prefix of that family covers (IPv6: the
// upper 64 bits; the lists hold nothing longer than /64).
func key4(a netip.Addr) uint64 {
	b := a.As4()
	return uint64(binary.BigEndian.Uint32(b[:]))
}

func key6(a netip.Addr) uint64 {
	b := a.As16()
	return binary.BigEndian.Uint64(b[:8])
}

func mask(key uint64, width, bits int) uint64 {
	if bits <= 0 {
		return 0
	}
	shift := uint(width - bits)
	return key >> shift << shift
}

func parse(text string) *table {
	type item struct {
		key  uint64
		code uint8
	}
	byLen := [2]map[int][]item{{}, {}}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		code, ok := codeOf[fields[0]]
		if !ok {
			continue
		}
		p, err := netip.ParsePrefix(fields[1])
		if err != nil {
			continue
		}
		p = p.Masked()
		if p.Addr().Is4() {
			byLen[0][p.Bits()] = append(byLen[0][p.Bits()], item{key4(p.Addr()), code})
		} else if p.Bits() <= 64 {
			byLen[1][p.Bits()] = append(byLen[1][p.Bits()], item{key6(p.Addr()), code})
		}
	}
	build := func(m map[int][]item) []bucket {
		out := make([]bucket, 0, len(m))
		for bits, items := range m {
			sort.Slice(items, func(i, j int) bool { return items[i].key < items[j].key })
			b := bucket{bits: bits, keys: make([]uint64, 0, len(items)), codes: make([]uint8, 0, len(items))}
			for _, it := range items {
				if n := len(b.keys); n > 0 && b.keys[n-1] == it.key {
					if b.codes[n-1] != it.code {
						b.codes[n-1] = ambiguous
					}
					continue
				}
				b.keys = append(b.keys, it.key)
				b.codes = append(b.codes, it.code)
			}
			out = append(out, b)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].bits > out[j].bits })
		return out
	}
	return &table{v4: build(byLen[0]), v6: build(byLen[1])}
}

func (t *table) lookup(a netip.Addr) string {
	a = a.Unmap()
	buckets, key, width := t.v6, uint64(0), 64
	switch {
	case a.Is4():
		buckets, key, width = t.v4, key4(a), 32
	case a.Is6():
		key = key6(a)
	default:
		return ""
	}
	for _, b := range buckets {
		k := mask(key, width, b.bits)
		i := sort.Search(len(b.keys), func(i int) bool { return b.keys[i] >= k })
		if i < len(b.keys) && b.keys[i] == k {
			if c := b.codes[i]; c != ambiguous && int(c) < len(codeName) {
				return codeName[c]
			}
			return "" // listed for two carriers: unknown
		}
	}
	return ""
}

// Lookup returns ct / cm / cu for an address one of the three carriers
// announces, "" otherwise (foreign, cloud, IX, private, invalid).
func Lookup(a netip.Addr) string {
	if !a.IsValid() {
		return ""
	}
	return get().lookup(a)
}

// LookupString is Lookup for a text address (brackets allowed); "" for a
// hostname or anything that is not an IP.
func LookupString(s string) string {
	a, err := netip.ParseAddr(strings.Trim(strings.TrimSpace(s), "[]"))
	if err != nil {
		return ""
	}
	return Lookup(a)
}
