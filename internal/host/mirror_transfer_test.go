package host

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestLegacyMirrorResumesAfterMissingDirectoryMetadata(t *testing.T) {
	ctx := context.Background()
	const signingHost = "publisher.test"
	source := offline(t)
	dst := &Host{Engine: offline(t), DataDir: t.TempDir(), Trust: []string{signingHost}}
	dir := t.TempDir()
	name := "post #4.html"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("rendered"), 0644); err != nil {
		t.Fatal(err)
	}
	root, err := source.AddDir(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}

	stage := filepath.Join(dst.DataDir, "host", "mirror-staging", root)
	if err := os.MkdirAll(filepath.Join(stage, "files"), 0700); err != nil {
		t.Fatal(err)
	}
	// Model a restart with one atomically completed download and a partial
	// second HTTP response left by the previous process.
	if err := os.WriteFile(filepath.Join(stage, "files", name), []byte("rendered"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "download-abandoned"), []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	var gets atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gets.Add(1)
		if r.Host != signingHost || r.URL.Path != "/v0/host/blocks/"+root || r.URL.Query().Get("local") != "1" {
			t.Errorf("unexpected legacy request %s %s", r.Host, r.URL)
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	origin, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	dst.mirrorTransport = mirrorFixtureTransport{origin}
	err = dst.materializeMirror(ctx, root, "https://"+root+"."+signingHost+"/", signingHost, []string{name})
	if err != nil {
		t.Fatal(err)
	}
	if got := gets.Load(); got != 1 {
		t.Fatalf("made %d HTTP requests, expected a single metadata lookup", got)
	}
	if ok, err := dst.Engine.HasLocalTree(ctx, root); !ok || err != nil {
		t.Fatalf("legacy root offline %v %v", ok, err)
	}
	if _, err := os.Stat(stage); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("staging retained after success", err)
	}
}

func TestLegacyMirrorRejectsWrongPayloadBeforeImport(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	source := offline(t)
	dst := &Host{Engine: offline(t), DataDir: t.TempDir()}
	dir := t.TempDir()
	path := filepath.Join(dir, "home.html")
	if err := os.WriteFile(path, []byte("home"), 0644); err != nil {
		t.Fatal(err)
	}
	root, err := source.AddDir(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("wrong"), 0644); err != nil {
		t.Fatal(err)
	}
	bad, err := source.FileCID(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "wrong") }))
	defer srv.Close()
	if err := dst.materializeMirror(ctx, root, srv.URL, "other.test", []string{"home.html"}); err == nil {
		t.Fatal("accepted incorrect signed root")
	}
	if _, err := dst.Engine.Block(context.Background(), bad); err == nil {
		t.Fatal("committed unverified legacy downloads")
	}
	var remaining atomic.Int64
	remaining.Store(4)
	if _, err := (mirrorBudgetWriter{io.Discard, &remaining}).Write([]byte("wrong")); !errors.Is(err, errMirrorBudget) {
		t.Fatal("oversized provisional response accepted", err)
	}
}
