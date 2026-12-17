package publish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/siteidentity"
	"github.com/mejango/croptop/internal/store"
)

// Resolve from the root's verified links, never a separate gateway path
// whose absence could make a bound site appear to be legacy.
func identityLinks(ctx context.Context, root map[string]string, links func(context.Context, string) (map[string]string, error)) (map[string]string, error) {
	var err error
	for _, part := range strings.Split(path.Dir(siteidentity.BindingPath), "/") {
		c := root[part]
		if c == "" {
			return nil, nil
		}
		root, err = links(ctx, c)
		if err != nil {
			return nil, err
		}
	}
	return root, nil
}

func (p *Publisher) readIdentity(ctx context.Context, eng postEngine, hostURL, c, dest string, root map[string]string, policy ...*store.Site) error {
	files, err := identityLinks(ctx, root, func(ctx context.Context, dir string) (map[string]string, error) {
		return p.links(ctx, eng, hostURL, dir, policy...)
	})
	if err != nil {
		return err
	}
	if files[path.Base(siteidentity.SuccessionPath)] != "" {
		return errors.New("this version announces a site move")
	}
	if want := files[path.Base(siteidentity.BindingPath)]; want != "" {
		return p.readFile(ctx, eng, hostURL, c, siteidentity.BindingPath, want, filepath.Join(dest, siteidentity.BindingPath), policy...)
	}
	return nil
}

func rememberBinding(site *store.Site, binding []byte) {
	if len(binding) > 0 {
		if site.Raw == nil {
			site.Raw = map[string]json.RawMessage{}
		}
		raw, _ := json.Marshal(binding)
		site.Raw[store.PublishedBindingKey] = raw
	}
}

func (p *Publisher) checkOwner(key, name, dir string, site *store.Site) ([]byte, error) {
	remote, err := ipfs.ReadPublishedBinding(dir)
	if err != nil {
		return nil, err
	}
	// A legacy head may still need to be merged before first publication.
	if site != nil {
		if err := site.CheckPublishedBinding(remote); err != nil {
			return nil, err
		}
	}
	if remote == nil {
		return nil, nil
	}
	local, err := p.Node.Keystore().StoredBinding(key)
	if err != nil {
		return nil, err
	}
	if !siteidentity.SameBinding(name, remote, local) {
		return nil, errors.New("restore the matching pair of site keys before continuing")
	}
	return remote, nil
}

func (p *Publisher) inspectBinding(ctx context.Context, eng postEngine, hostURL, name, dir string, entry *hostKey, links map[string]string) ([]byte, error) {
	if err := p.readIdentity(ctx, eng, hostURL, entry.CID, dir, links); err != nil {
		return nil, err
	}
	b, err := ipfs.ReadPublishedBinding(dir)
	if err != nil {
		return nil, err
	}
	if !entry.Bound {
		return b, siteidentity.CheckBinding(name, nil, b)
	}
	pin, status, err := httpGet(ctx, hostURL+"/v0/host/keys/"+name+"/binding")
	if err != nil || status != 200 || len(pin) == 0 {
		return nil, fmt.Errorf("cannot verify host binding (status %d): %v", status, err)
	}
	if b == nil {
		entry.missingBinding = true
		return pin, siteidentity.CheckBinding(name, nil, pin)
	}
	return b, siteidentity.CheckBinding(name, pin, b)
}

// Private owner state. Once this machine co-signs an update, an unfamiliar
// version must prove its destination before a merge can turn it into local
// posts that a later publish would sign with both keys.
const coSignedKey = "croptopCoSignedIPNS"

func (p *Publisher) rememberSigningMode(s *store.Site) {
	if ipfs.HasIPNSProof(recordOf(p.Node, s.ID)) {
		setRaw(s, coSignedKey, "v1")
	}
}

func (p *Publisher) verifyMerge(ctx context.Context, site *store.Site, rec *ipfs.Record, host, cid string) error {
	if len(site.Raw[coSignedKey]) == 0 {
		return nil
	}
	pin, err := p.Node.Keystore().StoredBinding(site.ID)
	if err != nil {
		return err
	}
	if err = site.CheckPublishedBinding(pin); err != nil {
		return err
	}
	want := ipfs.PQHead{CID: cid, Sequence: rec.Sequence}
	matches := func(raw []byte) bool {
		head, err := ipfs.VerifyExperimentalIPNS(site.IPNS, pin, raw, ipfs.PQHead{})
		return err == nil && head == want
	}
	if matches(rec.Raw) {
		return nil
	}
	// The host may have advanced before the DHT. Its JSON head alone is
	// insufficient. Fetch the exact record under the current storage policy.
	if host != "" {
		raw, status, err := p.hostRead(ctx, host, routingPath(site.IPNS, cid, rec.Sequence), site)
		if err == nil && status == 200 && matches(raw) {
			return nil
		}
	}
	if len(rec.Raw) == 0 {
		if node, ok := p.Node.(interface {
			GetRecord(context.Context, string) ([]byte, error)
		}); ok {
			raw, err := node.GetRecord(ctx, site.IPNS)
			if err == nil && matches(raw) {
				return nil
			}
		}
	}
	return errors.New("cannot merge a remote version without a matching co-signed IPNS record")
}
