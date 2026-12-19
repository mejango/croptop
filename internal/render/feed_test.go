package render

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFeedAndSearchPreserveArchive(t *testing.T) {
	dir := t.TempDir()
	const module = "export default () => {}"
	const inline = `<script type="croptop/preview">` + module + `</script>`
	content := strings.Repeat("🌱", 210) + inline + `<img alt="garden" src="data:image/jpeg;base64,` + strings.Repeat("YQ==", 5000) + `">after`
	posts := []PublicPost{{ID: "second", Content: content, ContentRendered: content, ImageText: "poster", ImageTopics: []string{"tree"}}, {ID: "first", Content: "older"}}
	site := map[string]any{"articles": posts, "name": "test"}
	if err := writeFeed(dir, site, posts); err != nil {
		t.Fatal(err)
	}
	read := func(name string, target any) {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if len(data) > 4000 {
			t.Fatalf("%s contains embedded media", name)
		}
		if err = json.Unmarshal(data, target); err != nil {
			t.Fatal(err)
		}
	}
	var feed struct {
		Name, SearchVersion string
		Articles            []struct{ ID, Content, ContentRendered, PreviewDigest, ImageText string }
	}
	var search struct {
		Version   string
		Documents map[string]searchDocument
	}
	read(FeedFile, &feed)
	read(SearchFile, &search)
	if feed.Name != "test" || feed.SearchVersion == "" || feed.SearchVersion != search.Version || len(feed.Articles) != 2 {
		t.Fatal("missing or mismatched feed")
	}
	card := feed.Articles[0]
	if card.ID != "second" || card.Content != strings.Repeat("🌱", 200) || card.ContentRendered != "" || card.ImageText != "" || card.PreviewDigest != fmt.Sprintf("%x", sha256.Sum256([]byte(module))) {
		t.Fatal("unexpected preview")
	}
	doc := search.Documents["second"]
	if doc.ImageText != "poster" || !strings.Contains(doc.Content, "garden") || !strings.HasSuffix(doc.Content, "after") || strings.Contains(doc.Content, module) {
		t.Fatal("invalid search document")
	}
	if posts[0].Content != content || posts[0].ContentRendered != content || posts[0].ImageText != "poster" || site["searchVersion"] != nil {
		t.Fatal("archive was mutated")
	}
}
