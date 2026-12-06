//go:build !linux

package socket

// Plan 399: process health is read from /proc + cgroups, Linux only.
func readProcHealth() *ProcHealth { return nil }
