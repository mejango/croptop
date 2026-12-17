package render

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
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
	check := func(match bool) {
		t.Helper()
		if err := r.Render(t.Context(), fixtureID); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(s.PublicDir(fixtureID), "planet.json"))
		if err != nil {
			t.Fatal(err)
		}
		for token, want := range map[string]bool{"imageTopics": match, "sunflower": match, "imageText": match, "garden sign": match, "hidden-value": false, "unrelated": false} {
			if bytes.Contains(data, []byte(token)) != want {
				t.Errorf("expected %q present = %t", token, want)
			}
		}
	}
	write(filepath.Join(r.ImageCache, fmt.Sprintf("vision2-%x", sha256.Sum256([]byte("other")))), `{"labels":["unrelated"],"text":"unrelated"}`)
	check(true)
	write(photo, "replacement")
	check(false)
	write(photo, "example")
	r.ImageCache = ""
	check(false)
}
