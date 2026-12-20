package landing

import (
	"errors"
	"reflect"
	"testing"
)

// fakeMieruUDP records what the Manager asks the kernel for.
type fakeMieruUDP struct {
	calls    [][]int
	released int
	err      error
}

func (f *fakeMieruUDP) ensure(ports []int) error {
	f.calls = append(f.calls, append([]int{}, ports...))
	return f.err
}
func (f *fakeMieruUDP) release() error { f.released++; return nil }
func (f *fakeMieruUDP) last() []int {
	if len(f.calls) == 0 {
		return nil
	}
	return f.calls[len(f.calls)-1]
}

func mieruAt(t *testing.T, id int64, port int) Node {
	n := publicMieruNode(t, id)
	n.Port = port
	return n
}

// Plan 441: only public, enabled Mieru nodes; every other protocol (SS2022
// included, which serves UDP too) and every chain copy stays out.
func TestMieruUDPCandidatesMieruOnly(t *testing.T) {
	ss := testNode(t, 1) // ss2022 :30001 (TCP + UDP)
	vless := Node{ID: 2, InboundTag: "flvxl-2", Protocol: "vless_reality_vision", Port: 30002, Enabled: true}
	snell := Node{ID: 3, InboundTag: "flvxl-3", Protocol: ProtocolSnell, Port: 30003, Enabled: true}
	anytls := Node{ID: 4, InboundTag: "flvxl-4", Protocol: ProtocolAnyTLS, Port: 30004, Enabled: true}
	venc := Node{ID: 5, InboundTag: "flvxl-5", Protocol: ProtocolVLESSEnc, Port: 30005, Enabled: true}
	mieru := mieruAt(t, 6, 30000)
	disabled := mieruAt(t, 7, 30007)
	disabled.Enabled = false
	chain := mieruAt(t, 8, 30008)
	chain.Listen = ChainListen
	second := mieruAt(t, 9, 30009)
	d := Desired{Revision: 1, Enabled: true, Nodes: []Node{ss, vless, snell, anytls, venc, mieru, disabled, chain, second}}
	ports, shared := d.mieruUDPCandidates()
	if !reflect.DeepEqual(ports, []int{30000, 30009}) || len(shared) != 0 {
		t.Fatalf("ports %v shared %v, want [30000 30009] []", ports, shared)
	}
	// No Mieru node at all: nothing, whatever else serves UDP.
	d.Nodes = []Node{ss, vless, snell, anytls, venc}
	if ports, shared := d.mieruUDPCandidates(); len(ports) != 0 || len(shared) != 0 {
		t.Fatalf("no Mieru: ports %v shared %v", ports, shared)
	}
	// Landing disabled: nothing.
	d.Nodes, d.Enabled = []Node{mieru}, false
	if ports, _ := d.mieruUDPCandidates(); len(ports) != 0 {
		t.Fatalf("disabled landing: %v", ports)
	}
}

// A port another node of the desired state uses as well (any protocol, any
// listen address, enabled or not) is never dropped.
func TestMieruUDPCandidatesSharedPortSkipped(t *testing.T) {
	mieru := mieruAt(t, 1, 30000)
	ss := testNode(t, 2)
	ss.Port = 30000
	ss.Enabled = false
	chainSS := testNode(t, 3)
	chainSS.Port, chainSS.Listen = 30003, ChainListen
	other := mieruAt(t, 4, 30003)
	d := Desired{Revision: 1, Enabled: true, Nodes: []Node{mieru, ss, chainSS, other, mieruAt(t, 5, 30005)}}
	ports, shared := d.mieruUDPCandidates()
	if !reflect.DeepEqual(ports, []int{30005}) || !reflect.DeepEqual(shared, []int{30000, 30003}) {
		t.Fatalf("ports %v shared %v", ports, shared)
	}
}

func TestFilterForeignUDP(t *testing.T) {
	owners := map[int]map[int]bool{
		30000: {997: true},             // the Core's own socket
		30001: {0: true},               // root (gost service, WireGuard, …)
		30002: {997: true, 1000: true}, // reuseport with someone else
	}
	keep, foreign := filterForeignUDP([]int{30000, 30001, 30002, 30003}, owners, 997)
	if !reflect.DeepEqual(keep, []int{30000, 30003}) || !reflect.DeepEqual(foreign, []int{30001, 30002}) {
		t.Fatalf("keep %v foreign %v", keep, foreign)
	}
}

func TestParseProcNetUDP(t *testing.T) {
	udp := []byte(`   sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode ref pointer drops
  210: 00000000:7530 00000000:0000 07 00000000:00000000 00:00000000 00000000   997        0 2717436 2 0000000000000000 0
  211: 0100007F:0035 00000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 18190 2 0000000000000000 0
  212: 00000000:7531 00000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 18191 2 0000000000000000 0
`)
	udp6 := []byte(`  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode ref pointer drops
  610: 00000000000000000000000000000000:7530 00000000000000000000000000000000:0000 07 00000000:00000000 00:00000000 00000000   997        0 2717437 2 0000000000000000 0
  611: 00000000000000000000000001000000:7530 00000000000000000000000000000000:0000 07 00000000:00000000 00:00000000 00000000  1000        0 2717438 2 0000000000000000 0
`)
	got := map[int]map[int]bool{}
	want := map[int]bool{30000: true, 30001: true}
	parseProcNetUDP(udp, want, got)
	parseProcNetUDP(udp6, want, got)
	exp := map[int]map[int]bool{30000: {997: true, 1000: true}, 30001: {0: true}}
	if !reflect.DeepEqual(got, exp) {
		t.Fatalf("got %v want %v", got, exp)
	}
}

func newMieruUDPTestManager(t *testing.T, owners map[int]map[int]bool) (*Manager, *fakeMieruUDP) {
	m := NewManager(t.TempDir(), false)
	m.uid = 997
	f := &fakeMieruUDP{}
	m.mieruUDP.engine = f
	m.mieruUDP.owners = func() (map[int]map[int]bool, error) { return owners, nil }
	return m, f
}

// The set follows the desired state: add, port change, removal, a port
// reused by SS2022, landing removal, graceful stop.
func TestApplyMieruUDPFollowsDesired(t *testing.T) {
	owners := map[int]map[int]bool{30000: {997: true}}
	m, f := newMieruUDPTestManager(t, owners)
	set := func(nodes ...Node) {
		m.desired = Desired{Revision: m.desired.Revision + 1, Enabled: true, Nodes: nodes}
		m.loaded = true
		m.applyMieruUDP()
	}
	ss := testNode(t, 2) // ss2022 :30002

	// Fresh process without a desired state: the kernel is cleaned once.
	m.applyMieruUDP()
	if len(f.calls) != 1 || len(f.last()) != 0 {
		t.Fatalf("first tick: %v", f.calls)
	}
	set(ss)
	if len(f.last()) != 0 || len(m.mieruUDP.applied) != 0 {
		t.Fatalf("SS2022 only: %v", f.last())
	}
	set(ss, mieruAt(t, 1, 30000))
	if !reflect.DeepEqual(f.last(), []int{30000}) || !reflect.DeepEqual(m.mieruUDP.applied, []int{30000}) {
		t.Fatalf("Mieru added: %v applied %v", f.last(), m.mieruUDP.applied)
	}
	// Port change 30000 → 30010.
	set(ss, mieruAt(t, 1, 30010))
	if !reflect.DeepEqual(f.last(), []int{30010}) {
		t.Fatalf("port change: %v", f.last())
	}
	// Mieru removed, SS2022 takes the old Mieru port: no drop left on it.
	ss2 := testNode(t, 3)
	ss2.Port = 30010
	set(ss, ss2)
	if len(f.last()) != 0 || len(m.mieruUDP.applied) != 0 {
		t.Fatalf("port reused by SS2022: %v", f.last())
	}
	// Mieru node disabled (expired user): out of the set.
	dis := mieruAt(t, 4, 30004)
	set(ss, mieruAt(t, 5, 30005), dis)
	if !reflect.DeepEqual(f.last(), []int{30004, 30005}) {
		t.Fatalf("two Mieru: %v", f.last())
	}
	dis.Enabled = false
	set(ss, mieruAt(t, 5, 30005), dis)
	if !reflect.DeepEqual(f.last(), []int{30005}) {
		t.Fatalf("one disabled: %v", f.last())
	}
	// Landing Core removed (RemoveCore → resetAfterRemove): empty.
	m.desired, m.loaded = Desired{}, false
	m.applyMieruUDP()
	if len(f.last()) != 0 {
		t.Fatalf("removed: %v", f.last())
	}
	// Graceful stop: released, never rebuilt afterwards.
	set(mieruAt(t, 1, 30000))
	m.mu.Lock()
	m.releaseMieruUDPLocked()
	m.mu.Unlock()
	n := len(f.calls)
	set(mieruAt(t, 1, 30000))
	if f.released != 1 || len(f.calls) != n || len(m.mieruUDP.applied) != 0 {
		t.Fatalf("after release: released %d calls %d→%d applied %v", f.released, n, len(f.calls), m.mieruUDP.applied)
	}
}

// Another program's UDP socket on a Mieru port: skipped (logged), the other
// Mieru port still dropped.
func TestApplyMieruUDPForeignOwnerSkipped(t *testing.T) {
	owners := map[int]map[int]bool{30000: {997: true}, 30001: {0: true}}
	m, f := newMieruUDPTestManager(t, owners)
	m.desired = Desired{Revision: 1, Enabled: true, Nodes: []Node{mieruAt(t, 1, 30000), mieruAt(t, 2, 30001)}}
	m.loaded = true
	m.applyMieruUDP()
	if !reflect.DeepEqual(f.last(), []int{30000}) {
		t.Fatalf("got %v", f.last())
	}
	if m.mieruUDP.skipped[30001] == "" {
		t.Fatalf("skip not recorded: %v", m.mieruUDP.skipped)
	}
	// The other program goes away: the port is dropped on the next tick.
	delete(owners, 30001)
	m.applyMieruUDP()
	if !reflect.DeepEqual(f.last(), []int{30000, 30001}) {
		t.Fatalf("after release of 30001: %v", f.last())
	}
}

// Fail-safe: socket owners unreadable (or Core account unknown) → only
// ports already dropped and still Mieru stay; no new port.
func TestApplyMieruUDPOwnersUnknownKeepsOnlyApplied(t *testing.T) {
	m, f := newMieruUDPTestManager(t, map[int]map[int]bool{})
	m.desired = Desired{Revision: 1, Enabled: true, Nodes: []Node{mieruAt(t, 1, 30000)}}
	m.loaded = true
	m.applyMieruUDP()
	if !reflect.DeepEqual(f.last(), []int{30000}) {
		t.Fatalf("got %v", f.last())
	}
	m.mieruUDP.owners = func() (map[int]map[int]bool, error) { return nil, errors.New("boom") }
	m.desired.Nodes = append(m.desired.Nodes, mieruAt(t, 2, 30002))
	m.applyMieruUDP()
	if !reflect.DeepEqual(f.last(), []int{30000}) {
		t.Fatalf("owners error: %v", f.last())
	}
	m.mieruUDP.owners = func() (map[int]map[int]bool, error) { return map[int]map[int]bool{}, nil }
	m.uid = -1
	m.direct = false
	// coreUID falls back to the flvx-landing account; on a host without it
	// the Core account is unknown → same fail-safe.
	if m.coreUID() < 0 {
		m.applyMieruUDP()
		if !reflect.DeepEqual(f.last(), []int{30000}) {
			t.Fatalf("uid unknown: %v", f.last())
		}
	}
}

// A failing kernel call leaves applied unchanged and is retried next tick.
func TestApplyMieruUDPEngineErrorRetried(t *testing.T) {
	m, f := newMieruUDPTestManager(t, map[int]map[int]bool{})
	m.desired = Desired{Revision: 1, Enabled: true, Nodes: []Node{mieruAt(t, 1, 30000)}}
	m.loaded = true
	f.err = errors.New("netlink")
	m.applyMieruUDP()
	if len(m.mieruUDP.applied) != 0 {
		t.Fatalf("applied on error: %v", m.mieruUDP.applied)
	}
	f.err = nil
	m.applyMieruUDP()
	if !reflect.DeepEqual(m.mieruUDP.applied, []int{30000}) || len(f.calls) != 2 {
		t.Fatalf("retry: applied %v calls %v", m.mieruUDP.applied, f.calls)
	}
}
