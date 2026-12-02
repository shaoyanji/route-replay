//go:build linux

package sandbox

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error {
		// Kill the whole group: the target and anything it forked.
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// Enter is the sandbox-exec entry point. args are the arguments after
// EnterArg: --cpu N --mem BYTES -- target [args...]. It applies the limits to
// the current process and replaces it with the target, so it only returns on
// error.
func Enter(args []string) error {
	fs := flag.NewFlagSet(EnterArg, flag.ContinueOnError)
	cpu := fs.Uint64("cpu", 30, "CPU seconds")
	mem := fs.Uint64("mem", 1<<30, "address-space bytes")
	nproc := fs.Uint64("nproc", 0, "max processes for this uid (0: unchanged)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	target := fs.Args()
	if len(target) == 0 {
		return errors.New("sandbox-exec: no target")
	}
	limits := []struct {
		res int
		val uint64
	}{
		{syscall.RLIMIT_CPU, *cpu},
		{syscall.RLIMIT_AS, *mem},
		{syscall.RLIMIT_NOFILE, 64},
		{syscall.RLIMIT_FSIZE, 1 << 20},
		{syscall.RLIMIT_CORE, 0},
	}
	if *nproc > 0 {
		limits = append(limits, struct {
			res int
			val uint64
		}{rlimitNproc, *nproc})
	}
	for _, l := range limits {
		if err := syscall.Setrlimit(l.res, &syscall.Rlimit{Cur: l.val, Max: l.val}); err != nil {
			return fmt.Errorf("sandbox-exec: setrlimit %d: %w", l.res, err)
		}
	}
	path, err := exec.LookPath(target[0])
	if err != nil {
		return fmt.Errorf("sandbox-exec: %w", err)
	}
	return syscall.Exec(path, target, os.Environ())
}

// rlimitNproc is RLIMIT_NPROC, which package syscall does not export.
const rlimitNproc = 6

// runAs makes cmd start as uid:gid with no supplementary groups.
func runAs(cmd *exec.Cmd, uid, gid uint32) error {
	cmd.SysProcAttr.Credential = &syscall.Credential{Uid: uid, Gid: gid, Groups: []uint32{}}
	return nil
}

// reapUID SIGKILLs every process of uid. A helper started as uid calls
// kill(-1, SIGKILL) (Reap): the kernel signals every process of that uid in
// one pass that excludes concurrent fork, and a process with a pending
// SIGKILL cannot fork, so nothing escapes. Leftovers share the helper's uid
// and can kill or SIGSTOP it (even before it execs, which would block
// exec.Cmd.Start), so a helper that does not finish in time is treated as a
// failed attempt: the root worker kills everything of uid it can see in /proc
// and tries again. Success needs a helper run followed by /proc confirming
// the uid has no processes left.
func reapUID(self string, uid, gid uint32) error {
	for attempt := 0; attempt < 5; attempt++ {
		if runReaper(self, uid, gid) == nil {
			for wait := 0; wait < 100; wait++ {
				if !uidHasProcesses(uid) {
					return nil
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
		killVisible(uid)
	}
	return fmt.Errorf("sandbox: uid %d still has processes after reaping", uid)
}

func runReaper(self string, uid, gid uint32) error {
	cmd := exec.Command(self, ReapArg)
	cmd.Env = []string{}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid, Groups: []uint32{}}}
	done := make(chan error, 1)
	go func() { done <- cmd.Run() }()
	select {
	case err := <-done:
		return err
	case <-time.After(2 * time.Second):
		killVisible(uid) // includes the stuck helper, which unblocks Run
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		return fmt.Errorf("sandbox: reap helper for uid %d timed out", uid)
	}
}

// killVisible SIGKILLs every process of uid currently listed in /proc. Each
// pid is pinned with a pidfd and its owner rechecked before signalling, so a
// pid recycled to another process after the scan is never hit. Where pidfds
// are unavailable (old kernel, seccomp profile, unsupported arch) it falls
// back to kill(2) right after the ownership check.
func killVisible(uid uint32) {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return
	}
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || !ownedBy(pid, uid) {
			continue
		}
		if !killPinned(pid, uid) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

// killPinned signals pid through a pidfd if it is still owned by uid. It
// reports false only when pidfds cannot be used.
func killPinned(pid int, uid uint32) bool {
	if sysPidfdOpen < 0 {
		return false
	}
	fd, _, errno := syscall.Syscall(uintptr(sysPidfdOpen), uintptr(pid), 0, 0)
	switch {
	case errno == syscall.ESRCH:
		return true // already gone
	case errno != 0:
		return false
	}
	defer syscall.Close(int(fd))
	if ownedBy(pid, uid) {
		_, _, errno = syscall.Syscall6(uintptr(sysPidfdSendSignal), fd, uintptr(syscall.SIGKILL), 0, 0, 0, 0)
		return errno == 0 || errno == syscall.ESRCH
	}
	return true
}

// Reap sends SIGKILL to every process the caller may signal except itself:
// run as a sandbox uid, that is everything a strategy started.
func Reap() error {
	if err := syscall.Kill(-1, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("sandbox-reap: %w", err)
	}
	return nil
}

func uidHasProcesses(uid uint32) bool {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return true
	}
	for _, e := range ents {
		if pid, err := strconv.Atoi(e.Name()); err == nil && ownedBy(pid, uid) {
			return true
		}
	}
	return false
}

// ownedBy reports whether pid's real or effective uid is uid. Zombies count
// as gone: they hold no resources and are reaped by their parent.
func ownedBy(pid int, uid uint32) bool {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return false
	}
	want := strconv.FormatUint(uint64(uid), 10)
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) >= 2 && f[0] == "State:" && f[1] == "Z":
			return false
		case len(f) >= 3 && f[0] == "Uid:":
			return f[1] == want || f[2] == want
		}
	}
	return false
}
