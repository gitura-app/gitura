//go:build !windows

package agentsock

import "syscall"

// detached starts the app in its own session, so it outlives the bridge and its process group.
func detached() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
