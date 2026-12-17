package publish

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/siteidentity"
	"github.com/mejango/croptop/internal/store"
)

type moveNode struct {
	ipfs.Engine
	keys    *ipfs.Keystore
	files   map[string][]byte
	records map[string]*ipfs.Record
	pushes  int
}

func (n *moveNode) Keystore() *ipfs.Keystore { return n.keys }
func (n *moveNode) NetworkRecord(_ context.Context, name string) (*ipfs.Record, error) {
	return n.records[name], nil
}
func (n *moveNode) Get(_ context.Context, path, dest string) error {
	if n.files[path] == nil {
		return os.ErrNotExist
	}
	return os.WriteFile(dest, n.files[path], 0600)
}
func (n *moveNode) AddDir(_ context.Context, dir string) (string, error) {
	for _, path := range []string{"index.html", "planet.json", siteidentity.BindingPath, siteidentity.SuccessionPath} {
		data, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			return "", err
		}
		name := "/ipfs/final/" + path
		if prior := n.files[name]; prior != nil && !bytes.Equal(prior, data) {
			return "", errors.New("changed move on retry")
		}
		n.files[name] = data
	}
	return "final", nil
}
func (n *moveNode) NamePublish(_ context.Context, key, cid string, seq uint64) error {
	n.pushes++
	if n.pushes == 1 {
		return errors.New("lost acknowledgement")
	}
	return nil
}
func TestMoveRetryAndFinality(t *testing.T) {
	ctx := context.Background()
	n := &moveNode{keys: &ipfs.Keystore{Dir: t.TempDir()}, files: map[string][]byte{}, records: map[string]*ipfs.Record{}}
	p := &Publisher{Node: n, Store: &store.Store{Root: t.TempDir()}}
	add := func(id string) string {
		name, err := n.keys.Generate(id)
		if err != nil {
			t.Fatal(err)
		}
		binding, err := n.keys.StoredBinding(id)
		if err != nil {
			t.Fatal(err)
		}
		n.files["/ipfs/"+id+"/"+siteidentity.BindingPath] = binding
		n.records[name] = &ipfs.Record{Value: "/ipfs/" + id, Sequence: 2}
		site := &store.Site{ID: id, Name: id, IPNS: name, LastPublishedCID: &id, IPNSSequence: 2}
		if err = p.Store.SaveSite(site); err != nil {
			t.Fatal(err)
		}
		return name
	}
	from := add(fixtureID)
	to := add("00000000-0000-4000-8000-000000000002")
	other := add("00000000-0000-4000-8000-000000000003")
	for _, in := range []struct {
		src, dst string
		backed   bool
	}{{from, to, false}, {from, from, true}, {other, to, true}, {from, "unknown", true}} {
		if _, err := p.Move(ctx, fixtureID, in.src, in.dst, in.backed); err == nil {
			t.Fatal("accepted invalid move")
		}
	}
	n.records[to].Value = "/ipfs/elsewhere"
	if _, err := p.Move(ctx, fixtureID, from, to, true); !errors.Is(err, ErrPublishedElsewhere) || p.moveLocked(fixtureID) {
		t.Fatalf("stale destination: %v", err)
	}
	n.records[to].Value = "/ipfs/00000000-0000-4000-8000-000000000002"
	if _, err := p.Move(ctx, fixtureID, from, to, true); err == nil || n.pushes != 1 || !p.moveLocked(fixtureID) {
		t.Fatalf("move not frozen: %v", err)
	}
	if _, err := p.Move(ctx, fixtureID, from, other, true); err == nil {
		t.Fatal("allowed new destination")
	}
	if _, err := p.Publish(ctx, fixtureID, true); err == nil {
		t.Fatal("allowed overwrite")
	}
	for range 2 {
		res, err := p.Move(ctx, fixtureID, from, to, true)
		if err != nil || res.CID != "final" || res.Sequence != 3 || n.pushes != 2 {
			t.Fatalf("retry %+v: %v", res, err)
		}
	}
	final := "/ipfs/final/"
	move, err := siteidentity.VerifySuccession(from, n.files[final+siteidentity.BindingPath], n.files[final+siteidentity.SuccessionPath])
	if err != nil || move.To != to || !bytes.Contains(n.files[final+"index.html"], []byte(to)) {
		t.Fatalf("incorrect move: %v", err)
	}
}

type failMoveAnnounce struct{ *noPeers }

func (n failMoveAnnounce) NamePublish(context.Context, string, string, uint64) error {
	return errors.New("network unavailable")
}

func TestMoveHosted(t *testing.T) {
	ctx := context.Background()
	r := newChangesRig(t)
	const id = "00000000-0000-4000-8000-000000000002"
	if err := os.CopyFS(r.store.SiteDir(id), os.DirFS("../store/testdata/site")); err != nil {
		t.Fatal(err)
	}
	dest, err := r.store.Site(id)
	if err != nil {
		t.Fatal(err)
	}
	dest.ID = id
	enableHosting(t, dest)
	SetHost(dest, r.srv.URL)
	dest.LastPublishedCID = nil
	dest.IPNSSequence = 0
	dest.IPNS, err = r.laptop.Keystore().Generate(id)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.store.SaveSite(dest); err != nil {
		t.Fatal(err)
	}
	first, err := r.p.Publish(ctx, id, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.p.Push(ctx, dest, first.CID, first.Sequence); err != nil {
		t.Fatal(err)
	}
	r.p.Node = failMoveAnnounce{r.laptop}
	if _, err := r.p.Move(ctx, fixtureID, r.ipns, dest.IPNS, true); err == nil || !strings.Contains(err.Error(), "network unavailable") {
		t.Fatalf("expected pending move after host commit: %v", err)
	}
	r.p.Node = r.laptop
	res, err := r.p.Move(ctx, fixtureID, r.ipns, dest.IPNS, true)
	if err != nil {
		t.Fatal(err)
	}
	head, err := r.entry()
	if err != nil || head.CID != res.CID || head.Sequence != res.Sequence {
		t.Fatalf("host head: %+v %v", head, err)
	}

	resp, err := http.Get(r.srv.URL + "/routing/v1/ipns/" + r.ipns)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	hosted := r.verifyCoSigned(t, raw)
	if announced := r.verifyCoSigned(t, r.laptop.Record(fixtureID)); announced != hosted {
		t.Fatal("move head mismatch")
	}
	if err = r.p.Keepalive(ctx, fixtureID); err != nil {
		t.Fatal(err)
	}
	if renewed := r.verifyCoSigned(t, r.laptop.Record(fixtureID)); renewed != hosted {
		t.Fatal("renewal changed move head")
	}
}
