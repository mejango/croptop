package publish

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/mejango/croptop/internal/siteidentity"
	"github.com/mejango/croptop/internal/store"
)

func TestOwnerBindingCannotBeStrippedOrRegenerated(t *testing.T) {
	node := offlineNode(t)
	ks := node.Keystore()
	name, err := ks.Generate(fixtureID)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := ks.Binding(fixtureID)
	if err != nil {
		t.Fatal(err)
	}
	paired, err := ks.ExportPEM(fixtureID)
	if err != nil {
		t.Fatal(err)
	}
	ed, _ := pem.Decode(paired)
	if ed == nil {
		t.Fatal("missing private key")
	}
	if err := importKey(ks, "legacy", pem.EncodeToMemory(ed)); err != nil {
		t.Fatal(err)
	}
	site := &store.Site{ID: "legacy", IPNS: name}
	setRaw(site, "name", "fixture")
	p := Publisher{Node: node}
	dir := writeSite(t, map[string]string{siteidentity.BindingPath: string(binding)})
	if _, err := p.checkOwner(site.ID, name, dir, site); err == nil {
		t.Fatal("accepted a single-key restore of a bound site")
	}
	rememberBinding(site, binding)
	if _, err := p.checkOwner(fixtureID, name, t.TempDir(), site); err == nil {
		t.Fatal("accepted stripped binding after publication")
	}
	if _, err := ks.EnsureSite(site, t.TempDir()); err == nil {
		t.Fatal("replaced a missing key after publication")
	}
	if err := ks.RestoreSite(site, t.TempDir(), pem.EncodeToMemory(ed)); err == nil {
		t.Fatal("restored single key despite saved pin")
	}
	if raw, err := ks.StoredBinding(site.ID); err != nil || len(raw) != 0 {
		t.Fatal("generated a replacement key")
	}
	if _, err := p.checkOwner(fixtureID, name, dir, site); err != nil {
		t.Fatal(err)
	}
}

func TestGatewayPreservesMoveWithoutPlanetJSON(t *testing.T) {
	files := map[string]string{siteidentity.BindingPath: "binding", siteidentity.SuccessionPath: "succession"}
	cid, car := gatewayCAR(t, writeSite(t, files))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(car) }))
	defer srv.Close()
	dest := t.TempDir()
	if err := fetchTreeHTTP(context.Background(), srv.URL+"/", cid, dest, func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	for path, want := range files {
		got, err := os.ReadFile(filepath.Join(dest, path))
		if err != nil || string(got) != want {
			t.Fatalf("missing redirect metadata %s: %v", path, err)
		}
	}
}

func TestBoundNameClaim(t *testing.T) {
	r := newChangesRig(t)
	site, err := r.store.Site(fixtureID)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.p.Claim(context.Background(), site, "bound-name"); err != nil {
		t.Fatal(err)
	}
	entry, err := r.entry()
	if err != nil || !entry.Bound || entry.Name != "bound-name" {
		t.Fatalf("bound claim: %+v %v", entry, err)
	}
}
