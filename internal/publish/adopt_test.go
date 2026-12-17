package publish

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ipfs/boxo/ipld/merkledag"
	"github.com/ipfs/go-cid"
	"github.com/ipld/go-car/v2"
	"github.com/ipld/go-car/v2/storage"

	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/internal/store"
	"github.com/mejango/croptop/templates"
)

type fakeCIDs struct{}

func (fakeCIDs) FileCIDv0(ctx context.Context, p string) (string, error) {
	return "QmFAKE" + filepath.Base(p), nil
}

func TestRebuildSourceFromPublic(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "sites", fixtureID), os.DirFS("../store/testdata/site")); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{Root: root}
	const post = "0AC3B2B6-90BE-4D1B-B14F-3A549D7A9953"
	os.MkdirAll(st.PostDir(fixtureID, post), 0o755)
	os.WriteFile(filepath.Join(st.PostDir(fixtureID, post), "Screenshot 2025-11-01 at 01.28.05.png"), []byte("png"), 0o644)
	r := &render.Renderer{Store: st, Templates: templates.FS, CIDs: fakeCIDs{}}
	if err := r.Render(context.Background(), fixtureID); err != nil {
		t.Fatal(err)
	}
	origSite, _ := st.Site(fixtureID)
	origPosts, _ := st.Posts(fixtureID)

	rebuilt := &store.Store{Root: t.TempDir()}
	if err := rebuildSource(rebuilt, fixtureID, st.PublicDir(fixtureID)); err != nil {
		t.Fatal(err)
	}
	site, err := rebuilt.Site(fixtureID)
	if err != nil {
		t.Fatal(err)
	}
	if site.Name != origSite.Name || site.IPNS != origSite.IPNS || site.TemplateName != "Croptop" {
		t.Fatalf("site mismatch: %+v", site)
	}
	posts, _ := rebuilt.Posts(fixtureID)
	if len(posts) != len(origPosts) {
		t.Fatalf("%d posts, want %d", len(posts), len(origPosts))
	}
	byID := map[string]*store.Post{}
	for _, p := range posts {
		byID[p.ID] = p
	}
	for _, o := range origPosts {
		p := byID[o.ID]
		if p == nil {
			t.Fatalf("missing post %s", o.ID)
		}
		if p.Title != o.Title || p.Content != o.Content || len(p.Attachments) != len(o.Attachments) || p.Created != o.Created {
			t.Fatalf("post %s differs:\n%+v\n%+v", o.ID, p, o)
		}
		if len(p.Tags) != len(o.Tags) {
			t.Fatalf("tags differ for %s", o.ID)
		}
	}
	if _, err := os.Stat(filepath.Join(rebuilt.PostDir(fixtureID, post), "Screenshot 2025-11-01 at 01.28.05.png")); err != nil {
		t.Fatal("attachment not restored")
	}
	if p := byID[post]; p.Summary == nil || *p.Summary != "" {
		t.Fatal("summary should rebuild as empty string")
	}
	if _, err := os.Stat(filepath.Join(rebuilt.SiteDir(fixtureID), "templateSettings.json")); err != nil {
		t.Fatal("templateSettings.json not restored")
	}
}

func TestMergePosts(t *testing.T) {
	at := func(v float64) *store.AppleTime { a := store.AppleTime(v); return &a }
	local := []*store.Post{
		{ID: "a", Title: "a-local", Created: 10, Modified: at(20)},
		{ID: "b", Title: "b-local", Created: 10, Modified: at(50)},
		{ID: "c", Title: "c-local-only", Created: 10},
	}
	remote := []*store.Post{
		{ID: "a", Title: "a-remote", Created: 10, Modified: at(30)},
		{ID: "b", Title: "b-remote", Created: 10, Modified: at(40)},
		{ID: "d", Title: "d-remote-only", Created: 10},
		{ID: "e", Title: "e-deleted-here", Created: 10}, // deleted here at 100: stays deleted
	}
	merged, changed, added, updated := mergePosts(local, remote, map[string]store.AppleTime{"e": 100})
	if added != 1 || updated != 1 || len(merged) != 4 || len(changed) != 2 {
		t.Fatalf("added %d updated %d merged %d changed %d", added, updated, len(merged), len(changed))
	}
	titles := map[string]string{}
	for _, p := range merged {
		titles[p.ID] = p.Title
	}
	if titles["a"] != "a-remote" || titles["b"] != "b-local" || titles["c"] != "c-local-only" || titles["d"] != "d-remote-only" {
		t.Fatalf("bad merge: %v", titles)
	}
}

// A gateway-served tree must be enough to rebuild a site (the HTTP fallback
// adopt and sync use when no IPFS peer provides the version).
func TestFetchTreeHTTP(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "sites", fixtureID), os.DirFS("../store/testdata/site")); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{Root: root}
	const post = "0AC3B2B6-90BE-4D1B-B14F-3A549D7A9953"
	os.MkdirAll(st.PostDir(fixtureID, post), 0o755)
	os.WriteFile(filepath.Join(st.PostDir(fixtureID, post), "Screenshot 2025-11-01 at 01.28.05.png"), []byte("png"), 0o644)
	r := &render.Renderer{Store: st, Templates: templates.FS, CIDs: fakeCIDs{}}
	if err := r.Render(context.Background(), fixtureID); err != nil {
		t.Fatal(err)
	}
	rootCID, archive := gatewayCAR(t, st.PublicDir(fixtureID))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.ipld.car" {
			t.Error("missing CAR negotiation")
		}
		w.Write(archive)
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "site")
	if err := fetchTreeHTTP(context.Background(), srv.URL+"/", rootCID, dest, func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	rebuilt := &store.Store{Root: t.TempDir()}
	if err := rebuildSource(rebuilt, fixtureID, dest); err != nil {
		t.Fatal(err)
	}
	posts, _ := rebuilt.Posts(fixtureID)
	if len(posts) != 18 {
		t.Fatalf("%d posts", len(posts))
	}
	if _, err := os.Stat(filepath.Join(rebuilt.PostDir(fixtureID, post), "Screenshot 2025-11-01 at 01.28.05.png")); err != nil {
		t.Fatal("attachment not fetched over http")
	}
	if _, err := os.Stat(filepath.Join(dest, post, "nft.json.cid.txt")); err != nil {
		t.Fatal("nft cid not fetched over http")
	}
}

func gatewayCAR(t *testing.T, dir string) (string, []byte) {
	t.Helper()
	eng := offlineNode(t)
	ctx := testCtx(t)
	root, err := eng.AddDir(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	id, err := cid.Decode(root)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w, err := storage.NewWritable(&buf, []cid.Cid{id}, car.WriteAsCarV1(true))
	if err != nil {
		t.Fatal(err)
	}
	dag := merkledag.NewDAGService(eng.BlockService())
	err = merkledag.Walk(ctx, dag.GetLinks, id, func(c cid.Cid) bool {
		b, err := eng.Block(ctx, c.String())
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Put(ctx, c.KeyString(), b); err != nil {
			t.Fatal(err)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Finalize(); err != nil {
		t.Fatal(err)
	}
	return root, buf.Bytes()
}

func TestGatewayRejectsInvalidCAR(t *testing.T) {
	root, archive := gatewayCAR(t, writeSite(t, map[string]string{"planet.json": "{}"}))
	_, other := gatewayCAR(t, writeSite(t, map[string]string{"planet.json": "{\"other\":true}"}))
	archive[len(archive)-1] ^= 1
	for name, data := range map[string][]byte{"tampered block": archive, "other root": other, "plaintext": []byte("{}")} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(data) }))
			defer srv.Close()
			if err := fetchTreeHTTP(testCtx(t), srv.URL+"/", root, t.TempDir(), func() bool { return true }); err == nil {
				t.Fatal("accepted invalid CAR")
			}
		})
	}
}

func TestFetchHostedTree(t *testing.T) {
	ctx := testCtx(t)
	eng := offlineNode(t)
	const planet = `{"articles":[]}`
	root, err := eng.AddDir(ctx, writeSite(t, map[string]string{"planet.json": planet}))
	if err != nil {
		t.Fatal(err)
	}
	block, err := eng.Block(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		folder, file string
		mode         string
		ok           bool
	}{
		"valid":         {string(block), planet, store.StorageHosted, true},
		"bad file":      {string(block), "{}", store.StorageHosted, false},
		"bad directory": {"bad", planet, store.StorageHosted, false},
		"P2P only":      {string(block), planet, store.StorageP2P, false},
	} {
		t.Run(name, func(t *testing.T) {
			site := &store.Site{IPNS: "k51example"}
			if err := site.SetStorage(tc.mode); err != nil {
				t.Fatal(err)
			}
			p := &Publisher{Node: &storageFullTreeNode{get: func(context.Context, string, string) error { return errors.New("no peers") }}}
			var public, hosted int
			storageTransport(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Hostname() == root+".eth.sucks" || r.URL.Hostname() == site.IPNS+".eth.sucks" {
					if r.Header.Get("Accept") != "application/vnd.ipld.car" || r.URL.Query().Get("format") != "car" {
						t.Error("missing CAR negotiation")
					}
					public++
					return storageResponse(500, "gateway unavailable"), nil
				}
				hosted++
				if r.URL.String() == DefaultHost+"/v0/host/blocks/"+root && r.Header.Get("Accept") == "application/vnd.ipld.raw" {
					return storageResponse(200, tc.folder), nil
				}
				if r.URL.Path != "/planet.json" {
					t.Errorf("unexpected request %s", r.URL)
				}
				return storageResponse(200, tc.file), nil
			})
			dest := filepath.Join(t.TempDir(), "site")
			err := p.fetchSite(ctx, site.IPNS, root, dest, site)
			if (err == nil) != tc.ok || public == 0 || (hosted > 0) != site.HostingEnabled() {
				t.Fatalf("fetch error %v, public requests %d, hosted requests %d", err, public, hosted)
			}
			if tc.ok {
				if data, err := os.ReadFile(filepath.Join(dest, "planet.json")); err != nil || string(data) != planet {
					t.Fatalf("verified site missing: %v", err)
				}
			} else if _, err := os.Stat(dest); !os.IsNotExist(err) {
				t.Fatal("failed fetch left a partial site")
			}
		})
	}
}
