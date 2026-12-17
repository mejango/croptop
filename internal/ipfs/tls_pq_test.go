package ipfs

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	libtls "github.com/libp2p/go-libp2p/p2p/security/tls"
)

func requireHybrid(t *testing.T, cfg *tls.Config) {
	t.Helper()
	if cfg != nil && len(cfg.CurvePreferences) > 0 && !slices.Contains(cfg.CurvePreferences, tls.X25519MLKEM768) {
		t.Fatalf("missing X25519MLKEM768 in %v", cfg.CurvePreferences)
	}
}

func TestHybridHTTPS(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	// hostPeers uses DefaultClient. Clone its transport to trust the local certificate only.
	rt := http.DefaultClient.Transport
	if rt == nil {
		rt = http.DefaultTransport
	}
	tr := rt.(*http.Transport).Clone()
	defer tr.CloseIdleConnections()
	requireHybrid(t, tr.TLSClientConfig)
	if tr.TLSClientConfig == nil {
		tr.TLSClientConfig = &tls.Config{}
	}
	tr.TLSClientConfig.RootCAs = x509.NewCertPool()
	tr.TLSClientConfig.RootCAs.AddCert(server.Certificate())
	client := http.Client{Transport: tr, Timeout: 5 * time.Second}
	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.TLS.CurveID; got != tls.X25519MLKEM768 {
		t.Fatalf("HTTPS negotiated %v, want X25519MLKEM768", got)
	}
}

func TestNoHybridTLSOptOut(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, path := range []string{"go.mod", "cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, path), func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || (d.Name() != "go.mod" && (!strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go"))) {
				return nil
			}
			data, err := os.ReadFile(name)
			if bytes.Contains(data, []byte("tlsmlkem=0")) {
				t.Errorf("%s disables hybrid TLS", name)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// libp2p defaults offer TLS before Noise on TCP. Keep Noise for older peers.
func TestHybridPeerTLS(t *testing.T) {
	start := func() *Embedded {
		e := NewEmbedded(t.TempDir())
		e.Offline = true
		if err := e.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { e.Stop() })
		return e
	}
	a, b := start().host, start().host
	id, err := libtls.NewIdentity(a.Peerstore().PrivKey(a.ID()))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := id.ConfigForPeer(b.ID())
	requireHybrid(t, cfg)
	if err := a.Connect(t.Context(), peer.AddrInfo{ID: b.ID(), Addrs: b.Addrs()}); err != nil {
		t.Fatal(err)
	}
	conns := a.Network().ConnsToPeer(b.ID())
	if len(conns) == 0 {
		t.Fatal("no connection to local peer")
	}
	if got := conns[0].ConnState().Security; got != libtls.ID {
		t.Fatalf("negotiated %s, want TLS", got)
	}
}
