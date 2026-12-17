package render

import (
	"context"
	"os"
	"os/exec"
	"testing"
)

func TestPublishedSearchBrowser(t *testing.T) {
	if os.Getenv("PLAYWRIGHT_MODULE") == "" {
		t.Skip("set PLAYWRIGHT_MODULE to run Chromium")
	}
	r, s := fixtureRenderer(t)
	if err := r.Render(context.Background(), fixtureID); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", "testdata/search.mjs", s.PublicDir(fixtureID))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
}
