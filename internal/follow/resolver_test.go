package follow

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/publish"
	"github.com/mejango/croptop/internal/siteidentity"
)

// The embedded resolver tests own proof selection and persistence. This fake
// tracks which records and pins a follower actually requests and installs.
type upgradingEngine struct {
	*moveNetwork
	pins          map[string][]byte
	authenticated map[string]string
	checkpoints   map[string]bool
	queries       []string
	origins       []string
	fail          error
	hasProof      bool
}

func (n *upgradingEngine) NetworkRecord(ctx context.Context, name string) (*ipfs.Record, error) {
	n.queries = append(n.queries, "classical:"+name)
	r, err := n.moveNetwork.NetworkRecord(ctx, name)
	if err == nil {
		r.HasProof = n.hasProof
	}
	return r, err
}

func (n *upgradingEngine) HasFollowerCheckpoint(_ context.Context, name string) (bool, error) {
	return n.checkpoints[name], nil
}

func (n *upgradingEngine) ResolveFollowerIPNS(ctx context.Context, name string, pin []byte, origins ...string) (*ipfs.Record, error) {
	n.queries = append(n.queries, name)
	if !bytes.Equal(n.pins[name], pin) || !slices.Equal(origins, n.origins) {
		return nil, errors.New("unexpected trusted binding or routing origins")
	}
	if n.fail != nil {
		return nil, n.fail
	}
	if cid := n.authenticated[name]; cid != "" {
		n.checkpoints[name] = true
		return &ipfs.Record{Value: "/ipfs/" + cid, CoSigned: true}, nil
	}
	return n.moveNetwork.NetworkRecord(ctx, name)
}

func TestFollowerCoSignatures(t *testing.T) {
	ctx := context.Background()
	ks := &ipfs.Keystore{Dir: filepath.Join(t.TempDir(), "keys")}
	create := func(key string) (string, []byte) {
		name, err := ks.Generate(key)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := ks.Binding(key)
		if err != nil {
			t.Fatal(err)
		}
		return name, raw
	}
	old, pin := create("original")
	next, target := create("destination")
	statement, err := ks.Succession("original", next, target, "rotate")
	if err != nil {
		t.Fatal(err)
	}
	setup := func(t *testing.T) (*Store, *upgradingEngine) {
		const b = siteidentity.BindingPath
		n := &upgradingEngine{
			moveNetwork: &moveNetwork{heads: map[string]string{old: "legacy"}, files: map[string]map[string][]byte{
				"legacy": {b: pin}, "selected": {b: pin}, "move": {b: pin, siteidentity.SuccessionPath: statement}, "destination": {b: target},
			}},
			pins: map[string][]byte{old: pin, next: target}, authenticated: map[string]string{}, checkpoints: map[string]bool{},
		}
		return &Store{Root: t.TempDir(), Engine: n}, n
	}
	t.Run("same CID upgrade and restart", func(t *testing.T) {
		s, n := setup(t)
		if _, err := s.Follow(ctx, old); err != nil {
			t.Fatal(err)
		}
		n.authenticated[old] = "legacy"
		if changed, err := s.Refresh(ctx, old); err != nil || changed || n.gets != 1 {
			t.Fatalf("promotion %v %v gets=%d", changed, err, n.gets)
		}
		s = &Store{Root: s.Root, Engine: n}
		n.queries = nil
		n.heads[old] = "stripped"
		n.fail = ipfs.ErrPQConflict
		if _, err := s.Refresh(ctx, old); !errors.Is(err, ipfs.ErrPQConflict) {
			t.Fatal(err)
		}
		n.fail = nil
		delete(n.authenticated, old)
		if _, err := s.Refresh(ctx, old); !errors.Is(err, ipfs.ErrPQUnavailable) {
			t.Fatal(err)
		}
		delete(n.checkpoints, old)
		if _, err := s.Refresh(ctx, old); !errors.Is(err, ipfs.ErrPQCheckpoint) {
			t.Fatal(err)
		}
		s.Engine = n.moveNetwork
		if _, err := s.Refresh(ctx, old); !errors.Is(err, ipfs.ErrPQUnavailable) {
			t.Fatal(err)
		}
		e, err := s.Get(old)
		if err != nil || e.CID != "legacy" || e.Error == "" || n.gets != 1 || !slices.Equal(n.queries, []string{old, old}) {
			t.Fatalf("downgrade: %+v %v, queries %v", e, err, n.queries)
		}
	})
	t.Run("first proof cannot disappear during confirmation", func(t *testing.T) {
		s, n := setup(t)
		n.hasProof = true
		if _, err := s.Follow(ctx, old); !errors.Is(err, ipfs.ErrPQUnavailable) {
			t.Fatal(err)
		}
	})
	t.Run("failed authenticated download still requires embedded verification", func(t *testing.T) {
		s, n := setup(t)
		if _, err := s.Follow(ctx, old); err != nil {
			t.Fatal(err)
		}
		n.authenticated[old] = "broken"
		if _, err := s.Refresh(ctx, old); err == nil {
			t.Fatal("accepted missing binding")
		}
		s = &Store{Root: s.Root, Engine: n.moveNetwork}
		if _, err := s.Refresh(ctx, old); !errors.Is(err, ipfs.ErrPQUnavailable) {
			t.Fatal(err)
		}
		s.Engine = n
		n.authenticated[old] = "selected"
		if changed, err := s.Refresh(ctx, old); err != nil || !changed {
			t.Fatalf("retry %v %v", changed, err)
		}
	})
	t.Run("first contact and signed move", func(t *testing.T) {
		s, n := setup(t)
		n.authenticated[old] = "selected"
		if e, err := s.Follow(ctx, old); err != nil || e.CID != "selected" || n.gets != 2 {
			t.Fatalf("initial update: %+v %v", e, err)
		}
		n.queries = nil
		n.authenticated[old] = "move"
		n.authenticated[next] = "destination"
		if changed, err := s.Refresh(ctx, old); err != nil || !changed {
			t.Fatalf("move %v %v", changed, err)
		}
		if changed, err := s.Refresh(ctx, old); err != nil || changed {
			t.Fatalf("history %v %v", changed, err)
		}
		if !slices.Equal(n.queries, []string{old, next, old, next}) {
			t.Fatalf("wrong resolutions: %v", n.queries)
		}
	})
	t.Run("unbound requires no prior trust or proof", func(t *testing.T) {
		s, n := setup(t)
		n.heads[old] = "unbound"
		n.checkpoints[old] = true
		if _, err := s.Follow(ctx, old); !errors.Is(err, ipfs.ErrPQCheckpoint) {
			t.Fatal(err)
		}
		delete(n.checkpoints, old)
		n.hasProof = true
		if _, err := s.Follow(ctx, old); !errors.Is(err, ipfs.ErrPQCheckpoint) {
			t.Fatal(err)
		}
		n.hasProof = false
		if _, err := s.Follow(ctx, old); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("only trusted hosting origins", func(t *testing.T) {
		for _, custom := range []bool{true, false} {
			s, n := setup(t)
			if custom {
				n.files["legacy"]["planet.json"] = []byte(`{"croptopStorage":"hosted","croptopHost":"https://remote.example"}`)
			} else {
				n.files["legacy"]["planet.json"] = []byte(`{"croptopStorage":"hosted"}`)
				n.origins = []string{publish.DefaultHost}
			}
			if _, err := s.Follow(ctx, old); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Refresh(ctx, old); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// Exercise the real UnixFS tree and profile on an isolated node.
func TestEmbeddedFollowerFirstProof(t *testing.T) {
	ctx := t.Context()
	node := ipfs.NewEmbedded(t.TempDir())
	node.Private = true
	node.RoutingPuts = nil
	if err := node.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer node.Stop()
	name, err := node.Keystore().Generate("fixture")
	if err != nil {
		t.Fatal(err)
	}
	binding, err := node.Keystore().Binding("fixture")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for file, data := range map[string][]byte{siteidentity.BindingPath: binding, "planet.json": []byte(`{"name":"local"}`)} {
		path := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	cid, err := node.AddDir(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	record, err := node.SignRecord("fixture", cid, 1)
	if err != nil {
		t.Fatal(err)
	}
	// A private DHT has no other peers to acknowledge its local write.
	_ = node.PutRecord(ctx, name, record)
	s := &Store{Root: t.TempDir(), Engine: node}
	if e, err := s.Follow(ctx, name); err != nil || e.CID != cid {
		t.Fatalf("follow %+v %v", e, err)
	}
	if known, err := node.HasFollowerCheckpoint(ctx, name); err != nil || !known {
		t.Fatalf("checkpoint %v %v", known, err)
	}
	if changed, err := s.Refresh(ctx, name); err != nil || changed {
		t.Fatalf("refresh %v %v", changed, err)
	}
}
