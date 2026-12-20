package landing

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/user"
	"sort"
	"strconv"
	"strings"
)

// Plan 441: FLVX serves Mieru over TCP only (plan 439, fork.222), but the
// pinned Core's Mieru server binds TCP and UDP on the inbound port
// (Server.Network() is hard-coded, there is no config key, and the protocol
// code is not ours to patch). The agent closes the UDP side in the kernel:
//
//	table inet flvx_mieru_udp {
//	  set ports { type inet_service; elements = { <Mieru ports> } }
//	  chain input { type filter hook input priority filter; policy accept;
//	    meta l4proto udp udp dport @ports counter drop }
//	}
//
// Only Mieru. The set holds the public ports of the enabled Mieru nodes of the
// desired state and nothing else; a port is left out when
//   - any other (non-Mieru) node of the desired state uses it too, or
//   - a UDP socket on it belongs to another uid than the landing Core's
//     (some other program serves UDP there: never ours to close).
// The input hook only sees packets delivered to a local socket (after DNAT),
// so forwarded traffic (nft forwards, containers) is never matched; a drop in
// one base chain is final whatever other tables accept, and no other table is
// touched. The table is rebuilt (one atomic transaction) only when the set
// changes or the table vanished, deleted when the set becomes empty, and
// removed on a graceful agent stop (a rollback to an older agent leaves
// nothing behind; the next start adds it again on its first tick).

// mieruUDPEngine owns the kernel side (nft on Linux, a no-op elsewhere).
type mieruUDPEngine interface {
	// ensure makes the kernel drop UDP to exactly these ports (sorted, may
	// be empty = no table); cheap when nothing changed.
	ensure(ports []int) error
	// release removes the table (graceful agent stop).
	release() error
}

// mieruUDPState is the Manager's part (guarded by m.mu).
type mieruUDPState struct {
	engine   mieruUDPEngine
	applied  []int // ports the kernel drops now
	released bool  // the agent is stopping: never rebuild
	skipped  map[int]string
	// owners (tests) replaces the /proc/net/udp{,6} reader.
	owners func() (map[int]map[int]bool, error)
}

// mieruUDPCandidates: the public ports of the enabled Mieru nodes of an
// enabled desired state, sorted; shared lists the ones another node of the
// desired state (any protocol but Mieru, any listen address, enabled or not)
// uses as well — those are never dropped.
func (d Desired) mieruUDPCandidates() (ports []int, shared []int) {
	if !d.Enabled {
		return nil, nil
	}
	mieru := map[int]bool{}
	other := map[int]bool{}
	for _, n := range d.Nodes {
		if n.Port <= 0 || n.Port > 65535 {
			continue
		}
		if n.Protocol != ProtocolMieru {
			other[n.Port] = true
			continue
		}
		if n.Enabled && n.Listen == "" {
			mieru[n.Port] = true
		}
	}
	for p := range mieru {
		if other[p] {
			shared = append(shared, p)
		} else {
			ports = append(ports, p)
		}
	}
	sort.Ints(ports)
	sort.Ints(shared)
	return ports, shared
}

// filterForeignUDP drops every port where a UDP socket is held by another uid
// than coreUID. owners maps port → uids with a bound UDP socket on it.
func filterForeignUDP(ports []int, owners map[int]map[int]bool, coreUID int) (keep []int, foreign []int) {
	for _, p := range ports {
		bad := false
		for uid := range owners[p] {
			if uid != coreUID {
				bad = true
				break
			}
		}
		if bad {
			foreign = append(foreign, p)
		} else {
			keep = append(keep, p)
		}
	}
	return keep, foreign
}

// parseProcNetUDP reads a /proc/net/udp or udp6 table into port → uids,
// keeping only the ports in want.
func parseProcNetUDP(data []byte, want map[int]bool, into map[int]map[int]bool) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	first := true
	for sc.Scan() {
		if first { // header
			first = false
			continue
		}
		f := strings.Fields(sc.Text())
		if len(f) < 8 {
			continue
		}
		local := f[1]
		i := strings.LastIndexByte(local, ':')
		if i < 0 {
			continue
		}
		port64, err := strconv.ParseUint(local[i+1:], 16, 16)
		if err != nil || !want[int(port64)] {
			continue
		}
		uid, err := strconv.Atoi(f[7])
		if err != nil {
			continue
		}
		port := int(port64)
		if into[port] == nil {
			into[port] = map[int]bool{}
		}
		into[port][uid] = true
	}
}

// procUDPOwners reads the agent's namespace tables (the Core runs in it).
func procUDPOwners(want map[int]bool) (map[int]map[int]bool, error) {
	out := map[int]map[int]bool{}
	read := 0
	var firstErr error
	for _, path := range []string{"/proc/net/udp", "/proc/net/udp6"} {
		b, err := os.ReadFile(path)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue // e.g. IPv6 disabled
		}
		read++
		parseProcNetUDP(b, want, out)
	}
	if read == 0 {
		return nil, firstErr
	}
	return out, nil
}

// coreUID is the uid the landing Core runs as (-1 = unknown).
func (m *Manager) coreUID() int {
	if m.direct {
		return os.Getuid()
	}
	if m.uid >= 0 {
		return m.uid
	}
	account, err := user.Lookup("flvx-landing")
	if err != nil {
		return -1
	}
	uid, err := strconv.Atoi(account.Uid)
	if err != nil {
		return -1
	}
	return uid
}

// mieruUDPWant computes the ports to drop now. Fail-safe: when the socket
// owners cannot be read, only ports already dropped that are still Mieru
// candidates stay (never a new port without the check).
func (m *Manager) mieruUDPWant() []int {
	if !m.loaded {
		return nil
	}
	candidates, shared := m.desired.mieruUDPCandidates()
	skipped := map[int]string{}
	for _, p := range shared {
		skipped[p] = "port shared with another landing node"
	}
	var want []int
	if len(candidates) > 0 {
		uid := m.coreUID()
		wantSet := map[int]bool{}
		for _, p := range candidates {
			wantSet[p] = true
		}
		var owners map[int]map[int]bool
		var err error
		if m.mieruUDP.owners != nil {
			owners, err = m.mieruUDP.owners()
		} else {
			owners, err = procUDPOwners(wantSet)
		}
		if uid < 0 && err == nil {
			err = fmt.Errorf("landing Core account unknown")
		}
		m.logger().Record("landing mieru udp", "owners", errText(err))
		if err != nil {
			for _, p := range m.mieruUDP.applied {
				if wantSet[p] {
					want = append(want, p)
				}
			}
		} else {
			var foreign []int
			want, foreign = filterForeignUDP(candidates, owners, uid)
			for _, p := range foreign {
				skipped[p] = "UDP socket of another program"
			}
		}
	}
	m.noteMieruUDPSkipped(skipped)
	return want
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// noteMieruUDPSkipped logs a skipped port once per reason change.
func (m *Manager) noteMieruUDPSkipped(now map[int]string) {
	for p, why := range now {
		if m.mieruUDP.skipped[p] != why {
			fmt.Printf("landing: Mieru UDP drop skipped for port %d (%s)\n", p, why)
		}
	}
	m.mieruUDP.skipped = now
}

// applyMieruUDP brings the kernel in line with the desired state. Caller
// holds m.mu. Runs before the Core reconcile: a port that moves from Mieru to
// another protocol loses its drop before the Core binds it again.
func (m *Manager) applyMieruUDP() {
	if m.mieruUDP.released {
		return // the agent is stopping
	}
	if m.mieruUDP.engine == nil {
		m.mieruUDP.engine = newMieruUDPEngine()
	}
	want := m.mieruUDPWant()
	err := m.mieruUDP.engine.ensure(want)
	m.logger().Record("landing mieru udp", "nft", errText(err))
	if err != nil {
		return
	}
	if !equalPorts(want, m.mieruUDP.applied) {
		if len(want) == 0 {
			fmt.Printf("landing: Mieru UDP drop removed (ports %v)\n", m.mieruUDP.applied)
		} else {
			fmt.Printf("landing: Mieru UDP drop on ports %v (table inet %s)\n", want, mieruUDPTable)
		}
	}
	m.mieruUDP.applied = append([]int(nil), want...)
}

// releaseMieruUDPLocked removes the drop table when the agent stops
// gracefully (called by ReleaseRates with m.mu held: a rollback to an older
// agent must not keep the drop). If the lock could not be taken in time the
// table stays and the next start replaces it.
func (m *Manager) releaseMieruUDPLocked() {
	m.mieruUDP.released = true
	if m.mieruUDP.engine == nil {
		return // never applied by this process
	}
	err := m.mieruUDP.engine.release()
	m.logger().Record("landing mieru udp", "nft", errText(err))
	if err == nil {
		m.mieruUDP.applied = nil
	}
}

func equalPorts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
