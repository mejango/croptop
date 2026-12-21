package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mejango/croptop/internal/ctxlock"
	"github.com/mejango/croptop/internal/gateway"
	"github.com/mejango/croptop/internal/publish"
	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/internal/store"
	"github.com/mejango/croptop/internal/update"
)

// routesCroptop are the UI's own routes, beyond Planet's API.
func (s *Server) routesCroptop(mux *http.ServeMux) {
	mux.HandleFunc("GET /v0/croptop/status", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		info, err := s.Node.Info(ctx)
		latest := s.latestRelease()
		writeJSON(w, 200, map[string]any{
			"version":     s.Version,
			"imageSearch": s.Visual.Status(),
			"latest":      latest,
			"update":      update.Newer(s.Version, latest),
			"appBundle":   appBundle(),
			"legacyApp":   s.PlanetContainer == "" && oldAppInstalled() && !publish.AppRetired(s.Store),
			"dataDir":     s.DataDir,
			"listen":      s.Cfg.Listen,
			"passcode":    s.Cfg.HasPasscode(),
			"ipfs": map[string]any{
				"running": s.Node.Running() && err == nil, "peers": info.Peers, "peerID": info.PeerID,
				"version": info.Version, "lastError": s.Node.LastError(),
			},
		})
	})
	handleConsole(mux, "POST /v0/croptop/legacy/retire", func(w http.ResponseWriter, r *http.Request) {
		container := s.PlanetContainer
		if container == "" {
			container = publish.DefaultPlanetContainer()
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		sites, merged, err := publish.RetireAll(s.Store, container)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		if merged > 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			for _, id := range sites {
				s.Pub.Render.Render(ctx, id)
			}
		}
		s.log("retired the old Croptop app (%d sites, %d posts merged)", len(sites), merged)
		writeJSON(w, 200, map[string]int{"sites": len(sites), "merged": merged})
	})
	handleConsole(mux, "POST /v0/croptop/update", func(w http.ResponseWriter, r *http.Request) {
		rel, err := update.Latest(r.Context())
		if err != nil {
			writeErr(w, 502, err)
			return
		}
		if !update.Newer(s.Version, rel.Version()) {
			writeErr(w, 400, fmt.Errorf("croptop %s is already the newest release", s.Version))
			return
		}
		exe, err := update.Apply(r.Context(), rel, func(m string) { s.log("%s", m) })
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]any{"installed": rel.Version(), "restarting": true})
		go func() {
			time.Sleep(500 * time.Millisecond) // let the response leave
			s.log("restarting as croptop %s", rel.Version())
			if err := update.Restart(exe); err != nil {
				s.log("restart failed: %v (start croptop again by hand)", err)
			}
		}()
	})
	handleConsole(mux, "POST /v0/croptop/quit", func(w http.ResponseWriter, r *http.Request) {
		if s.Quit == nil {
			writeErr(w, 400, fmt.Errorf("this console cannot quit itself"))
			return
		}
		writeJSON(w, 200, map[string]any{"quitting": true})
		go func() { time.Sleep(300 * time.Millisecond); s.Quit() }()
	})
	handleConsole(mux, "POST /v0/croptop/markdown", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(render.Markdown(string(b))))
	})
	mux.HandleFunc("GET /v0/croptop/gateways", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, gateway.Table)
	})
	mux.HandleFunc("GET /v0/croptop/template", func(w http.ResponseWriter, r *http.Request) {
		meta, err := s.meta()
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, meta)
	})
	mux.HandleFunc("GET /v0/croptop/sites/{id}/settings", func(w http.ResponseWriter, r *http.Request) {
		site, ok := s.site(w, r)
		if !ok {
			return
		}
		stored, err := s.Store.TemplateSettings(site.ID)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		meta, err := s.metaFor(site)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, meta.SettingsWithDefaults(stored))
	})
	handleConsole(mux, "PUT /v0/croptop/sites/{id}/settings", s.saveShopAwareSettings)
	handleConsole(mux, "PATCH /v0/croptop/sites/{id}/settings", s.saveShopAwareSettings)
	handleConsole(mux, "PUT /v0/croptop/sites/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name, About  *string
			Domain       *string
			CustomDomain *string
			Tags         map[string]string
			Archived     *bool
			Gateway      *string
			Host         *string // endpoint used only with hosted storage
			Storage      *string
			Custom       map[string]json.RawMessage // customCodeHead etc, passed through to Raw
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, 400, err)
			return
		}
		// Read the request before waiting so a disconnected client can cancel
		// the queued edit. Load the current site only after acquiring the lock.
		if err := ctxlock.Lock(r.Context(), &s.mu); err != nil {
			writeErr(w, http.StatusRequestTimeout, err)
			return
		}
		changedID := ""
		defer func() {
			s.mu.Unlock()
			if changedID != "" {
				s.render(r.Context(), changedID)
			}
		}()
		site, ok := s.site(w, r)
		if !ok {
			return
		}
		if in.Storage != nil {
			if err := site.SetStorage(*in.Storage); err != nil {
				writeErr(w, 400, err)
				return
			}
		}
		if in.CustomDomain != nil {
			if err := gateway.SetCustomDomain(site, *in.CustomDomain); err != nil {
				writeErr(w, 400, err)
				return
			}
		}
		if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
			site.Name = *in.Name
		}
		if in.About != nil {
			site.About = *in.About
		}
		if in.Domain != nil {
			d := strings.TrimSpace(*in.Domain)
			site.Domain = &d
		}
		if in.Tags != nil {
			site.Tags = in.Tags
		}
		if in.Archived != nil {
			site.Archived = in.Archived
		}
		if in.Gateway != nil {
			gateway.Set(site, *in.Gateway)
		}
		if in.Host != nil {
			publish.SetHost(site, *in.Host)
		}
		if site.Raw == nil {
			site.Raw = map[string]json.RawMessage{}
		}
		for k, v := range in.Custom {
			if k == store.ExtensionsKey {
				checked, err := store.ExtensionSettings(v)
				if err != nil {
					writeErr(w, 400, err)
					return
				}
				if string(checked) == "[]" {
					delete(site.Raw, k)
				} else {
					site.Raw[k] = checked
				}
			} else if strings.HasPrefix(k, "customCode") || k == "doNotIndex" || strings.HasSuffix(k, "Username") || k == "discordLink" || k == "plausibleEnabled" || k == "plausibleDomain" || k == "plausibleAPIServer" {
				site.Raw[k] = v
			}
		}
		site.Updated = store.Now()
		if err := s.Store.SaveSite(site); err != nil {
			writeErr(w, 500, err)
			return
		}
		changedID = site.ID
		writeJSON(w, 200, siteResponse(site))
	})
	handleConsole(mux, "POST /v0/croptop/sites/{id}/name", func(w http.ResponseWriter, r *http.Request) {
		site, ok := s.site(w, r)
		if !ok {
			return
		}
		var in struct{ Name string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, 400, err)
			return
		}
		if err := s.Pub.Claim(r.Context(), site, in.Name); err != nil {
			writeErr(w, 400, err)
			return
		}
		s.render(r.Context(), site.ID)
		writeJSON(w, 200, siteResponse(site))
	})
	handleConsole(mux, "GET /v0/croptop/sites/{id}/key", func(w http.ResponseWriter, r *http.Request) {
		site, ok := s.site(w, r)
		if !ok {
			return
		}
		ks := s.Node.Keystore()
		if _, err := ks.EnsureSite(site, s.Store.PublicDir(site.ID)); err != nil {
			writeErr(w, 409, errors.New("cannot verify both site keys, restore a complete backup"))
			return
		}
		pem, err := ks.ExportPEM(site.ID)
		if err != nil {
			writeErr(w, 404, errors.New("no key for this site on this machine"))
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/x-pem-file")
		w.Write(pem)
	})
	handleConsole(mux, "POST /v0/croptop/sites/{id}/key", func(w http.ResponseWriter, r *http.Request) {
		site, ok := s.site(w, r)
		if !ok {
			return
		}
		var in struct{ PEM string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, 400, err)
			return
		}
		ks := s.Node.Keystore()
		if err := ks.RestoreSite(site, s.Store.PublicDir(site.ID), []byte(in.PEM)); err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]string{"ipns": site.IPNS})
	})
	handleConsole(mux, "POST /v0/croptop/adopt", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name, PEM, AcceptTemplateChange string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, 400, err)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		id, err := s.Pub.AdoptWithTemplateApproval(ctx, in.Name, []byte(in.PEM), false, in.AcceptTemplateChange)
		var change *publish.TemplateChange
		if errors.As(err, &change) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": change.Error(), "templateChangeCID": change.CID})
			return
		}
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		s.Pub.Render.Render(ctx, id)
		writeJSON(w, 200, map[string]string{"id": id})
	})
	handleConsole(mux, "POST /v0/croptop/sites/{id}/move", s.moveSite)
	handleConsole(mux, "POST /v0/croptop/sites/{id}/sync", func(w http.ResponseWriter, r *http.Request) {
		site, ok := s.site(w, r)
		if !ok {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		res, err := s.Pub.Sync(ctx, site.ID)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})
	handleConsole(mux, "POST /v0/croptop/sites/{id}/publish", func(w http.ResponseWriter, r *http.Request) {
		s.publishSite(w, r, r.URL.Query().Get("force") == "true")
	})
	mux.HandleFunc("GET /v0/croptop/sites/{id}/url", func(w http.ResponseWriter, r *http.Request) {
		site, ok := s.site(w, r)
		if !ok {
			return
		}
		writeJSON(w, 200, map[string]string{"url": render.SiteURL(site)})
	})
}

// latestRelease is the newest release tag, checked at most hourly.
// oldAppInstalled asks Spotlight, once per run, whether the old Croptop Mac
// app is on this machine, without looking inside its container (that makes
// macOS ask the user about other apps' data). ponytail: Spotlight off means
// no banner, the quiet side.
var oldAppInstalled = sync.OnceValue(func() bool {
	out, err := exec.Command("mdfind", "kMDItemCFBundleIdentifier == 'xyz.planetable.Lite'").Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
})

// appBundle reports whether this node runs inside a macOS .app, where the app,
// not the node, applies updates.
func appBundle() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return update.InsideAppBundle(exe)
}

func (s *Server) latestRelease() string {
	s.relMu.Lock()
	defer s.relMu.Unlock()
	if time.Since(s.relAt) < time.Hour {
		return s.rel
	}
	s.relAt = time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if r, err := update.Latest(ctx); err == nil {
		s.rel = r.Version()
	}
	return s.rel
}
