package visual

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/internal/store"
)

func fixture(t *testing.T, data []byte) (*store.Store, string) {
	t.Helper()
	st := &store.Store{Root: t.TempDir()}
	if err := st.SaveSite(&store.Site{ID: "site", Name: "local"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"post", "copy"} {
		if err := st.SavePost("site", &store.Post{ID: id, Attachments: []string{"photo.png"}}); err != nil {
			t.Fatal(err)
		}
		dir := st.PostDir("site", id)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "photo.png"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return st, render.SearchImageDigest(filepath.Join(st.PostDir("site", "post"), "photo.png"))
}
func TestScanEditsAndReplacement(t *testing.T) {
	st, digest := fixture(t, []byte("same bytes"))
	cache := t.TempDir()
	v := make([]float32, 768)
	v[0] = 1
	b, _ := json.Marshal(analysis{Labels: []string{"orange"}, Vector: v})
	if err := os.WriteFile(filepath.Join(cache, render.VisualPrefix+digest), b, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "vision2-"+digest), []byte(`{"labels":["Orange","drawing"],"text":"Hello"}`), 0600); err != nil {
		t.Fatal(err)
	}
	p, _ := st.Post("site", "post")
	p.ImageSearchOverrides = store.ImageSearchOverrides{"photo.png": {Digest: digest}}
	if err := st.SavePost("site", p); err != nil {
		t.Fatal(err)
	}
	idx := &Index{rows: map[key]entry{}}
	w := &worker{cache: cache}
	idx.scan(t.Context(), st, w)
	if idx.Status() != "" {
		t.Fatal(idx.Status())
	}
	if hits := idx.rank("site", v); len(hits) != 1 || hits[0].Post != "copy" {
		t.Fatal(hits)
	}
	if hits := idx.rank("another", v); len(hits) != 0 {
		t.Fatal(hits)
	}
	if a, ok := idx.Analysis("site", "post", "photo.png"); !ok || a.Text != "Hello" || !slices.Equal(a.Labels, []string{"orange", "drawing"}) {
		t.Fatal(a)
	}
	rev := idx.Revision()
	idx.scan(t.Context(), st, w)
	if idx.Revision() != rev {
		t.Fatal("unchanged scan notified clients")
	}
	if err := os.WriteFile(filepath.Join(cache, render.VisionPrefix+digest), []byte(`{"text":"Late arriving OCR"}`), 0600); err != nil {
		t.Fatal(err)
	}
	idx.scan(t.Context(), st, w)
	if a, _ := idx.Analysis("site", "post", "photo.png"); a.Text != "Late arriving OCR" {
		t.Fatal("missed changed Vision file")
	}
	p.ImageSearchOverrides = nil
	if err := st.SavePost("site", p); err != nil {
		t.Fatal(err)
	}
	idx.scan(t.Context(), st, w)
	if len(idx.rank("", v)) != 2 || idx.Revision() == rev {
		t.Fatal("reset should restore vector")
	}
	if err := st.DeletePost("site", "copy"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(st.PostDir("site", "post"), "photo.png"), []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	idx.scan(t.Context(), st, w)
	if len(idx.rank("", v)) != 0 {
		t.Fatal("stale vectors")
	}
}

func TestColorsAndWeakMatches(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for x := 0; x < 20; x++ {
		for y := 0; y < 20; y++ {
			img.Set(x, y, color.RGBA{255, 123, 12, 255})
		}
	}
	if got := labels(img, []float32{1}, []topic{{"weak", []float32{0.09}}, {"computer code", []float32{0.11}}, {"screenshot", []float32{0.095}}}); !slices.Equal(got, []string{"orange"}) {
		t.Fatal(got)
	}
	i := &Index{rows: map[key]entry{{"a", "p", "n"}: {vector: []float32{.04}}}}
	for j := range 25 {
		i.rows[key{"a", string(rune('A' + j)), "file"}] = entry{vector: []float32{.070}}
	}
	i.rows[key{"a", "noise", "file"}] = entry{vector: []float32{.092}}
	if len(i.rank("a", []float32{1})) != 0 {
		t.Fatal("weak nearest neighbour")
	}
}

// On CI the native runners fetch pinned files once. A local run can use
// CT_TEST_MODELS pointing to the previously verified assets directory.
func TestDesktopIndex(t *testing.T) {
	dir := os.Getenv("CT_TEST_MODELS")
	if dir == "" {
		t.Skip("set CT_TEST_MODELS to run desktop integration")
	}
	t.Setenv("CROPTOP_IMAGE_CACHE", "")
	var data []byte
	path := os.Getenv("CT_TEST_ORANGE")
	if path != "" {
		var err error
		data, err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		var buf bytes.Buffer
		img := image.NewRGBA(image.Rect(0, 0, 96, 96))
		for y := range 96 {
			for x := range 96 {
				img.Set(x, y, color.RGBA{255, 120, 0, 255})
			}
		}
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		data = buf.Bytes()
	}
	st, _ := fixture(t, data)
	cache := t.TempDir()
	idx := &Index{rows: map[key]entry{}, refresh: make(chan struct{}, 1)}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	done := make(chan struct{})
	go func() { defer close(done); idx.run(ctx, st, cache, dir) }()
	defer func() { cancel(); <-done }()
	for idx.Revision() < 2 || idx.Status() != "" {
		if ctx.Err() != nil {
			t.Fatal(ctx.Err(), idx.Status())
		}
		time.Sleep(50 * time.Millisecond)
	}
	a, ok := idx.Analysis("site", "post", "photo.png")
	t.Log("automatic topics", a.Labels)
	if !ok || !slices.Contains(a.Labels, "orange") {
		t.Fatal("missing orange")
	}
	if path != "" {
		for _, label := range []string{"illustration", "cartoon"} {
			if !slices.Contains(a.Labels, label) {
				t.Fatal("missing", label)
			}
		}
		for _, query := range []string{"orange", "cartoon orange", "laranja", "naranja", "a cartoon fruit wearing glasses", "pineapple"} {
			hits := idx.Matches(ctx, "site", query)
			t.Log(query, hits)
			if (query == "pineapple") != (len(hits) == 0) {
				t.Fatal(query)
			}
		}
	}
}

// Exercise the complete query path against the repository's CC0 photo set.
// These are retrieval checks, not a requirement that one label fit every photo.
func TestWelcomePhotoSearch(t *testing.T) {
	dir := os.Getenv("CT_TEST_MODELS")
	if dir == "" {
		t.Skip("set CT_TEST_MODELS to run the native image search benchmark")
	}
	lib, err := acquire(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	enc, err := newEncoder(lib, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.close()
	idx := &Index{encoder: enc, rows: map[key]entry{}}
	paths, err := filepath.Glob("../../examples/croptop-welcome/photo/*.jpg")
	if err != nil || len(paths) < 13 {
		t.Fatal("missing welcome photos", err)
	}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		vec, err := enc.image(img)
		if err != nil {
			t.Fatal(err)
		}
		idx.rows[key{"welcome", filepath.Base(p), filepath.Base(p)}] = entry{vector: vec}
	}
	samples := map[string][]string{
		"network.jpg":    {"bridge", "ponte", "puente", "bridge over water"},
		"video.jpg":      {"dog", "cachorro", "perro", "trotting dog"},
		"start.jpg":      {"temple", "templo", "doorway", "entrada"},
		"bots.jpg":       {"flowers", "flores", "bouquet", "flower arrangement"},
		"writing.jpg":    {"moon", "lua", "luna", "lunar craters"},
		"film.jpg":       {"bird", "pássaro", "pájaro", "flying bird"},
		"faq.jpg":        {"stairs", "escadas", "escaleras", "stone staircase"},
		"documents.jpg":  {"street", "rua", "calle", "city street"},
		"music.jpg":      {"dancer", "bailarino", "bailarín"},
		"allowances.jpg": {"clothes shop", "loja de roupas", "tienda de ropa"},
	}
	matched, total := 0, 0
	for file, queries := range samples {
		for _, q := range queries {
			hits := idx.Matches(t.Context(), "welcome", q)
			total++
			if slices.ContainsFunc(hits[:min(3, len(hits))], func(m Match) bool { return m.Post == file }) {
				matched++
			}
		}
	}
	t.Logf("target in top three for %d of %d queries", matched, total)
	if matched < 25 {
		t.Error("multilingual retrieval regression")
	}
	unrelated := []string{"pineapple", "horse", "elephant", "asldkjadas", "spaceship", "basketball", "helicopter", "tiger", "giraffe", "strawberry", "airplane", "submarine", "octopus", "football", "cheese", "volcano"}
	var falseHits []string
	for _, q := range unrelated {
		if len(idx.Matches(t.Context(), "welcome", q)) != 0 {
			falseHits = append(falseHits, q)
		}
	}
	t.Logf("unrelated queries with results %d of %d", len(falseHits), len(unrelated))
	if len(falseHits) > 1 {
		t.Errorf("unrelated hits %v", falseHits)
	}
}
