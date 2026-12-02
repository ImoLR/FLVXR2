package ddns

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"strings"
	"time"
)

// AuthoritativeHas asks one authoritative server (ip:53, no recursion)
// whether it already serves name (plan 303 round 3). Asking the zone's own
// servers caches nothing anywhere — unlike a public resolver, which would
// keep a too-early NXDOMAIN for the zone's negative TTL (30 min). One UDP
// query, 2 s timeout.
func AuthoritativeHas(ctx context.Context, server, name string) (bool, error) {
	var id [2]byte
	_, _ = rand.Read(id[:])
	q := []byte{id[0], id[1], 0x00, 0x00, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, label := range strings.Split(strings.TrimSuffix(strings.ToLower(name), "."), ".") {
		if label == "" || len(label) > 63 {
			return false, errors.New("bad name")
		}
		q = append(q, byte(len(label)))
		q = append(q, label...)
	}
	q = append(q, 0, 0, 5, 0, 1) // CNAME IN
	d := net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(ctx, "udp", server)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	deadline := time.Now().Add(2 * time.Second)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)
	if _, err := conn.Write(q); err != nil {
		return false, err
	}
	buf := make([]byte, 1500)
	n, err := conn.Read(buf)
	if err != nil {
		return false, err
	}
	m := buf[:n]
	if n < 12 || m[0] != id[0] || m[1] != id[1] || m[2]&0x80 == 0 {
		return false, errors.New("bad reply")
	}
	rcode := int(m[3] & 0x0f)
	answers := int(m[6])<<8 | int(m[7])
	switch rcode {
	case 0:
		return answers > 0, nil
	case 3: // NXDOMAIN: not there yet
		return false, nil
	}
	return false, errors.New("rcode " + string(rune('0'+rcode%10)))
}

// AuthoritativeAnswer (plan 370) asks one authoritative server (ip:53, no
// recursion) for name's records of qtype ("CNAME" or "A") and returns the
// answers owned by name itself: CNAME targets (lower case, no trailing dot)
// or IPv4 literals. NXDOMAIN / no data = empty list. One UDP query, 2 s
// timeout. Like AuthoritativeHas it caches nothing anywhere.
func AuthoritativeAnswer(ctx context.Context, server, name, qtype string) ([]string, error) {
	var code uint16
	switch strings.ToUpper(qtype) {
	case "A":
		code = 1
	case "CNAME":
		code = 5
	default:
		return nil, errors.New("unsupported type")
	}
	var id [2]byte
	_, _ = rand.Read(id[:])
	q := []byte{id[0], id[1], 0x00, 0x00, 0, 1, 0, 0, 0, 0, 0, 0}
	want := strings.TrimSuffix(strings.ToLower(name), ".")
	for _, label := range strings.Split(want, ".") {
		if label == "" || len(label) > 63 {
			return nil, errors.New("bad name")
		}
		q = append(q, byte(len(label)))
		q = append(q, label...)
	}
	q = append(q, 0, byte(code>>8), byte(code), 0, 1)
	d := net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(ctx, "udp", server)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	deadline := time.Now().Add(2 * time.Second)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)
	if _, err := conn.Write(q); err != nil {
		return nil, err
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}
	return parseAnswer(buf[:n], id, want, code)
}

// parseAnswer reads the answer section of a DNS reply (name compression
// supported) and keeps the records of type code owned by want.
func parseAnswer(m []byte, id [2]byte, want string, code uint16) ([]string, error) {
	if len(m) < 12 || m[0] != id[0] || m[1] != id[1] || m[2]&0x80 == 0 {
		return nil, errors.New("bad reply")
	}
	switch rcode := int(m[3] & 0x0f); rcode {
	case 0:
	case 3:
		return []string{}, nil
	default:
		return nil, errors.New("rcode " + string(rune('0'+rcode%10)))
	}
	qd := int(m[4])<<8 | int(m[5])
	an := int(m[6])<<8 | int(m[7])
	off := 12
	for i := 0; i < qd; i++ {
		_, next, err := readName(m, off)
		if err != nil {
			return nil, err
		}
		off = next + 4
	}
	out := []string{}
	for i := 0; i < an; i++ {
		owner, next, err := readName(m, off)
		if err != nil {
			return nil, err
		}
		if next+10 > len(m) {
			return nil, errors.New("short reply")
		}
		typ := uint16(m[next])<<8 | uint16(m[next+1])
		rdlen := int(m[next+8])<<8 | int(m[next+9])
		rd := next + 10
		if rd+rdlen > len(m) {
			return nil, errors.New("short reply")
		}
		if typ == code && owner == want {
			switch code {
			case 1:
				if rdlen == 4 {
					out = append(out, net.IP(m[rd:rd+4]).String())
				}
			case 5:
				target, _, err := readName(m, rd)
				if err != nil {
					return nil, err
				}
				out = append(out, target)
			}
		}
		off = rd + rdlen
	}
	return out, nil
}

// readName decodes a (possibly compressed) domain name at off; next is the
// offset right after the name in the original position.
func readName(m []byte, off int) (name string, next int, err error) {
	labels := []string{}
	next = -1
	for jumps := 0; ; {
		if off >= len(m) {
			return "", 0, errors.New("short name")
		}
		l := int(m[off])
		switch {
		case l == 0:
			if next < 0 {
				next = off + 1
			}
			return strings.ToLower(strings.Join(labels, ".")), next, nil
		case l&0xc0 == 0xc0:
			if off+1 >= len(m) {
				return "", 0, errors.New("short pointer")
			}
			if next < 0 {
				next = off + 2
			}
			jumps++
			if jumps > 16 {
				return "", 0, errors.New("pointer loop")
			}
			off = (l&0x3f)<<8 | int(m[off+1])
		default:
			if off+1+l > len(m) {
				return "", 0, errors.New("short label")
			}
			labels = append(labels, string(m[off+1:off+1+l]))
			off += 1 + l
		}
	}
}
