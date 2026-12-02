//go:build linux && (alpha || mips || mipsle || mips64 || mips64le)

package sandbox

// These architectures offset their syscall numbers; killVisible uses kill(2)
// on them instead of pidfds.
var (
	sysPidfdSendSignal = -1
	sysPidfdOpen       = -1
)
