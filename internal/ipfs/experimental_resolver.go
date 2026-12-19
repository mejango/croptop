package ipfs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ipfs/boxo/ipns"
	"github.com/ipfs/go-datastore"
	"github.com/mejango/croptop/internal/ctxlock"
	"github.com/mejango/croptop/internal/siteidentity"
)

var (
	ErrPQConflict    = errors.New("conflicting authenticated IPNS destinations")
	ErrPQCheckpoint  = errors.New("invalid IPNS checkpoint or changed binding")
	ErrPQUnavailable = errors.New("no current authenticated IPNS update")
)

const recordMediaType = "application/vnd.ipfs.ipns-record"

// ResolveFollowerIPNS lets a pinned pre-upgrade site publish its first
// co-signed record. Once authenticated, no classical fallback is possible.
func (e *Embedded) ResolveFollowerIPNS(ctx context.Context, name string, pin []byte, origins ...string) (*Record, error) {
	records, err := e.ipnsCandidates(ctx, name, pin, origins...)
	if err != nil {
		return nil, err
	}
	return e.selectUpdate(ctx, name, pin, records, true)
}

// ResolveExperimentalIPNS is the strict entry point, including on first use.
func (e *Embedded) ResolveExperimentalIPNS(ctx context.Context, name string, pin []byte, origins ...string) (PQHead, error) {
	records, err := e.ipnsCandidates(ctx, name, pin, origins...)
	if err != nil {
		return PQHead{}, err
	}
	return e.acceptPQRecords(ctx, name, pin, records)
}

// Use only caller-configured service origins, never sources supplied by a site.
func (e *Embedded) ipnsCandidates(ctx context.Context, name string, pin []byte, origins ...string) ([][]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	n, _, err := mobileRecordKey(name)
	if err != nil || n.String() != name || len(origins) > 4 || e.dht == nil || e.ds == nil {
		return nil, errPQRecord
	}
	if _, err = siteidentity.VerifyBinding(name, pin); err != nil {
		return nil, err
	}
	for _, origin := range origins {
		if !routingOriginAllowed(origin, e.Offline) {
			return nil, errPQRecord
		}
	}

	// Keep independent source budgets so a noisy DHT cannot crowd out a mirror.
	results := make([][]byte, len(origins))
	var wg sync.WaitGroup
	for i, origin := range origins {
		wg.Go(func() { results[i] = readPQRecord(ctx, origin, name) })
	}
	var candidates [][]byte
	_ = e.visitRecords(ctx, n, func(raw []byte) bool {
		if len(raw) <= ipns.MaxRecordSize {
			candidates = append(candidates, bytes.Clone(raw))
		}
		return len(candidates) < 16 && ctx.Err() == nil
	})
	wg.Wait()
	return append(candidates, results...), nil
}

func routingOriginAllowed(origin string, offline bool) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	local := net.ParseIP(u.Hostname()).IsLoopback()
	if (offline && !local) || (u.Scheme != "https" && !(local && u.Scheme == "http")) {
		return false
	}
	return true
}

func readPQRecord(ctx context.Context, origin, name string) []byte {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/routing/v1/ipns/"+name, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", recordMediaType)
	req.Header.Set("Cache-Control", "no-cache")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != recordMediaType {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, int64(ipns.MaxRecordSize)+1))
	if err != nil || len(raw) > ipns.MaxRecordSize {
		return nil
	}
	return raw
}

type pqCheckpoint struct {
	Pin  [32]byte
	Head PQHead
}

func (e *Embedded) acceptPQRecords(ctx context.Context, name string, pin []byte, records [][]byte) (PQHead, error) {
	rec, err := e.selectUpdate(ctx, name, pin, records, false)
	if err != nil {
		return PQHead{}, err
	}
	return PQHead{CID: strings.TrimPrefix(rec.Value, "/ipfs/"), Sequence: rec.Sequence}, nil
}

// Never rank by an unverified sequence. A newer authenticated sequence
// supersedes disagreements about older history.
func (e *Embedded) selectUpdate(ctx context.Context, name string, pin []byte, records [][]byte, allowLegacy bool) (*Record, error) {
	var legacy *Record
	var badProof bool
	var best PQHead
	var conflict bool
	var expires time.Time
	for _, raw := range records {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(raw) == 0 {
			continue
		}
		h, end, err := verifyPQCandidate(name, pin, raw)
		if err != nil {
			if allowLegacy && ValidateRecord(name, raw) == nil {
				if HasIPNSProof(raw) {
					badProof = true
					continue
				}
				rec, err := parseNetworkRecord(raw)
				if err == nil && (legacy == nil || rec.Sequence > legacy.Sequence) {
					legacy = rec
				}
			}
			continue
		}
		if h.Sequence < best.Sequence {
			continue
		}
		if h.Sequence == best.Sequence && best.CID != h.CID {
			conflict = true
			continue
		}
		if h.Sequence > best.Sequence {
			best, expires, conflict = h, end, false
		} else if end.After(expires) {
			expires = end
		}
	}
	if err := ctxlock.Lock(ctx, &e.mu); err != nil {
		return nil, err
	}
	defer e.mu.Unlock()
	key := checkpointKey(name)
	next := pqCheckpoint{sha256.Sum256(pin), best}
	data, err := e.ds.Get(ctx, key)
	var saved pqCheckpoint
	switch {
	case err == nil:
		if json.Unmarshal(data, &saved) != nil || saved.Pin != next.Pin {
			return nil, ErrPQCheckpoint
		}
		if saved.Head == (PQHead{}) {
			return nil, ErrPQCheckpoint
		}
	case !errors.Is(err, datastore.ErrNotFound):
		return nil, err
	}
	if saved.Head.Sequence == 0 && best.Sequence == 0 && !badProof && legacy != nil && legacy.Validity.After(time.Now()) {
		return legacy, nil
	}
	if !expires.After(time.Now()) {
		return nil, ErrPQUnavailable
	}
	if err := best.checkFloor(saved.Head); err != nil {
		return nil, err
	}
	if conflict {
		return nil, ErrPQConflict
	}
	if best != saved.Head {
		b, err := json.Marshal(next)
		if err != nil {
			return nil, err
		}
		if err = e.ds.Put(ctx, key, b); err != nil {
			return nil, err
		}
		if err = e.ds.Sync(ctx, key); err != nil {
			return nil, err
		}
	}
	return &Record{HasProof: true, CoSigned: true, Value: "/ipfs/" + best.CID, Sequence: best.Sequence, Validity: expires}, nil
}

func checkpointKey(name string) datastore.Key {
	return datastore.NewKey("/croptop/experimental/ipns-v1/" + name)
}

// HasFollowerCheckpoint prevents re-following an authenticated name as unbound.
func (e *Embedded) HasFollowerCheckpoint(ctx context.Context, name string) (bool, error) {
	n, err := ipns.NameFromString(name)
	if err != nil {
		return false, errPQRecord
	}
	if err := ctxlock.Lock(ctx, &e.mu); err != nil {
		return false, err
	}
	defer e.mu.Unlock()
	if e.ds == nil {
		return false, ErrPQCheckpoint
	}
	return e.ds.Has(ctx, checkpointKey(n.String()))
}

// DelegatedRecord resolves a publisher's fallback via a configured routing
// service. Keep the signed bytes available for the owner's binding checks.
func (e *Embedded) DelegatedRecord(ctx context.Context, origin, name string) (*Record, error) {
	return delegatedRecord(ctx, origin, name, e.Offline || e.Private)
}

func (n *Node) DelegatedRecord(ctx context.Context, origin, name string) (*Record, error) {
	return delegatedRecord(ctx, origin, name, false)
}

func delegatedRecord(ctx context.Context, origin, name string, offline bool) (*Record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key, err := ipns.NameFromString(name)
	if err != nil || key.String() != name || !routingOriginAllowed(origin, offline) {
		return nil, ErrNoRecord
	}
	raw := readPQRecord(ctx, origin, name)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, ErrNoRecord
	}
	if err := ValidateRecord(name, raw); err != nil {
		return nil, err
	}
	rec, err := parseNetworkRecord(raw)
	if err != nil {
		return nil, err
	}
	root, ok := strings.CutPrefix(rec.Value, "/ipfs/")
	if !ok || root == "" || strings.Contains(root, "/") {
		return nil, ErrNoRecord
	}
	return rec, nil
}
