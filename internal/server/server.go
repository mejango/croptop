// Package server is the local HTTP surface: the Planet-compatible /v0 API,
// the rendered sites at /<site-uuid>/, and the embedded UI at /.
package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mejango/croptop/internal/collaboration"
	"github.com/mejango/croptop/internal/config"
	"github.com/mejango/croptop/internal/follow"
	"github.com/mejango/croptop/internal/gateway"
	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/publish"
	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/internal/shop"
	"github.com/mejango/croptop/internal/store"
	"github.com/mejango/croptop/internal/tpl"
	"github.com/mejango/croptop/internal/visual"
)

type Server struct {
	searchIndex libraryIndex
	Visual      *visual.Index
	shopRPC     shop.RPC // injectable read-only RPC for deployment verification

	collabOnce sync.Once
	collab     *collaboration.Manager
	Store      *store.Store
	Pub        *publish.Publisher
	Follow     *follow.Store
	Tpl        *tpl.Resolver
	Node       ipfs.Engine
	Cfg        *config.Config
	UI         fs.FS
	Templates  fs.FS
	Version    string
	// Quit stops the process; set by the command line so the console can offer it.
	Quit func()

	relMu   sync.Mutex
	rel     string
	relAt   time.Time
	DataDir string
	// MobileOrigin is the trusted, separately hosted phone composer. An empty
	// value uses the standard service; MobileHTTP permits isolated tests.
	MobileOrigin string
	MobileHTTP   *http.Client
	phoneOnce    sync.Once
	phone        *phoneConnections
	Log          func(string)
	// PlanetContainer is the old Croptop Mac app's data folder; empty means
	// publish.DefaultPlanetContainer (none off macOS).
	PlanetContainer string

	mu sync.Mutex // serializes render/publish per process
}

// Locker is the console's render and publish lock, for background work that
// renders (the publisher's Gate).
func (s *Server) Locker() sync.Locker { return &s.mu }

var uuidRe = regexp.MustCompile(`^[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}$`)

func (s *Server) Handler() http.Handler {
	addr := s.Cfg.Listen
	if addr == "" {
		addr = config.DefaultListen
	}
	return s.handler(addr)
}

func (s *Server) handler(addr string) http.Handler {
	mux := http.NewServeMux()
	s.routesAPI(mux)
	mux.HandleFunc("GET /v0/visual", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]any{"status": s.Visual.Status(), "revision": s.Visual.Revision()})
	})
	handleConsole(mux, "POST /v0/visual", func(w http.ResponseWriter, r *http.Request) {
		s.Visual.Refresh()
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	s.routesCroptop(mux)
	s.routesShop(mux)
	s.routesFollow(mux)
	s.routesCollaboration(mux)
	s.routesTemplate(mux)
	s.quickRoutes(mux)
	s.routesMobilePhone(mux)

	// UI
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, s.UI, "index.html")
	})
	for _, f := range []string{"app.js", "style.css"} {
		f := f
		mux.HandleFunc("GET /"+f, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, s.UI, f)
		})
	}
	// the template's own web fonts, so the console looks like the site
	mux.HandleFunc("GET /fonts/{file}", func(w http.ResponseWriter, r *http.Request) {
		f := r.PathValue("file")
		if !strings.HasSuffix(f, ".woff2") || strings.Contains(f, "/") {
			http.NotFound(w, r)
			return
		}
		http.ServeFileFS(w, r, s.Templates, "assets/"+f)
	})
	// public trees: /<site-uuid>/...
	mux.HandleFunc("GET /{site}/{path...}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("site")
		if !uuidRe.MatchString(id) {
			http.NotFound(w, r)
			return
		}
		p := r.PathValue("path")
		if p == "" || strings.HasSuffix(p, "/") {
			p += "index.html"
		}
		id = strings.ToUpper(id)
		file := s.Store.PublicDir(id) + "/" + p
		// A saved post's attachment reaches public/ only with the next render,
		// which a publish may hold back for minutes. Serve the saved copy until then.
		if post, name, ok := strings.Cut(p, "/"); ok && uuidRe.MatchString(post) && name == filepath.Base(name) {
			if _, err := os.Stat(file); err != nil {
				file = filepath.Join(s.Store.PostDir(id, post), name)
			}
		}
		http.ServeFile(w, r, file)
	})
	mux.HandleFunc("GET /{site}", func(w http.ResponseWriter, r *http.Request) {
		if uuidRe.MatchString(r.PathValue("site")) {
			http.Redirect(w, r, "/"+r.PathValue("site")+"/", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})
	next := s.auth(mux)
	bind, port, _ := net.SplitHostPort(addr)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Use the actual listener for ephemeral ports and wildcard LAN binds.
		local, expected := "", port
		if tcp, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok {
			local, expected = tcp.IP.String(), strconv.Itoa(tcp.Port)
		}
		host, supplied, err := net.SplitHostPort(r.Host)
		if err != nil && expected == "80" {
			host, supplied, _ = net.SplitHostPort(r.Host + ":80")
		}
		allowed := strings.EqualFold(host, "localhost") || host == "127.0.0.1" || host == "::1" || strings.EqualFold(host, bind) || host == local
		if host == "" || !allowed || supplied != expected {
			http.Error(w, "misdirected request", http.StatusMisdirectedRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// auth requires HTTP Basic (user "Croptop") when a passcode is configured,
// except for the public site trees. Planet's own clients (pn) speak this.
func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Local site and feed documents contain author-controlled JavaScript.
		// Give them opaque origins so they cannot impersonate the console,
		// read wallet capabilities, or mutate shop sessions on this origin.
		if isPublicPath(r.URL.Path) {
			w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-forms allow-popups allow-downloads")
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}
		if !s.Cfg.HasPasscode() || isPublicPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		user, pass, ok := r.BasicAuth()
		if ok && subtle.ConstantTimeCompare([]byte(strings.ToLower(user)), []byte("croptop")) == 1 && s.Cfg.CheckPasscode(pass) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="Croptop"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	})
}

func isPublicPath(p string) bool {
	seg := strings.SplitN(strings.TrimPrefix(p, "/"), "/", 2)[0]
	if uuidRe.MatchString(seg) || strings.HasPrefix(p, "/f/") {
		return true
	}
	return strings.HasPrefix(p, "/v0/planets/my/") && strings.HasSuffix(p, "/public")
}

// ListenAndServe refuses non-loopback binds without a passcode.
func (s *Server) ListenAndServe(ctx context.Context, addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", addr, err)
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) && !s.Cfg.HasPasscode() {
		return errors.New("refusing to listen on a non-loopback address without a passcode; run `croptop passcode set` first")
	}
	if sites, err := s.Store.Sites(); err != nil {
		s.log("retired gateways: %v", err)
	} else {
		for _, site := range sites {
			if gateway.DropRetired(site) {
				if err := s.Store.SaveSite(site); err != nil {
					s.log("retired gateway %s: %v", site.Name, err)
				}
			}
		}
	}
	srv := &http.Server{Addr: addr, Handler: s.handler(addr)}
	go s.RunComposites(ctx)
	go func() {
		<-ctx.Done()
		srv.Shutdown(context.Background())
	}()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *Server) log(format string, a ...any) {
	if s.Log != nil {
		s.Log(fmt.Sprintf(format, a...))
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// render re-renders a site after a change; errors are logged, not fatal,
// so an editing mistake never loses the saved data.
func (s *Server) render(ctx context.Context, siteID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.Pub.Render.Render(ctx, siteID); err != nil {
		s.log("render %s: %v", siteID, err)
	}
}

func (s *Server) meta() (*render.Meta, error) { return render.LoadMeta(s.Templates) }

// metaFor is the template.json of the template the site actually uses.
func (s *Server) metaFor(site *store.Site) (*render.Meta, error) {
	if s.Tpl != nil {
		if fsys, _, err := s.Tpl.For(site); err == nil {
			return render.LoadMeta(fsys)
		}
	}
	return s.meta()
}
