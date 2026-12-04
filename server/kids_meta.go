package main

// Hebrew names and posters for the ילדים library.
//
// Every title in ילדים is shown by its Hebrew name only ("בת הים הקטנה" for
// "The.Little.Mermaid.1989.1080p"), with the film's poster next to it. The PC
// finds both on TMDB in Hebrew and keeps the posters in a "posters" folder
// next to config.json, so each one is downloaded once.
//
// When TMDB has no poster (or there's no TMDB key), the poster is a frame
// from the video itself, made with FFmpeg. A picture saved in the folder
// ("poster.jpg", "folder.jpg", "cover.jpg", or one named like the video)
// always wins, and a Hebrew name typed in the web player wins over TMDB's.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// kidsMetaVersion changes when the lookup rules change, so titles are checked again.
const kidsMetaVersion = 1

// tmdbImageBase is where TMDB serves posters, 342 pixels wide. Tests replace it.
var tmdbImageBase = "https://image.tmdb.org/t/p/w342"

type kidsMeta struct {
	Hebrew  string    `json:"hebrew,omitempty"`
	Poster  string    `json:"poster,omitempty"` // file name in the posters folder
	Found   string    `json:"found,omitempty"`  // what TMDB matched, for troubleshooting
	Checked time.Time `json:"checked"`
	V       int       `json:"v"`
}

type metaJob struct {
	id  string
	abs string // absKey
}

func (k *Kids) postersDir() string { return filepath.Join(filepath.Dir(k.path), "posters") }

// meta returns what's known about a title, and queues a lookup when it's new or stale.
func (k *Kids) meta(id, abs string) (kidsMeta, bool) {
	t := k.lib.Titles
	k.mu.Lock()
	defer k.mu.Unlock()
	m, ok := k.data.Meta[abs]
	if ok && m.V >= kidsMetaVersion && (m.Hebrew != "" && m.Poster != "" || time.Since(m.Checked) < 14*24*time.Hour) {
		return *m, true
	}
	if t.Enabled() && !k.metaQueued[abs] {
		k.metaQueued[abs] = true
		select {
		case k.metaQueue <- metaJob{id, abs}:
		default:
		}
	}
	if ok {
		return *m, true // older answer, still better than nothing
	}
	return kidsMeta{}, false
}

func (k *Kids) metaWorker() {
	for job := range k.metaQueue {
		t := k.lib.Titles
		t.mu.Lock()
		key := t.key
		t.mu.Unlock()
		if key == "" {
			continue
		}
		m, err := k.lookupMeta(key, job.id)
		if err != nil {
			log.Printf("ילדים: looking up %s failed: %v", job.abs, err)
			k.mu.Lock()
			delete(k.metaQueued, job.abs)
			k.mu.Unlock()
			time.Sleep(5 * time.Second)
			continue
		}
		log.Printf("ילדים: %s → %q, poster %q (TMDB: %s)", filepath.Base(job.abs), m.Hebrew, m.Poster, m.Found)
		k.mu.Lock()
		k.data.Meta[job.abs] = &m
		k.mu.Unlock()
		k.save()
		time.Sleep(250 * time.Millisecond)
	}
}

// lookupMeta finds a title on TMDB and returns its Hebrew name and poster.
func (k *Kids) lookupMeta(key, id string) (kidsMeta, error) {
	t := k.lib.Titles
	m := kidsMeta{Checked: time.Now(), V: kidsMetaVersion}
	cands, err := k.lib.trailerNames(id)
	if err != nil {
		return m, err
	}
	var best *tmdbResult
	for _, c := range cands {
		r, sure, err := t.match(key, c.pn)
		if err != nil {
			return m, err
		}
		if r != nil && (sure || best == nil) {
			best = r
			if sure {
				break
			}
		}
	}
	if best == nil || best.ID == 0 {
		m.Found = "not found"
		return m, nil
	}
	if best.MediaType == "" {
		best.MediaType = "movie"
	}
	m.Found = best.describe()
	var d struct {
		Title  string `json:"title"`
		Name   string `json:"name"`
		Poster string `json:"poster_path"`
	}
	if err := t.get(key, fmt.Sprintf("/%s/%d", best.MediaType, best.ID), url.Values{"language": {"he-IL"}}, &d); err != nil {
		return m, err
	}
	if he := strings.TrimSpace(d.Title + d.Name); hasHebrew(he) {
		m.Hebrew = he
	} else if best.israeli() {
		m.Hebrew = t.hebrewName(key, best)
	}
	if m.Hebrew == "" {
		m.Hebrew = t.israeliAltTitle(key, best)
	}
	poster := d.Poster
	if poster == "" {
		poster = best.PosterPath
	}
	if poster != "" {
		name := fmt.Sprintf("tmdb-%s-%d%s", best.MediaType, best.ID, path.Ext(poster))
		if err := t.download(tmdbImageBase+poster, filepath.Join(k.postersDir(), name)); err != nil {
			log.Printf("ילדים: couldn't download the poster for %s: %v", m.Found, err)
		} else {
			m.Poster = name
		}
	}
	return m, nil
}

// israeliAltTitle is the name a title was released under in Israel, when
// TMDB lists one but has no Hebrew translation.
func (t *Titles) israeliAltTitle(key string, r *tmdbResult) string {
	var a struct {
		Titles  []struct{ Title, Iso string } `json:"titles"`
		Results []struct{ Title, Iso string } `json:"results"`
	}
	q := url.Values{}
	if r.MediaType == "movie" {
		q.Set("country", "IL")
	}
	if t.get(key, fmt.Sprintf("/%s/%d/alternative_titles", r.MediaType, r.ID), q, &a) != nil {
		return ""
	}
	for _, x := range append(a.Titles, a.Results...) {
		if hasHebrew(x.Title) {
			return strings.TrimSpace(x.Title)
		}
	}
	return ""
}

// download saves a URL to a file, unless the file is already there.
func (t *Titles) download(u, dest string) error {
	if st, err := os.Stat(dest); err == nil && st.Size() > 0 {
		return nil
	}
	resp, err := t.client.Get(u)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", resp.Status)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp := dest + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(resp.Body, 10<<20))
	f.Close()
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dest)
}

// kidsName is the name a ילדים title is shown by: a name typed by hand,
// TMDB's Hebrew name, or (when neither is known yet) the cleaned-up file name.
func (k *Kids) kidsName(u kidsUnit, id string) string {
	base := path.Base(u.rel)
	raw := base
	if !u.dir {
		raw = strings.TrimSuffix(base, path.Ext(base))
	}
	abs := k.absKey(u.root, u.rel)
	k.mu.Lock()
	manual := k.data.Names[abs]
	k.mu.Unlock()
	if manual != "" {
		return manual
	}
	if hasHebrew(parseName(raw).Title) {
		return k.lib.display(raw)
	}
	if m, ok := k.meta(id, abs); ok && m.Hebrew != "" {
		pn := parseName(raw)
		if !u.dir || pn.HasSeason {
			return pn.compose(m.Hebrew, true)
		}
		return m.Hebrew
	}
	return k.lib.display(raw)
}

// localPoster finds a picture saved next to the video or in the folder.
func localPoster(abs string, dir bool) string {
	folder, stem := abs, ""
	if !dir {
		folder, stem = filepath.Dir(abs), strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return ""
	}
	want := map[string]bool{}
	for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp"} {
		if stem != "" {
			want[strings.ToLower(stem+ext)] = true
			want[strings.ToLower(stem+"-poster"+ext)] = true
		}
		if dir || countVideos(folder) == 1 {
			for _, n := range []string{"poster", "folder", "cover"} {
				want[n+ext] = true
			}
		}
	}
	for _, e := range entries {
		if !e.IsDir() && want[strings.ToLower(e.Name())] {
			return filepath.Join(folder, e.Name())
		}
	}
	return ""
}

// posterURL is the address of a title's poster, or "" when there's none yet.
// The ?v= part changes when the picture does, so the apps fetch it again.
func (k *Kids) posterURL(u kidsUnit, id string) string {
	abs := filepath.Join(k.lib.Roots[u.root].Path, filepath.FromSlash(u.rel))
	if p := localPoster(abs, u.dir); p != "" {
		if st, err := os.Stat(p); err == nil {
			return fmt.Sprintf("/api/poster/%s?v=l%d", id, st.ModTime().Unix())
		}
	}
	m, known := k.meta(id, k.absKey(u.root, u.rel))
	if m.Poster != "" {
		return "/api/poster/" + id + "?v=" + url.QueryEscape(strings.TrimSuffix(m.Poster, path.Ext(m.Poster)))
	}
	// A frame from the video, once TMDB has had its say (or there's no key).
	if k.CanFrame && (known || !k.lib.Titles.Enabled()) {
		return "/api/poster/" + id + "?v=f"
	}
	return ""
}

var frameMu sync.Mutex // one FFmpeg frame at a time

// frame saves one picture from a video as a JPEG, about a fifth of the way in.
func (f *FFmpeg) frame(video, dest string) error {
	if st, err := os.Stat(dest); err == nil && st.Size() > 0 {
		return nil
	}
	frameMu.Lock()
	defer frameMu.Unlock()
	at := 120.0
	if mi, err := f.Probe(video); err == nil && mi.Duration > 0 {
		at = mi.Duration / 5
		if at > 900 {
			at = 900
		}
	}
	os.MkdirAll(filepath.Dir(dest), 0o755)
	for _, ss := range []float64{at, 5} {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		err := command(ctx, f.FFmpeg, "-hide_banner", "-loglevel", "error", "-ss", fmt.Sprintf("%.1f", ss), "-i", video,
			"-frames:v", "1", "-vf", "scale=480:-2", "-q:v", "4", "-y", dest).Run()
		cancel()
		if st, e := os.Stat(dest); err == nil && e == nil && st.Size() > 0 {
			return nil
		}
	}
	os.Remove(dest)
	return fmt.Errorf("FFmpeg couldn't take a frame from %s", filepath.Base(video))
}

// handlePoster sends a ילדים title's poster.
func (s *Server) handlePoster(w http.ResponseWriter, r *http.Request) {
	k := s.lib.Kids
	if k == nil {
		http.NotFound(w, r)
		return
	}
	id := r.PathValue("id")
	u, ok := k.Units()[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	abs := filepath.Join(k.lib.Roots[u.root].Path, filepath.FromSlash(u.rel))
	file := localPoster(abs, u.dir)
	if file == "" {
		m, _ := k.meta(id, k.absKey(u.root, u.rel))
		if m.Poster != "" {
			file = filepath.Join(k.postersDir(), m.Poster)
		}
	}
	if file == "" || !fileExists(file) {
		if s.ff == nil {
			http.NotFound(w, r)
			return
		}
		video := abs
		if u.dir {
			vids := findVideos(abs, 3)
			if len(vids) == 0 {
				http.NotFound(w, r)
				return
			}
			video = vids[0]
		}
		file = filepath.Join(k.postersDir(), "frame-"+fileKey(video)+".jpg")
		if err := s.ff.frame(video, file); err != nil {
			log.Printf("ילדים: %v", err)
			http.NotFound(w, r)
			return
		}
	}
	w.Header().Set("Cache-Control", "max-age=604800")
	http.ServeFile(w, r, file)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Size() > 0
}

// SetName saves a Hebrew name typed by hand for a ילדים title ("" goes back to TMDB's).
func (k *Kids) SetName(id, name string) error {
	u, ok := k.Units()[id]
	if !ok {
		return errBadID
	}
	name = strings.TrimSpace(name)
	abs := k.absKey(u.root, u.rel)
	k.mu.Lock()
	if name == "" {
		delete(k.data.Names, abs)
	} else {
		k.data.Names[abs] = name
	}
	k.mu.Unlock()
	k.save()
	return nil
}

func (s *Server) handleKidsName(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&body); err != nil || len([]rune(body.Name)) > 200 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if s.lib.Kids == nil {
		http.NotFound(w, r)
		return
	}
	if err := s.lib.Kids.SetName(r.PathValue("id"), body.Name); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
