package ddns

import (
	"context"
	"net"
	"testing"
	"time"
)

// Plan 370: AuthoritativeAnswer reads the answer section (compressed names)
// of a real-shaped reply from a tiny UDP server.
func TestAuthoritativeAnswer(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			q := append([]byte(nil), buf[:n]...)
			qtype := q[n-3]
			// header: id, flags QR|AA, rcode 0, qd 1, an 2
			resp := []byte{q[0], q[1], 0x84, 0x00, 0, 1, 0, 2, 0, 0, 0, 0}
			resp = append(resp, q[12:]...) // question
			switch qtype {
			case 5: // CNAME → aliyun-gz.imgamer.top (target compressed: "imgamer.top" points into the question)
				rd := []byte{9, 'a', 'l', 'i', 'y', 'u', 'n', '-', 'g', 'z', 0xc0, 12 + 8}
				resp = append(resp, 0xc0, 12, 0, 5, 0, 1, 0, 0, 0, 60, 0, byte(len(rd)))
				resp = append(resp, rd...)
				// an unrelated record of another owner is ignored
				resp = append(resp, 0xc0, 12+8, 0, 5, 0, 1, 0, 0, 0, 60, 0, 2, 0xc0, 12)
			case 1:
				resp = append(resp, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 101, 96, 213, 164)
				resp = append(resp, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 8, 134, 172, 154)
			}
			_, _ = pc.WriteTo(resp, addr)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// "abcdefg.imgamer.top": label 7 at offset 12, "imgamer" at 12+8.
	got, err := AuthoritativeAnswer(ctx, pc.LocalAddr().String(), "AbcDefg.imgamer.top.", "CNAME")
	if err != nil || len(got) != 1 || got[0] != "aliyun-gz.imgamer.top" {
		t.Fatalf("cname: %v %v", got, err)
	}
	got, err = AuthoritativeAnswer(ctx, pc.LocalAddr().String(), "abcdefg.imgamer.top", "A")
	if err != nil || len(got) != 2 || got[0] != "101.96.213.164" || got[1] != "8.134.172.154" {
		t.Fatalf("a: %v %v", got, err)
	}
	if _, err := AuthoritativeAnswer(ctx, pc.LocalAddr().String(), "abcdefg.imgamer.top", "TXT"); err == nil {
		t.Fatal("unsupported type accepted")
	}
}

func TestParseAnswerNXDomainAndLoop(t *testing.T) {
	id := [2]byte{1, 2}
	if v, err := parseAnswer([]byte{1, 2, 0x84, 0x03, 0, 0, 0, 0, 0, 0, 0, 0}, id, "x.y", 5); err != nil || len(v) != 0 {
		t.Fatalf("nxdomain: %v %v", v, err)
	}
	// answer owner is a pointer to itself → loop guarded, no hang
	m := []byte{1, 2, 0x84, 0x00, 0, 0, 0, 1, 0, 0, 0, 0, 0xc0, 12}
	if _, err := parseAnswer(m, id, "x.y", 5); err == nil {
		t.Fatal("pointer loop accepted")
	}
}
