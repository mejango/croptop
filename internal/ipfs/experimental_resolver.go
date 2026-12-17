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

// ResolveExperimentalIPNS accepts only caller-configured routing service origins.
// It never reads a pin or a list of services from the site being resolved.
// A successful lookup commits the checkpoint before returning the destination.
func (e *Embedded) ResolveExperimentalIPNS(ctx context.Context, name string, pin []byte, origins ...string) (PQHead, error) {
	if err := ctx.Err(); err != nil {
		return PQHead{}, err
	}
	n, _, err := mobileRecordKey(name)
	if err != nil || n.String() != name || len(origins) > 4 || e.dht == nil || e.ds == nil {
		return PQHead{}, errPQRecord
	}
	if _, err = siteidentity.VerifyBinding(name, pin); err != nil {
		return PQHead{}, err
	}
	for _, origin := range origins {
		u, err := url.Parse(origin)
		if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return PQHead{}, errPQRecord
		}
		local := net.ParseIP(u.Hostname()).IsLoopback()
		if (e.Offline && !local) || (u.Scheme != "https" && !(local && u.Scheme == "http")) {
			return PQHead{}, errPQRecord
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
	return e.acceptPQRecords(ctx, name, pin, append(candidates, results...))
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

// Never rank by an unverified sequence. A newer authenticated sequence
// supersedes disagreements about older history.
func (e *Embedded) acceptPQRecords(ctx context.Context, name string, pin []byte, records [][]byte) (PQHead, error) {
	var best PQHead
	var conflict bool
	var expires time.Time
	for _, raw := range records {
		if err := ctx.Err(); err != nil {
			return PQHead{}, err
		}
		if len(raw) == 0 {
			continue
		}
		h, end, err := verifyPQCandidate(name, pin, raw)
		if err != nil || h.Sequence < best.Sequence {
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
		return PQHead{}, err
	}
	defer e.mu.Unlock()
	key := datastore.NewKey("/croptop/experimental/ipns-v1/" + name)
	next := pqCheckpoint{sha256.Sum256(pin), best}
	data, err := e.ds.Get(ctx, key)
	var saved pqCheckpoint
	switch {
	case err == nil:
		if json.Unmarshal(data, &saved) != nil || saved.Pin != next.Pin {
			return PQHead{}, ErrPQCheckpoint
		}
		if saved.Head == (PQHead{}) {
			return PQHead{}, ErrPQCheckpoint
		}
	case !errors.Is(err, datastore.ErrNotFound):
		return PQHead{}, err
	}
	if !expires.After(time.Now()) {
		return PQHead{}, ErrPQUnavailable
	}
	if err := best.checkFloor(saved.Head); err != nil {
		return PQHead{}, err
	}
	if conflict {
		return PQHead{}, ErrPQConflict
	}
	if best != saved.Head {
		b, err := json.Marshal(next)
		if err != nil {
			return PQHead{}, err
		}
		if err = e.ds.Put(ctx, key, b); err != nil {
			return PQHead{}, err
		}
		if err = e.ds.Sync(ctx, key); err != nil {
			return PQHead{}, err
		}
	}
	return best, nil
}
