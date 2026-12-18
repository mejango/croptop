package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/mejango/croptop/internal/follow"
	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/internal/store"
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
