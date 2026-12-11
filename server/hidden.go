package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Folders that hold no videos (installers, software, photos…) are left out
// of the library. A folder can also be hidden by hand with "hide" in
// config.json: a folder name ("Office 2021") or a full path.

const (
	videoScanDepth   = 6     // how deep to look for a video
	videoScanEntries = 20000 // give up (and hide) after this many entries
	videoCacheTTL    = 5 * time.Minute
)

type hasVideoEntry struct {
	mod     time.Time
	checked time.Time
	has     bool
}

type folderFilter struct {
	mu    sync.Mutex
	cache map[string]hasVideoEntry
	names map[string]bool // lower-case folder names
	paths map[string]bool // lower-case cleaned absolute paths
}

// SetHidden sets the folders hidden by hand (names or full paths).
func (l *Library) SetHidden(list []string) {
	f := l.filter()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.names, f.paths = map[string]bool{}, map[string]bool{}
	for _, h := range list {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if strings.ContainsAny(h, `/\`) {
			if abs, err := filepath.Abs(h); err == nil {
				f.paths[strings.ToLower(filepath.Clean(abs))] = true
			}
			continue
		}
		f.names[strings.ToLower(h)] = true
	}
}

func (l *Library) filter() *folderFilter {
	l.filterOnce.Do(func() { l.folders = &folderFilter{cache: map[string]hasVideoEntry{}} })
	return l.folders
}

// hideFolder reports whether a folder should be left out of the library.
func (l *Library) hideFolder(abs string) bool {
	f := l.filter()
	f.mu.Lock()
	byHand := f.names[strings.ToLower(filepath.Base(abs))] || f.paths[strings.ToLower(filepath.Clean(abs))]
	f.mu.Unlock()
	return byHand || !f.hasVideo(abs)
}

// hasVideo reports whether the folder holds a playable video anywhere
// inside it. Answers are cached for a few minutes, and dropped sooner when
// the folder itself changes.
func (f *folderFilter) hasVideo(abs string) bool {
	st, err := os.Stat(abs)
	if err != nil {
		return false
	}
	now := time.Now()
	f.mu.Lock()
	c, ok := f.cache[abs]
	f.mu.Unlock()
	if ok && c.mod.Equal(st.ModTime()) && now.Sub(c.checked) < videoCacheTTL {
		return c.has
	}
	budget := videoScanEntries
	has := findVideo(abs, 0, &budget)
	f.mu.Lock()
	f.cache[abs] = hasVideoEntry{mod: st.ModTime(), checked: now, has: has}
	f.mu.Unlock()
	return has
}

func findVideo(dir string, depth int, budget *int) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	var subdirs []string
	for _, e := range entries {
		*budget--
		if *budget < 0 {
			return false
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") {
			continue
		}
		full := filepath.Join(dir, name)
		if e.IsDir() || (e.Type()&os.ModeSymlink != 0 && isDir(full)) {
			if !isSubsFolder(name) {
				subdirs = append(subdirs, full)
			}
			continue
		}
		if _, ok := videoExts[strings.ToLower(filepath.Ext(name))]; ok && !isSample(name) && !isTrailerFile(name) {
			return true
		}
	}
	if depth >= videoScanDepth {
		return false
	}
	for _, s := range subdirs {
		if findVideo(s, depth+1, budget) {
			return true
		}
	}
	return false
}
