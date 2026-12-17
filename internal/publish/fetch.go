package publish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ipfs/go-cid"
	"github.com/ipld/go-car/v2"
	"golang.org/x/sync/errgroup"

	"github.com/mejango/croptop/internal/gateway"
	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/internal/siteidentity"
	"github.com/mejango/croptop/internal/store"
)

const httpFetchTimeout = 5 * time.Minute

// ipfsFetchTimeout bounds one read over IPFS. A variable so that tests can
// lower it.
var ipfsFetchTimeout = 4 * time.Minute

// fetchSite downloads a published site into dest. It tries IPFS first (the
// exact CID), then reads the files rebuildSource needs over HTTP from the
// gateway list. HTTP is what keeps adopt and sync working when the only
// IPFS provider of the new version has gone offline.
func (p *Publisher) fetchSite(ctx context.Context, ipns, cid, dest string, policy ...*store.Site) error {
	if len(policy) == 0 || policy[0] == nil {
		return FetchSite(ctx, p.Node, ipns, cid, dest, p.log)
	}
	return fetchSiteFromURLs(ctx, p.Node, cid, dest, p.log, func() []string {
		site := policy[0]
		if p.Store != nil {
			current, err := p.Store.Site(site.ID)
			if err != nil {
				return nil
			}
			site = current
		}
		return gateway.FetchURLsForSite(site, cid)
	})
}

// FetchSite is the shared fetch used by adopt, sync, and follow.
func FetchSite(ctx context.Context, node ipfs.Engine, ipns, cid, dest string, logf func(string, ...any)) error {
	return fetchSiteFromURLs(ctx, node, cid, dest, logf, func() []string { return gateway.FetchURLs(ipns, cid) })
}

func fetchSiteFromURLs(ctx context.Context, node ipfs.Engine, cid, dest string, logf func(string, ...any), urls func() []string) error {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	ictx, cancel := context.WithTimeout(ctx, ipfsFetchTimeout)
	err := node.Get(ictx, "/ipfs/"+cid, dest)
	cancel()
	if err == nil {
		if _, statErr := os.Stat(filepath.Join(dest, "planet.json")); statErr == nil {
			return nil
		}
		if _, statErr := os.Stat(filepath.Join(dest, siteidentity.SuccessionPath)); statErr == nil {
			return nil
		}
		err = errors.New("fetched tree has no planet.json")
	}
	logf("ipfs fetch failed (%v); trying gateways", err)
	os.RemoveAll(dest)
	last := ErrHostingDisabled
	allowed := func(base string) bool {
		for _, current := range urls() {
			if base == current {
				return true
			}
		}
		return false
	}
	for _, base := range urls() {
		hctx, cancel := context.WithTimeout(ctx, httpFetchTimeout)
		last = fetchTreeHTTP(hctx, base, cid, dest, func() bool { return allowed(base) })
		cancel()
		if last == nil {
			logf("fetched from %s", base)
			return nil
		}
		logf("%s: %v", base, last)
		os.RemoveAll(dest)
	}
	return fmt.Errorf("could not fetch %s from IPFS or any gateway: %w", cid, last)
}

// Public gateways must supply a CAR. Croptop hosts already expose raw
// directory blocks and files, so verify those against the same root.
func fetchTreeHTTP(ctx context.Context, base, root, dest string, allowed func() bool) error {
	id, err := cid.Decode(root)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "croptop-blocks-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	engine, closeDB, err := ipfs.OfflineBlocks(tmp)
	if err != nil {
		return err
	}
	defer closeDB()
	client := &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(ctx context.Context, u, accept string) (io.ReadCloser, error) {
		if !allowed() {
			return nil, ErrHostingDisabled
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", accept)
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("%s: %s", u, resp.Status)
		}
		return resp.Body, nil
	}
	host := ""
	if strings.HasSuffix(base, "."+gateway.Default+"/") {
		host = DefaultHost
	}
	if host == "" {
		body, err := get(ctx, base+"?format=car", "application/vnd.ipld.car")
		if err != nil {
			return err
		}
		defer body.Close()
		limited := &io.LimitedReader{R: body, N: (1 << 30) + 1}
		reader, err := car.NewBlockReader(limited)
		if err != nil {
			return fmt.Errorf("gateway did not provide a valid CAR: %w", err)
		}
		if len(reader.Roots) != 1 || !reader.Roots[0].Equals(id) {
			return fmt.Errorf("gateway CAR root does not match %s", root)
		}
		for {
			b, err := reader.Next()
			if limited.N == 0 {
				return errors.New("gateway CAR exceeds 1 GiB")
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if err := engine.PutBlock(ctx, b.Cid().String(), b.RawData()); err != nil {
				return err
			}
		}
	}
	links := func(ctx context.Context, c string) (map[string]string, error) {
		if host != "" {
			body, err := get(ctx, host+"/v0/host/blocks/"+c, "application/vnd.ipld.raw")
			if err != nil {
				return nil, err
			}
			defer body.Close()
			data, err := io.ReadAll(io.LimitReader(body, 4<<20))
			if err != nil {
				return nil, err
			}
			if err := engine.PutBlock(ctx, c, data); err != nil {
				return nil, err
			}
		}
		return engine.Links(ctx, c)
	}
	save := func(ctx context.Context, folder, name, want string) error {
		if want == "" {
			return nil
		}
		if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "/\\") {
			return fmt.Errorf("invalid file name %q", name)
		}
		rel := folder + name
		path := filepath.Join(dest, filepath.FromSlash(rel))
		var body io.ReadCloser
		var err error
		if host == "" {
			body, _, err = engine.OpenFile(ctx, root, rel)
		} else {
			body, err = get(ctx, base+folder+url.PathEscape(name), "*/*")
		}
		if err != nil {
			return err
		}
		defer body.Close()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		n, err := io.Copy(f, io.LimitReader(body, 512<<20+1))
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if n > 512<<20 {
			return fmt.Errorf("%s exceeds file limit", rel)
		}
		if host != "" {
			got, err := engine.FileCID(ctx, path)
			if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("%s does not match %s", rel, want)
			}
		}
		return nil
	}
	top, err := links(ctx, root)
	if err != nil {
		return err
	}
	files, err := identityLinks(ctx, top, links)
	if err != nil {
		return err
	}
	for _, file := range []string{siteidentity.BindingPath, siteidentity.SuccessionPath} {
		folder, name := path.Split(file)
		if err := save(ctx, folder, name, files[name]); err != nil {
			return err
		}
	}
	if top["planet.json"] == "" {
		if files[path.Base(siteidentity.SuccessionPath)] != "" {
			return nil
		}
		return errors.New("fetched tree has no planet.json")
	}
	for _, name := range []string{"planet.json", "templateSettings.json", "avatar.png", "favicon.ico"} {
		if err := save(ctx, "", name, top[name]); err != nil {
			return err
		}
	}
	planetJSON, err := os.ReadFile(filepath.Join(dest, "planet.json"))
	if err != nil {
		return err
	}
	var planet struct {
		Articles []render.PublicPost `json:"articles"`
	}
	if err := json.Unmarshal(planetJSON, &planet); err != nil {
		return fmt.Errorf("planet.json: %w", err)
	}
	group, gctx := errgroup.WithContext(ctx)
	group.SetLimit(4)
	for _, a := range planet.Articles {
		group.Go(func() error {
			if !fs.ValidPath(a.ID) || a.ID == "." || strings.ContainsAny(a.ID, "/\\") {
				return fmt.Errorf("invalid article ID %q", a.ID)
			}
			if top[a.ID] == "" { // inline post only
				return nil
			}
			files, err := links(gctx, top[a.ID])
			if err != nil {
				return err
			}
			names := []string{"article.json", "nft.json", "nft.json.cid.txt", "_cover.png", "_videoThumbnail.png"}
			for _, name := range append(names, a.Attachments...) {
				if err := save(gctx, a.ID+"/", name, files[name]); err != nil {
					return err
				}
			}
			return nil
		})
	}
	return group.Wait()
}

// prewarm asks the public gateways for the site so they fetch and cache it
// while this node is still online, as Planet does after every publish. It
// returns once every request has finished or the deadline passes.
func (p *Publisher) prewarm(ctx context.Context, site *store.Site, cid string) {
	site, err := p.hostedSite(site)
	if err != nil {
		return
	}
	hostURL := HostOf(site)
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	root := gateway.URL(site)
	urls := []string{root, root + "planet.json", root + "avatar.png", root + "favicon.ico", root + "rss.xml", gateway.CIDURL(site, cid), gateway.CIDURL(site, cid) + "planet.json"}
	client := &http.Client{Timeout: 80 * time.Second}
	var wg sync.WaitGroup
	for _, u := range urls {
		if strings.Contains(u, "dweb.link") {
			continue // refuses programmatic fetches since 2026-09-21
		}
		u := u
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := p.checkHost(site, hostURL); err != nil {
				return
			}
			req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
			if err != nil {
				return
			}
			resp, err := client.Do(req)
			if err != nil {
				p.log("prewarm %s: %v", strings.TrimPrefix(u, "https://"), err)
				return
			}
			io.Copy(io.Discard, io.LimitReader(resp.Body, 8<<20))
			resp.Body.Close()
			p.log("prewarm %s: %s", strings.TrimPrefix(u, "https://"), resp.Status)
		}()
	}
	wg.Wait()
}

// prewarmAll walks every published file and asks the canonical gateway for it
// by CID, so the gateway's node holds the whole site while this one is still
// online. Runs in the background after publish; a few requests at a time.
func (p *Publisher) prewarmAll(site *store.Site, cid string) {
	site, err := p.hostedSite(site)
	if err != nil {
		return
	}
	hostURL := HostOf(site)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
	defer cancel()
	base := gateway.CIDURL(site, cid)
	if strings.Contains(base, "dweb.link") {
		return // a CIDv0 root: its only CID gateway refuses programmatic fetches
	}
	dir := p.Store.PublicDir(site.ID)
	var paths []string
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, path)
			paths = append(paths, filepath.ToSlash(rel))
		}
		return nil
	})
	client := &http.Client{Timeout: 3 * time.Minute}
	start := time.Now()
	remaining := paths
	// The gateway keeps whatever blocks it managed to fetch, so a second and
	// third pass over the failures usually completes a site a slow link
	// could not deliver in one go.
	for pass := 1; pass <= 3 && len(remaining) > 0 && ctx.Err() == nil; pass++ {
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		var mu sync.Mutex
		var failed []string
		for _, rel := range remaining {
			if err := p.checkHost(site, hostURL); err != nil {
				wg.Wait()
				return
			}
			rel := rel
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				if err := p.checkHost(site, hostURL); err != nil {
					return
				}
				req, err := http.NewRequestWithContext(ctx, "GET", base+rel, nil)
				if err != nil {
					return
				}
				resp, err := client.Do(req)
				if err == nil {
					io.Copy(io.Discard, io.LimitReader(resp.Body, 32<<20))
					resp.Body.Close()
				}
				if err != nil || resp.StatusCode >= 400 {
					mu.Lock()
					failed = append(failed, rel)
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		remaining = failed
	}
	ok, failed := len(paths)-len(remaining), len(remaining)
	p.log("gateway now holds %d of %d files for %s (%d failed) after %s", ok, len(paths), site.Name, failed, time.Since(start).Round(time.Second))
}
