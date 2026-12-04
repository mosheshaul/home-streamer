package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKidsHebrewNamesAndPosters(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/img/lm.jpg":
			w.Write([]byte("JPEGDATA"))
		case r.URL.Path == "/movie/10144" && q.Get("language") == "he-IL":
			w.Write([]byte(`{"title":"בת הים הקטנה","poster_path":"/lm.jpg"}`))
		case r.URL.Path == "/movie/555" && q.Get("language") == "he-IL":
			w.Write([]byte(`{"title":"Obscure Cartoon","poster_path":""}`))
		case r.URL.Path == "/movie/555/alternative_titles":
			w.Write([]byte(`{"titles":[{"iso_3166_1":"IL","title":"קריקטורה נסתרת"}]}`))
		case q.Get("query") == "The Little Mermaid":
			w.Write([]byte(`{"results":[{"id":10144,"media_type":"movie","title":"The Little Mermaid","original_title":"The Little Mermaid","original_language":"en","release_date":"1989-11-17","genre_ids":[16,10751],"poster_path":"/en.jpg"}]}`))
		case q.Get("query") == "Obscure Cartoon":
			w.Write([]byte(`{"results":[{"id":555,"media_type":"movie","title":"Obscure Cartoon","original_title":"Obscure Cartoon","original_language":"en","release_date":"2001-01-01","genre_ids":[10751]}]}`))
		default:
			w.Write([]byte(`{"results":[]}`))
		}
	}))
	defer ts.Close()
	old := tmdbImageBase
	tmdbImageBase = ts.URL + "/img"
	defer func() { tmdbImageBase = old }()

	dir := t.TempDir()
	mk := func(rel string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	mk("Kids/The.Little.Mermaid.1989.1080p/The.Little.Mermaid.1989.mkv")
	mk("Kids/Obscure.Cartoon.2001.mp4")
	mk("Kids/Home.Movie/clip.mp4")
	mk("Kids/Home.Movie/poster.jpg")

	cfgDir := t.TempDir()
	lib := NewLibrary([]string{dir})
	lib.Titles = NewTitles(filepath.Join(cfgDir, "titles.json"), "k")
	lib.Titles.baseURL = ts.URL
	lib.Kids = NewKids(lib, filepath.Join(cfgDir, "kids.json"))

	byFile := func() map[string]Item {
		kl, err := lib.Browse(kidsID)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]Item{}
		for _, it := range kl.Items {
			m[it.FileName] = it
		}
		return m
	}
	deadline := time.Now().Add(20 * time.Second)
	var items map[string]Item
	for time.Now().Before(deadline) {
		items = byFile()
		if items["The.Little.Mermaid.1989.1080p"].Name == "בת הים הקטנה" && items["Obscure.Cartoon.2001.mp4"].Name == "קריקטורה נסתרת" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	lm := items["The.Little.Mermaid.1989.1080p"]
	if lm.Name != "בת הים הקטנה" {
		t.Fatalf("Little Mermaid name: %q", lm.Name)
	}
	if !strings.Contains(lm.Poster, "/api/poster/"+lm.ID) || !strings.Contains(lm.Poster, "tmdb-movie-10144") {
		t.Errorf("Little Mermaid poster: %q", lm.Poster)
	}
	if data, _ := os.ReadFile(filepath.Join(cfgDir, "posters", "tmdb-movie-10144.jpg")); string(data) != "JPEGDATA" {
		t.Errorf("poster not saved: %q", data)
	}
	if n := items["Obscure.Cartoon.2001.mp4"].Name; n != "קריקטורה נסתרת" {
		t.Errorf("alt title: %q", n)
	}
	// No TMDB poster and no FFmpeg: no poster.
	if p := items["Obscure.Cartoon.2001.mp4"].Poster; p != "" {
		t.Errorf("unexpected poster %q", p)
	}
	// A poster.jpg in the folder wins.
	if p := items["Home.Movie"].Poster; !strings.Contains(p, "?v=l") {
		t.Errorf("local poster: %q", p)
	}

	// The poster endpoint serves the TMDB poster.
	srv := &Server{lib: lib}
	rec := httptest.NewRecorder()
	srv.routes().ServeHTTP(rec, httptest.NewRequest("GET", lm.Poster, nil))
	if rec.Code != 200 || rec.Body.String() != "JPEGDATA" {
		t.Errorf("poster endpoint: %d %q", rec.Code, rec.Body.String())
	}

	// A name typed by hand wins, and clearing it goes back to TMDB's.
	if err := lib.Kids.SetName(lm.ID, "בת הים"); err != nil {
		t.Fatal(err)
	}
	if n := byFile()["The.Little.Mermaid.1989.1080p"].Name; n != "בת הים" {
		t.Errorf("manual name: %q", n)
	}
	lib.Kids.SetName(lm.ID, "")
	if n := byFile()["The.Little.Mermaid.1989.1080p"].Name; n != "בת הים הקטנה" {
		t.Errorf("after clearing: %q", n)
	}
}

func TestKidsTrailersDubbedOnly(t *testing.T) {
	videos := []tmdbVideo{
		{Key: "orig", Name: "Official Trailer", Site: "YouTube", Type: "Trailer", Lang: "en", Official: true},
		{Key: "sub", Name: "בת הים הקטנה - טריילר מתורגם", Site: "YouTube", Type: "Trailer", Lang: "he"},
		{Key: "heb", Name: "בת הים הקטנה - טריילר", Site: "YouTube", Type: "Trailer", Lang: "he"},
		{Key: "dub", Name: "בת הים הקטנה - טריילר מדובב", Site: "YouTube", Type: "Trailer", Lang: "he"},
	}
	got := rankTrailers(videos, false, "en", true)
	var keys []string
	for _, tr := range got {
		keys = append(keys, tr.Key)
		if !tr.Dubbed {
			t.Errorf("%s not marked dubbed", tr.Key)
		}
	}
	if strings.Join(keys, ",") != "dub,heb" {
		t.Errorf("kids trailers: %v", keys)
	}
	// Outside ילדים nothing changes: subtitled first.
	if adult := rankTrailers(videos, false, "en", false); adult[0].Key != "sub" {
		t.Errorf("adult first: %s", adult[0].Key)
	}
	if q := searchQuery("בת הים הקטנה", "1989", false, true); q != "בת הים הקטנה 1989 טריילר מדובב" {
		t.Errorf("search query: %q", q)
	}
}
