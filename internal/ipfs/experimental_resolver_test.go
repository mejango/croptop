package ipfs

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ipfs/boxo/ipns"
	"github.com/ipfs/go-datastore"
	"github.com/mejango/croptop/internal/siteidentity"
)

func startPQNode(t *testing.T, dir string) *Embedded {
	t.Helper()
	e := NewEmbedded(dir)
	e.Offline = true
	if err := e.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestExperimentalIPNSRecovery(t *testing.T) {
	ctx := t.Context()
	f, k := fixturePQ(t, vectorPath)
	dir := t.TempDir()
	e := startPQNode(t, dir)
	defer func() {
		if e != nil {
			e.Stop()
		}
	}()
	unsigned, payload, err := newUnsignedRecordAt(f.Name, f.CID, 9000, f.Validity)
	if err != nil {
		t.Fatal(err)
	}
	classical, err := CompleteRecord(f.Name, unsigned, ed25519.Sign(k.ed, payload))
	if err != nil {
		t.Fatal(err)
	}
	_ = e.PutRecord(ctx, f.Name, classical)
	if got, err := e.GetRecord(ctx, f.Name); err != nil || !bytes.Equal(got, classical) {
		t.Fatal("offline DHT did not return classical record", err)
	}
	if got, err := e.ResolveExperimentalIPNS(ctx, f.Name, f.Binding); !errors.Is(err, ErrPQUnavailable) || got != (PQHead{}) {
		t.Fatal(got, err)
	}
	server := func(b []byte) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/routing/v1/ipns/"+f.Name || r.Header.Get("Accept") != recordMediaType || r.Method != "GET" {
				t.Error("unexpected routing request")
			}
			w.Header().Set("Content-Type", recordMediaType)
			w.Write(b)
		}))
		t.Cleanup(srv.Close)
		return srv.URL
	}
	old := server(f.Record)
	invalid := server(classical)
	current := PQHead{f.CID, 43}
	sign := func(h PQHead) []byte {
		raw, err := SignExperimentalIPNS(f.Name, f.Binding, k.ed, k.pq, h, f.Validity)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	newer := server(sign(current))
	fork := server(sign(PQHead{strings.Replace(f.CID, "kre", "ybe", 1), 43}))
	for _, urls := range [][]string{{newer, fork, old}, {old, fork, newer}} {
		if _, err = e.ResolveExperimentalIPNS(ctx, f.Name, f.Binding, urls...); !errors.Is(err, ErrPQConflict) {
			t.Fatal(err)
		}
	}
	if h, err := e.ResolveExperimentalIPNS(ctx, f.Name, f.Binding, old, invalid); err != nil || h.Sequence != 42 {
		t.Fatal(h, err)
	}
	for _, urls := range [][]string{{invalid, newer, old}, {old, newer, invalid}} {
		if h, err := e.ResolveExperimentalIPNS(ctx, f.Name, f.Binding, urls...); err != nil || h != current {
			t.Fatal(h, err)
		}
	}
	if err := e.Stop(); err != nil {
		t.Fatal(err)
	}
	e = nil
	e = startPQNode(t, dir)
	if _, err = e.ResolveExperimentalIPNS(ctx, f.Name, f.Binding, old); !errors.Is(err, ErrPQUnavailable) {
		t.Fatal("rollback after restart", err)
	}
	if _, err = e.ResolveExperimentalIPNS(ctx, f.Name, f.Binding, fork); !errors.Is(err, ErrPQConflict) {
		t.Fatal("fork after restart", err)
	}
	if h, err := e.ResolveExperimentalIPNS(ctx, f.Name, f.Binding, newer); err != nil || h != current {
		t.Fatal(h, err)
	}
	changed, err := siteidentity.NewBinding(k.ed, k.pq, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.ResolveExperimentalIPNS(ctx, f.Name, changed, newer); !errors.Is(err, ErrPQCheckpoint) {
		t.Fatal("pin silently replaced", err)
	}
	if err = e.ds.Put(ctx, checkpointKey(f.Name), []byte("{")); err != nil {
		t.Fatal(err)
	}
	if _, err = e.ResolveExperimentalIPNS(ctx, f.Name, f.Binding, newer); !errors.Is(err, ErrPQCheckpoint) {
		t.Fatal("corrupt checkpoint ignored", err)
	}
}

func TestExperimentalIPNSConcurrentCheckpoint(t *testing.T) {
	ctx := t.Context()
	f, k := fixturePQ(t, vectorPath)
	e := startPQNode(t, t.TempDir())
	defer e.Stop()
	_ = e.PutRecord(ctx, f.Name, f.Record)
	if h, err := e.ResolveExperimentalIPNS(ctx, f.Name, f.Binding); err != nil || h.Sequence != 42 {
		t.Fatal(h, err)
	}
	var wg sync.WaitGroup
	for seq := uint64(43); seq <= 50; seq++ {
		raw, err := SignExperimentalIPNS(f.Name, f.Binding, k.ed, k.pq, PQHead{f.CID, seq}, f.Validity)
		if err != nil {
			t.Fatal(err)
		}
		wg.Go(func() {
			got, err := e.acceptPQRecords(ctx, f.Name, f.Binding, [][]byte{raw})
			if err != nil && (seq == 50 || !errors.Is(err, ErrPQUnavailable)) {
				t.Error(seq, err)
			}
			if err == nil && got.Sequence != seq {
				t.Error(got)
			}
		})
	}
	wg.Wait()
	raw, err := SignExperimentalIPNS(f.Name, f.Binding, k.ed, k.pq, PQHead{f.CID, 49}, f.Validity)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.acceptPQRecords(ctx, f.Name, f.Binding, [][]byte{raw}); !errors.Is(err, ErrPQUnavailable) {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = e.acceptPQRecords(cancelled, f.Name, f.Binding, [][]byte{raw}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestExperimentalIPNSRoutingLimits(t *testing.T) {
	f, _ := fixturePQ(t, vectorPath)
	e := startPQNode(t, t.TempDir())
	defer e.Stop()
	for _, origin := range []string{"http://example.com", "https://example.com", "http://localhost", "http://user@127.0.0.1", "http://127.0.0.1/path"} {
		if _, err := e.ResolveExperimentalIPNS(t.Context(), f.Name, f.Binding, origin); !errors.Is(err, errPQRecord) {
			t.Fatal(origin, err)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			t.Error("followed redirect")
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "redirect"):
			http.Redirect(w, r, "/redirect", 302)
		case strings.HasSuffix(r.URL.Path, "huge"):
			w.Header().Set("Content-Type", recordMediaType)
			w.Write(make([]byte, ipns.MaxRecordSize+1))
		default:
			w.Write(f.Record)
		}
	}))
	defer srv.Close()
	for _, name := range []string{"redirect", "huge", "mime"} {
		if raw := readPQRecord(t.Context(), srv.URL, name); raw != nil {
			t.Fatal(name)
		}
	}
}

type failingCheckpoint struct{ datastore.Batching }

func (failingCheckpoint) Put(context.Context, datastore.Key, []byte) error {
	return errors.New("checkpoint write failed")
}

func TestExperimentalIPNSFailedWrite(t *testing.T) {
	f, _ := fixturePQ(t, vectorPath)
	e := &Embedded{ds: failingCheckpoint{datastore.NewMapDatastore()}}
	if got, err := e.acceptPQRecords(t.Context(), f.Name, f.Binding, [][]byte{f.Record}); err == nil || err.Error() != "checkpoint write failed" || got != (PQHead{}) {
		t.Fatal(got, err)
	}
}

func TestFollowerIPNSTransition(t *testing.T) {
	f, k := fixturePQ(t, vectorPath)
	ctx := t.Context()
	dir := t.TempDir()
	e := startPQNode(t, dir)
	defer func() {
		if e != nil {
			e.Stop()
		}
	}()
	_ = e.PutRecord(ctx, f.Name, f.Legacy)
	rec, err := e.ResolveFollowerIPNS(ctx, f.Name, f.Binding)
	if err != nil || rec.CoSigned || rec.HasProof || rec.Sequence != 42 {
		t.Fatal(rec, err)
	}
	if ok, err := e.HasFollowerCheckpoint(ctx, f.Name); ok || err != nil {
		t.Fatal(ok, err)
	}
	// A different binding with a different key must not allow an invalid
	// extension to be reinterpreted as a classical record during migration.
	otherKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	other, err := siteidentity.NewBinding(k.ed, otherKey, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.selectUpdate(ctx, f.Name, other, [][]byte{f.Legacy, f.Record}, true); !errors.Is(err, ErrPQUnavailable) {
		t.Fatal(err)
	}
	signed, err := SignExperimentalIPNS(f.Name, f.Binding, k.ed, k.pq, PQHead{f.CID, 43}, f.Validity)
	if err != nil {
		t.Fatal(err)
	}
	_ = e.PutRecord(ctx, f.Name, signed)
	rec, err = e.ResolveFollowerIPNS(ctx, f.Name, f.Binding)
	if err != nil || !rec.CoSigned || !rec.HasProof || rec.Sequence != 43 {
		t.Fatal(rec, err)
	}
	if err = e.Stop(); err != nil {
		t.Fatal(err)
	}
	e = nil
	e = startPQNode(t, dir)
	if ok, err := e.HasFollowerCheckpoint(ctx, f.Name); !ok || err != nil {
		t.Fatal(ok, err)
	}
	unsigned, payload, err := newUnsignedRecordAt(f.Name, f.CID, 44, f.Validity)
	if err != nil {
		t.Fatal(err)
	}
	classical, err := CompleteRecord(f.Name, unsigned, ed25519.Sign(k.ed, payload))
	if err != nil {
		t.Fatal(err)
	}
	_ = e.PutRecord(ctx, f.Name, classical)
	if rec, err = e.ResolveFollowerIPNS(ctx, f.Name, f.Binding); rec != nil || !errors.Is(err, ErrPQUnavailable) {
		t.Fatal("accepted downgrade after restart", rec, err)
	}
}

func TestDelegatedRejectsMismatchedRecords(t *testing.T) {
	f, _ := fixturePQ(t, vectorPath)
	e := NewEmbedded(t.TempDir())
	e.Offline = true
	other, err := e.Keystore().Generate("other")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", recordMediaType)
		w.Write(f.Record)
	}))
	defer srv.Close()
	if _, err := e.DelegatedRecord(t.Context(), srv.URL, other); err == nil {
		t.Fatal("accepted wrong signer")
	}
	if _, err := e.DelegatedRecord(t.Context(), srv.URL, f.Name+"/extra"); err == nil {
		t.Fatal("accepted path")
	}
	if _, err := e.DelegatedRecord(t.Context(), "https://routing.invalid", f.Name); !errors.Is(err, ErrNoRecord) {
		t.Fatal("offline lookup", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := e.DelegatedRecord(ctx, srv.URL, f.Name); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
