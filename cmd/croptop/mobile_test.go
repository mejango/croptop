package main

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/templates"
)

func TestDedicatedMobileRuntimeIsPrivateAndHasNoGateway(t *testing.T) {
	t.Setenv("CROPTOP_MOBILE_PROXY_SECRET", "test-edge-secret")
	t.Setenv("CROPTOP_MOBILE_REQUIRE_HOSTED_SITE", "true")
	t.Setenv("CROPTOP_MOBILE_MAX_OPEN_OPERATIONS", "20")
	a := &app{dataDir: t.TempDir(), mobileOrigin: "https://composer.example", mobileHost: "https://crop.top"}
	runtime, err := a.openMobile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runtime.close(); err != nil {
			t.Error(err)
		}
	})
	if !runtime.server.RequireHostedSite || runtime.server.MaxOpenOperations != 20 {
		t.Fatal("standalone service did not load operator enrollment/resource settings")
	}
	if !runtime.engine.Private || !runtime.engine.Offline || len(runtime.engine.RoutingPuts) != 0 || runtime.engine.PeersURL != "" {
		t.Fatal("dedicated publisher enabled public IPFS networking")
	}
	info, err := runtime.engine.Info(context.Background())
	if err != nil || info.Peers != 0 {
		t.Fatalf("private engine peers=%d err=%v", info.Peers, err)
	}
	if n := runtime.engine.ConnectLocalNodes(context.Background()); n != 0 {
		t.Fatalf("private engine discovered %d local peers", n)
	}
	for _, hostname := range []string{"composer.example", "service.railway.app", "crop.top", "alice.crop.top"} {
		for _, path := range []string{"/ipfs/bafy/index.html", "/ipns/k51test", "/routing/v1/ipns/k51test", "/v0/host/health", "/v0/planets/my", "/alice", "/protocol.test.mjs"} {
			w := httptest.NewRecorder()
			runtime.handler.ServeHTTP(w, httptest.NewRequest("GET", "https://"+hostname+path, nil))
			if w.Code != 404 {
				t.Fatalf("%s%s status %d, want 404", hostname, path, w.Code)
			}
		}
	}
	for _, test := range []struct {
		host, path string
		status     int
	}{
		{"composer.example", "/", 200},
		{"service.railway.app", "/", 404},
		{"service.railway.app", "/v0/mobile/health", 200},
		{"service.railway.app", "/v0/mobile/config", 403},
	} {
		w := httptest.NewRecorder()
		runtime.handler.ServeHTTP(w, httptest.NewRequest("GET", "https://"+test.host+test.path, nil))
		if w.Code != test.status {
			t.Fatalf("%s%s status %d, want %d: %s", test.host, test.path, w.Code, test.status, w.Body.String())
		}
		if test.path == "/" && test.status == 200 && !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatal("composer lacks its trusted-origin policy")
		}
	}
	if info, err := os.Stat(a.dataDir); err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("private root permissions: %v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(a.dataDir, "host")); !os.IsNotExist(err) {
		t.Fatal("dedicated service initialized public host state")
	}
	if err := runtime.close(); err != nil {
		t.Fatal(err)
	}
	if runtime.engine.Running() {
		t.Fatal("private engine stayed running after shutdown")
	}
	// Closing releases the journal and engine datastore locks, permitting a
	// clean service restart on the same persistent Railway volume.
	restarted, err := a.openMobile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := restarted.close(); err != nil {
		t.Fatal(err)
	}
}

func TestPhonePublisherRespectsConfiguredTemplate(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, templates.FS); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "style.css"), []byte("body{color:blue}"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"", dir} {
		a := &app{dataDir: t.TempDir(), mobileOrigin: "https://composer.example", mobileHost: "https://crop.top", templatesDir: source}
		runtime, err := a.openMobile(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { runtime.close() })
		digest, err := render.MobileTemplateDigest(a.tmpl)
		if err != nil || runtime.server.Templates[digest] == nil {
			t.Fatalf("configured source is unavailable: %v", err)
		}
		_, hasPrior599 := runtime.server.Templates[templates.Build599Digest]
		if hasPrior599 != (source == "") {
			t.Fatalf("build 599 available for templates directory %q: %t", source, hasPrior599)
		}
		_, hasPrior600 := runtime.server.Templates[templates.Build600Digest]
		if hasPrior600 != (source == "") {
			t.Fatalf("build 600 available for templates directory %q: %t", source, hasPrior600)
		}
		_, hasPrior603 := runtime.server.Templates[templates.Build603Digest]
		if hasPrior603 != (source == "") {
			t.Fatalf("build 603 available for templates directory %q: %t", source, hasPrior603)
		}
		_, hasPrior604 := runtime.server.Templates[templates.Build604Digest]
		if hasPrior604 != (source == "") {
			t.Fatalf("build 604 available for templates directory %q: %t", source, hasPrior604)
		}
		_, hasPrior605 := runtime.server.Templates[templates.Build605Digest]
		if hasPrior605 != (source == "") {
			t.Fatalf("build 605 available for templates directory %q: %t", source, hasPrior605)
		}
		_, hasPrior606 := runtime.server.Templates[templates.Build606Digest]
		if hasPrior606 != (source == "") {
			t.Fatalf("build 606 available for templates directory %q: %t", source, hasPrior606)
		}
		_, hasPrior607 := runtime.server.Templates[templates.Build607Digest]
		if hasPrior607 != (source == "") {
			t.Fatalf("build 607 available for templates directory %q: %t", source, hasPrior607)
		}
		_, hasPrior608 := runtime.server.Templates[templates.Build608Digest]
		if hasPrior608 != (source == "") {
			t.Fatalf("build 608 available for templates directory %q: %t", source, hasPrior608)
		}
		_, hasPrior609 := runtime.server.Templates[templates.Build609Digest]
		if hasPrior609 != (source == "") {
			t.Fatalf("build 609 available for templates directory %q: %t", source, hasPrior609)
		}
		_, hasPrior610 := runtime.server.Templates[templates.Build610Digest]
		if hasPrior610 != (source == "") {
			t.Fatalf("build 610 available for templates directory %q: %t", source, hasPrior610)
		}
		_, hasPrior611 := runtime.server.Templates[templates.Build611Digest]
		if hasPrior611 != (source == "") {
			t.Fatalf("build 611 available for templates directory %q: %t", source, hasPrior611)
		}
		_, hasPrior612 := runtime.server.Templates[templates.Build612Digest]
		if hasPrior612 != (source == "") {
			t.Fatalf("build 612 available for templates directory %q: %t", source, hasPrior612)
		}
		_, hasPrior613 := runtime.server.Templates[templates.Build613Digest]
		if hasPrior613 != (source == "") {
			t.Fatalf("build 613 available for templates directory %q: %t", source, hasPrior613)
		}
		_, hasPrior614 := runtime.server.Templates[templates.Build614Digest]
		if hasPrior614 != (source == "") {
			t.Fatalf("build 614 available for templates directory %q: %t", source, hasPrior614)
		}
		if _, ok := runtime.server.Templates[templates.Build616Digest]; ok != (source == "") {
			t.Fatalf("unexpected build 616 availability for %q", source)
		}
		if _, ok := runtime.server.Templates[templates.Build617Digest]; ok != (source == "") {
			t.Fatalf("unexpected build 617 availability for %q", source)
		}
		if _, ok := runtime.server.Templates[templates.Build618Digest]; ok != (source == "") {
			t.Fatalf("unexpected build 618 availability for %q", source)
		}
		if _, ok := runtime.server.Templates[templates.Build619Digest]; ok != (source == "") {
			t.Fatalf("unexpected build 619 availability for %q", source)
		}
		if _, ok := runtime.server.Templates[templates.Build620Digest]; ok != (source == "") {
			t.Fatalf("unexpected build 620 availability for %q", source)
		}
		if _, ok := runtime.server.Templates[templates.Build621Digest]; ok != (source == "") {
			t.Fatalf("unexpected build 621 availability for %q", source)
		}
		if _, ok := runtime.server.Templates[templates.Build622Digest]; ok != (source == "") {
			t.Fatalf("unexpected build 622 availability for %q", source)
		}
		if _, ok := runtime.server.Templates[templates.Build623Digest]; ok != (source == "") {
			t.Fatalf("unexpected build 623 availability for %q", source)
		}
		if _, ok := runtime.server.Templates[templates.Build624Digest]; ok != (source == "") {
			t.Fatalf("unexpected build 624 availability for %q", source)
		}
		_, hasPrior615 := runtime.server.Templates[templates.Build615Digest]
		if hasPrior615 != (source == "") {
			t.Fatalf("build 615 available for templates directory %q: %t", source, hasPrior615)
		}
	}
}

func TestDedicatedMobileRejectsMissingOrUnsafeOrigin(t *testing.T) {
	for _, origin := range []string{"", "http://composer.example", "https://crop.top", "https://unreserved.crop.top"} {
		a := &app{dataDir: t.TempDir(), mobileOrigin: origin, mobileHost: "https://crop.top"}
		if runtime, err := a.openMobile(context.Background()); err == nil {
			_ = runtime.close()
			t.Fatalf("unsafe origin %q accepted", origin)
		}
	}
}

func TestDedicatedMobileRejectsInvalidResourceConfiguration(t *testing.T) {
	for _, test := range []struct{ key, value string }{
		{"CROPTOP_MOBILE_REQUIRE_HOSTED_SITE", "invalid"},
		{"CROPTOP_MOBILE_MAX_OPEN_OPERATIONS", "-1"},
		{"CROPTOP_MOBILE_MAX_OPEN_OPERATIONS", "invalid"},
	} {
		t.Run(test.key+test.value, func(t *testing.T) {
			t.Setenv(test.key, test.value)
			a := &app{dataDir: t.TempDir(), mobileOrigin: "https://composer.example", mobileHost: "https://crop.top"}
			if runtime, err := a.openMobile(context.Background()); err == nil {
				_ = runtime.close()
				t.Fatalf("invalid %s accepted", test.key)
			}
			if a.engine.Running() {
				t.Fatal("failed configuration left private engine running")
			}
		})
	}
}
