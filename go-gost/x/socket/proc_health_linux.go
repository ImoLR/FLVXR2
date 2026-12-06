//go:build linux

package socket

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// procRoot / cgroupRoot are overridden by tests.
var (
	procRoot   = "/proc"
	cgroupRoot = "/sys/fs/cgroup"
)

func readProcHealth() *ProcHealth {
	self := os.Getpid()
	h := &ProcHealth{}
	kids, ok := childPIDs(self)
	if !ok {
		kids = scanChildPIDs(self)
	}
	for _, pid := range kids {
		h.Children++
		if procState(pid) == "Z" {
			h.Zombies++
		}
	}
	h.Tasks, h.TasksMax = cgroupPids(self)
	if h.Tasks == 0 {
		h.Tasks = procThreads(self) + h.Children
	}
	return h
}

// childPIDs reads /proc/<pid>/task/*/children (CONFIG_PROC_CHILDREN): only
// our own children, no walk over every process. ok=false = not available.
func childPIDs(pid int) ([]int, bool) {
	files, _ := filepath.Glob(filepath.Join(procRoot, strconv.Itoa(pid), "task", "*", "children"))
	ok := false
	seen := map[int]bool{}
	var out []int
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		ok = true
		for _, s := range strings.Fields(string(b)) {
			if c, err := strconv.Atoi(s); err == nil && c > 0 && !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out, ok
}

// scanChildPIDs is the fallback: every /proc/<n>/stat whose ppid is pid.
func scanChildPIDs(pid int) []int {
	stats, _ := filepath.Glob(filepath.Join(procRoot, "[0-9]*", "stat"))
	want := strconv.Itoa(pid)
	var out []int
	for _, f := range stats {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if _, ppid := parseStat(string(b)); ppid == want {
			if c, err := strconv.Atoi(filepath.Base(filepath.Dir(f))); err == nil {
				out = append(out, c)
			}
		}
	}
	return out
}

// parseStat returns state and ppid of a /proc/<pid>/stat line (the comm in
// parentheses may contain spaces).
func parseStat(s string) (state, ppid string) {
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return "", ""
	}
	f := strings.Fields(s[i+1:])
	if len(f) < 2 {
		return "", ""
	}
	return f[0], f[1]
}

func procState(pid int) string {
	b, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "stat"))
	if err != nil {
		return ""
	}
	st, _ := parseStat(string(b))
	return st
}

func procThreads(pid int) int {
	b, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "status"))
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(line, "Threads:"); ok {
			n, _ := strconv.Atoi(strings.TrimSpace(v))
			return n
		}
	}
	return 0
}

// cgroupPids: pids.current of our cgroup and the smallest numeric pids.max
// from it up to the root (systemd's TasksMax sits on the unit; a parent
// slice may be tighter). cgroup v2 ("0::/path") or v1 ("N:pids:/path").
func cgroupPids(pid int) (cur, max int) {
	b, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "cgroup"))
	if err != nil {
		return 0, 0
	}
	var dir string
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		if parts[0] == "0" && parts[1] == "" {
			dir = filepath.Join(cgroupRoot, parts[2])
		} else if strings.Contains(","+parts[1]+",", ",pids,") {
			dir = filepath.Join(cgroupRoot, "pids", parts[2])
			break
		}
	}
	if dir == "" {
		return 0, 0
	}
	cur = readInt(filepath.Join(dir, "pids.current"))
	for d := dir; strings.HasPrefix(d, cgroupRoot) && len(d) > len(cgroupRoot); d = filepath.Dir(d) {
		if m := readInt(filepath.Join(d, "pids.max")); m > 0 && (max == 0 || m < max) {
			max = m
		}
	}
	return cur, max
}

// readInt: a one-number file; 0 for "max", missing or junk.
func readInt(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || n < 0 {
		return 0
	}
	return n
}
