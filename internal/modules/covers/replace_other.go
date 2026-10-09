//go:build !windows

package covers

import "os"

func replaceFile(from, to string) error { return os.Rename(from, to) }
