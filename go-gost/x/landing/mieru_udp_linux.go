//go:build linux

package landing

import (
	"github.com/google/nftables"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
	"golang.org/x/sys/unix"
)

// Plan 441 kernel side: see mieru_udp.go. A table of its own — the agent's
// "flvx" table is rebuilt on every WebSocket reconnect and
// flvx_machine_protection is the overload guard — so
// `nft delete table inet flvx_mieru_udp` removes every trace.
const (
	mieruUDPTable = "flvx_mieru_udp"
	mieruUDPSet   = "ports"
	mieruUDPChain = "input"
)

type nftMieruUDP struct {
	nsFd    int // -1 = the agent's namespace; tests: a lab namespace
	applied []int
	present bool // the table holding applied was built by this process
	checked bool // a leftover of an earlier process was looked for
}

func newMieruUDPEngine() mieruUDPEngine { return &nftMieruUDP{nsFd: -1} }

func (e *nftMieruUDP) conn() (*nftables.Conn, error) {
	if e.nsFd >= 0 {
		return nftables.New(nftables.WithNetNSFd(e.nsFd))
	}
	return nftables.New()
}

func mieruUDPTableRef() *nftables.Table {
	return &nftables.Table{Name: mieruUDPTable, Family: nftables.TableFamilyINet}
}

func mieruUDPTableExists(c *nftables.Conn) (bool, error) {
	tables, err := c.ListTablesOfFamily(nftables.TableFamilyINet)
	if err != nil {
		return false, err
	}
	for _, t := range tables {
		if t.Name == mieruUDPTable {
			return true, nil
		}
	}
	return false, nil
}

// ensure: no ports → no table (looked up once per process, then only after
// this process built one, so a node without Mieru does no netlink work per
// tick). Ports → the table is rebuilt in one transaction when the set
// changed, when it was left by an earlier process or when it vanished
// (nft flush ruleset, firewall reload).
func (e *nftMieruUDP) ensure(ports []int) error {
	if len(ports) == 0 && e.checked && !e.present {
		return nil
	}
	c, err := e.conn()
	if err != nil {
		return err
	}
	exists, err := mieruUDPTableExists(c)
	if err != nil {
		return err
	}
	e.checked = true
	if len(ports) == 0 {
		if exists {
			c.DelTable(mieruUDPTableRef())
			if err := c.Flush(); err != nil {
				return err
			}
		}
		e.present, e.applied = false, nil
		return nil
	}
	if exists && e.present && equalPorts(ports, e.applied) {
		return nil
	}
	if exists {
		c.DelTable(mieruUDPTableRef())
	}
	t := c.AddTable(mieruUDPTableRef())
	set := &nftables.Set{Table: t, Name: mieruUDPSet, KeyType: nftables.TypeInetService}
	elems := make([]nftables.SetElement, 0, len(ports))
	for _, p := range ports {
		elems = append(elems, nftables.SetElement{Key: binaryutil.BigEndian.PutUint16(uint16(p))})
	}
	if err := c.AddSet(set, elems); err != nil {
		return err
	}
	policy := nftables.ChainPolicyAccept
	ch := c.AddChain(&nftables.Chain{Name: mieruUDPChain, Table: t, Type: nftables.ChainTypeFilter,
		Hooknum: nftables.ChainHookInput, Priority: nftables.ChainPriorityFilter, Policy: &policy})
	// meta l4proto udp udp dport @ports counter drop
	c.AddRule(&nftables.Rule{Table: t, Chain: ch, Exprs: []expr.Any{
		&expr.Meta{Key: expr.MetaKeyL4PROTO, Register: 1},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{unix.IPPROTO_UDP}},
		&expr.Payload{OperationType: expr.PayloadLoad, DestRegister: 1, Base: expr.PayloadBaseTransportHeader, Offset: 2, Len: 2},
		&expr.Lookup{SourceRegister: 1, SetName: set.Name, SetID: set.ID},
		&expr.Counter{},
		&expr.Verdict{Kind: expr.VerdictDrop},
	}})
	if err := c.Flush(); err != nil {
		e.present = false
		return err
	}
	e.present, e.applied = true, append([]int(nil), ports...)
	return nil
}

func (e *nftMieruUDP) release() error {
	c, err := e.conn()
	if err != nil {
		return err
	}
	exists, err := mieruUDPTableExists(c)
	if err != nil {
		return err
	}
	if exists {
		c.DelTable(mieruUDPTableRef())
		if err := c.Flush(); err != nil {
			return err
		}
	}
	e.present, e.applied = false, nil
	return nil
}
