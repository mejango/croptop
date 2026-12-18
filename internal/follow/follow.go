// Package follow keeps copies of other people's sites: fetched, served
// locally, and re-provided to the network so a site stays online because
// its readers host it.
package follow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/publish"
	"github.com/mejango/croptop/internal/siteidentity"
	"github.com/mejango/croptop/internal/store"
)

type Entry struct {
	Name    string          `json:"name"`              // follow address or canonical crop.top link
	IPNS    string          `json:"ipns"`              // resolved IPNS name, the folder key
	MovedTo string          `json:"movedTo,omitempty"` // current verified address, without changing local links
	CID     string          `json:"cid"`               // last fetched root
	Title   string          `json:"title"`             // planet.json name
	Checked store.AppleTime `json:"checked"`
	Changed store.AppleTime `json:"changed"`
	Error   string          `json:"error,omitempty"` // last refresh problem, cleared on success
}

// Keep verification material on disk and out of list/feed API responses.
type subscription struct {
	Entry
	Binding []byte    `json:"binding,omitempty"`
	Moves   []receipt `json:"moves,omitempty"`
	// The embedded node owns sequence checkpoints. Keep the requirement
	// per name here too, so changing engines cannot silently drop it.
	Strict   map[string]bool `json:"strictIPNS,omitempty"`
	Conflict bool            `json:"conflict,omitempty"`
}

// Keep the first verified statement even if fetching its destination fails.
type receipt struct {
	From      string
	CID       string
	Binding   []byte
	Statement []byte
	Hosted    bool
}

func (e Entry) CurrentIPNS() string {
	if e.MovedTo != "" {
		return e.MovedTo
	}
	return e.IPNS
}

type Store struct {
	Root   string
	Engine ipfs.Engine
	Log    func(string)

	mu        sync.Mutex
	transport http.RoundTripper
}

func (s *Store) log(format string, a ...any) {
	if s.Log != nil {
		s.Log(fmt.Sprintf(format, a...))
	}
}

func (s *Store) dir(ipns string) string     { return filepath.Join(s.Root, "following", ipns) }
func (s *Store) SiteDir(ipns string) string { return filepath.Join(s.dir(ipns), "site") }
func (s *Store) entryPath(ipns string) string {
	return filepath.Join(s.dir(ipns), "follow.json")
}

func (s *Store) Get(ipns string) (*Entry, error) {
	e, err := s.load(ipns)
	if err != nil {
		return nil, err
	}
	return &e.Entry, nil
}

func (s *Store) load(ipns string) (*subscription, error) {
	if !filepath.IsLocal(ipns) || filepath.Base(ipns) != ipns || ipns == "." {
		return nil, errors.New("invalid subscription")
	}
	b, err := os.ReadFile(s.entryPath(ipns))
	if err != nil {
		return nil, err
	}
	var e subscription
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, err
	}
	if e.IPNS != ipns {
		return nil, errors.New("subscription address mismatch")
	}
	return &e, nil
}

func (s *Store) save(e *subscription) error {
	if err := os.MkdirAll(s.dir(e.IPNS), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(e, "", "  ")
	tmp, err := os.CreateTemp(s.dir(e.IPNS), ".follow-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(append(b, '\n'))
	if err := tmp.Close(); err != nil {
		return err
	}
	if writeErr != nil {
		return writeErr
	}
	return os.Rename(tmp.Name(), s.entryPath(e.IPNS))
}

func (s *Store) List() ([]*Entry, error) {
	entries, err := os.ReadDir(filepath.Join(s.Root, "following"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*Entry
	for _, d := range entries {
		if e, err := s.Get(d.Name()); err == nil {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title) })
	return out, nil
}

// Follow resolves name to an IPNS name, fetches the site, and provides it.
func (s *Store) Follow(ctx context.Context, name string) (*Entry, error) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "/ipns/")
	if name == "" {
		return nil, errors.New("name is required")
	}
	ipns := name
	label, err := claimLabel(name)
	if err != nil {
		return nil, err
	}
	if label != "" {
		ipns, err = s.claimIPNS(ctx, label)
		if err != nil {
			return nil, err
		}
		name = "crop.top/" + label
	} else if !strings.HasPrefix(name, "k51") || strings.Contains(name, ".") {
		resolved, err := s.Engine.Resolve(ctx, "/ipns/"+name)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", name, err)
		}
		if !strings.HasPrefix(resolved, "/ipns/") {
			return nil, fmt.Errorf("%s points at a fixed CID, not an IPNS name", name)
		}
		ipns = strings.TrimPrefix(resolved, "/ipns/")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, err := s.Get(ipns); err == nil {
		return e, nil // already following
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	e := &subscription{Entry: Entry{Name: name, IPNS: ipns}}
	if err := s.save(e); err != nil {
		return nil, err
	}
	if _, err := s.refresh(ctx, e); err != nil {
		os.RemoveAll(s.dir(ipns))
		return nil, err
	}
	return s.Get(ipns)
}

// Refresh fetches the current version when the IPNS record moved.
func (s *Store) Refresh(ctx context.Context, ipns string) (changed bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.load(ipns)
	if err != nil {
		return false, err
	}
	return s.refresh(ctx, e)
}

func (s *Store) refresh(ctx context.Context, e *subscription) (changed bool, err error) {
	defer func() {
		if changed {
			return
		} // install already committed the new pin with the copy.
		e.Checked = store.Now()
		e.Error = ""
		if err != nil {
			e.Error = err.Error()
		}
		if saveErr := s.save(e); saveErr != nil {
			err = errors.Join(err, saveErr)
		}
	}()
	if e.Conflict {
		return false, errConflict
	}
	tmp := filepath.Join(s.dir(e.IPNS), "site.new")
	defer os.RemoveAll(tmp)
	if err := s.checkHistory(ctx, e, tmp); err != nil {
		return false, err
	}
	current, pin := e.CurrentIPNS(), e.Binding
	// A previously accepted move remains authoritative even after its
	// source expires. Retry the final destination with its signed pin.
	if e.hasMove(current) {
		last := e.Moves[len(e.Moves)-1]
		move, err := siteidentity.VerifySuccession(last.From, last.Binding, last.Statement)
		if err != nil {
			return false, err
		}
		current, pin = move.To, move.ToBinding
	}
	for {
		hosted := len(pin) != 0 && current == e.CurrentIPNS() && hostedOnCropTop(s.SiteDir(e.IPNS))
		rec, err := s.resolve(ctx, e, current, pin, hosted)
		if err != nil {
			return false, fmt.Errorf("resolve: %w", err)
		}
		cid := strings.TrimPrefix(rec.Value, "/ipfs/")
		if current == e.CurrentIPNS() && cid == e.CID && (len(pin) != 0 || !rec.HasProof) {
			if len(pin) == 0 {
				if err := s.checkUnbound(ctx, current, rec); err != nil {
					return false, err
				}
			}
			if _, statErr := os.Stat(filepath.Join(s.SiteDir(e.IPNS), "planet.json")); statErr == nil {
				s.Engine.Provide(ctx, cid)
				return false, nil
			}
		}
		binding, err := s.fetchBinding(ctx, current, pin, cid, tmp)
		if err != nil {
			return false, err
		}
		// On first contact the classical record can only locate a candidate
		// binding. Ask the checkpointing reader to select the actual update.
		// Keep pin nil so a first-contact move remains ineligible.
		checked := pin
		_, canVerify := s.Engine.(followerResolver)
		if len(binding) == 0 {
			if err := s.checkUnbound(ctx, current, rec); err != nil {
				return false, err
			}
		} else if len(pin) == 0 && canVerify {
			checked = binding
			hadProof := rec.HasProof
			rec, err = s.resolve(ctx, e, current, checked, hostedOnCropTop(tmp))
			if err != nil {
				return false, fmt.Errorf("confirm first site update: %w", err)
			}
			if hadProof && !rec.CoSigned {
				return false, ipfs.ErrPQUnavailable
			}
			if selected := strings.TrimPrefix(rec.Value, "/ipfs/"); selected != cid {
				cid = selected
				binding, err = s.fetchBinding(ctx, current, checked, cid, tmp)
				if err != nil {
					return false, err
				}
			}
		}
		// The checkpoint includes a digest of the exact binding. A rotation
		// needs an explicit checkpoint migration before it can be installed.
		if rec.CoSigned && !bytes.Equal(checked, binding) {
			return false, ipfs.ErrPQCheckpoint
		}
		statement, err := readStatement(tmp, siteidentity.SuccessionPath)
		if err != nil {
			return false, err
		}
		if statement == nil {
			return s.install(ctx, e, tmp, cid, current, binding)
		}
		if len(pin) == 0 || !siteidentity.SameBinding(current, pin, binding) {
			return false, errors.New("a move must use the previously saved site key")
		}
		move, err := siteidentity.VerifySuccession(current, pin, statement)
		if err != nil {
			return false, fmt.Errorf("verify move: %w", err)
		}
		if e.hasMove(move.To) || move.To == current {
			return false, errors.New("circular site move")
		}
		if saved, err := s.load(move.To); err == nil {
			if err := siteidentity.CheckBinding(move.To, saved.Binding, move.ToBinding); err != nil {
				return false, err
			}
		} else if !os.IsNotExist(err) {
			return false, err
		}
		if len(e.Moves) >= 16 {
			return false, errors.New("too many site moves")
		}
		m := receipt{From: current, CID: cid, Binding: pin, Statement: statement, Hosted: hosted}
		e.Moves = append(e.Moves, m)
		if m.Hosted && s.hostConflict(ctx, m) {
			e.Conflict = true
			return false, errConflict
		}
		if err := s.save(e); err != nil {
			return false, err
		}
		current, pin = move.To, move.ToBinding
	}
}

type followerResolver interface {
	ResolveFollowerIPNS(context.Context, string, []byte, ...string) (*ipfs.Record, error)
}

func (s *Store) checkCheckpoint(ctx context.Context, name string, expected bool) error {
	reader, ok := s.Engine.(interface {
		HasFollowerCheckpoint(context.Context, string) (bool, error)
	})
	if !ok {
		return nil
	}
	known, err := reader.HasFollowerCheckpoint(ctx, name)
	if err != nil {
		return err
	}
	if known != expected {
		return ipfs.ErrPQCheckpoint
	}
	return nil
}

// A fresh subscription can have a prior checkpoint, e.g. after unfollow.
func (s *Store) checkUnbound(ctx context.Context, name string, rec *ipfs.Record) error {
	if rec.HasProof {
		return ipfs.ErrPQCheckpoint
	}
	return s.checkCheckpoint(ctx, name, false)
}

func (s *Store) resolve(ctx context.Context, e *subscription, name string, pin []byte, hosted bool) (*ipfs.Record, error) {
	resolver, ok := s.Engine.(followerResolver)
	if !ok && len(e.Strict) > 0 {
		return nil, ipfs.ErrPQUnavailable
	}
	if e.Strict[name] {
		if err := s.checkCheckpoint(ctx, name, true); err != nil {
			return nil, err
		}
	}
	if !ok || len(pin) == 0 {
		return s.Engine.NetworkRecord(ctx, name)
	}
	var origins []string
	if hosted {
		origins = []string{publish.DefaultHost}
	}
	rec, err := resolver.ResolveFollowerIPNS(ctx, name, pin, origins...)
	if err != nil {
		return nil, err
	}
	if (e.Strict[name] || rec.HasProof) && !rec.CoSigned {
		return nil, ipfs.ErrPQUnavailable
	}
	if rec.CoSigned && !e.Strict[name] {
		if e.Strict == nil {
			e.Strict = make(map[string]bool)
		}
		e.Strict[name] = true
		// A download can fail or be interrupted after the embedded node
		// advances its checkpoint. Persist the engine requirement first.
		if err := s.save(e); err != nil {
			return nil, err
		}
	}
	return rec, nil
}

func (s *Store) fetchBinding(ctx context.Context, current string, pin []byte, cid, tmp string) ([]byte, error) {
	if err := os.RemoveAll(tmp); err != nil {
		return nil, err
	}
	if err := publish.FetchSite(ctx, s.Engine, current, cid, tmp, s.log); err != nil {
		return nil, err
	}
	binding, err := readStatement(tmp, siteidentity.BindingPath)
	if err != nil {
		return nil, err
	}
	if err := siteidentity.CheckBinding(current, pin, binding); err != nil {
		return nil, fmt.Errorf("verify site binding: %w", err)
	}
	return binding, nil
}

var errConflict = errors.New("conflicting signed site moves detected; automatic updates stopped")

func (e *subscription) hasMove(name string) bool {
	for _, m := range e.Moves {
		if m.From == name {
			return true
		}
	}
	return false
}

// Retired names can expire. Only another verified, contradictory statement
// can stop a subscription to an already verified destination.
func (s *Store) checkHistory(ctx context.Context, e *subscription, tmp string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for _, m := range e.Moves {
		if m.Hosted && s.hostConflict(ctx, m) {
			e.Conflict = true
			return errConflict
		}
		rec, err := s.resolve(ctx, e, m.From, m.Binding, m.Hosted)
		if err != nil || rec.Value == "/ipfs/"+m.CID {
			continue
		}
		if err := os.RemoveAll(tmp); err != nil {
			return err
		}
		if err := publish.FetchSite(ctx, s.Engine, m.From, strings.TrimPrefix(rec.Value, "/ipfs/"), tmp, s.log); err != nil {
			continue
		}
		raw, err := readStatement(tmp, siteidentity.SuccessionPath)
		if err != nil || raw == nil {
			continue
		}
		if m.conflicts(raw) {
			e.Conflict = true
			return errConflict
		}
	}
	return nil
}

func (m receipt) conflicts(raw []byte) bool {
	other, err := siteidentity.VerifySuccession(m.From, m.Binding, raw)
	if err != nil {
		return false
	}
	first, err := siteidentity.VerifySuccession(m.From, m.Binding, m.Statement)
	return err == nil && (first.To != other.To || !siteidentity.SameBinding(first.To, first.ToBinding, other.ToBinding))
}

// Only consult crop.top for a previously saved site explicitly hosted there.
// Never send requests to a host URL supplied by a remote site.
func hostedOnCropTop(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "planet.json"))
	var site store.Site
	return err == nil && json.Unmarshal(b, &site) == nil && site.HostingEnabled() && publish.HostOf(&site) == publish.DefaultHost
}

func (s *Store) hostConflict(ctx context.Context, m receipt) bool {
	client := http.Client{Timeout: 3 * time.Second, Transport: s.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, publish.DefaultHost+"/v0/host/keys/"+m.From+"/succession", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		return true
	}
	if resp.StatusCode != http.StatusOK {
		return false
	}
	raw, err := statementBytes(resp.Body)
	return err == nil && m.conflicts(raw)
}

func readStatement(dir, path string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return statementBytes(f)
}

func statementBytes(f io.Reader) ([]byte, error) {
	const limit = 32 << 10
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > limit {
		return nil, errors.New("invalid site identity statement size")
	}
	return data, nil
}

func (s *Store) install(ctx context.Context, e *subscription, tmp, cid, current string, binding []byte) (bool, error) {
	ipns := e.IPNS
	title := e.Title
	b, err := os.ReadFile(filepath.Join(tmp, "planet.json"))
	if err != nil {
		return false, err
	}
	var pj *struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(b, &pj) != nil || pj == nil {
		return false, errors.New("invalid planet.json")
	}
	if pj.Name != "" {
		title = pj.Name
	}
	previous := filepath.Join(s.dir(ipns), "site.previous")
	if err := os.RemoveAll(previous); err != nil {
		return false, err
	}
	if err := os.Rename(s.SiteDir(ipns), previous); err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if err := os.Rename(tmp, s.SiteDir(ipns)); err != nil {
		os.Rename(previous, s.SiteDir(ipns))
		return false, err
	}
	next := *e
	next.Binding = binding
	if current != ipns {
		next.MovedTo = current
	}
	next.CID, next.Title, next.Changed = cid, title, store.Now()
	next.Checked, next.Error = next.Changed, ""
	if err := s.save(&next); err != nil {
		if restoreErr := os.Rename(s.SiteDir(ipns), tmp); restoreErr != nil {
			return false, errors.Join(err, restoreErr)
		}
		if restoreErr := os.Rename(previous, s.SiteDir(ipns)); restoreErr != nil && !os.IsNotExist(restoreErr) {
			return false, errors.Join(err, restoreErr)
		}
		return false, err
	}
	*e = next
	defer os.RemoveAll(previous)
	if err := s.Engine.Provide(ctx, cid); err != nil {
		s.log("provide %s: %v", title, err)
	}
	s.log("following %s at %s", title, cid)
	return true, nil
}

func (s *Store) Unfollow(ipns string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.Get(ipns); err != nil {
		return fmt.Errorf("not following %s", ipns)
	}
	return os.RemoveAll(s.dir(ipns))
}

// ProvideAll re-announces every followed root.
func (s *Store) ProvideAll(ctx context.Context) {
	list, _ := s.List()
	for _, e := range list {
		if e.CID != "" {
			s.Engine.Provide(ctx, e.CID)
		}
	}
}

// Run refreshes every followed site now and then every interval.
func (s *Store) Run(ctx context.Context, every time.Duration) {
	refresh := func() {
		list, _ := s.List()
		for _, e := range list {
			if _, err := s.Refresh(ctx, e.IPNS); err != nil {
				s.log("refresh %s: %v", e.Title, err)
			}
		}
	}
	refresh()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			refresh()
		}
	}
}
