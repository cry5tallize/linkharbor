//go:build windows

package bridge

import (
	"os/exec"
	"syscall"
)

func hideThumbnailWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
