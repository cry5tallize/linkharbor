//go:build windows

package filemanager

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows"
)

func TestOpenDirectoryPassesNativePathsToWindows(t *testing.T) {
	for _, path := range []string{
		`D:\下载目录\作者 昵称\笔记 #100%`,
		`D:\Downloads\author\note`,
		`\\server\共享 下载\作者\笔记`,
	} {
		t.Run(path, func(t *testing.T) {
			called := false
			err := openDirectoryWithShell(path, func(hwnd windows.Handle, verb, target, args, cwd *uint16, show int32) error {
				called = true
				if got := windows.UTF16PtrToString(target); got != path {
					t.Errorf("shell target = %q, want native path %q", got, path)
				}
				if windows.UTF16PtrToString(verb) != "open" || hwnd != 0 || args != nil || cwd != nil || show != windows.SW_SHOWNORMAL {
					t.Error("unexpected Windows directory launch arguments")
				}
				return nil
			})
			if err != nil || !called {
				t.Fatalf("launch called = %v, error = %v", called, err)
			}
		})
	}
}

func TestOpenDirectoryReportsNativeLaunchFailures(t *testing.T) {
	want := windows.ERROR_PATH_NOT_FOUND
	err := openDirectoryWithShell(`D:\downloads\note`, func(windows.Handle, *uint16, *uint16, *uint16, *uint16, int32) error {
		return want
	})
	if !errors.Is(err, want) {
		t.Fatalf("native failure was hidden: %v", err)
	}
}

func TestOpenDirectoryRejectsInvalidNativePaths(t *testing.T) {
	err := openDirectoryWithShell("D:\\downloads\\note\x00other", func(windows.Handle, *uint16, *uint16, *uint16, *uint16, int32) error {
		t.Fatal("invalid path was sent to Windows")
		return nil
	})
	if err == nil {
		t.Fatal("invalid native path was accepted")
	}
}
