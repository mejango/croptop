package ipfs

import (
	"archive/zip"
	"bytes"
	"crypto/sha512"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssetName(t *testing.T) {
	cases := map[[2]string]string{
		{"darwin", "arm64"}:  "kubo_v0.43.0_darwin-arm64.tar.gz",
		{"linux", "amd64"}:   "kubo_v0.43.0_linux-amd64.tar.gz",
		{"windows", "amd64"}: "kubo_v0.43.0_windows-amd64.zip",
	}
	for k, want := range cases {
		if got := assetName(k[0], k[1]); got != want {
			t.Fatalf("%v: got %s want %s", k, got, want)
		}
	}
}

func TestFreePortSkipsBusy(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	busy := l.Addr().(*net.TCPAddr).Port
	p, err := freePort(busy, busy+3)
	if err != nil || p == busy {
		t.Fatalf("got %d %v", p, err)
	}
}

func TestKuboPins(t *testing.T) {
	for _, platform := range []string{"darwin", "linux", "windows"} {
		for _, arch := range []string{"amd64", "arm64"} {
			asset := assetName(platform, arch)
			if len(kuboSHA512[asset]) != 2*sha512.Size {
				t.Errorf("missing or invalid pin for %s", asset)
			}
		}
	}
}

func TestInstallKubo(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, err := z.Create("kubo/" + binaryName())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("fixture")); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/archive.zip" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		w.Write(buf.Bytes())
	}))
	defer srv.Close()
	dir := t.TempDir()
	bin := filepath.Join(dir, binaryName())
	url := srv.URL + "/archive.zip"
	progress := func(string) {}
	if _, err := installKubo(bin, url, strings.Repeat("0", 128), progress); err == nil || !strings.Contains(err.Error(), "sha512 mismatch") {
		t.Fatalf("wrong pin: %v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("failed install left files %v, %v", entries, err)
	}
	if _, err := installKubo(bin, url, fmt.Sprintf("%x", sha512.Sum512(buf.Bytes())), progress); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(bin); err != nil || string(got) != "fixture" {
		t.Fatalf("installed %q, %v", got, err)
	}
	if path, err := EnsureKubo(dir, nil); err != nil || path != bin {
		t.Fatalf("cached install %q, %v", path, err)
	}
}
