package render

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/mejango/croptop/internal/store"
)

func TestImagePublication(t *testing.T) {
	r, s := fixtureRenderer(t)
	r.ImageCache = t.TempDir()
	posts, err := s.Posts(fixtureID)
	if err != nil {
		t.Fatal(err)
	}
	p := posts[0]
	p.Attachments = []string{"photo.png"}
	if err := s.SavePost(fixtureID, p); err != nil {
		t.Fatal(err)
	}
	dir := s.PostDir(fixtureID, p.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, data string) {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	photo := filepath.Join(dir, "photo.png")
	write(photo, "example")
	write(filepath.Join(r.ImageCache, fmt.Sprintf("vision2-%x", sha256.Sum256([]byte("example")))), `{"labels":["sunflower"],"text":"garden sign","other":"hidden-value"}`)
	write(filepath.Join(r.ImageCache, VisualPrefix+SearchImageDigest(photo)), `{"labels":["illustration"],"text":"secondary-ocr","vector":[0.6789123]}`)
	check := func(match bool, corrected bool) {
		t.Helper()
		if err := r.Render(t.Context(), fixtureID); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(s.PublicDir(fixtureID), "planet.json"))
		if err != nil {
			t.Fatal(err)
		}
		for token, want := range map[string]bool{
			"imageTopics": match || corrected, "imageText": match || corrected,
			"sunflower": match, "garden sign": match, "amended": corrected, "orange": corrected,
			"illustration": match, "secondary-ocr": false, "0.6789123": false, "hidden-value": false, "unrelated": false, "imageSearchOverrides": false,
		} {
			if bytes.Contains(data, []byte(token)) != want {
				t.Errorf("expected %q present = %t", token, want)
			}
		}
	}
	write(filepath.Join(r.ImageCache, fmt.Sprintf("vision2-%x", sha256.Sum256([]byte("other")))), `{"labels":["unrelated"],"text":"unrelated"}`)
	check(true, false)
	digest := SearchImageDigest(photo)
	setEdit := func(text string, labels []string) {
		t.Helper()
		p.ImageSearchOverrides = store.ImageSearchOverrides{"photo.png": {Digest: digest, Text: text, Labels: labels}}
		if err := s.SavePost(fixtureID, p); err != nil {
			t.Fatal(err)
		}
	}
	setEdit("", []string{})
	check(false, false)
	setEdit("amended", []string{"orange"})
	check(false, true)
	write(photo, "replacement")
	check(false, false)
	write(photo, "example")
	r.ImageCache = ""
	check(false, true)
	p.ImageSearchOverrides = nil
	if err := s.SavePost(fixtureID, p); err != nil {
		t.Fatal(err)
	}
	check(false, false)
}

func TestImagePublicationAttribution(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	for name, metadata := range map[string]string{
		"cover.png":  `{"labels":["river"],"text":"first"}`,
		"detail.jpg": `{"labels":["river","bridge"],"text":"second"}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		key := fmt.Sprintf("vision2-%x", sha256.Sum256([]byte(name)))
		if err := os.WriteFile(filepath.Join(cache, key), []byte(metadata), 0600); err != nil {
			t.Fatal(err)
		}
	}
	hero := "cover.png"
	for _, tc := range []struct {
		files    []string
		expected int
	}{
		{[]string{"cover.png"}, 0},
		{[]string{"detail.jpg"}, 1},
		{[]string{"cover.png", "detail.jpg"}, 2},
	} {
		p := PublicPost{Attachments: tc.files, HeroImageFilename: &hero}
		imageCache(cache).add(&p, nil, dir, dir)
		if len(p.ImageMatches) != tc.expected {
			t.Fatalf("%v: %+v", tc.files, p.ImageMatches)
		}
		if tc.expected > 0 {
			m := p.ImageMatches[tc.expected-1]
			if m.Filename != "detail.jpg" || m.Text != "second" || m.Topics[len(m.Topics)-1] != "bridge" {
				t.Fatalf("%v: %+v", tc.files, m)
			}
		}
	}
}
