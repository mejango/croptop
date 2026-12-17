package server

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"

	"github.com/mejango/croptop/internal/config"
	"github.com/mejango/croptop/internal/follow"
	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/internal/store"
	"github.com/mejango/croptop/web"
)

// Exercise console, request guards and the actual scoped API together.
func TestConsoleLibraryBrowser(t *testing.T) {
	if os.Getenv("PLAYWRIGHT_MODULE") == "" {
		t.Skip("set PLAYWRIGHT_MODULE to run Chromium")
	}
	s, _ := feedTestServer(t)
	s.Cfg = &config.Config{}
	s.UI = web.FS
	s.Templates = os.DirFS("../../templates/croptop")
	const id = "11111111-1111-1111-1111-111111111111"
	const post = "22222222-2222-2222-2222-222222222222"
	if err := s.Store.SaveSite(&store.Site{ID: id, Name: "Journal", IPNS: "k51test"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.SavePost(id, &store.Post{ID: post, Title: "Harbor", Content: "The lighthouse illuminates the harbor."}); err != nil {
		t.Fatal(err)
	}
	saveFeedFollowing(t, s, follow.Entry{IPNS: "k51photo"}, "Photos",
		render.PublicPost{ID: post, ImageTopics: []string{"lighthouse"}, ImageText: "The lighthouse illuminates the harbor."})
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	cmd := exec.Command("node", "testdata/search.mjs", server.URL, id, post)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
