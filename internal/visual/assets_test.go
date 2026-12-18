package visual

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAcquireAssets(t *testing.T) {
	dir := t.TempDir()
	data := "weights"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.URL.Path[1:]) }))
	defer server.Close()
	a := asset{"model", server.URL + "/" + data, int64(len(data)), fmt.Sprintf("%x", sha256.Sum256([]byte(data)))}
	dst := filepath.Join(dir, a.name)
	ctx := context.Background()
	var completed bool
	report := func(done, total int64) { completed = done == total && total == a.size }
	if err := acquireAssets(ctx, dir, []asset{a}, report); err != nil || !completed || !a.valid(dst) {
		t.Fatal("first install", err)
	}
	if err := os.WriteFile(dst, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"short", "changed", "weights!"} {
		a.url = server.URL + "/" + bad
		if err := acquireAssets(ctx, dir, []asset{a}, nil); err == nil {
			t.Fatal("accepted", bad)
		}
		files, _ := os.ReadDir(dir)
		old, _ := os.ReadFile(dst)
		if len(files) != 1 || string(old) != "invalid" {
			t.Fatal("failed install modified cache")
		}
	}
	a.url = server.URL + "/" + data
	stop, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := acquireAssets(stop, dir, []asset{a}, func(n, _ int64) {
		if n > 0 {
			cancel()
		}
	}); !errors.Is(err, context.Canceled) || a.valid(dst) {
		t.Fatal("cancellation", err)
	}
	if err := acquireAssets(ctx, dir, []asset{a}, nil); err != nil || !a.valid(dst) {
		t.Fatal("repair", err)
	}
	server.Close()
	if err := acquireAssets(ctx, dir, []asset{a}, nil); err != nil {
		t.Fatal("offline reuse", err)
	}
}

// Rehearse a pin update against unmodified release archives without network I/O.
func TestRuntimeArchives(t *testing.T) {
	dir := os.Getenv("CROPTOP_TEST_ORT_ARCHIVES")
	if dir == "" {
		t.Skip("set CROPTOP_TEST_ORT_ARCHIVES to a directory with the pinned Microsoft archives")
	}
	for platform, rt := range runtimes {
		t.Run(platform, func(t *testing.T) {
			src := filepath.Join(dir, rt.archive.name)
			dst := filepath.Join(t.TempDir(), rt.library.name)
			if !rt.archive.valid(src) {
				t.Fatal("invalid runtime archive")
			}
			if err := rt.extract(context.Background(), src, dst); err != nil || !rt.library.valid(dst) {
				t.Fatal("invalid runtime library", err)
			}
		})
	}
}
