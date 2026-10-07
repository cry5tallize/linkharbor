//go:build windows

package filemanager

import (
	"fmt"

	"golang.org/x/sys/windows"
)

type shellExecuteFunc func(windows.Handle, *uint16, *uint16, *uint16, *uint16, int32) error

func OpenDirectory(path string) error {
	return openDirectoryWithShell(path, windows.ShellExecute)
}

func openDirectoryWithShell(path string, execute shellExecuteFunc) error {
	// Pass the native Unicode path unchanged. A file URL would encode the
	// author/title and cannot reliably be handled as a local directory.
	target, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	if err = execute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("无法打开下载目录：%w", err)
	}
	return nil
}
