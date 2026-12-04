package main

// Trailers: the apps ask for the trailer of a folder (or a single video). The
// PC works out which film or show it is from the file and folder names, finds
// its trailers on TMDB (which lists YouTube videos with their language and
// country), and answers with YouTube links. Nothing is downloaded: the TV
// plays the trailer in the YouTube app.
//
// For films that aren't Israeli, trailers made for Israel come first: TMDB
// tags those he / IL, and Israeli distributors upload them with Hebrew
// subtitles ("מתורגם"). The original trailer is the fallback.

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Trailer struct {
	Key      string `json:"key"` // YouTube video id
	Name     string `json:"name"`
	Type     string `json:"type"`               // Trailer, Teaser, ...
	Language string `json:"language,omitempty"` // ISO 639-1, e.g. "he"
	Country  string `json:"country,omitempty"`  // ISO 3166-1, e.g. "IL"
	Hebrew   bool   `json:"hebrew"`             // made for Israel: Hebrew subtitles or audio
	Dubbed   bool   `json:"dubbed,omitempty"`   // Hebrew dubbing rather than subtitles
	URL      string `json:"url"`
	// Embeddable is false when the uploader allows the video only on YouTube
	// itself, so the TV app can't play it in its own trailer player.
	Embeddable bool `json:"embeddable"`
	score      int
}

type TrailerAnswer struct {
	Found       bool      `json:"found"`
	Title       string    `json:"title,omitempty"` // as TMDB names it
	Hebrew      string    `json:"hebrewTitle,omitempty"`
	Year        string    `json:"year,omitempty"`
	Israeli     bool      `json:"israeli,omitempty"`
	MatchedName string    `json:"matchedName,omitempty"` // the file or folder name that identified it
	Trailers    []Trailer `json:"trailers"`
	HebrewFirst bool      `json:"hebrewFirst"` // the first trailer has Hebrew subtitles/audio
	// A YouTube search that finds trailers with Hebrew subtitles, for when
	// TMDB doesn't list one.
	SearchQuery string `json:"searchQuery"`
	// Kids is true in the ילדים library, where only Hebrew-dubbed trailers are offered.
	Kids    bool   `json:"kids,omitempty"`
	Message string `json:"message,omitempty"`
}

type trailerCache struct {
	mu sync.Mutex
	m  map[string]cachedTrailer
}

type cachedTrailer struct {
	a  *TrailerAnswer
	at time.Time
}

var trailers = &trailerCache{m: map[string]cachedTrailer{}}

// youtubeCheckURL is YouTube's oEmbed endpoint, used to skip removed videos
// (it needs no key). Tests replace it.
var youtubeCheckURL = "https://www.youtube.com/oembed"

// trailerCandidate is a name that may identify the title, with hints.
type trailerCandidate struct {
	pn   ParsedName
	from string
}

// trailerNames lists the names that may identify what's in a folder or video,
// best first. For a folder holding one film (even inside sub-folders) that's
// the film's file and the folders around it; for a folder of episodes, the
// show's folder, then the episode names.
func (l *Library) trailerNames(id string) ([]trailerCandidate, error) {
	_, rel, abs, err := l.Resolve(id)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	var names []string // raw file/folder names, best first
	tv := false
	season := 0
	// addFolders adds the folder names from fromRel up to topRel, and further
	// up while the names say nothing ("Season 2", "1080p").
	addFolders := func(fromRel, topRel string) {
		for r := fromRel; r != "" && r != "."; r = path.Dir(r) {
			names = append(names, path.Base(r))
			if len(r) <= len(topRel) && parseName(path.Base(r)).Title != "" {
				break
			}
		}
	}
	if !st.IsDir() {
		if _, ok := videoExts[strings.ToLower(filepath.Ext(abs))]; !ok {
			return nil, errBadID
		}
		base := path.Base(rel)
		names = append(names, strings.TrimSuffix(base, path.Ext(base)))
		addFolders(path.Dir(rel), path.Dir(rel))
	} else {
		videos := findVideos(abs, 3)
		var episodes int
		for _, v := range videos {
			if pn := parseName(strings.TrimSuffix(filepath.Base(v), filepath.Ext(v))); pn.HasEp {
				episodes++
				if season == 0 {
					season = pn.Season
				}
			}
		}
		tv = episodes >= 2 || (len(videos) > 2 && episodes > 0)
		if len(videos) == 1 && !tv {
			// One film, possibly a few folders down: its own name and every folder
			// from it up to the one chosen.
			vr, _ := filepath.Rel(abs, videos[0])
			vrel := path.Join(rel, filepath.ToSlash(vr))
			base := path.Base(vrel)
			names = append(names, strings.TrimSuffix(base, path.Ext(base)))
			addFolders(path.Dir(vrel), rel)
		} else {
			addFolders(rel, rel)
			if tv {
				for _, v := range videos {
					names = append(names, strings.TrimSuffix(filepath.Base(v), filepath.Ext(v)))
					break
				}
			}
		}
		if pn := parseName(path.Base(rel)); pn.HasSeason {
			season = pn.Season
		}
	}

	var out []trailerCandidate
	seen := map[string]bool{}
	for _, raw := range names {
		pn := parseName(raw)
		// "Abba Ganuv Trilogy" → "Abba Ganuv"
		lower := strings.ToLower(pn.Title)
		for _, suf := range []string{" trilogy", " collection", " duology", " complete series"} {
			if strings.HasSuffix(lower, suf) && len(lower) > len(suf)+2 {
				pn.Title = strings.TrimSpace(pn.Title[:len(pn.Title)-len(suf)])
			}
		}
		if tv && !pn.HasSeason && !pn.HasEp {
			pn.HasSeason = true // search TV shows, not films
		}
		if !worthLookingUp(pn) || seen[titleKey(pn)] {
			continue
		}
		seen[titleKey(pn)] = true
		if season > 0 && pn.Season == 0 {
			pn.Season = season
		}
		out = append(out, trailerCandidate{pn: pn, from: raw})
	}
	// A name with a year is the surest; keep the order otherwise.
	sort.SliceStable(out, func(i, j int) bool { return out[i].pn.Year > 0 && out[j].pn.Year == 0 })
	return out, nil
}

// findVideos returns the videos in dir and its sub-folders (up to depth
// levels down), skipping samples, extras and subtitle folders.
func findVideos(dir string, depth int) []string {
	var out []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var subdirs []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") {
			continue
		}
		full := filepath.Join(dir, name)
		if e.IsDir() || (e.Type()&os.ModeSymlink != 0 && isDir(full)) {
			switch strings.ToLower(name) {
			case "extras", "featurettes", "behind the scenes", "deleted scenes", "trailers", "samples", "sample", "subs", "subtitles", "sub":
				continue
			}
			subdirs = append(subdirs, full)
			continue
		}
		if _, ok := videoExts[strings.ToLower(filepath.Ext(name))]; ok && !isSample(name) && !isTrailerFile(name) {
			out = append(out, full)
		}
	}
	sort.Slice(out, func(i, j int) bool { return naturalLess(out[i], out[j]) })
	if depth > 0 {
		sort.Slice(subdirs, func(i, j int) bool { return naturalLess(subdirs[i], subdirs[j]) })
		for _, d := range subdirs {
			out = append(out, findVideos(d, depth-1)...)
			if len(out) > 50 {
				break
			}
		}
	}
	return out
}

func isTrailerFile(name string) bool {
	n := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
	return n == "trailer" || strings.HasSuffix(n, "-trailer") || strings.HasSuffix(n, ".trailer")
}

// match finds the TMDB title for a name. sure is false when TMDB only offered
// its best guess.
func (t *Titles) match(key string, pn ParsedName) (best *tmdbResult, sure bool, err error) {
	path := "/search/multi"
	if pn.HasSeason || pn.HasEp {
		path = "/search/tv"
	}
	years := []int{0}
	if pn.Year > 0 && path != "/search/multi" {
		years = []int{pn.Year, 0}
	}
	var guess *tmdbResult
	for _, lang := range []string{"en-US", "he-IL"} {
		for _, y := range years {
			res, err := t.search(key, path, pn.Title, lang, y)
			if err != nil {
				return nil, false, err
			}
			b, confident := pick(res, pn.Title, pn.Year)
			if b == nil {
				continue
			}
			yearOK := pn.Year > 0 && strings.HasPrefix(b.year(), fmt.Sprint(pn.Year))
			if confident || yearOK {
				return b, true, nil
			}
			if guess == nil {
				guess = b
			}
		}
	}
	// An Israeli title written in English letters.
	for _, cand := range hebrewSpellings(pn.Title, 6) {
		res, err := t.search(key, path, cand, "he-IL", 0)
		if err != nil {
			return nil, false, err
		}
		for i := range res {
			if res[i].israeli() && sameSkeleton(res[i].OriginalTitle+res[i].OriginalName, cand) {
				return &res[i], true, nil
			}
		}
	}
	return guess, false, nil
}

type tmdbVideo struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Site      string `json:"site"`
	Type      string `json:"type"`
	Official  bool   `json:"official"`
	Lang      string `json:"iso_639_1"`
	Country   string `json:"iso_3166_1"`
	Published string `json:"published_at"`
}

// rankTrailers orders YouTube trailers: made-for-Israel (with Hebrew
// subtitles) first for foreign films, then the original trailer.
//
// For ילדים (kids) only Hebrew-dubbed trailers are kept: Hebrew trailers that
// say they're dubbed ("מדובב") first, then other Hebrew ones that don't say
// they're subtitled (Israeli trailers for kids' films are almost always dubbed).
func rankTrailers(videos []tmdbVideo, israeli bool, origLang string, kids bool) []Trailer {
	var out []Trailer
	seen := map[string]bool{}
	for _, v := range videos {
		if !strings.EqualFold(v.Site, "YouTube") || v.Key == "" || seen[v.Key] {
			continue
		}
		seen[v.Key] = true
		name := strings.ToLower(v.Name)
		score := 0
		switch v.Type {
		case "Trailer":
			score += 40
		case "Teaser":
			score += 25
		case "Clip", "Opening Credits":
			score += 5
		default:
			continue // featurettes, bloopers, behind the scenes
		}
		if v.Official {
			score += 5
		}
		hebrew := v.Lang == "he" || v.Country == "IL" || hasHebrew(v.Name) ||
			strings.Contains(name, "hebrew") || strings.Contains(name, "heb sub")
		dubbed := strings.Contains(v.Name, "מדובב") || strings.Contains(name, "dubbed") || strings.Contains(name, "hebrew dub")
		subtitled := strings.Contains(v.Name, "מתורגם") || strings.Contains(v.Name, "כתוביות") || strings.Contains(name, "subtitle") || strings.Contains(name, "subbed")
		if kids {
			if !hebrew || (subtitled && !dubbed && !israeli) {
				continue
			}
			score += 100
			if dubbed {
				score += 30
			}
			out = append(out, Trailer{
				Key: v.Key, Name: v.Name, Type: v.Type, Language: v.Lang, Country: v.Country,
				Hebrew: true, Dubbed: true,
				URL: "https://www.youtube.com/watch?v=" + url.QueryEscape(v.Key), score: score,
			})
			continue
		}
		switch {
		case hebrew && dubbed && !israeli:
			score += 15 // Hebrew, but without the original voices
		case hebrew:
			score += 100
			if subtitled {
				score += 20
			}
		case v.Lang == origLang:
			score += 30 // the original trailer
		case v.Lang == "en" || v.Lang == "":
			score += 20
		}
		out = append(out, Trailer{
			Key: v.Key, Name: v.Name, Type: v.Type, Language: v.Lang, Country: v.Country,
			Hebrew: hebrew && (!dubbed || israeli), Dubbed: hebrew && dubbed,
			URL: "https://www.youtube.com/watch?v=" + url.QueryEscape(v.Key), score: score,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	return out
}

// videos fetches a title's details in Hebrew together with its videos.
func (t *Titles) details(key string, r *tmdbResult, season int) (hebrewTitle string, videos []tmdbVideo, err error) {
	langs := "he,en,null"
	if r.OriginalLang != "" && r.OriginalLang != "he" && r.OriginalLang != "en" {
		langs += "," + r.OriginalLang
	}
	var d struct {
		Title  string `json:"title"`
		Name   string `json:"name"`
		Videos struct {
			Results []tmdbVideo `json:"results"`
		} `json:"videos"`
	}
	q := url.Values{"language": {"he-IL"}, "append_to_response": {"videos"}, "include_video_language": {langs}}
	if err := t.get(key, fmt.Sprintf("/%s/%d", r.MediaType, r.ID), q, &d); err != nil {
		return "", nil, err
	}
	videos = d.Videos.Results
	if r.MediaType == "tv" && season > 0 {
		// The season's own trailer, when TMDB has one, comes first.
		var s struct {
			Results []tmdbVideo `json:"results"`
		}
		if t.get(key, fmt.Sprintf("/tv/%d/season/%d/videos", r.ID, season), url.Values{"include_video_language": {langs}, "language": {"he-IL"}}, &s) == nil {
			videos = append(s.Results, videos...)
		}
	}
	if he := strings.TrimSpace(d.Title + d.Name); hasHebrew(he) {
		hebrewTitle = he
	}
	return hebrewTitle, videos, nil
}

// youtubeCheck asks YouTube whether a video still exists and whether it can
// play outside YouTube. When YouTube can't be reached the video is assumed fine.
func youtubeCheck(client *http.Client, key string) (available, embeddable bool) {
	q := url.Values{"format": {"json"}, "url": {"https://www.youtube.com/watch?v=" + key}}
	resp, err := client.Get(youtubeCheckURL + "?" + q.Encode())
	if err != nil {
		return true, true
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusBadRequest:
		return false, false
	case http.StatusUnauthorized, http.StatusForbidden:
		return true, false // exists, but only plays on YouTube
	}
	return true, true
}

func searchQuery(title string, year string, israeli, kids bool) string {
	q := strings.TrimSpace(title + " " + year)
	switch {
	case israeli:
		return q + " טריילר"
	case kids:
		return q + " טריילר מדובב"
	}
	return q + " טריילר מתורגם"
}

// inKids is true for a title in the ילדים library, or anything inside one.
func (l *Library) inKids(id string) bool {
	if l.Kids == nil {
		return false
	}
	n, rel, _, err := l.Resolve(id)
	if err != nil || rel == "" {
		return false
	}
	_, ok := l.Kids.containing(l.Kids.Units(), n, rel)
	return ok
}

// Trailer finds the trailers for the film or show in a folder or video.
func (l *Library) Trailer(id string) (*TrailerAnswer, error) {
	cands, err := l.trailerNames(id)
	if err != nil {
		return nil, err
	}
	kids := l.inKids(id)
	cacheKey := fmt.Sprint(id, "|", kids)
	trailers.mu.Lock()
	if c, ok := trailers.m[cacheKey]; ok && time.Since(c.at) < 12*time.Hour {
		trailers.mu.Unlock()
		return c.a, nil
	}
	trailers.mu.Unlock()

	fallbackQuery := ""
	if len(cands) > 0 {
		pn := cands[0].pn
		y := ""
		if pn.Year > 0 {
			y = fmt.Sprint(pn.Year)
		}
		fallbackQuery = searchQuery(pn.Title, y, hasHebrew(pn.Title) && !kids, kids)
	}
	t := l.Titles
	if t == nil || !t.Enabled() {
		return &TrailerAnswer{Trailers: []Trailer{}, SearchQuery: fallbackQuery, Kids: kids,
			Message: "To find trailers, the PC needs a free TMDB key. Add it in Settings → Hebrew titles."}, nil
	}
	if len(cands) == 0 {
		return &TrailerAnswer{Trailers: []Trailer{}, SearchQuery: fallbackQuery, Kids: kids,
			Message: "Couldn't tell which film or show this is from its name."}, nil
	}
	t.mu.Lock()
	key := t.key
	t.mu.Unlock()

	var best *tmdbResult
	var from trailerCandidate
	for _, c := range cands {
		r, sure, err := t.match(key, c.pn)
		if err != nil {
			return nil, err
		}
		if r != nil && (sure || best == nil) {
			best, from = r, c
			if sure {
				break
			}
		}
	}
	if best == nil || best.ID == 0 {
		a := &TrailerAnswer{Trailers: []Trailer{}, SearchQuery: fallbackQuery, Kids: kids,
			Message: fmt.Sprintf("TMDB doesn't know %q.", cands[0].pn.Title)}
		return a, nil
	}
	if best.MediaType == "" {
		best.MediaType = "movie"
	}
	heTitle, videos, err := t.details(key, best, from.pn.Season)
	if err != nil {
		return nil, err
	}
	israeli := best.israeli()
	a := &TrailerAnswer{
		Found: true, Title: strings.TrimSpace(best.Title + best.Name), Hebrew: heTitle,
		Israeli: israeli, MatchedName: from.from, Trailers: []Trailer{}, Kids: kids,
	}
	if y := best.year(); len(y) >= 4 {
		a.Year = y[:4]
	}
	if israeli && heTitle == "" {
		heTitle = t.hebrewName(key, best)
		a.Hebrew = heTitle
	}
	qTitle := heTitle
	if qTitle == "" {
		qTitle = a.Title
	}
	a.SearchQuery = searchQuery(qTitle, a.Year, israeli, kids)

	checks := 0
	for _, tr := range rankTrailers(videos, israeli, best.OriginalLang, kids) {
		if checks < 6 {
			checks++
			ok, embed := youtubeCheck(t.client, tr.Key)
			if !ok {
				continue
			}
			tr.Embeddable = embed
		} else {
			tr.Embeddable = true
		}
		a.Trailers = append(a.Trailers, tr)
	}
	if len(a.Trailers) > 0 {
		a.HebrewFirst = a.Trailers[0].Hebrew
	} else if kids {
		a.Message = "TMDB doesn't list a Hebrew-dubbed trailer for this one."
	} else {
		a.Message = "TMDB has no trailer for this one."
	}
	trailers.mu.Lock()
	trailers.m[cacheKey] = cachedTrailer{a, time.Now()}
	trailers.mu.Unlock()
	return a, nil
}

func (s *Server) handleTrailer(w http.ResponseWriter, r *http.Request) {
	a, err := s.lib.Trailer(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, errBadID) || errors.Is(err, os.ErrNotExist) {
			writeErr(w, err)
			return
		}
		http.Error(w, "Couldn't look up the trailer: "+err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, a)
}
