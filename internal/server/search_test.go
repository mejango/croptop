package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mejango/croptop/internal/follow"
	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/internal/store"
	"github.com/mejango/croptop/internal/visual"
)

func TestSearchContract(t *testing.T) {
	b, err := os.ReadFile("../../testdata/search.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Content, Query string
		Match          bool
	}
	if err = json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		d := searchDocument{body: readerText(c.Content)}
		if _, ok := d.find(searchTerms(c.Query)); ok != c.Match {
			t.Errorf("%q in %q = %v", c.Query, d.body, ok)
		}
	}
}

func TestLibrarySearch(t *testing.T) {
	s, _ := feedTestServer(t)
	mux := http.NewServeMux()
	s.routesAPI(mux)
	get := func(path string, out any) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/v0/search?"+path, nil))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	query := func(path string, want int) searchResponse {
		t.Helper()
		var got searchResponse
		get(path, &got)
		if got.Total != want {
			t.Fatalf("%s: %#v", path, got)
		}
		return got
	}
	if err := s.Store.SaveSite(&store.Site{ID: "a", Name: "Mine"}); err != nil {
		t.Fatal(err)
	}
	save := func(p store.Post) {
		t.Helper()
		if err := s.Store.SavePost("a", &p); err != nil {
			t.Fatal(err)
		}
	}
	save(store.Post{ID: "one", Title: "Moon", Content: "Private words", Attachments: []string{"shot.png"}})
	save(store.Post{ID: "page", ArticleType: 1, Title: "Moon"})
	save(store.Post{ID: "two", Tags: map[string]string{"Moon": "moon"}, Content: strings.Repeat("星", 420) + " bright"})
	f := follow.Entry{IPNS: "k51test"}
	saveFeedFollowing(t, s, f, "Other", render.PublicPost{ID: "one", Content: "The moon shines"})
	var images []feedItem
	get("scope=owned&images=1", &images)
	if len(images) != 1 || images[0].ID != "one" || images[0].Content != "" || images[0].Summary != "" {
		t.Fatal(images)
	}
	got := query("scope=all&q=moon&limit=1", 3)
	if len(got.Items) != 1 || got.Items[0].SiteID != "a" || got.Items[0].Content != "" || got.Items[0].Match != "Title" {
		t.Fatal(got)
	}
	if x := query("scope=owned&site=a&q=moon+bright", 1); !strings.Contains(x.Items[0].Summary, "bright") {
		t.Fatal(x)
	}
	query("scope=owned&site=b&q=moon", 0)
	query("scope=following&q=private", 0)
	var item feedItem
	get("scope=following&site=k51test&post=one", &item)
	if item.Content != "The moon shines" {
		t.Fatal(item)
	}
	save(store.Post{ID: "one", Title: "Sun"})
	query("scope=owned&q=moon", 1)
	if err := s.Store.DeletePost("a", "two"); err != nil {
		t.Fatal(err)
	}
	query("scope=owned&q=moon", 0)
	saveFeedFollowing(t, s, f, "Other",
		render.PublicPost{ID: "one", Content: "The moon shines", Attachments: []string{"front.jpg", "lunar.jpg"}, ImageText: "moon", ImageMatches: []render.ImageMatch{{Filename: "lunar.jpg", Text: "moon"}}},
		render.PublicPost{ID: "two", Title: "Pier", Attachments: []string{"cover.png", "detail.jpg", "../bad.png", "bad.js"}, ImageMatches: []render.ImageMatch{
			{Filename: "../bad.png", Topics: []string{"moon"}},
			{Filename: "bad.js", Topics: []string{"moon"}},
			{Filename: "absent.png", Topics: []string{"moon"}},
			{Filename: "detail.jpg", Topics: []string{"moon"}},
		}, ImageTopics: []string{"moon", "water"}, Created: 1},
		render.PublicPost{ID: "three", Attachments: []string{"clip.mov", "sign.jpg"}, ImageText: "Moon\nFestival", Created: 2})
	hits := query("scope=following&site=k51test&q=moon", 3).Items
	if hits[0].Hero != "lunar.jpg" || hits[1].Hero != "detail.jpg" || hits[2].Hero != "sign.jpg" {
		t.Fatal(hits)
	}
	if hits[0].Match != "Post" || hits[1].Match != "Image topic" || hits[2].Match != "Text in image" || hits[2].Summary != "Moon Festival" {
		t.Fatal(hits)
	}
	if x := query("scope=all&q=pier+water", 1); x.Items[0].Match != "Image topic" {
		t.Fatal(x)
	}
	query("scope=following&q=%22moon+festival%22", 1)
	query("scope=following&q=festival&ask=1", 0)
	query("scope=following&q=water&ask=1", 0)
	query("scope=owned&q=festival", 0)
	saveFeedFollowing(t, s, f, "Other", render.PublicPost{ID: "one", Content: "Another post"})
	query("scope=following&q=moon", 0)
	if err := os.RemoveAll(s.Follow.SiteDir(f.IPNS)); err != nil {
		t.Fatal(err)
	}
	if !query("scope=all&q=sun", 1).Incomplete {
		t.Fatal("missing cache was silent")
	}
	var legacy map[string]any
	get("q=sun", &legacy)
	if legacy["articles"] == nil || legacy["items"] != nil {
		t.Fatal(legacy)
	}
}

func BenchmarkLibrarySearch(b *testing.B) {
	s := &Server{Store: &store.Store{Root: b.TempDir()}}
	if err := s.Store.SaveSite(&store.Site{ID: "a", Name: "A"}); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 1000; i++ {
		if err := s.Store.SavePost("a", &store.Post{ID: strconv.Itoa(i), Content: strings.Repeat("Looking at the Moon. ", 50)}); err != nil {
			b.Fatal(err)
		}
	}
	req := httptest.NewRequest("GET", "/v0/search?scope=owned&q=moon", nil)
	s.search(httptest.NewRecorder(), req)
	for b.Loop() {
		s.search(httptest.NewRecorder(), req)
	}
}

func TestQuestionPassages(t *testing.T) {
	b, err := os.ReadFile("../../testdata/ask.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Content, Query, Expected string }
	if err = json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		d := searchDocument{body: readerText(c.Content)}
		h, ok := d.passage(keywords(c.Query))
		if ok != (c.Expected != "") || !strings.Contains(h.Summary, c.Expected) {
			t.Errorf("question %q returned %q", c.Query, h.Summary)
		}
	}
}

func TestQuestionScopeAndChangedSource(t *testing.T) {
	s, _ := feedTestServer(t)
	mux := http.NewServeMux()
	s.routesAPI(mux)
	fetch := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/v0/search?"+path, nil))
		return w
	}
	if err := s.Store.SaveSite(&store.Site{ID: "a", Name: "Mine"}); err != nil {
		t.Fatal(err)
	}
	save := func(text string) {
		if err := s.Store.SavePost("a", &store.Post{ID: "one", Content: text}); err != nil {
			t.Fatal(err)
		}
	}
	save("The lighthouse illuminates the harbor.")
	saveFeedFollowing(t, s, follow.Entry{IPNS: "k51test"}, "Other", render.PublicPost{ID: "one", Content: "The lighthouse illuminates the cliff."})
	ask := func(scope string, n int) searchResponse {
		w := fetch("ask=1&q=what+does+the+lighthouse+illuminate&scope=" + scope)
		var result searchResponse
		if json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Total != n {
			t.Fatal(w.Body.String())
		}
		return result
	}
	ask("all", 2)
	result := ask("owned", 1)
	hit := result.Items[0]
	if hit.Snapshot == "" || !strings.Contains(hit.Summary, "harbor") {
		t.Fatal(hit)
	}
	path := "scope=owned&site=a&post=one&snapshot=" + hit.Snapshot
	if fetch(path).Code != 200 {
		t.Fatal("snapshot unavailable")
	}
	save("Another subject")
	if fetch(path).Code != 409 {
		t.Fatal("stale citation")
	}
	ask("owned", 0)
	ask("following", 1)
}

func TestImageSearchOverrides(t *testing.T) {
	s, _ := feedTestServer(t)
	mux := http.NewServeMux()
	s.routesAPI(mux)
	if err := s.Store.SaveSite(&store.Site{ID: "A", Name: "Mine"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.SavePost("A", &store.Post{ID: "B", Title: "Moon", Attachments: []string{"a.png"}}); err != nil {
		t.Fatal(err)
	}
	dir := s.Store.PostDir("A", "B")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "a.png")
	if err := os.WriteFile(file, []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	const path = "/v0/planets/my/A/articles/B"
	request := func(method, url, value string, code int) string {
		t.Helper()
		var body bytes.Buffer
		m := multipart.NewWriter(&body)
		if value != "" {
			if err := m.WriteField("imageSearchOverrides", value); err != nil {
				t.Fatal(err)
			}
		}
		if err := m.Close(); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, url, &body)
		r.Header.Set("Content-Type", m.FormDataContentType())
		r.Header.Set(ConsoleHeader, "1")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %d: %s", url, w.Code, w.Body)
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, w.Body.Bytes()); err != nil {
			t.Fatal(err)
		}
		return compact.String()
	}
	edit := `{"a.png":{"digest":"` + render.SearchImageDigest(file) + `","labels":["fruit"],"text":"orange"}}`
	save := func(value string, code int) { request("POST", path+"?render=skip", value, code) }
	save(edit, 200)
	save("", 200)
	for _, invalid := range []string{"null", strings.Replace(edit, "a.png", "b.png", 1), strings.Replace(edit, "orange", strings.Repeat("x", 65537), 1), strings.Replace(edit, `,"text":"orange"`, "", 1), strings.Replace(edit, "fruit", "", 1)} {
		save(invalid, 400)
	}
	for _, url := range []string{path, "/v0/search?scope=owned&images=1"} {
		if got := request("GET", url, "", 200); !strings.Contains(got, edit) {
			t.Error(got)
		}
	}
	for _, url := range []string{"/v0/planets/my/A/articles", "/v0/search?scope=owned&q=Moon"} {
		if got := request("GET", url, "", 200); strings.Contains(got, "imageSearchOverrides") {
			t.Error(got)
		}
	}
	checkReset := func() {
		t.Helper()
		if got := request("GET", path, "", 200); strings.Contains(got, "imageSearchOverrides") {
			t.Error(got)
		}
	}
	save(strings.Replace(edit, `["fruit"]`, `[]`, 1), 200)
	if got := request("GET", path, "", 200); !strings.Contains(got, `"labels":[]`) {
		t.Error(got)
	}
	save("{}", 200)
	checkReset()
	save(edit, 200)
	if err := os.WriteFile(file, []byte("two"), 0600); err != nil {
		t.Fatal(err)
	}
	save(edit, 400)
	request("DELETE", path+"/attachments/a.png?render=skip", "", 200)
	checkReset()
}

func TestVisualSearchHit(t *testing.T) {
	d := searchDocument{item: feedItem{ID: "A", Title: "Fruit", Attachments: []string{"a.jpg", "b.jpg"}, Preview: true}}
	m := visual.Match{Filename: "b.jpg", Score: 0.1}
	index := map[string]store.ImageSearchOverride{"b.jpg": {Digest: "current", Text: "Mandarin"}}
	analysis := func(_, _, name string) (store.ImageSearchOverride, bool) { a, ok := index[name]; return a, ok }
	hit, ok := d.withVisual([]string{"orange"}, m, analysis)
	if !ok || hit.Match != "Related image" || hit.Hero != "b.jpg" || hit.Preview || hit.score >= -1 {
		t.Fatal(hit)
	}
	hit, ok = d.withVisual([]string{"fruit"}, m, analysis)
	if !ok || hit.Match != "Title" || hit.Hero != "b.jpg" || !hit.VisualMatch || hit.score <= 0 {
		t.Fatal(hit)
	}
	d.item.imageEdits = store.ImageSearchOverrides{"b.jpg": {Digest: "current"}}
	for _, term := range []string{"orange", "mandarin"} {
		if _, ok = d.withVisual([]string{term}, m, analysis); ok {
			t.Fatal("ignored blank correction", term)
		}
	}
	d.item.imageEdits["b.jpg"] = store.ImageSearchOverride{Digest: "current", Labels: []string{"citrus"}}
	if _, ok = d.withVisual([]string{"citrus"}, m, analysis); !ok {
		t.Fatal("missing corrected topic")
	}
	delete(d.item.imageEdits, "b.jpg")
	if hit, ok = d.withVisual([]string{"mandarin"}, m, analysis); !ok || hit.Match != "Text in image" {
		t.Fatal("reset", hit)
	}
	index["a.jpg"] = store.ImageSearchOverride{Digest: "other", Labels: []string{"orange"}}
	hit, ok = d.withVisual([]string{"orange"}, m, analysis)
	if !ok || hit.Match != "Image topic" || hit.Hero != "a.jpg" {
		t.Fatal(hit)
	}
	m.Filename = "gone.jpg"
	if _, ok = d.withVisual([]string{"pear"}, m, analysis); ok {
		t.Fatal("matched removed file")
	}
}
