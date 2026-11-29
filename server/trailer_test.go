package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func touch(t *testing.T, p string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTrailers(t *testing.T) {
	root := t.TempDir()
	// A film two folders down, behind a collection-style folder name.
	touch(t, filepath.Join(root, "Nolan", "Inception.2010.1080p.BluRay.x264", "Subs", "heb.srt"))
	touch(t, filepath.Join(root, "Nolan", "Inception.2010.1080p.BluRay.x264", "inception-1080p.mkv"))
	touch(t, filepath.Join(root, "Nolan", "Inception.2010.1080p.BluRay.x264", "Sample", "sample.mkv"))
	// A show folder whose season folder says nothing on its own.
	touch(t, filepath.Join(root, "Fauda", "Season 2", "Fauda.S02E01.mkv"))
	touch(t, filepath.Join(root, "Fauda", "Season 2", "Fauda.S02E02.mkv"))

	var seasonAsked bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/oembed":
			if strings.Contains(q.Get("url"), "gone") {
				w.WriteHeader(http.StatusNotFound)
			} else if strings.Contains(q.Get("url"), "DUB1") {
				w.WriteHeader(http.StatusUnauthorized) // embedding turned off
			}
		case strings.HasPrefix(r.URL.Path, "/search/"):
			switch q.Get("query") {
			case "Inception":
				w.Write([]byte(`{"results":[{"id":27205,"media_type":"movie","title":"Inception","original_title":"Inception","original_language":"en","release_date":"2010-07-15"}]}`))
			case "Fauda":
				if r.URL.Path != "/search/tv" {
					t.Errorf("show searched at %s", r.URL.Path)
				}
				w.Write([]byte(`{"results":[{"id":64464,"name":"Fauda","original_name":"פאודה","original_language":"he","first_air_date":"2015-02-15"}]}`))
			default:
				w.Write([]byte(`{"results":[]}`))
			}
		case r.URL.Path == "/movie/27205":
			if !strings.Contains(q.Get("include_video_language"), "he") {
				t.Errorf("Hebrew videos not asked for: %v", q)
			}
			w.Write([]byte(`{"title":"התחלה","videos":{"results":[
				{"key":"ENG1","name":"Official Trailer","site":"YouTube","type":"Trailer","official":true,"iso_639_1":"en","iso_3166_1":"US"},
				{"key":"gone1","name":"טריילר מתורגם","site":"YouTube","type":"Trailer","iso_639_1":"he","iso_3166_1":"IL"},
				{"key":"DUB1","name":"טריילר מדובב","site":"YouTube","type":"Trailer","iso_639_1":"he","iso_3166_1":"IL"},
				{"key":"HEB1","name":"Inception - טריילר מתורגם","site":"YouTube","type":"Trailer","iso_639_1":"he","iso_3166_1":"IL"},
				{"key":"BTS","name":"Making of","site":"YouTube","type":"Behind the Scenes","iso_639_1":"en"},
				{"key":"vim","name":"Trailer","site":"Vimeo","type":"Trailer","iso_639_1":"en"}]}}`))
		case r.URL.Path == "/tv/64464":
			w.Write([]byte(`{"name":"פאודה","videos":{"results":[{"key":"SHOW","name":"Fauda trailer","site":"YouTube","type":"Trailer","iso_639_1":"en"}]}}`))
		case r.URL.Path == "/tv/64464/season/2/videos":
			seasonAsked = true
			w.Write([]byte(`{"results":[{"key":"S2","name":"פאודה עונה 2 טריילר","site":"YouTube","type":"Trailer","iso_639_1":"he","iso_3166_1":"IL"}]}`))
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()
	youtubeCheckURL = ts.URL + "/oembed"
	trailers.m = map[string]cachedTrailer{}

	tt := NewTitles(filepath.Join(t.TempDir(), "titles.json"), "k")
	tt.baseURL = ts.URL
	lib := NewLibrary([]string{root})
	lib.Titles = tt

	// The collection folder holds one film, so it's found from the nested folder.
	a, err := lib.Trailer(makeID(0, "Nolan"))
	if err != nil {
		t.Fatal(err)
	}
	if !a.Found || a.Title != "Inception" || a.Hebrew != "התחלה" || a.Year != "2010" {
		t.Fatalf("film: %+v", a)
	}
	var keys []string
	for _, tr := range a.Trailers {
		keys = append(keys, tr.Key)
	}
	if got := strings.Join(keys, ","); got != "HEB1,ENG1,DUB1" {
		t.Errorf("trailer order: %s", got)
	}
	if !a.HebrewFirst || !a.Trailers[0].Hebrew || a.Trailers[2].Hebrew || !a.Trailers[2].Dubbed {
		t.Errorf("hebrew flags: %+v", a.Trailers)
	}
	if !a.Trailers[0].Embeddable || a.Trailers[2].Embeddable {
		t.Errorf("embeddable flags: %+v", a.Trailers)
	}
	if a.SearchQuery != "התחלה 2010 טריילר מתורגם" {
		t.Errorf("search query: %q", a.SearchQuery)
	}

	// The video itself works too.
	a, err = lib.Trailer(makeID(0, "Nolan/Inception.2010.1080p.BluRay.x264/inception-1080p.mkv"))
	if err != nil || a.Title != "Inception" {
		t.Errorf("video: %+v %v", a, err)
	}

	// A season folder: the show's name is one folder up, and the season's trailer comes first.
	a, err = lib.Trailer(makeID(0, "Fauda/Season 2"))
	if err != nil {
		t.Fatal(err)
	}
	if !a.Found || !a.Israeli || a.Hebrew != "פאודה" || len(a.Trailers) != 2 || a.Trailers[0].Key != "S2" || !seasonAsked {
		t.Errorf("show: %+v", a)
	}
	if a.SearchQuery != "פאודה 2015 טריילר" {
		t.Errorf("show search query: %q", a.SearchQuery)
	}

	// No key: a message and a YouTube search to fall back on.
	lib.Titles = NewTitles(filepath.Join(t.TempDir(), "t2.json"), "")
	trailers.m = map[string]cachedTrailer{}
	a, err = lib.Trailer(makeID(0, "Nolan"))
	if err != nil || a.Found || a.Message == "" || a.SearchQuery != "Inception 2010 טריילר מתורגם" {
		t.Errorf("no key: %+v %v", a, err)
	}
}
