package main

// Search: find folders and videos anywhere in the shared folders by name, in
// Hebrew or English, as typed or spoken.
//
// Names are matched as shown (with their Hebrew titles) and by the file or
// folder's own release name. A spoken English title often comes back from a
// Hebrew speech recognizer in Hebrew letters ("אווטאר" for "Avatar"), and the
// other way around, so names are also compared by their consonants: both
// scripts are reduced to the same sound classes before comparing.

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

type searchEntry struct {
	item   Item
	root   int
	rel    string
	parent string // the parent folder's name to show; "" at the top
	names  []string
	words  [][]string // each name's words, normalized
	skels  [][]string // each name's words as sound skeletons
}

type searchIndex struct {
	mu      sync.Mutex
	scanMu  sync.Mutex
	entries []searchEntry
	built   time.Time
}

func (l *Library) searchIdx() *searchIndex {
	l.searchOnce.Do(func() { l.search = &searchIndex{} })
	return l.search
}

// searchEntries returns the index, rebuilding it when it is more than a couple of
// minutes old. Like the ילדים scan, a stale index is used right away while a
// new one is built in the background.
func (l *Library) searchEntries() []searchEntry {
	ix := l.searchIdx()
	ix.mu.Lock()
	entries, fresh := ix.entries, time.Since(ix.built) < 2*time.Minute
	ix.mu.Unlock()
	if entries != nil && fresh {
		return entries
	}
	if entries != nil {
		go l.rebuildSearch()
		return entries
	}
	return l.rebuildSearch()
}

func (l *Library) rebuildSearch() []searchEntry {
	ix := l.searchIdx()
	if !ix.scanMu.TryLock() {
		ix.mu.Lock()
		e := ix.entries
		ix.mu.Unlock()
		if e != nil {
			return e
		}
		ix.scanMu.Lock() // the first build: wait for it
	}
	defer ix.scanMu.Unlock()
	e := l.buildSearch()
	ix.mu.Lock()
	ix.entries, ix.built = e, time.Now()
	ix.mu.Unlock()
	return e
}

func (l *Library) buildSearch() []searchEntry {
	var kids map[string]kidsUnit
	if l.Kids != nil {
		kids = l.Kids.Units()
	}
	var out []searchEntry
	var walk func(root int, rel, parentName string, depth int)
	walk = func(root int, rel, parentName string, depth int) {
		abs := filepath.Join(l.Roots[root].Path, filepath.FromSlash(rel))
		entries, err := os.ReadDir(abs)
		if err != nil {
			return
		}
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
			id := makeID(root, childRel)
			if e.IsDir() || (e.Type()&os.ModeSymlink != 0 && isDir(full)) {
				if isSubsFolder(name) || l.hideFolder(full) {
					continue
				}
				shown := l.display(name)
				out = append(out, newSearchEntry(Item{Type: "folder", ID: id, Name: shown, FileName: name}, root, childRel, parentName, cleanName(name)))
				if depth < 6 {
					walk(root, childRel, shown, depth+1)
				}
				continue
			}
			mime, ok := videoExts[strings.ToLower(filepath.Ext(name))]
			if !ok || isSample(name) || isTrailerFile(name) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			base := strings.TrimSuffix(name, filepath.Ext(name))
			out = append(out, newSearchEntry(Item{
				Type: "video", ID: id, Name: l.display(base), FileName: name,
				Size: info.Size(), Modified: info.ModTime(), MimeType: mime, StreamURL: "/stream/" + id,
			}, root, childRel, parentName, cleanName(base)))
		}
	}
	for i, r := range l.Roots {
		top := ""
		if len(l.Roots) > 1 {
			top = r.Name
		}
		walk(i, "", top, 0)
	}
	if l.Kids != nil {
		for i := range out {
			if _, ok := l.Kids.containing(kids, out[i].root, out[i].rel); ok {
				out[i].item.Kids = true
			}
		}
	}
	return out
}

func newSearchEntry(it Item, root int, rel, parent string, other string) searchEntry {
	e := searchEntry{item: it, root: root, rel: rel, parent: parent}
	for _, n := range []string{it.Name, other} {
		dup := false
		for _, have := range e.names {
			if have == n {
				dup = true
			}
		}
		if n == "" || dup {
			continue
		}
		e.names = append(e.names, n)
		w := strings.Fields(searchNorm(n))
		e.words = append(e.words, w)
		sk := make([]string, len(w))
		for i := range w {
			sk[i] = soundSkeleton(w[i])
		}
		e.skels = append(e.skels, sk)
	}
	return e
}

// searchNorm lowercases a name, drops Hebrew vowel points and apostrophes,
// writes Hebrew final letters as regular ones, and turns punctuation into spaces.
func searchNorm(s string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.Is(unicode.Mn, r), r == '\'', r == '’', r == '׳', r == '״', r == '"':
			continue
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(finalToRegular(r))
			space = false
		default:
			if !space {
				b.WriteByte(' ')
				space = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}

// soundSkeleton writes a normalized word as its consonant sounds, the same way
// for Hebrew and English letters, so "avatar" and "אווטאר" both become "TR".
// Vowels and the letters Hebrew uses as vowels (א ה ו י ע) are left out.
func soundSkeleton(w string) string {
	var b strings.Builder
	add := func(c byte) {
		if s := b.String(); len(s) == 0 || s[len(s)-1] != c {
			b.WriteByte(c)
		}
	}
	r := []rune(w)
	for i := 0; i < len(r); i++ {
		c := r[i]
		next := rune(0)
		if i+1 < len(r) {
			next = r[i+1]
		}
		two := func(n rune) bool {
			if next == n {
				i++
				return true
			}
			return false
		}
		switch c {
		// English letters
		case 's':
			two('h')
			add('S')
		case 'c':
			switch {
			case two('h'), two('k'):
				add('K')
			case next == 'e' || next == 'i' || next == 'y':
				add('S')
			default:
				add('K')
			}
		case 't':
			if two('h') {
				add('T')
			} else if two('z') || two('s') {
				add('S')
			} else {
				add('T')
			}
		case 'p':
			two('h')
			add('P')
		case 'k':
			two('h')
			add('K')
		case 'b':
			add('B')
		case 'd':
			add('D')
		case 'f':
			add('P')
		case 'g', 'j':
			add('G')
		case 'q':
			add('K')
		case 'l':
			add('L')
		case 'm':
			add('M')
		case 'n':
			add('N')
		case 'r':
			add('R')
		case 'x':
			add('K')
			add('S')
		case 'z':
			add('Z')
		// Hebrew letters (finals are already regular)
		case 'ב':
			add('B')
		case 'ג':
			add('G')
		case 'ד':
			add('D')
		case 'ז':
			add('Z')
		case 'ח', 'כ', 'ק':
			add('K')
		case 'ט', 'ת':
			add('T')
		case 'ל':
			add('L')
		case 'מ':
			add('M')
		case 'נ':
			add('N')
		case 'ס', 'צ', 'ש':
			add('S')
		case 'פ':
			add('P')
		case 'ר':
			add('R')
		default:
			if unicode.IsDigit(c) {
				b.WriteRune(c)
			}
			// a e i o u y h w v, א ה ו י ע: left out
		}
	}
	return b.String()
}

// matchScore says how well a query matches an entry: 0 for no match, higher
// for better matches.
func (e *searchEntry) matchScore(q string) int {
	qn := searchNorm(q)
	if qn == "" {
		return 0
	}
	qWords := strings.Fields(qn)
	qCompact := strings.ReplaceAll(qn, " ", "")
	var qSkel string
	for _, w := range qWords {
		qSkel += soundSkeleton(w)
	}
	best := 0
	for i := range e.names {
		words := e.words[i]
		joined := strings.Join(words, " ")
		score := 0
		switch {
		case joined == qn:
			score = 100
		case strings.HasPrefix(joined, qn):
			score = 90
		case strings.Contains(" "+joined, " "+qn):
			score = 80
		case allWordsPrefix(qWords, words):
			score = 70
		case len([]rune(qCompact)) >= 3 && strings.Contains(strings.ReplaceAll(joined, " ", ""), qCompact):
			score = 60
		default:
			score = skeletonScore(qSkel, e.skels[i])
		}
		if i > 0 {
			score -= 5 // the release name counts a little less than the name shown
		}
		if score > best {
			best = score
		}
	}
	return best
}

func allWordsPrefix(q, words []string) bool {
	if len(q) == 0 {
		return false
	}
	for _, qw := range q {
		found := false
		for _, w := range words {
			if strings.HasPrefix(w, qw) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// skeletonScore compares by sound: the query's skeleton must be the skeleton
// of a run of whole words in the name, or, when it is long enough to be
// telling, the start of one.
func skeletonScore(q string, skels []string) int {
	if len(q) < 2 {
		return 0
	}
	best := 0
	for start := range skels {
		run := ""
		for end := start; end < len(skels); end++ {
			run += skels[end]
			s := 0
			switch {
			case run == q:
				s = 50
			case len(q) >= 4 && strings.HasPrefix(run, q):
				s = 40
			}
			if s > 0 && start > 0 {
				s -= 10
			}
			if s > best {
				best = s
			}
			if len(run) >= len(q) {
				break
			}
		}
	}
	return best
}

// Search finds titles matching any of the queries (a spoken query comes with
// a few alternatives), best first. A match inside a folder that also matched
// is left out, so a movie's folder shows once and not again with its file.
func (l *Library) Search(queries []string, limit int) []Item {
	type hit struct {
		e     *searchEntry
		score int
	}
	entries := l.searchEntries()
	var hits []hit
	for i := range entries {
		e := &entries[i]
		best := 0
		for qi, q := range queries {
			s := e.matchScore(q)
			if qi > 0 {
				s -= 3 // later alternatives are the recognizer's less likely guesses
			}
			if s > best {
				best = s
			}
		}
		if best > 0 {
			hits = append(hits, hit{e, best})
		}
	}
	matched := map[string]bool{}
	for _, h := range hits {
		if h.e.item.Type == "folder" {
			matched[makeID(h.e.root, h.e.rel)] = true
		}
	}
	kept := hits[:0]
	for _, h := range hits {
		inside := false
		for r := path.Dir(h.e.rel); r != "." && r != "" && r != "/"; r = path.Dir(r) {
			if matched[makeID(h.e.root, r)] {
				inside = true
				break
			}
		}
		if !inside {
			kept = append(kept, h)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool {
		a, b := kept[i], kept[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.e.item.Type != b.e.item.Type {
			return a.e.item.Type == "folder"
		}
		return naturalLess(a.e.item.Name, b.e.item.Name)
	})
	if len(kept) > limit {
		kept = kept[:limit]
	}
	out := make([]Item, 0, len(kept))
	for _, h := range kept {
		it := h.e.item
		it.Parent = h.e.parent
		if it.Type == "video" {
			it.Subtitles = l.findSidecars(h.e.root, h.e.rel, filepath.Join(l.Roots[h.e.root].Path, filepath.FromSlash(h.e.rel)),
				countVideos(filepath.Join(l.Roots[h.e.root].Path, filepath.FromSlash(path.Dir(h.e.rel)))) == 1)
		}
		out = append(out, it)
	}
	return out
}

// handleSearch answers /api/search?q=...; q may be given more than once.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	var qs []string
	for _, q := range r.URL.Query()["q"] {
		if q = strings.TrimSpace(q); q != "" && len(qs) < 8 {
			if len(q) > 200 {
				q = q[:200]
			}
			qs = append(qs, q)
		}
	}
	items := []Item{}
	if len(qs) > 0 {
		items = s.lib.Search(qs, 60)
	}
	writeJSON(w, map[string]any{"items": items})
}
