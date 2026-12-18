package render

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"testing"

	"github.com/mejango/croptop/internal/store"
)

func TestPublishedExtensionsBrowser(t *testing.T) {
	if os.Getenv("PLAYWRIGHT_MODULE") == "" {
		t.Skip("set PLAYWRIGHT_MODULE to run Chromium")
	}
	r, s := fixtureRenderer(t)
	site, err := s.Site(fixtureID)
	if err != nil {
		t.Fatal(err)
	}
	var packages []json.RawMessage
	for _, name := range []string{"announcement", "comments", "preferences"} {
		b, err := os.ReadFile("../../examples/extensions/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		packages = append(packages, b)
	}
	raw, err := json.Marshal(packages)
	if err != nil {
		t.Fatal(err)
	}
	site.Raw[store.ExtensionsKey], err = store.ExtensionSettings(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveSite(site); err != nil {
		t.Fatal(err)
	}
	if err = r.Render(context.Background(), fixtureID); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", "testdata/extensions.mjs", s.PublicDir(fixtureID))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
