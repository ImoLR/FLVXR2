//go:build linux

package socket

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestProcHealthCountsZombieChildren(t *testing.T) {
	base := readProcHealth()
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skip("no sleep binary:", err)
	}
	_ = cmd.Process.Kill() // the old tcpkill pattern: Kill, no Wait
	time.Sleep(200 * time.Millisecond)
	h := readProcHealth()
	if h.Zombies != base.Zombies+1 || h.Children < base.Children+1 {
		t.Fatalf("after Kill without Wait: %+v (base %+v), want one more zombie", *h, *base)
	}
	if h.Tasks <= 0 {
		t.Fatalf("tasks = %d, want > 0", h.Tasks)
	}
	_ = cmd.Wait()
	if h := readProcHealth(); h.Zombies != base.Zombies {
		t.Fatalf("after Wait: zombies %d, want %d", h.Zombies, base.Zombies)
	}
}

func TestStartReapedLeavesNoZombie(t *testing.T) {
	base := readProcHealth()
	for i := 0; i < 20; i++ {
		if err := startReaped(exec.Command("true")); err != nil {
			t.Skip("no true binary:", err)
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if h := readProcHealth(); h.Zombies == base.Zombies && h.Children == base.Children {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("startReaped left children: %+v (base %+v)", *readProcHealth(), *base)
}

func TestStartReapedStartError(t *testing.T) {
	if err := startReaped(exec.Command("/nonexistent/systemd-run-399")); err == nil {
		t.Fatal("want a start error")
	}
}

func writeFile(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCgroupPidsV2AndV1(t *testing.T) {
	oldProc, oldCg := procRoot, cgroupRoot
	t.Cleanup(func() { procRoot, cgroupRoot = oldProc, oldCg })
	procRoot, cgroupRoot = t.TempDir(), t.TempDir()
	pid := 4242
	cg := filepath.Join(procRoot, strconv.Itoa(pid), "cgroup")

	// v2: unit TasksMax 546, the slice has none.
	writeFile(t, cg, "0::/system.slice/flvxx.service\n")
	writeFile(t, filepath.Join(cgroupRoot, "system.slice/flvxx.service/pids.current"), "12\n")
	writeFile(t, filepath.Join(cgroupRoot, "system.slice/flvxx.service/pids.max"), "546\n")
	writeFile(t, filepath.Join(cgroupRoot, "system.slice/pids.max"), "max\n")
	if cur, max := cgroupPids(pid); cur != 12 || max != 546 {
		t.Fatalf("v2 = %d/%d, want 12/546", cur, max)
	}
	// A tighter parent wins.
	writeFile(t, filepath.Join(cgroupRoot, "system.slice/pids.max"), "300\n")
	if _, max := cgroupPids(pid); max != 300 {
		t.Fatalf("v2 parent max = %d, want 300", max)
	}
	// Unlimited everywhere → 0.
	writeFile(t, filepath.Join(cgroupRoot, "system.slice/flvxx.service/pids.max"), "max\n")
	writeFile(t, filepath.Join(cgroupRoot, "system.slice/pids.max"), "max\n")
	if _, max := cgroupPids(pid); max != 0 {
		t.Fatalf("unlimited max = %d, want 0", max)
	}
	// v1 (hybrid): the pids controller line wins over 0::.
	writeFile(t, cg, "12:pids:/system.slice/flvx_agent.service\n3:cpu,cpuacct:/system.slice/flvx_agent.service\n0::/system.slice/flvx_agent.service\n")
	writeFile(t, filepath.Join(cgroupRoot, "pids/system.slice/flvx_agent.service/pids.current"), "9\n")
	writeFile(t, filepath.Join(cgroupRoot, "pids/system.slice/flvx_agent.service/pids.max"), "1131\n")
	if cur, max := cgroupPids(pid); cur != 9 || max != 1131 {
		t.Fatalf("v1 = %d/%d, want 9/1131", cur, max)
	}
	// No cgroup file → 0/0.
	if cur, max := cgroupPids(pid + 1); cur != 0 || max != 0 {
		t.Fatalf("missing = %d/%d", cur, max)
	}
}

func TestParseStatCommWithSpaces(t *testing.T) {
	st, ppid := parseStat("123 (a b) c) Z 77 1 1 0")
	if st != "Z" || ppid != "77" {
		t.Fatalf("parseStat = %q %q", st, ppid)
	}
	if st, _ := parseStat("junk"); st != "" {
		t.Fatalf("junk → %q", st)
	}
}

func TestScanChildPIDsMatchesChildrenFile(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	scan := scanChildPIDs(os.Getpid())
	found := false
	for _, p := range scan {
		if p == cmd.Process.Pid {
			found = true
		}
	}
	if !found {
		t.Fatalf("scan %v misses child %d", scan, cmd.Process.Pid)
	}
	if kids, ok := childPIDs(os.Getpid()); ok {
		found = false
		for _, p := range kids {
			if p == cmd.Process.Pid {
				found = true
			}
		}
		if !found {
			t.Fatalf("children file %v misses child %d", kids, cmd.Process.Pid)
		}
	}
}

// Sent in the first metric of a session, then only on change, read ≤ 1/min.
func TestProcHealthReportGating(t *testing.T) {
	w := &WebSocketReporter{}
	first := w.procHealthReport()
	if first == nil {
		t.Fatal("first metric of a session must carry procs")
	}
	if again := w.procHealthReport(); again != nil {
		t.Fatalf("unchanged within the minute must be nil, got %+v", *again)
	}
	at := w.procsAt
	w.procHealthReport()
	if !w.procsAt.Equal(at) {
		t.Fatal("re-read within the minute")
	}
	w.procsSent = nil // new session
	if w.procHealthReport() == nil {
		t.Fatal("new session must resend")
	}
	w.procsLast = &ProcHealth{Zombies: 7, Tasks: 20, TasksMax: 546}
	if r := w.procHealthReport(); r == nil || r.Zombies != 7 {
		t.Fatalf("changed reading must be sent, got %v", r)
	}
}
