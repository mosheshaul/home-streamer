package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func names(l *Listing) []string {
	var out []string
	for _, it := range l.Items {
		out = append(out, it.FileName)
	}
	return out
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestKidsLibrary(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/movie/862/release_dates":
			w.Write([]byte(`{"results":[{"iso_3166_1":"US","release_dates":[{"certification":"G"}]}]}`))
		case r.URL.Path == "/movie/223702/release_dates":
			w.Write([]byte(`{"results":[{"iso_3166_1":"US","release_dates":[{"certification":"R"}]}]}`))
		case r.URL.Query().Get("query") == "Toy Story":
			w.Write([]byte(`{"results":[{"id":862,"media_type":"movie","title":"Toy Story","original_title":"Toy Story","original_language":"en","release_date":"1995-10-30","genre_ids":[16,12,35]}]}`))
		case r.URL.Query().Get("query") == "Sausage Party":
			w.Write([]byte(`{"results":[{"id":223702,"media_type":"movie","title":"Sausage Party","original_title":"Sausage Party","original_language":"en","release_date":"2016-08-09","genre_ids":[16,35]}]}`))
		case r.URL.Query().Get("query") == "Paddington":
			w.Write([]byte(`{"results":[{"id":116149,"media_type":"movie","title":"Paddington","original_title":"Paddington","original_language":"en","release_date":"2014-11-24","genre_ids":[35,10751]}]}`))
		case r.URL.Query().Get("query") == "Inception":
			w.Write([]byte(`{"results":[{"id":27205,"media_type":"movie","title":"Inception","original_title":"Inception","original_language":"en","release_date":"2010-07-15","genre_ids":[28,878]}]}`))
		default:
			w.Write([]byte(`{"results":[]}`))
		}
	}))
	defer ts.Close()

	dir := t.TempDir()
	mk := func(rel string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	mk("Frozen.2013.Hebrew.Dubbed.1080p/Frozen.mkv")
	mk("מלך האריות מדובב.mp4")
	mk("Kids/Bluey S01/Bluey.S01E01.mkv")
	mk("Kids/Peppa.Pig.mp4")
	mk("Toy.Story.1995.1080p.BluRay/Toy.Story.1995.mkv")
	mk("Sausage.Party.2016.1080p/Sausage.Party.mkv")
	mk("Movies/Paddington.2014.1080p/Paddington.mkv")
	mk("Inception.2010.1080p/Inception.mkv")

	lib := NewLibrary([]string{dir})
	lib.Titles = NewTitles(filepath.Join(t.TempDir(), "titles.json"), "k")
	lib.Titles.baseURL = ts.URL
	lib.Kids = NewKids(lib, filepath.Join(t.TempDir(), "kids.json"))

	// Each scan queues TMDB checks; scan again until nothing new is queued.
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		lib.Kids.rescan()
		lib.Kids.mu.Lock()
		pending := 0
		for k := range lib.Kids.queued {
			if _, ok := lib.Kids.data.TMDB[k]; !ok {
				pending++
			}
		}
		lib.Kids.mu.Unlock()
		if pending == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	lib.Kids.rescan()

	root, err := lib.Browse("")
	if err != nil {
		t.Fatal(err)
	}
	if root.Items[0].ID != kidsID || root.Items[0].Kind != "kids" || root.Items[0].Name != "ילדים" {
		t.Fatalf("ילדים isn't first: %+v", root.Items[0])
	}
	main := names(root)
	for _, gone := range []string{"Frozen.2013.Hebrew.Dubbed.1080p", "מלך האריות מדובב.mp4", "Kids", "Toy.Story.1995.1080p.BluRay"} {
		if has(main, gone) {
			t.Errorf("%s still in the main library: %v", gone, main)
		}
	}
	for _, stays := range []string{"Inception.2010.1080p", "Sausage.Party.2016.1080p", "Movies"} {
		if !has(main, stays) {
			t.Errorf("%s missing from the main library: %v", stays, main)
		}
	}

	kl, err := lib.Browse(kidsID)
	if err != nil {
		t.Fatal(err)
	}
	kids := names(kl)
	for _, want := range []string{"Frozen.2013.Hebrew.Dubbed.1080p", "מלך האריות מדובב.mp4", "Bluey S01", "Peppa.Pig.mp4", "Toy.Story.1995.1080p.BluRay", "Paddington.2014.1080p"} {
		if !has(kids, want) {
			t.Errorf("%s not in ילדים: %v", want, kids)
		}
	}
	if has(kids, "Sausage.Party.2016.1080p") || has(kids, "Inception.2010.1080p") || has(kids, "Kids") {
		t.Errorf("wrong titles in ילדים: %v", kids)
	}

	// Inside a kids' title, the listing says so.
	var frozenID, incID string
	for _, it := range kl.Items {
		if it.FileName == "Frozen.2013.Hebrew.Dubbed.1080p" {
			frozenID = it.ID
		}
	}
	if l, _ := lib.Browse(frozenID); !l.Kids {
		t.Error("Frozen's folder doesn't say it's in ילדים")
	}

	// Taking a title out by hand puts it back in the library, and adding one moves it.
	if err := lib.Kids.Set(frozenID, false); err != nil {
		t.Fatal(err)
	}
	for _, it := range root.Items {
		if it.FileName == "Inception.2010.1080p" {
			incID = it.ID
		}
	}
	if err := lib.Kids.Set(incID, true); err != nil {
		t.Fatal(err)
	}
	root, _ = lib.Browse("")
	kl, _ = lib.Browse(kidsID)
	if !has(names(root), "Frozen.2013.Hebrew.Dubbed.1080p") || has(names(kl), "Frozen.2013.Hebrew.Dubbed.1080p") {
		t.Errorf("Frozen wasn't taken out: main %v, kids %v", names(root), names(kl))
	}
	if has(names(root), "Inception.2010.1080p") || !has(names(kl), "Inception.2010.1080p") {
		t.Errorf("Inception wasn't moved in: main %v, kids %v", names(root), names(kl))
	}
	// The choice survives a restart.
	again := NewKids(lib, lib.Kids.path)
	if v, ok := again.data.Manual[lib.Kids.absKey(0, "Inception.2010.1080p")]; !ok || !v {
		t.Error("manual choice not saved")
	}
}

func TestHebrewDubNames(t *testing.T) {
	for name, want := range map[string]bool{
		"Frozen.2013.Hebrew.Dubbed.1080p": true,
		"Moana.2016.HebDub.720p":          true,
		"Cars 2006 Heb Dub":               true,
		"Shrek.2001.DUBBED.HEB":           true,
		"מלך האריות - מדובב":              true,
		"Inception.2010.HebSub.1080p":     false,
		"The.Hebrew.Hammer.2003":          false,
		"Dubai.Bling.S01":                 false,
	} {
		if got, _ := kidsByName(name); got != want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
