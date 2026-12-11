package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSoftwareFoldersHidden(t *testing.T) {
	dir := t.TempDir()
	mk := func(rel string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	mk("Microsoft Office 2021/setup.exe")
	mk("Microsoft Office 2021/Office/Data/stream.x64.dat")
	mk("Some Game/sample.mkv")
	mk("Avatar.2009.1080p/Avatar.2009.1080p.mkv")
	mk("Shows/Friends/Season 1/Friends.S01E01.mkv")
	mk("Tool With Video/tool.exe")
	mk("Tool With Video/demo/intro.mp4")
	os.MkdirAll(filepath.Join(dir, "Empty"), 0o755)

	lib := NewLibrary([]string{dir})
	names := func() map[string]bool {
		l, err := lib.Browse("")
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]bool{}
		for _, it := range l.Items {
			m[it.FileName] = true
		}
		return m
	}
	got := names()
	for _, want := range []string{"Avatar.2009.1080p", "Shows", "Tool With Video"} {
		if !got[want] {
			t.Errorf("%q missing: %v", want, got)
		}
	}
	for _, gone := range []string{"Microsoft Office 2021", "Some Game", "Empty"} {
		if got[gone] {
			t.Errorf("%q should be hidden", gone)
		}
	}
	if r := lib.Search([]string{"office"}, 10); len(r) != 0 {
		t.Errorf("search found a hidden folder: %+v", r)
	}

	// Hidden by hand: by name, and by full path.
	lib.SetHidden([]string{"tool with video", filepath.Join(dir, "Shows")})
	got = names()
	if got["Tool With Video"] || got["Shows"] {
		t.Errorf("hidden by hand still listed: %v", got)
	}
	if !got["Avatar.2009.1080p"] {
		t.Errorf("Avatar missing: %v", got)
	}
}
