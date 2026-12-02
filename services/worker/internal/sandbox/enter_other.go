//go:build !linux

package sandbox

import (
	"errors"
	"os/exec"
)

func setProcessGroup(*exec.Cmd) {}

// Enter is only implemented on Linux, where rlimits are applied.
func Enter([]string) error { return errors.New("sandbox-exec: only supported on linux") }

func runAs(*exec.Cmd, uint32, uint32) error {
	return errors.New("sandbox: per-run uids are only supported on linux")
}

func reapUID(uint32) error { return errors.New("sandbox: per-run uids are only supported on linux") }
