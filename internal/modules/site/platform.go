// Package site names the content platforms this application can parse.
//
// It is a leaf package on purpose: accounts, notes, parsing and downloads all
// need to say which platform a row belongs to, and none of them may import the
// others' models to do it.
package site

import "errors"

// Platform is persisted, so the values are fixed and never reordered.
type Platform int8

const (
	Unknown Platform = 0
	// XHS is 小红书.
	XHS Platform = 1
	// Kuaishou is 快手.
	Kuaishou Platform = 2
	Douyin   Platform = 3
)

// ErrUnknown reports a platform value this build does not know, which can only
// come from a newer schema or a corrupted row.
var ErrUnknown = errors.New("未知的平台")

// Valid reports whether the value is one this build can handle.
func (p Platform) Valid() bool { return p == XHS || p == Kuaishou || p == Douyin }

// String names the platform for logs and diagnostics. User-facing labels live
// in the UI layer, not here.
func (p Platform) String() string {
	switch p {
	case XHS:
		return "xhs"
	case Kuaishou:
		return "kuaishou"
	case Douyin:
		return "douyin"
	default:
		return "unknown"
	}
}
