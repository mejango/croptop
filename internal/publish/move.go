package publish

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/internal/siteidentity"
	"github.com/mejango/croptop/internal/store"
)

// Freeze the exact randomized signature and sequence before sending anything.
// A lost reply must retry the same move, never sign a conflicting successor.
type moveIntent struct {
	Statement []byte
	Sequence  uint64
	CID       string
	Host      string
}

func (p *Publisher) movePath(id string) string {
	return filepath.Join(p.Store.SiteDir(id), "succession.json")
}
func (p *Publisher) moveLocked(id string) bool {
	_, err := os.Stat(p.movePath(id))
	return !errors.Is(err, os.ErrNotExist)
}

func (p *Publisher) freezeMove(id string, plan moveIntent) error {
	target := p.movePath(id)
	f, err := os.CreateTemp(filepath.Dir(target), ".move-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(plan); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Link(f.Name(), target)
}

func (p *Publisher) readMove(site *store.Site, binding []byte) (moveIntent, *siteidentity.Succession, error) {
	var plan moveIntent
	raw, err := os.ReadFile(p.movePath(site.ID))
	if err != nil {
		return plan, nil, err
	}
	if err = json.Unmarshal(raw, &plan); err != nil {
		return plan, nil, err
	}
	if plan.Sequence == 0 || plan.CID == "" {
		return plan, nil, errors.New("incomplete site move")
	}
	move, err := siteidentity.VerifySuccession(site.IPNS, binding, plan.Statement)
	return plan, move, err
}

func (p *Publisher) renewMove(ctx context.Context, id string) error {
	site, err := p.Store.Site(id)
	if err != nil {
		return err
	}
	binding, err := p.Node.Keystore().StoredBinding(id)
	if err != nil {
		return err
	}
	plan, _, err := p.readMove(site, binding)
	if err != nil {
		return err
	}
	if plan.CID != deref(site.LastPublishedCID) || plan.Sequence != site.IPNSSequence {
		return errors.New("finish the pending move before renewing the site")
	}
	return p.Node.NamePublish(ctx, id, plan.CID, plan.Sequence)
}

func (p *Publisher) moveBinding(ctx context.Context, site *store.Site) ([]byte, error) {
	if site.IsArchived() || site.PublishedElsewhere || deref(site.LastPublishedCID) == "" {
		return nil, errors.New("publish both sites and sync any remote changes before moving")
	}
	local, err := p.Node.Keystore().StoredBinding(site.ID)
	if err != nil {
		return nil, err
	}
	if _, err = siteidentity.VerifyBinding(site.IPNS, local); err != nil {
		return nil, fmt.Errorf("restore both keys for %s before moving: %w", site.Name, err)
	}
	if err := render.CheckPublishedBinding(site, local); err != nil {
		return nil, err
	}
	var published []byte
	if site.HostingEnabled() {
		var status int
		published, status, err = p.hostRead(ctx, HostOf(site), "/v0/host/keys/"+site.IPNS+"/binding", site)
		if err != nil || status != 200 {
			return nil, errors.New("publish both site bindings on a compatible host before moving")
		}
	} else {
		dir, err := os.MkdirTemp("", "croptop-binding-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		path := filepath.Join(dir, "binding.cbor")
		if err = p.Node.Get(ctx, "/ipfs/"+*site.LastPublishedCID+"/"+siteidentity.BindingPath, path); err != nil {
			return nil, err
		}
		published, err = os.ReadFile(path)
		if err != nil {
			return nil, err
		}
	}
	if !bytes.Equal(local, published) {
		return nil, errors.New("published binding differs from the local key backup")
	}
	return local, nil
}

func (p *Publisher) activeMoveHead(ctx context.Context, site *store.Site) (*ipfs.Record, error) {
	rec, err := p.latestRecord(ctx, site)
	if err != nil {
		return nil, err
	}
	if strings.TrimPrefix(rec.Value, "/ipfs/") != *site.LastPublishedCID {
		return nil, ErrPublishedElsewhere
	}
	if site.HostingEnabled() {
		_, status, err := p.hostRead(ctx, HostOf(site), "/v0/host/keys/"+site.IPNS+"/succession", site)
		if err != nil || status != 404 {
			return nil, errors.New("cannot confirm that the site has not already moved")
		}
	}
	return rec, nil
}

func writeMove(dir, from, to string, binding, statement []byte) error {
	if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(siteidentity.BindingPath)), 0755); err != nil {
		return err
	}
	// The target has already been checked as a canonical base36 IPNS name.
	link := "https://crop.top/ipns/" + to + "/"
	html := `<!doctype html><meta charset="utf-8"><title>Site moved</title><meta http-equiv="refresh" content="0;url=` + link + `"><a href="` + link + `">This site moved</a>`
	planet, err := json.Marshal(map[string]any{"ipns": from, "name": "Site moved", "articles": []any{}})
	if err != nil {
		return err
	}
	for name, data := range map[string][]byte{"index.html": []byte(html), "planet.json": planet, siteidentity.BindingPath: binding, siteidentity.SuccessionPath: statement} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0644); err != nil {
			return err
		}
	}
	return nil
}

// Move redirects an existing published site to another published, locally
// owned site. It never copies posts or grants a host publishing permission.
func (p *Publisher) Move(ctx context.Context, id, from, to string, backedUp bool) (Result, error) {
	if !backedUp || from == "" || to == "" || from == to {
		return Result{}, errors.New("confirm backups for two distinct sites before moving")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	site, err := p.Store.Site(id)
	if err != nil {
		return Result{}, err
	}
	if site.IPNS != from {
		return Result{}, errors.New("source address changed")
	}
	sites, err := p.Store.Sites()
	if err != nil {
		return Result{}, err
	}
	var dest *store.Site
	for _, candidate := range sites {
		if candidate.IPNS == to {
			dest = candidate
			break
		}
	}
	if dest == nil || p.moveLocked(dest.ID) {
		return Result{}, errors.New("choose an owned destination that has not moved")
	}
	p.pushMu.Lock()
	busy := p.pushing[id] || p.pushing[dest.ID]
	p.pushMu.Unlock()
	if busy {
		return Result{}, ErrSiteBusy
	}
	src, err := p.moveBinding(ctx, site)
	if err != nil {
		return Result{}, err
	}
	dst, err := p.moveBinding(ctx, dest)
	if err != nil {
		return Result{}, err
	}
	host := ""
	if site.HostingEnabled() {
		host = HostOf(site)
	}
	plan, move, err := p.readMove(site, src)
	fresh := errors.Is(err, os.ErrNotExist)
	if fresh {
		if _, err := p.activeMoveHead(ctx, dest); err != nil {
			return Result{}, err
		}
		plan.Host = host
		rec, err := p.activeMoveHead(ctx, site)
		if err != nil {
			return Result{}, err
		}
		plan.Sequence = max(rec.Sequence, site.IPNSSequence) + 1
		if plan.Sequence == 0 {
			return Result{}, ErrWouldResetSequence
		}
		plan.Statement, err = p.Node.Keystore().Succession(id, to, dst, "rotate")
		if err != nil {
			return Result{}, err
		}
		move, err = siteidentity.VerifySuccession(from, src, plan.Statement)
		if err != nil {
			return Result{}, err
		}
	} else if err != nil {
		return Result{}, err
	}
	if plan.Host != host || move.To != to || !bytes.Equal(move.ToBinding, dst) {
		return Result{}, errors.New("a different move was already recorded")
	}
	result := Result{CID: plan.CID, Sequence: plan.Sequence}
	if !fresh && plan.CID == *site.LastPublishedCID && plan.Sequence == site.IPNSSequence {
		return result, nil
	}
	dir, err := os.MkdirTemp("", "croptop-move-*")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(dir)
	if err = writeMove(dir, from, to, src, plan.Statement); err != nil {
		return Result{}, err
	}
	cid, err := p.Node.AddDir(ctx, dir)
	if err != nil {
		return Result{}, err
	}
	result.CID = cid
	if fresh {
		plan.CID = cid
		if err = p.freezeMove(id, plan); err != nil {
			return Result{}, err
		}
	} else if plan.CID != cid {
		return Result{}, errors.New("redirect bytes changed during move")
	}
	// A previous attempt may have committed to the host before the client
	// received a response. An exact replay needs no second upload.
	committed := false
	if host != "" && !fresh {
		accepted, status, err := p.hostRead(ctx, host, "/v0/host/keys/"+from+"/succession", site)
		if err != nil {
			return Result{}, err
		}
		committed = status == 200 && bytes.Equal(accepted, plan.Statement)
		if !committed && status != 404 {
			return Result{}, errors.New("cannot verify previous move with host")
		}
	}
	if host != "" && !committed {
		record, payload, err := ipfs.NewUnsignedRecord(from, cid, plan.Sequence)
		if err != nil {
			return Result{}, err
		}
		sig, err := p.Node.Keystore().Sign(id, payload)
		if err != nil {
			return Result{}, err
		}
		record, err = ipfs.CompleteRecord(from, record, sig)
		if err != nil {
			return Result{}, err
		}
		if err = p.pushDir(ctx, site, id, cid, plan.Sequence, pushSpec{Dir: dir, Record: record, Succession: plan.Statement}); err != nil {
			return Result{}, fmt.Errorf("move pending, retry this destination: %w", err)
		}
		accepted, status, err := p.hostRead(ctx, host, "/v0/host/keys/"+from+"/succession", site)
		if err != nil || status != 200 || !bytes.Equal(accepted, plan.Statement) {
			return Result{}, errors.New("host has not confirmed this move, retry the same destination")
		}
	}
	if err = p.Node.NamePublish(ctx, id, cid, plan.Sequence); err != nil {
		return Result{}, fmt.Errorf("move pending, retry this destination: %w", err)
	}
	return result, p.published(id, cid, plan.Sequence)
}
