package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSoundSkeleton(t *testing.T) {
	same := [][2]string{
		{"avatar", "אווטאר"},
		{"frozen", "פרוזן"},
		{"shrek", "שרק"},
		{"moana", "מואנה"},
		{"cinderella", "סינדרלה"},
		{"klum", "כלום"},
		{"clum", "כלום"},
	}
	for _, p := range same {
		a, b := soundSkeleton(searchNorm(p[0])), soundSkeleton(searchNorm(p[1]))
		if a != b {
			t.Errorf("%s=%q but %s=%q", p[0], a, p[1], b)
		}
	}
}

func TestSearch(t *testing.T) {
	dir := t.TempDir()
	mk := func(rel string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	mk("Avatar.2009.1080p.BluRay.x264/Avatar.2009.1080p.BluRay.x264.mkv")
	mk("Frozen.II.2019.1080p/Frozen.II.2019.1080p.mkv")
	mk("Lo.Kara.Clum.2023.1080p.WEB-DL/Lo.Kara.Clum.S01E01.mkv")
	mk("The.Matrix.1999.mkv")
	mk("Shows/Friends/Season 1/Friends.S01E01.mkv")
	mk("Shows/Friends/Season 1/Friends.S01E01.srt")
	lib := NewLibrary([]string{dir})

	names := func(items []Item) []string {
		var out []string
		for _, it := range items {
			out = append(out, it.Name)
		}
		return out
	}
	first := func(q ...string) string {
		r := lib.Search(q, 10)
		if len(r) == 0 {
			return ""
		}
		return r[0].Name
	}
	if got := first("avat"); got != "Avatar" {
		t.Errorf("avat: %q (%v)", got, names(lib.Search([]string{"avat"}, 10)))
	}
	if got := first("AVATAR"); got != "Avatar" {
		t.Errorf("AVATAR: %q", got)
	}
	// Spoken English, heard by a Hebrew recognizer.
	if got := first("אווטאר"); got != "Avatar" {
		t.Errorf("אווטאר: %q", got)
	}
	if got := first("פרוזן"); got != "Frozen II" {
		t.Errorf("פרוזן: %q", got)
	}
	// An Israeli title spoken in Hebrew, found by its English release name.
	if got := first("לא קרה כלום"); got != "Lo Kara Clum" {
		t.Errorf("לא קרה כלום: %q (%v)", got, names(lib.Search([]string{"לא קרה כלום"}, 10)))
	}
	if got := first("matrix"); got != "The Matrix" {
		t.Errorf("matrix: %q", got)
	}
	// The folder matches, so its episode isn't listed again.
	r := lib.Search([]string{"friends"}, 10)
	if len(r) != 1 || r[0].Type != "folder" || r[0].Parent != "Shows" {
		t.Errorf("friends: %+v", r)
	}
	// Later alternatives still count.
	if got := first("zzzz", "matrix"); got != "The Matrix" {
		t.Errorf("alternatives: %q", got)
	}
	if r := lib.Search([]string{"qqqqq"}, 10); len(r) != 0 {
		t.Errorf("qqqqq: %v", names(r))
	}
}
