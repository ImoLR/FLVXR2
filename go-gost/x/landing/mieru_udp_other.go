//go:build !linux

package landing

const mieruUDPTable = "flvx_mieru_udp"

type stubMieruUDP struct{}

func newMieruUDPEngine() mieruUDPEngine { return stubMieruUDP{} }

func (stubMieruUDP) ensure([]int) error { return nil }
func (stubMieruUDP) release() error     { return nil }
