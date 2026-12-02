// Package sandbox builds a submitted strategy into a standalone program and
// runs it in a resource-limited child process.
//
// What it enforces: a wall-clock deadline (the whole process group is killed),
// RLIMIT_CPU, RLIMIT_AS (address space), RLIMIT_NOFILE, RLIMIT_FSIZE and
// RLIMIT_CORE, an empty environment, an empty scratch working directory, and a
// cap on output size. Untrusted code is compiled with cgo disabled and the
// module proxy off, so it can import only the standard library and the
// harness itself.
//
// What it does not enforce: network, filesystem and syscall isolation. That
// needs a kernel-level sandbox (gVisor, nsjail, Firecracker) and is the
// documented next step; the Exec seam is where it plugs in. Until then the
// worker must run in a disposable container with no credentials but its own
// database role, which is how deploy/ runs it.
//
// The limits are applied by re-executing the worker binary itself in
// "sandbox-exec" mode (see Enter), which sets the rlimits on its own process
// and then execs the target, because the standard library cannot set rlimits
// on a child directly.
package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Limits bounds one sandboxed execution.
type Limits struct {
	// CPU is the CPU-time limit (RLIMIT_CPU), rounded up to whole seconds.
	CPU time.Duration
	// MemoryBytes is the address-space limit (RLIMIT_AS).
	MemoryBytes uint64
	// Wall is the wall-clock limit; the process group is killed after it.
	Wall time.Duration
	// MaxOutputBytes caps stdout; exceeding it fails the run.
	MaxOutputBytes int64
	// Users, when set, runs each strategy as its own unprivileged uid
	// (requires the worker to run as root). The strategy then cannot write
	// the harness checkout, the build cache or another run's files, nor
	// signal or trace concurrent runs. Nil runs as the worker's own user.
	Users *UserPool
}

// UserPool hands out dedicated sandbox uids, one per concurrent run.
type UserPool struct {
	gid  uint32
	free chan uint32
}

// NewUserPool returns a pool of n uids starting at base, all in group gid.
// n should be at least the number of runs executed concurrently.
func NewUserPool(base, n, gid uint32) *UserPool {
	p := &UserPool{gid: gid, free: make(chan uint32, n)}
	for i := uint32(0); i < n; i++ {
		p.free <- base + i
	}
	return p
}

// acquire waits at most wait for a free uid. A timeout is a platform error,
// so the run goes back to the queue instead of holding its lease.
func (p *UserPool) acquire(ctx context.Context, wait time.Duration) (uint32, error) {
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case uid := <-p.free:
		return uid, nil
	case <-t.C:
		return 0, fmt.Errorf("sandbox: no sandbox uid free after %s", wait)
	case <-ctx.Done():
		return 0, fmt.Errorf("sandbox: wait for a sandbox uid: %w", ctx.Err())
	}
}

// recycle kills everything left running under uid and returns it to the
// pool. If that fails the uid stays out of the pool, and is retried in the
// background until it is clean.
func (p *UserPool) recycle(self string, uid uint32) {
	if reapUID(self, uid, p.gid) == nil {
		p.free <- uid
		return
	}
	go func() {
		for reapUID(self, uid, p.gid) != nil {
			time.Sleep(time.Second)
		}
		p.free <- uid
	}()
}

// CheckRunnableByOthers reports whether the worker binary can be executed by
// a sandbox uid: the binary and every directory above it must be
// executable by others. A binary from `go run` (under a 0700 temp dir) is not.
func CheckRunnableByOthers() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("sandbox: locate worker binary: %w", err)
	}
	for p := exe; ; p = filepath.Dir(p) {
		fi, err := os.Stat(p)
		if err != nil {
			return fmt.Errorf("sandbox: stat %s: %w", p, err)
		}
		if fi.Mode().Perm()&0o001 == 0 {
			return fmt.Errorf("sandbox: %s is not executable by sandbox uids; install the worker binary somewhere world-executable or unset SANDBOX_UID_BASE", p)
		}
		if p == filepath.Dir(p) {
			return nil
		}
	}
}

// DefaultLimits are conservative limits for one replay.
func DefaultLimits() Limits {
	return Limits{CPU: 30 * time.Second, MemoryBytes: 1 << 30, Wall: 60 * time.Second, MaxOutputBytes: 64 << 20}
}

// Failure is a run failure caused by the submission rather than by the
// platform: it does not build, crashes, exceeds a limit or answers garbage.
// Failures are deterministic, so the worker does not retry them.
type Failure struct {
	Reason string
}

// Error implements error.
func (f *Failure) Error() string { return f.Reason }

func failf(format string, args ...any) error { return &Failure{Reason: fmt.Sprintf(format, args...)} }

// IsFailure reports whether err is a submission failure.
func IsFailure(err error) bool {
	var f *Failure
	return errors.As(err, &f)
}

// EnterArg is the argv[1] that puts the worker binary in sandbox-exec mode.
const EnterArg = "sandbox-exec"

// ReapArg is the argv[1] that makes the worker binary kill every process of
// the uid it runs as (see Reap).
const ReapArg = "sandbox-reap"

// Exec runs argv under lim with stdin as input and returns its stdout.
// self is the worker binary that implements Enter; empty means os.Executable.
func Exec(ctx context.Context, self string, lim Limits, argv []string, stdin []byte) ([]byte, error) {
	if len(argv) == 0 {
		return nil, errors.New("sandbox: empty argv")
	}
	if self == "" {
		var err error
		if self, err = os.Executable(); err != nil {
			return nil, fmt.Errorf("sandbox: locate worker binary: %w", err)
		}
	}
	scratch, err := os.MkdirTemp("", "rr-sandbox-*")
	if err != nil {
		return nil, fmt.Errorf("sandbox: scratch dir: %w", err)
	}
	defer os.RemoveAll(scratch)

	var uid uint32
	if lim.Users != nil {
		if uid, err = lim.Users.acquire(ctx, lim.Wall); err != nil {
			return nil, err
		}
		// Anything the strategy left running (even outside its process
		// group) dies before the uid is reused.
		defer lim.Users.recycle(self, uid)
		if err := os.Chown(scratch, int(uid), int(lim.Users.gid)); err != nil {
			return nil, fmt.Errorf("sandbox: chown scratch dir: %w", err)
		}
	}

	ctx, cancel := context.WithTimeout(ctx, lim.Wall)
	defer cancel()
	cpuSecs := int64((lim.CPU + time.Second - 1) / time.Second)
	args := []string{EnterArg, "--cpu", strconv.FormatInt(cpuSecs, 10), "--mem", strconv.FormatUint(lim.MemoryBytes, 10)}
	if lim.Users != nil {
		args = append(args, "--nproc", "64")
	}
	args = append(append(args, "--"), argv...)
	cmd := exec.CommandContext(ctx, self, args...)
	cmd.Dir = scratch
	// GOMEMLIMIT makes a Go strategy GC hard before it hits RLIMIT_AS.
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + scratch, "TMPDIR=" + scratch,
		"GOMEMLIMIT=" + strconv.FormatUint(lim.MemoryBytes*3/4, 10), "GOMAXPROCS=1"}
	cmd.Stdin = bytes.NewReader(stdin)
	stdout := &capped{max: lim.MaxOutputBytes}
	stderr := &capped{max: 8 << 10}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	setProcessGroup(cmd)
	if lim.Users != nil {
		if err := runAs(cmd, uid, lim.Users.gid); err != nil {
			return nil, err
		}
	}
	cmd.WaitDelay = 2 * time.Second

	start := time.Now()
	err = cmd.Run()
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return nil, failf("strategy exceeded the %s wall-clock limit", lim.Wall)
	case ctx.Err() != nil:
		return nil, fmt.Errorf("sandbox: %w", ctx.Err())
	case stdout.overflow:
		return nil, failf("strategy wrote more than %d bytes of output", lim.MaxOutputBytes)
	case err != nil:
		return nil, failf("strategy process failed after %s: %s%s", time.Since(start).Round(time.Millisecond), describeExit(err), tail(stderr.String()))
	}
	return stdout.Bytes(), nil
}

func describeExit(err error) string {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			switch ws.Signal() {
			case syscall.SIGXCPU, syscall.SIGKILL:
				return "killed by " + ws.Signal().String() + " (CPU or memory limit)"
			}
			return "killed by " + ws.Signal().String()
		}
		return "exit status " + strconv.Itoa(ee.ExitCode())
	}
	return err.Error()
}

func tail(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) > 2000 {
		s = "..." + s[len(s)-2000:]
	}
	return ": " + s
}

// capped is a buffer that stops accepting writes past max, so a chatty
// strategy cannot exhaust the worker's memory. The buffer is a field, not
// embedded: an embedded bytes.Buffer would promote ReadFrom, and io.Copy
// (which os/exec uses to drain the child's pipes) would then bypass Write.
type capped struct {
	buf      bytes.Buffer
	max      int64
	overflow bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.overflow {
		return 0, io.ErrShortWrite
	}
	if int64(c.buf.Len()+len(p)) > c.max {
		c.overflow = true
		return 0, io.ErrShortWrite
	}
	return c.buf.Write(p)
}

// Bytes returns what was written.
func (c *capped) Bytes() []byte { return c.buf.Bytes() }

// String returns what was written, as a string.
func (c *capped) String() string { return c.buf.String() }
