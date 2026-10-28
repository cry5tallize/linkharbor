//go:build !windows

package bridge

import "os/exec"

func hideThumbnailWindow(*exec.Cmd) {}
