//go:build !windows

package main

import (
	"os"
	"time"
)

// addedTime is when a file or folder arrived in the library. Outside Windows
// there's no reliable creation time, so it's the last change.
func addedTime(info os.FileInfo) time.Time { return info.ModTime() }
