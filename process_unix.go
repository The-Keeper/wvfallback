//go:build unix

package wvfallback

import (
	"os/exec"
	"syscall"
)

// terminateProcess asks the browser to shut down gracefully so it can close its
// child processes and release the isolated profile.
func terminateProcess(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	return cmd.Process.Signal(syscall.SIGTERM)
}
