//go:build linux && !alpha && !mips && !mipsle && !mips64 && !mips64le

package sandbox

// pidfd syscall numbers, shared by every architecture on the unified syscall
// table (Linux 5.3+).
const (
	sysPidfdSendSignal = 424
	sysPidfdOpen       = 434
)
