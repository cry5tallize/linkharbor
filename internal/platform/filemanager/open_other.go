//go:build !windows

package filemanager

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

func OpenDirectory(path string) error {
	var browser application.BrowserManager
	return browser.OpenFile(path)
}
