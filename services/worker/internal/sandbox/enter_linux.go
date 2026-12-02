//go:build linux

package sandbox

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"syscall"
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
