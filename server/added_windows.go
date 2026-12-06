//go:build windows

package main

import (
	"os"
	"syscall"
	"time"
)

// addedTime is when a file or folder arrived in the library: its creation
// time on Windows, which is when it was copied or downloaded to the PC.
func addedTime(info os.FileInfo) time.Time {
	if d, ok := info.Sys().(*syscall.Win32FileAttributeData); ok && d.CreationTime.Nanoseconds() > 0 {
		return time.Unix(0, d.CreationTime.Nanoseconds())
	}
	return info.ModTime()
}
