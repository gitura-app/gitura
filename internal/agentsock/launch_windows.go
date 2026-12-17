//go:build windows

package agentsock

import "syscall"

// detachedProcess is DETACHED_PROCESS, which syscall does not name.
const detachedProcess = 0x00000008

// detached starts the app without the bridge's console, so it outlives the bridge.
func detached() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | detachedProcess}
}
