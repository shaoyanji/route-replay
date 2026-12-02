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

// reapUID SIGKILLs every process whose real or effective uid is uid. It runs
// as the (root) worker, so the processes it targets cannot interfere with it,
// and it rescans until a pass finds nothing, which catches processes forked
// during a scan (RLIMIT_NPROC bounds how many there can be).
func reapUID(uid uint32) error {
	for pass := 0; pass < 100; pass++ {
		ents, err := os.ReadDir("/proc")
		if err != nil {
			return fmt.Errorf("sandbox: reap uid %d: %w", uid, err)
		}
		found := false
		for _, e := range ents {
			pid, err := strconv.Atoi(e.Name())
			if err != nil || !ownedBy(pid, uid) {
				continue
			}
			found = true
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		if !found {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("sandbox: uid %d still has processes after reaping", uid)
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
