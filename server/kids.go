package main

// The ילדים (kids) library: a library pinned at the top of the home screen
// that gathers every film or show meant for children, and every Hebrew-dubbed
// video, from all the shared folders. Nothing is moved on the disk; the PC
// just lists those titles under ילדים instead of in their usual place.
//
// A title goes to ילדים when:
//   - its name says it's dubbed into Hebrew ("Frozen.2013.Hebrew.Dubbed",
//     "מדובב", "HebDub"),
//   - it sits in a folder for kids ("Kids", "ילדים", "Cartoons", "מצוירים"),
//   - or TMDB lists it as a family film, a kids' show, or an animated film
//     rated G or PG (needs the TMDB key that Hebrew titles use).
//
// Moshe can also move a folder in or out by hand from the app; that choice
// is saved in kids.json next to config.json and always wins.
//
// The folders are scanned again every few minutes, so new videos land in
// ילדים on their own.

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	kidsID   = "@kids" // '@' is never part of a real (base64url) id
	kidsName = "ילדים"
	// kidsLookupVersion changes when the TMDB rules change, so titles are checked again.
	kidsLookupVersion = 1
)

var (
	// Hebrew dubbing in a release name.
	reHebDub = regexp.MustCompile(`(?i)(\bheb(rew)?[ ._\-]*dub(bed|s)?\b|\bdub(bed)?[ ._\-]*heb(rew)?\b|\bhebdub(bed)?\b|מדובב|דיבוב|בדיבוב)`)
	// A folder that holds kids' videos, like "Kids", "Kids Movies", "סרטי ילדים".
	reKidsFolder = regexp.MustCompile(`(?i)(\bkids?\b|\bchildren\b|\bcartoons?\b|ילדים|מצוירים|מדובבים|\bdubbed\b)`)
)

type kidsGuess struct {
	Kids    bool      `json:"kids"`
	Found   string    `json:"found,omitempty"` // what TMDB matched
	Checked time.Time `json:"checked"`
	V       int       `json:"v"`
}

type kidsFile struct {
	// Manual choices, by full path: true = in ילדים, false = never.
	Manual map[string]bool `json:"manual"`
	// TMDB answers, by title|year.
	TMDB map[string]*kidsGuess `json:"tmdb"`
	// Hebrew names and posters, by full path.
	Meta map[string]*kidsMeta `json:"meta,omitempty"`
	// Hebrew names typed by hand, by full path.
	Names map[string]string `json:"names,omitempty"`
}

// kidsUnit is one title in ילדים: a folder (a film or a show) or a single video.
type kidsUnit struct {
	root int
	rel  string
	dir  bool
	why  string
	// container is a "Kids" folder whose videos are all in ילדים: it's hidden
	// from the library but isn't listed as a title itself.
	container bool
}

type Kids struct {
	lib  *Library
	path string

	mu      sync.Mutex
	data    kidsFile
	queued  map[string]bool
	queue   chan ParsedName
	units   map[string]kidsUnit // by makeID(root, rel)
	scanned time.Time
	scanMu  sync.Mutex // one scan at a time

	metaQueued map[string]bool
	metaQueue  chan metaJob
	// CanFrame is true when FFmpeg can take a poster frame from a video.
	CanFrame bool
}

func NewKids(lib *Library, savePath string) *Kids {
	k := &Kids{lib: lib, path: savePath, queued: map[string]bool{}, queue: make(chan ParsedName, 10000),
		metaQueued: map[string]bool{}, metaQueue: make(chan metaJob, 10000)}
	if data, err := os.ReadFile(savePath); err == nil {
		json.Unmarshal(data, &k.data)
	}
	if k.data.Manual == nil {
		k.data.Manual = map[string]bool{}
	}
	if k.data.TMDB == nil {
		k.data.TMDB = map[string]*kidsGuess{}
	}
	if k.data.Meta == nil {
		k.data.Meta = map[string]*kidsMeta{}
	}
	if k.data.Names == nil {
		k.data.Names = map[string]string{}
	}
	go k.worker()
	go k.metaWorker()
	return k
}

func (k *Kids) save() {
	k.mu.Lock()
	data, _ := json.MarshalIndent(k.data, "", "  ")
	k.mu.Unlock()
	tmp := k.path + ".tmp"
	if os.WriteFile(tmp, data, 0o644) == nil {
		os.Rename(tmp, k.path)
	}
}

func (k *Kids) absKey(root int, rel string) string {
	return strings.ToLower(filepath.Join(k.lib.Roots[root].Path, filepath.FromSlash(rel)))
}

// kidsByName says whether a file or folder name alone marks it as a kids' title.
func kidsByName(name string) (bool, string) {
	if reHebDub.MatchString(name) {
		return true, "Hebrew dubbed"
	}
	return false, ""
}

// isKidsFolder is a folder that only holds kids' videos, like "Kids" or "סרטי ילדים".
func isKidsFolder(name string) bool {
	pn := parseName(name)
	return pn.Year == 0 && !pn.HasSeason && reKidsFolder.MatchString(name) && len(strings.Fields(name)) <= 4
}

// tmdb returns what TMDB said about a title, and queues a lookup if it's new.
func (k *Kids) tmdb(raw string) (bool, string) {
	t := k.lib.Titles
	pn := parseName(raw)
	if t == nil || !worthLookingUp(pn) || hasHebrew(pn.Title) {
		return false, ""
	}
	key := titleKey(pn) + fmt.Sprint("|", pn.HasSeason || pn.HasEp)
	k.mu.Lock()
	defer k.mu.Unlock()
	if g, ok := k.data.TMDB[key]; ok && g.V >= kidsLookupVersion && (g.Kids || time.Since(g.Checked) < 30*24*time.Hour) {
		if g.Kids {
			return true, "TMDB: " + g.Found
		}
		return false, ""
	}
	if t.Enabled() && !k.queued[key] {
		k.queued[key] = true
		select {
		case k.queue <- pn:
		default:
		}
	}
	return false, ""
}

func (k *Kids) worker() {
	for pn := range k.queue {
		t := k.lib.Titles
		t.mu.Lock()
		key := t.key
		t.mu.Unlock()
		if key == "" {
			continue
		}
		ck := titleKey(pn) + fmt.Sprint("|", pn.HasSeason || pn.HasEp)
		kids, found, err := t.kidsLookup(key, pn)
		if err != nil {
			log.Printf("Kids check for %q failed: %v", pn.Title, err)
			k.mu.Lock()
			delete(k.queued, ck)
			k.mu.Unlock()
			time.Sleep(5 * time.Second)
			continue
		}
		if kids {
			log.Printf("For kids (ילדים): %s (TMDB: %s)", pn.Title, found)
		}
		k.mu.Lock()
		k.data.TMDB[ck] = &kidsGuess{Kids: kids, Found: found, Checked: time.Now(), V: kidsLookupVersion}
		if kids {
			k.scanned = time.Time{} // show it in ילדים on the next visit
		}
		k.mu.Unlock()
		k.save()
		time.Sleep(250 * time.Millisecond)
	}
}

// TMDB genre ids.
const (
	genreAnimation = 16
	genreFamily    = 10751
	genreKids      = 10762 // TV only
)

// kidsLookup asks TMDB whether a title is for children: a family film or
// show, a kids' show, or an animated film rated G or PG in the US.
func (t *Titles) kidsLookup(key string, pn ParsedName) (bool, string, error) {
	best, sure, err := t.match(key, pn)
	if err != nil {
		return false, "", err
	}
	if best == nil || !sure {
		return false, "not found", nil
	}
	found := best.describe()
	has := func(g int) bool {
		for _, x := range best.GenreIDs {
			if x == g {
				return true
			}
		}
		return false
	}
	if has(genreFamily) || has(genreKids) {
		return true, found + " family", nil
	}
	if best.MediaType == "movie" && has(genreAnimation) && best.ID != 0 {
		var rd struct {
			Results []struct {
				Country string `json:"iso_3166_1"`
				Dates   []struct {
					Cert string `json:"certification"`
				} `json:"release_dates"`
			} `json:"results"`
		}
		if err := t.get(key, fmt.Sprintf("/movie/%d/release_dates", best.ID), url.Values{}, &rd); err != nil {
			return false, "", err
		}
		for _, c := range rd.Results {
			if c.Country != "US" {
				continue
			}
			for _, d := range c.Dates {
				if d.Cert == "G" || d.Cert == "PG" {
					return true, found + " animated, rated " + d.Cert, nil
				}
			}
		}
	}
	return false, found, nil
}

// classify decides whether a folder or video is a kids' title from its name
// and, with a TMDB key, from what TMDB says about it.
func (k *Kids) classify(name string, dir bool) (bool, string) {
	if ok, why := kidsByName(name); ok {
		return true, why
	}
	if !dir {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	return k.tmdb(name)
}

// scan walks the shared folders and finds the kids' titles.
func (k *Kids) scan() map[string]kidsUnit {
	units := map[string]kidsUnit{}
	k.mu.Lock()
	manual := make(map[string]bool, len(k.data.Manual))
	for p, v := range k.data.Manual {
		manual[p] = v
	}
	k.mu.Unlock()

	// walk returns true when everything in the folder went to ילדים.
	var walk func(root int, rel string, depth int, inKidsFolder bool) bool
	walk = func(root int, rel string, depth int, inKidsFolder bool) bool {
		abs := filepath.Join(k.lib.Roots[root].Path, filepath.FromSlash(rel))
		entries, err := os.ReadDir(abs)
		if err != nil {
			return false
		}
		all := true
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") {
				continue
			}
			childRel := name
			if rel != "" {
				childRel = rel + "/" + name
			}
			full := filepath.Join(abs, name)
			isFolder := e.IsDir() || (e.Type()&os.ModeSymlink != 0 && isDir(full))
			if isFolder && (isSubsFolder(name) || k.lib.hideFolder(full)) {
				continue
			}
			if !isFolder {
				if _, ok := videoExts[strings.ToLower(filepath.Ext(name))]; !ok || isSample(name) || isTrailerFile(name) {
					continue
				}
			}
			add := func(why string) {
				units[makeID(root, childRel)] = kidsUnit{root: root, rel: childRel, dir: isFolder, why: why}
			}
			if m, ok := manual[k.absKey(root, childRel)]; ok {
				if m {
					add("added by hand")
				} else {
					all = false // a manual "not for kids" also keeps its contents out
				}
				continue
			}
			if inKidsFolder {
				add("in a kids folder")
				continue
			}
			if isFolder && isKidsFolder(name) {
				// "Kids" / "סרטי ילדים": everything inside is for kids.
				if walk(root, childRel, depth+1, true) {
					units[makeID(root, childRel)] = kidsUnit{root: root, rel: childRel, dir: true, container: true}
				} else {
					all = false
				}
				continue
			}
			if ok, why := k.classify(name, isFolder); ok {
				add(why)
				continue
			}
			all = false
			if isFolder && depth < 4 {
				walk(root, childRel, depth+1, false)
			}
		}
		return all
	}
	for i := range k.lib.Roots {
		walk(i, "", 0, false)
	}
	return units
}

func hasDirectVideos(dir string) bool {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if _, ok := videoExts[strings.ToLower(filepath.Ext(e.Name()))]; ok && !e.IsDir() {
			return true
		}
	}
	return false
}

// Units returns the kids' titles, scanning the folders when the last scan is
// more than a few minutes old.
func (k *Kids) Units() map[string]kidsUnit {
	k.mu.Lock()
	units, fresh := k.units, time.Since(k.scanned) < 3*time.Minute
	k.mu.Unlock()
	if units != nil && fresh {
		return units
	}
	if units != nil {
		// Show the last result now and refresh in the background.
		go k.rescan()
		return units
	}
	return k.rescan()
}

func (k *Kids) rescan() map[string]kidsUnit {
	if !k.scanMu.TryLock() {
		k.mu.Lock()
		u := k.units
		k.mu.Unlock()
		if u != nil {
			return u
		}
		k.scanMu.Lock() // the first scan: wait for it
	}
	defer k.scanMu.Unlock()
	u := k.scan()
	k.mu.Lock()
	k.units, k.scanned = u, time.Now()
	k.mu.Unlock()
	return u
}

// containing finds the kids' title that root/rel is, or is inside.
func (k *Kids) containing(units map[string]kidsUnit, root int, rel string) (kidsUnit, bool) {
	for r := rel; r != "" && r != "."; r = path.Dir(r) {
		if u, ok := units[makeID(root, r)]; ok && !u.container {
			return u, true
		}
	}
	return kidsUnit{}, false
}

// Listing is the ילדים library.
func (k *Kids) Listing() *Listing {
	out := &Listing{ID: kidsID, Title: kidsName, Kind: "kids", Items: []Item{}}
	var folders, videos []Item
	for id, u := range k.Units() {
		if u.container {
			continue
		}
		abs := filepath.Join(k.lib.Roots[u.root].Path, filepath.FromSlash(u.rel))
		info, err := os.Stat(abs)
		if err != nil {
			continue
		}
		base := path.Base(u.rel)
		if u.dir {
			folders = append(folders, Item{Type: "folder", ID: id, Name: k.kidsName(u, id), FileName: base, Kids: true, Poster: k.posterURL(u, id), Added: addedMs(info)})
			continue
		}
		videos = append(videos, Item{
			Type: "video", ID: id, Name: k.kidsName(u, id), FileName: base, Poster: k.posterURL(u, id),
			Size: info.Size(), Modified: info.ModTime(), Added: addedMs(info), MimeType: videoExts[strings.ToLower(path.Ext(base))],
			StreamURL: "/stream/" + id, Kids: true,
			Subtitles: k.lib.findSidecars(u.root, u.rel, abs, countVideos(filepath.Dir(abs)) == 1),
		})
	}
	sortItems(folders)
	sortItems(videos)
	out.Items = append(append(out.Items, folders...), videos...)
	return out
}

// Set moves a folder or video into ילדים (kids=true) or out of it. Taking
// out something that's inside a kids' title takes out the whole title.
func (k *Kids) Set(id string, kids bool) error {
	n, rel, abs, err := k.lib.Resolve(id)
	if err != nil {
		return err
	}
	if rel == "" {
		return errBadID // not a whole shared folder
	}
	if _, err := os.Stat(abs); err != nil {
		return err
	}
	target := rel
	if !kids {
		if u, ok := k.containing(k.Units(), n, rel); ok {
			target = u.rel
		}
	}
	k.mu.Lock()
	k.data.Manual[k.absKey(n, target)] = kids
	k.mu.Unlock()
	k.save()
	k.rescan()
	return nil
}

func (s *Server) handleKidsSet(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kids bool `json:"kids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := s.lib.Kids.Set(r.PathValue("id"), body.Kids); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
