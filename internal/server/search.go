package server

import (
	"errors"
	"net/http"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/internal/store"
	"github.com/mejango/croptop/internal/visual"

	"golang.org/x/net/html"
)

type searchHit struct {
	Snapshot string `json:"snapshot,omitempty"`
	feedItem
	Match       string `json:"match"`
	VisualMatch bool   `json:"visualMatch,omitempty"`
	score       int
	similarity  float32
}

type searchDocument struct {
	item                   feedItem
	body, tags             string
	imageText, imageTopics string
	imageMatches           []render.ImageMatch
}
type searchSite struct {
	stamp os.FileInfo
	name  string
	docs  []searchDocument
}
type libraryIndex struct {
	mu      sync.Mutex
	sources map[string]map[string]*searchSite
}
type searchScan struct {
	old, next  map[string]*searchSite
	current    *searchSite
	incomplete bool
}

// Store writes posts by atomic rename, changing the Articles directory.
// Follow refresh swaps the saved site. Never use cached data for absent sites.
func (idx *searchScan) skip(id, name, path string) bool {
	info, err := os.Stat(path)
	if err != nil && !os.IsNotExist(err) {
		idx.incomplete = true
		return true
	}
	old := idx.old[id]
	if old != nil && old.name == name && info != nil && old.stamp != nil && os.SameFile(info, old.stamp) && info.ModTime() == old.stamp.ModTime() && info.Size() == old.stamp.Size() {
		idx.next[id] = old
		return true
	}
	idx.current = &searchSite{stamp: info, name: name}
	idx.next[id] = idx.current
	return false
}
func (idx *searchScan) miss() { idx.incomplete = true; idx.current.stamp = nil }
func (idx *searchScan) add(item feedItem, post *render.PublicPost) {
	names := []string{}
	for k, v := range post.Tags {
		names = append(names, k)
		if !strings.EqualFold(k, v) {
			names = append(names, v)
		}
	}
	sort.Strings(names)
	doc := searchDocument{item: item, body: readerText(item.Content), tags: strings.Join(names, " ")}
	// Keep publisher-supplied recognition separate from quotable passages.
	doc.imageMatches = post.ImageMatches
	doc.imageText = strings.Join(strings.Fields(post.ImageText), " ")
	doc.imageTopics = strings.Join(post.ImageTopics, ", ")
	doc.item.Content = ""
	doc.item.Summary = ""
	idx.current.docs = append(idx.current.docs, doc)
}
func (s *Server) documents(source string) (map[string]*searchSite, bool) {
	idx := &s.searchIndex
	idx.mu.Lock()
	defer idx.mu.Unlock()
	if idx.sources == nil {
		idx.sources = make(map[string]map[string]*searchSite)
	}
	scan := searchScan{old: idx.sources[source], next: make(map[string]*searchSite)}
	_, err := s.walkFeed(source, "", &scan, scan.add)
	idx.sources[source] = scan.next
	return scan.next, scan.incomplete || err != nil
}

var generatedAlt = regexp.MustCompile("(?i)^(screenshot |pasted graphic$|image$)|\\.(png|jpe?g|gif|webp|heic)$")
var queryParts = regexp.MustCompile("\"[^\"]+\"|[^\"\\s]+")

func searchTerms(q string) []string {
	var terms []string
	for _, part := range queryParts.FindAllString(strings.ToLower(q), -1) {
		if term := strings.Join(strings.Fields(strings.Trim(part, "\"")), " "); term != "" {
			terms = append(terms, term)
		}
	}
	return terms
}

func readerText(raw string) string {
	z := html.NewTokenizer(strings.NewReader(raw))
	var b strings.Builder
	depth := 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(mdRe.ReplaceAllString(b.String(), "$1")), " ")
		case html.TextToken:
			if depth == 0 {
				b.Write(z.Text())
			}
		default:
			tok := z.Token()
			switch tok.Data {
			case "script", "style", "template", "svg":
				if tok.Type == html.StartTagToken {
					depth++
				} else if tok.Type == html.EndTagToken && depth > 0 {
					depth--
				}
			case "img":
				if depth == 0 {
					for _, a := range tok.Attr {
						if a.Key == "alt" && !generatedAlt.MatchString(a.Val) {
							b.WriteString(" " + a.Val + " ")
						}
					}
				}
			case "div", "p", "li", "br", "section", "h1", "h2", "h3", "pre", "figure":
				b.WriteByte(' ')
			}
		}
	}
}

func excerpt(text, term string) string {
	if utf8.RuneCountInString(text) <= 240 {
		return text
	}
	i := strings.Index(strings.ToLower(text), term)
	start := 0
	if i > 0 {
		start = max(0, utf8.RuneCountInString(strings.ToLower(text)[:i])-80)
	}
	chars := []rune(text)
	end := min(len(chars), start+240)
	out := string(chars[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(chars) {
		out += "…"
	}
	return out
}

// A legacy feed may have only the aggregate fields. Prefer its cover when
// it is an actual image attachment, then the first usable image.
func (d searchDocument) matchedImage(term string, topic bool) string {
	for _, m := range d.imageMatches {
		value := m.Text
		if topic {
			value = strings.Join(m.Topics, ", ")
		}
		if strings.Contains(strings.ToLower(value), term) && render.IsSearchImage(m.Filename) && slices.Contains(d.item.Attachments, m.Filename) {
			return m.Filename
		}
	}
	if render.IsSearchImage(d.item.Hero) && slices.Contains(d.item.Attachments, d.item.Hero) {
		return d.item.Hero
	}
	for _, name := range d.item.Attachments {
		if render.IsSearchImage(name) {
			return name
		}
	}
	return ""
}

func (d searchDocument) find(terms []string) (searchHit, bool) {
	hit := searchHit{feedItem: d.item}
	fields := []struct {
		name, text string
		weight     int
	}{{"Title", d.item.Title, 8}, {"Tag", d.tags, 4}, {"Post", d.body, 2},
		{"Image topic", d.imageTopics, 0}, {"Text in image", d.imageText, -1}}
	found := make([]bool, len(terms))
	best := 0
	for _, f := range fields {
		if f.text == "" {
			continue
		}
		lower := strings.ToLower(f.text)
		n, overlap, first := 0, 0, ""
		for i, t := range terms {
			if strings.Contains(lower, t) {
				if f.weight <= 0 && found[i] {
					overlap++
					continue
				}
				found[i] = true
				n++
				if first == "" {
					first = t
				}
			}
		}
		// If recognition supplies a missing term, show its evidence and
		// rank below every hit fully supported by authored fields.
		if f.weight > 0 {
			hit.score += n * f.weight
		} else if hit.score > 0 && overlap == len(terms) && overlap > 0 {
			// Keep the authored match's rank, but show the matching attachment.
			if name := d.matchedImage(terms[0], f.weight == 0); name != "" {
				hit.Hero, hit.Preview = name, false
				break
			}
		} else if n > 0 {
			hit.score = f.weight
			hit.Hero = d.matchedImage(first, f.weight == 0)
			best = 0
		}
		if n > best || (n == best && n > 0 && f.name == "Post") {
			best = n
			hit.Match = f.name
			hit.Summary = excerpt(f.text, first)
		}
	}
	for _, ok := range found {
		if !ok {
			return searchHit{}, false
		}
	}
	if strings.EqualFold(d.item.Title, strings.Join(terms, " ")) {
		hit.score += 1000
	}
	return hit, best > 0
}

type searchResponse struct {
	Items      []searchHit `json:"items"`
	Total      int         `json:"total"`
	Incomplete bool        `json:"incomplete"`
}

// Recognition can change while the post and its cached text stay unchanged.
// Only enrich the per-request copy, keeping Ask grounded in authored passages.
func (d searchDocument) withVisual(terms []string, m visual.Match, analysis func(string, string, string) (store.ImageSearchOverride, bool)) (searchHit, bool) {
	var labels, words []string
	related := false
	for _, name := range d.item.Attachments {
		if !render.IsSearchImage(name) {
			continue
		}
		a, ok := analysis(d.item.SiteID, d.item.ID, name)
		if !ok {
			continue
		}
		if edit, ok := d.item.imageEdits[name]; ok && edit.Digest == a.Digest {
			// Corrections take precedence even during a background refresh.
			a = edit
		} else if name == m.Filename {
			related = true
		}
		d.imageMatches = append(d.imageMatches, render.ImageMatch{Filename: name, Topics: a.Labels, Text: a.Text})
		labels = append(labels, a.Labels...)
		if a.Text != "" {
			words = append(words, a.Text)
		}
	}
	d.imageTopics = strings.Join(labels, ", ")
	d.imageText = strings.Join(strings.Fields(strings.Join(words, " ")), " ")
	hit, ok := d.find(terms)
	if related {
		if !ok {
			hit = searchHit{feedItem: d.item, Match: "Related image", score: -2, similarity: float32(m.Score)}
		}
		if !ok || hit.score > 0 {
			hit.Hero, hit.Preview, hit.VisualMatch = m.Filename, false, true
		}
		return hit, true
	}
	return hit, ok
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	scope, site, post := q.Get("scope"), q.Get("site"), q.Get("post")
	if scope != "owned" && scope != "following" && scope != "all" || scope == "all" && site != "" || post != "" && site == "" || len(q.Get("q")) > 512 {
		writeErr(w, 400, errors.New("invalid search scope or query"))
		return
	}
	if post != "" {
		var result *feedItem
		ipns := ""
		if scope == "following" {
			ipns = site
		}
		status, err := s.walkFeed(scope, ipns, nil, func(item feedItem, _ *render.PublicPost) {
			if item.ID == post && (scope == "following" || site == item.SiteID) {
				result = &item
			}
		})
		if err != nil {
			writeErr(w, status, err)
			return
		}
		if result == nil {
			writeErr(w, 404, errors.New("post unavailable"))
			return
		}
		if v := q.Get("snapshot"); v != "" && v != postVersion(result.Title, readerText(result.Content)) {
			writeErr(w, 409, errors.New("the source has changed. Run the question again"))
			return
		}
		writeJSON(w, 200, result)
		return
	}
	// Native image recognition needs the complete current membership, never
	// the bodies or a partial snapshot that could evict still-live records.
	if scope == "owned" && site == "" && q.Get("images") == "1" {
		sites, missing := s.documents("owned")
		if missing {
			writeErr(w, 503, errors.New("some owned posts are unavailable"))
			return
		}
		type imageItem struct {
			feedItem
			ImageSearchOverrides store.ImageSearchOverrides `json:"imageSearchOverrides,omitempty"`
		}
		items := []imageItem{}
		for _, group := range sites {
			for _, d := range group.docs {
				if len(d.item.Attachments) > 0 {
					items = append(items, imageItem{d.item, d.item.imageEdits})
				}
			}
		}
		sort.Slice(items, func(i, j int) bool {
			if items[i].Created == items[j].Created {
				return items[i].Link < items[j].Link
			}
			return items[i].Created > items[j].Created
		})
		writeJSON(w, 200, items)
		return
	}
	terms := searchTerms(q.Get("q"))
	var asking map[string]bool
	if q.Get("ask") == "1" {
		asking = keywords(q.Get("q"))
	}
	res := searchResponse{Items: []searchHit{}}
	if len(terms) == 0 {
		writeJSON(w, 200, res)
		return
	}
	type key struct{ site, post string }
	matches := make(map[key]visual.Match)
	localImages := s.Visual != nil && asking == nil && scope != "following" && consoleRequestAllowed(r, ConsoleHeader, "/")
	if localImages && q.Get("visual") == "1" && !strings.Contains(q.Get("q"), `"`) {
		for _, m := range s.Visual.Matches(r.Context(), site, q.Get("q")) {
			k := key{m.Site, m.Post}
			if prev, found := matches[k]; !found || prev.Score < m.Score {
				matches[k] = m
			}
		}
	}
	for _, source := range []string{"owned", "following"} {
		if scope != "all" && scope != source {
			continue
		}
		sites, missing := s.documents(source)
		res.Incomplete = res.Incomplete || missing
		for id, group := range sites {
			if site != "" && id != site {
				continue
			}
			for _, d := range group.docs {
				if r.Context().Err() != nil {
					return
				}
				var hit searchHit
				var ok bool
				if asking != nil {
					hit, ok = d.passage(asking)
				} else if source == "owned" && localImages {
					hit, ok = d.withVisual(terms, matches[key{id, d.item.ID}], s.Visual.Analysis)
				} else {
					hit, ok = d.find(terms)
				}
				if ok {
					res.Items = append(res.Items, hit)
				}
			}
		}
	}
	sort.Slice(res.Items, func(i, j int) bool {
		a, b := res.Items[i], res.Items[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.similarity != b.similarity {
			return a.similarity > b.similarity
		}
		if a.Created != b.Created {
			return a.Created > b.Created
		}
		return a.Link < b.Link
	})
	res.Total = len(res.Items)
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	start := min(max(0, offset), res.Total)
	res.Items = res.Items[start:min(start+limit, res.Total)]
	writeJSON(w, 200, res)
}
