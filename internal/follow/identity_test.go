package follow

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
)

type moveNetwork struct {
	fakeEngine
	heads map[string]string
	files map[string]map[string][]byte
}

func (n *moveNetwork) NetworkRecord(ctx context.Context, name string) (*ipfs.Record, error) {
	cid, ok := n.heads[name]
	if !ok {
		return nil, ipfs.ErrNoRecord
	}
	return &ipfs.Record{Value: "/ipfs/" + cid}, nil
}

func (n *moveNetwork) Get(ctx context.Context, path, dest string) error {
	cid := strings.TrimPrefix(path, "/ipfs/")
	n.title = cid
	if err := n.fakeEngine.Get(ctx, path, dest); err != nil {
		return err
	}
	for file, data := range n.files[cid] {
		name := filepath.Join(dest, file)
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(name, data, 0644); err != nil {
			return err
		}
	}
	return nil
}

type hostResponse func(*http.Request) (*http.Response, error)

func (fn hostResponse) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestFollowerContinuity(t *testing.T) {
	ctx := context.Background()
	ks := &ipfs.Keystore{Dir: filepath.Join(t.TempDir(), "keys")}
	type site struct {
		key, name string
		binding   []byte
	}
	create := func(key string) site {
		name, err := ks.Generate(key)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := ks.Binding(key)
		if err != nil {
			t.Fatal(err)
		}
		return site{key, name, raw}
	}
	move := func(from, to site) []byte {
		raw, err := ks.Succession(from.key, to.name, to.binding, "rotate")
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	old, next, other := create("old"), create("next"), create("other")
	valid := move(old, next)
	bad := append([]byte{}, valid...)
	bad[len(bad)-1] ^= 1
	const binding, statement = siteidentity.BindingPath, siteidentity.SuccessionPath
	n := &moveNetwork{heads: map[string]string{old.name: "original"}, files: map[string]map[string][]byte{
		"original":  {binding: old.binding},
		"broken":    {binding: next.binding, "planet.json": []byte("null")},
		"bad":       {binding: old.binding, statement: bad},
		"move":      {binding: old.binding, statement: valid},
		"alternate": {binding: old.binding, statement: move(old, other)},
		"wrong":     {binding: other.binding},
		"new":       {binding: next.binding},
		"cycle":     {binding: next.binding, statement: move(next, old)},
	}}
	t.Run("hosted conflict", func(t *testing.T) {
		for _, tc := range []struct {
			status int
			raw    []byte
		}{{409, nil}, {200, n.files["alternate"][statement]}} {
			n.heads[old.name] = "original"
			n.files["original"]["planet.json"] = []byte(`{"name":"original","croptopStorage":"hosted"}`)
			calls := 0
			s := &Store{Root: t.TempDir(), Engine: n, transport: hostResponse(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.String() != "https://crop.top/v0/host/keys/"+old.name+"/succession" {
					t.Fatalf("unexpected lookup %s", r.URL)
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(bytes.NewReader(tc.raw))}, nil
			})}
			if _, err := s.Follow(ctx, old.name); err != nil {
				t.Fatal(err)
			}
			n.heads[old.name] = "move"
			if changed, err := s.Refresh(ctx, old.name); changed || !errors.Is(err, errConflict) || calls != 1 {
				t.Fatalf("missed conflict: %v %v, calls %d", changed, err, calls)
			}
		}
		delete(n.files["original"], "planet.json")
		n.heads[old.name] = "original"
	})
	s := &Store{Root: t.TempDir(), Engine: n}
	if _, err := s.Follow(ctx, old.name); err != nil {
		t.Fatal(err)
	}
	for _, cid := range []string{"missing", "wrong", "bad", "move"} {
		n.heads[old.name] = cid
		if changed, err := s.Refresh(ctx, old.name); changed || err == nil {
			t.Fatalf("accepted %s: %v", cid, err)
		}
		e, err := s.Get(old.name)
		if err != nil || e.CID != "original" || e.Error == "" || e.MovedTo != "" {
			t.Fatalf("lost saved copy: %+v %v", e, err)
		}
	}
	fresh := &Store{Root: t.TempDir(), Engine: n}
	n.heads[next.name] = "new"
	if _, err := fresh.Follow(ctx, old.name); err == nil {
		t.Fatal("accepted unpinned move")
	}
	// Restart with an expired source after a failed destination fetch.
	delete(n.heads, old.name)
	s = &Store{Root: s.Root, Engine: n}
	for _, cid := range []string{"wrong", "missing", "cycle", "broken"} {
		n.heads[next.name] = cid
		if changed, err := s.Refresh(ctx, old.name); changed || err == nil {
			t.Fatalf("accepted destination %s: %v", cid, err)
		}
	}
	n.heads[next.name] = "new"
	if changed, err := s.Refresh(ctx, old.name); !changed || err != nil {
		t.Fatalf("resume: %v %v", changed, err)
	}
	e, err := s.Get(old.name)
	if err != nil || e.CID != "new" || e.Title != "new" || e.MovedTo != next.name || e.Error != "" {
		t.Fatalf("after move: %+v %v", e, err)
	}
	n.heads[old.name] = "bad"
	if changed, err := s.Refresh(ctx, old.name); changed || err != nil {
		t.Fatalf("invalid old statement interfered: %v %v", changed, err)
	}
	for _, cid := range []string{"alternate", "move"} {
		n.heads[old.name] = cid
		if changed, err := s.Refresh(ctx, old.name); changed || !errors.Is(err, errConflict) {
			t.Fatalf("conflict not retained: %v %v", changed, err)
		}
	}
}

func TestK51ENSResolution(t *testing.T) {
	s := &Store{Root: t.TempDir(), Engine: &fakeEngine{cid: "original"}}
	e, err := s.Follow(context.Background(), "k51site.ETH.")
	if err != nil || e.IPNS != "k51fake" {
		t.Fatalf("resolution bypassed: %+v %v", e, err)
	}
}
