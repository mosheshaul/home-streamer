package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBrowseSendsAddedTime(t *testing.T) {
	dir := t.TempDir()
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Mkdir(filepath.Join(dir, "Old.Movie.2019"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Old.Movie.2019", "Old.Movie.2019.mkv"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "New.Movie.2024.mkv"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(dir, "Old.Movie.2019"), old, old); err != nil {
		t.Fatal(err)
	}
	l, err := NewLibrary([]string{dir}).Browse("")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Items) != 2 {
		t.Fatalf("got %d items", len(l.Items))
	}
	for _, it := range l.Items {
		if it.Added <= 0 {
			t.Errorf("%s: no added time", it.Name)
		}
	}
	// A–Z order is kept; the app sorts by date when asked.
	if l.Items[0].Type != "folder" || l.Items[1].Added <= l.Items[0].Added {
		t.Errorf("unexpected items: %+v", l.Items)
	}
}
