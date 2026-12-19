package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/mobile"
	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/templates"
	"github.com/mejango/croptop/web"
)

// mobileHandler is shared by host and dedicated phone-service commands so
// template compatibility, private storage and trusted-origin routing agree.
func (a *app) mobileHandler(publicDomain string, fallback http.Handler) (*mobile.Server, http.Handler, error) {
	if err := mobile.ValidateComposerOrigin(a.mobileOrigin, publicDomain); err != nil {
		return nil, nil, err
	}
	sources := []fs.FS{a.tmpl}
	if a.templatesDir == "" {
		prior599, err := templates.Build599()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 599: %w", err)
		}
		prior600, err := templates.Build600()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 600: %w", err)
		}
		prior603, err := templates.Build603()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 603: %w", err)
		}
		prior604, err := templates.Build604()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 604: %w", err)
		}
		prior605, err := templates.Build605()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 605: %w", err)
		}
		prior606, err := templates.Build606()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 606: %w", err)
		}
		prior607, err := templates.Build607()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 607: %w", err)
		}
		prior608, err := templates.Build608()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 608: %w", err)
		}
		prior609, err := templates.Build609()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 609: %w", err)
		}
		prior610, err := templates.Build610()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 610: %w", err)
		}
		prior611, err := templates.Build611()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 611: %w", err)
		}
		prior612, err := templates.Build612()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 612: %w", err)
		}
		prior613, err := templates.Build613()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 613: %w", err)
		}
		prior614, err := templates.Build614()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 614: %w", err)
		}
		prior615, err := templates.Build615()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 615: %w", err)
		}
		prior616, err := templates.Build616()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 616: %w", err)
		}
		prior617, err := templates.Build617()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 617: %w", err)
		}
		prior618, err := templates.Build618()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 618: %w", err)
		}
		prior619, err := templates.Build619()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 619: %w", err)
		}
		prior620, err := templates.Build620()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 620: %w", err)
		}
		prior621, err := templates.Build621()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 621: %w", err)
		}
		prior622, err := templates.Build622()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 622: %w", err)
		}
		prior623, err := templates.Build623()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 623: %w", err)
		}
		prior624, err := templates.Build624()
		if err != nil {
			return nil, nil, fmt.Errorf("phone template build 624: %w", err)
		}
		sources = append(sources, prior599, prior600, prior603, prior604, prior605, prior606, prior607, prior608, prior609, prior610, prior611, prior612, prior613, prior614, prior615, prior616, prior617, prior618, prior619, prior620, prior621, prior622, prior623, prior624)
	}
	available, err := render.NewMobileTemplates(sources...)
	if err != nil {
		return nil, nil, fmt.Errorf("phone template: %w", err)
	}
	if a.templatesDir == "" && (available[templates.Build599Digest] == nil || available[templates.Build600Digest] == nil || available[templates.Build603Digest] == nil || available[templates.Build604Digest] == nil || available[templates.Build605Digest] == nil || available[templates.Build606Digest] == nil || available[templates.Build607Digest] == nil || available[templates.Build608Digest] == nil || available[templates.Build609Digest] == nil || available[templates.Build610Digest] == nil || available[templates.Build611Digest] == nil || available[templates.Build612Digest] == nil || available[templates.Build613Digest] == nil || available[templates.Build614Digest] == nil || available[templates.Build615Digest] == nil || available[templates.Build616Digest] == nil || available[templates.Build617Digest] == nil || available[templates.Build618Digest] == nil || available[templates.Build619Digest] == nil || available[templates.Build620Digest] == nil || available[templates.Build621Digest] == nil || available[templates.Build622Digest] == nil || available[templates.Build623Digest] == nil || available[templates.Build624Digest] == nil) {
		return nil, nil, errors.New("bundled phone templates differ from released builds 599/600/603/604/605/606/607/608/609/610/611/612/613/614/615/616/617/618/619/620/621/622/623/624")
	}
	phone := &mobile.Server{Publisher: mobile.NewPrivatePublisher(a.pub, available), DataDir: filepath.Join(a.dataDir, "mobile"), Origin: a.mobileOrigin, HostURL: a.mobileHost, Templates: available, Enabled: true}
	if strings.TrimSpace(a.mobileAllowSites) != "" {
		for _, name := range strings.Split(a.mobileAllowSites, ",") {
			phone.AllowSites = append(phone.AllowSites, strings.TrimSpace(name))
		}
	}
	phone.ProxySecret = os.Getenv("CROPTOP_MOBILE_PROXY_SECRET")
	if raw := os.Getenv("CROPTOP_MOBILE_REQUIRE_HOSTED_SITE"); raw != "" {
		phone.RequireHostedSite, err = strconv.ParseBool(raw)
		if err != nil {
			return nil, nil, errors.New("CROPTOP_MOBILE_REQUIRE_HOSTED_SITE must be true or false")
		}
	}
	if raw := os.Getenv("CROPTOP_MOBILE_MAX_OPEN_OPERATIONS"); raw != "" {
		phone.MaxOpenOperations, err = strconv.Atoi(raw)
		if err != nil || phone.MaxOpenOperations < 0 {
			return nil, nil, errors.New("CROPTOP_MOBILE_MAX_OPEN_OPERATIONS must be a nonnegative integer")
		}
	}
	if err := phone.Init(); err != nil {
		return nil, nil, fmt.Errorf("phone service: %w", err)
	}
	assets, err := fs.Sub(web.FS, "mobile")
	if err != nil {
		_ = phone.Close()
		return nil, nil, err
	}
	return phone, mobile.Gateway(phone, assets, a.tmpl, publicDomain, fallback), nil
}

type mobileRuntime struct {
	server  *mobile.Server
	handler http.Handler
	engine  *ipfs.Embedded
}

func (m *mobileRuntime) close() error {
	// Stop jobs before closing the base engine used for publication inspection.
	return errors.Join(m.server.Close(), m.engine.Stop())
}

// openMobile never starts host routes, DHT bootstrapping, local discovery,
// swarm listeners, followers or keepalive loops. The engine only verifies
// already-published blocks fetched from the fixed HTTPS publication host.
func (a *app) openMobile(ctx context.Context) (*mobileRuntime, error) {
	if a.mobileOrigin == "" {
		return nil, errors.New("--mobile-origin is required for the dedicated phone service")
	}
	u, err := url.Parse(a.mobileHost)
	if err != nil || u.Hostname() == "" {
		return nil, errors.New("--mobile-host must be a fixed publishing origin")
	}
	if err := mobile.ValidateComposerOrigin(a.mobileOrigin, u.Hostname()); err != nil {
		return nil, err
	}
	if err := a.open("embedded"); err != nil {
		return nil, err
	}
	if err := os.Chmod(a.dataDir, 0700); err != nil {
		return nil, err
	}
	e := a.engine.(*ipfs.Embedded)
	e.Private, e.RoutingPuts, e.PeersURL = true, nil, ""
	if err := e.Start(ctx); err != nil {
		_ = e.Stop()
		return nil, fmt.Errorf("private phone inspection engine: %w", err)
	}
	phone, handler, err := a.mobileHandler(u.Hostname(), http.NotFoundHandler())
	if err != nil {
		_ = e.Stop()
		return nil, err
	}
	return &mobileRuntime{server: phone, handler: handler, engine: e}, nil
}

func (a *app) mobile(listen string) error {
	if listen == "" {
		listen = "127.0.0.1:8090"
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	runtime, err := a.openMobile(ctx)
	if err != nil {
		return err
	}
	defer runtime.close()
	srv := &http.Server{Addr: listen, Handler: runtime.handler, ReadHeaderTimeout: 15 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 32 << 10}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		// Cancel active jobs first; they retain recoverable operation journals.
		_ = runtime.server.Close()
		shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := srv.Shutdown(shutdown); err != nil {
			_ = srv.Close()
		}
	}()
	println(fmt.Sprintf("phone service for %s at http://%s (private IPFS; no gateway)", a.mobileOrigin, listen))
	err = srv.ListenAndServe()
	cancel()
	<-stopped
	if err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
