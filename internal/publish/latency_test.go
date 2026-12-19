package publish

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/store"
)

type renewalProbe struct {
	ipfs.Engine
	name    string
	checked chan struct{}
}

func (n *renewalProbe) NetworkRecord(ctx context.Context, name string) (*ipfs.Record, error) {
	if name == n.name {
		close(n.checked)
	}
	return n.Engine.NetworkRecord(ctx, name)
}

func TestPublishDuringRenewal(t *testing.T) {
	p, s, _ := fakePublisher(t)
	site, err := s.Site(fixtureID)
	if err != nil {
		t.Fatal(err)
	}
	cid := "bafyOLD"
	site.LastPublishedCID = &cid
	site.IPNSSequence = 2
	if err = s.SaveSite(site); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		w.WriteHeader(http.StatusNotFound)
	}))
	defer host.Close()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	const other = "AAAA456D-904F-4EE6-8BB5-AD175C65319A"
	site.ID = other
	site.IPNS, err = p.Node.Keystore().Generate(other)
	if err != nil {
		t.Fatal(err)
	}
	SetHost(site, host.URL)
	if err = s.SaveSite(site); err != nil {
		t.Fatal(err)
	}
	probe := &renewalProbe{p.Node, site.IPNS, make(chan struct{})}
	p.Node = probe
	renewed := make(chan error, 1)
	go func() { renewed <- p.Keepalive(t.Context(), other) }()
	select {
	case <-entered:
	case err := <-renewed:
		t.Fatalf("early renewal: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("host never called")
	}
	select {
	case <-probe.checked:
	case <-time.After(time.Second):
		t.Error("network lookup waited for host")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Millisecond)
	defer cancel()
	if _, err := p.PublishHosted(ctx, other, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("same site bypassed renewal: %v", err)
	}
	done := make(chan error, 1)
	go func() { _, err := p.Publish(t.Context(), fixtureID, false); done <- err }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Error("unrelated publication blocked")
	}
	close(release)
	if err := <-renewed; err != nil {
		t.Fatal(err)
	}
}

type listingProbe struct {
	*noPeers
	listed  chan struct{}
	walks   int
	overlap bool
}

func (n *listingProbe) Files(ctx context.Context, root string) ([]ipfs.VersionFile, error) {
	n.walks++
	if n.walks == 1 {
		close(n.listed)
	}
	return n.noPeers.Files(ctx, root)
}

func (n *listingProbe) NetworkRecord(ctx context.Context, name string) (*ipfs.Record, error) {
	select {
	case <-n.listed:
		n.overlap = true
	case <-time.After(2 * time.Second):
	}
	return n.noPeers.NetworkRecord(ctx, name)
}

func TestHostedUpdateWalksNewRootOnceDuringLookup(t *testing.T) {
	r := newChangesRig(t)
	n := &listingProbe{noPeers: r.laptop, listed: make(chan struct{})}
	r.p.Node = n
	r.p.Log = func(msg string) { t.Log(msg) }
	const id = "AA44456D-904F-4EE6-8BB5-AD175C65319A"
	if err := r.store.SavePost(fixtureID, &store.Post{ID: id, Link: "/" + id + "/", Title: "New post", Content: "Hello", Created: r.post.Created}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	sent, manifests, res := r.push()
	t.Logf("one post in %s, %d bytes", time.Since(start), sent)
	if manifests != 1 || !n.overlap || n.walks != 1 || !r.heldAtAnnounce[res.CID] {
		t.Fatalf("manifest pushes %d, concurrent %v, walks %d, held %v", manifests, n.overlap, n.walks, r.heldAtAnnounce[res.CID])
	}
}
