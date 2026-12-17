package host

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ipfs/boxo/ipns"

	"github.com/mejango/croptop/internal/atomicfile"
	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/siteidentity"
)

// Entries are immutable once installed. Publish memory and the durable pins
// together, only after the full registry has reached disk. Caller holds h.mu.
func (h *Host) save(entries ...Entry) error {
	next := registry{Mirrored: h.reg.Mirrored, Keys: maps.Clone(h.reg.Keys), Names: maps.Clone(h.reg.Names)}
	for _, e := range entries {
		if old := next.Keys[e.IPNS]; old != nil && old.Name != "" && old.Name != e.Name {
			delete(next.Names, old.Name)
		}
		if e.Name != "" {
			next.Names[e.Name] = e.IPNS
		}
		next.Keys[e.IPNS] = &e
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := atomicfile.Write(h.file(), data); err != nil {
		return err
	}
	h.reg = next
	return nil
}

func (h *Host) current(name string) Entry {
	if e := h.reg.Keys[name]; e != nil {
		return *e
	}
	return Entry{IPNS: name}
}

func (e Entry) public() Entry {
	e.Bound = len(e.Binding) > 0
	e.Record, e.Binding, e.Succession = nil, nil, nil
	e.ClaimTime = 0
	return e
}

func (h *Host) statement(w http.ResponseWriter, name, kind string) {
	h.mu.Lock()
	e := h.current(name)
	h.mu.Unlock()
	var b []byte
	switch kind {
	case "binding":
		b = e.Binding
	case "succession":
		if e.MoveConflict {
			http.Error(w, "conflicting successions", 409)
			return
		}
		b = e.Succession
	}
	if len(b) == 0 {
		http.Error(w, "not found", 404)
		return
	}
	w.Header().Set("Content-Type", "application/cbor")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}

// Verify both signatures over the binding-specific authorization before
// accepting any parts. Compare to the current pin again under the commit lock.
func authorized(name, domain string, msg, sig, binding, pq []byte) bool {
	// A key must have a single registry entry across all its encodings.
	if len(name) > 128 {
		return false
	}
	key, err := ipns.NameFromString(name)
	if err != nil || key.String() != name {
		return false
	}
	auth := siteidentity.Authorization(binding, msg)
	if !ipfs.VerifyIPNS(name, auth, sig) {
		return false
	}
	if len(binding) == 0 && len(pq) == 0 {
		return true
	}
	return siteidentity.Verify(name, binding, domain, auth, pq) == nil
}

// Unbound routing peers can only validate the standard IPNS signature.
// Keep classical records readable, but never ignore a present co-signature.
func validateUpdate(name string, binding, raw []byte) error {
	if len(binding) > 0 && ipfs.HasIPNSProof(raw) {
		_, err := ipfs.VerifyExperimentalIPNS(name, binding, raw, ipfs.PQHead{})
		return err
	}
	return ipfs.ValidateRecord(name, raw)
}

// Recheck persisted records against the current binding after restart or rebind.
func (e Entry) hostedRecord() []byte {
	if len(e.Record) > 0 && len(e.Binding) > 0 && checkHead(e.IPNS, e.CID, e.Sequence, e.Binding, e.Record) != nil {
		return nil
	}
	return e.Record
}

// Registry keys use the canonical spelling, even for routing requests
// addressed with an alternate IPNS encoding.
func (h *Host) routingEntry(name string) Entry {
	if n, err := ipns.NameFromString(name); err == nil {
		name = n.String()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.current(name)
}

func recordExpiry(raw []byte) time.Time {
	if r, err := ipns.UnmarshalRecord(raw); err == nil {
		t, _ := r.Validity()
		return t
	}
	return time.Time{}
}

// A routing PUT can refresh a hosted record, never publish a different head.
// Save only a strictly later expiry so a replay cannot shorten the lease.
func (h *Host) refreshRecord(e Entry, raw []byte) error {
	if len(e.Binding) == 0 || e.CID == "" || !ipfs.HasIPNSProof(raw) || bytes.Equal(e.Record, raw) {
		return nil
	}
	root, seq, err := signedMirrorHead(raw)
	if err != nil || root != e.CID || seq != e.Sequence {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	current := h.current(e.IPNS)
	if current.CID != root || current.Sequence != seq || !bytes.Equal(current.Binding, e.Binding) || !recordExpiry(raw).After(recordExpiry(current.Record)) {
		return nil
	}
	current.Record = raw
	return h.save(current)
}

// A routing record is optional. If relayed, it must describe exactly the
// head authorized by both keys, even when a valid older record is available.
func checkHead(name, cid string, seq uint64, binding, raw []byte) error {
	if err := validateUpdate(name, binding, raw); err != nil {
		return errors.New("invalid mirror record")
	}
	root, n, err := signedMirrorHead(raw)
	if err != nil || root != cid || n != seq {
		return errors.New("record does not match signed version")
	}
	return nil
}

type pushProof struct{ binding, succession []byte }

func readProof(r *http.Request) (pushProof, []byte, error) {
	var proof pushProof
	var sig []byte
	for k, dest := range map[string]*[]byte{"Binding": &proof.binding, "Sig-MLDSA": &sig, "Succession": &proof.succession} {
		values := r.Header.Values("X-Croptop-" + k)
		if len(values) == 0 {
			continue
		}
		if len(values) != 1 || values[0] == "" || len(values[0]) > 32768 {
			return proof, nil, errors.New("invalid proof header")
		}
		b, err := base64.StdEncoding.DecodeString(values[0])
		if err != nil || base64.StdEncoding.EncodeToString(b) != values[0] {
			return proof, nil, errors.New("invalid proof encoding")
		}
		*dest = b
	}
	return proof, sig, nil
}

// Caller holds h.mu. A second independently verified move to another
// successor cannot replace the first, even after a restart.
func (h *Host) checkProof(e Entry, proof pushProof, cid string, seq uint64) (*siteidentity.Succession, error) {
	if err := siteidentity.CheckBinding(e.IPNS, e.Binding, proof.binding); err != nil {
		return nil, err
	}
	var move *siteidentity.Succession
	if len(proof.succession) > 0 {
		if len(e.Binding) == 0 || !siteidentity.SameBinding(e.IPNS, proof.binding, e.Binding) {
			return nil, errors.New("move requires existing binding")
		}
		var err error
		move, err = siteidentity.VerifySuccession(e.IPNS, e.Binding, proof.succession)
		if err != nil {
			return nil, err
		}
		if e.MovedTo != "" && !e.MoveConflict && !bytes.Equal(e.Succession, proof.succession) {
			first, err := siteidentity.VerifySuccession(e.IPNS, e.Binding, e.Succession)
			if err != nil {
				return nil, err
			}
			if first.To != move.To || !siteidentity.SameBinding(move.To, first.ToBinding, move.ToBinding) {
				e.MoveConflict = true
				if err := h.save(e); err != nil {
					return nil, err
				}
				h.log("conflicting successions for %s", e.IPNS)
			}
		}
	}
	if e.MovedTo != "" && (cid != e.CID || seq != e.Sequence || !bytes.Equal(e.Succession, proof.succession)) {
		return nil, errors.New("site already moved")
	}
	if len(proof.binding) > 0 && e.CID != "" && seq == e.Sequence && cid != e.CID {
		return nil, errors.New("conflicting version at same sequence")
	}
	return move, nil
}

// Check the final content-addressed tree rather than the last multipart
// request. Either statement may be carried forward from a parent.
func (h *Host) checkFiles(ctx context.Context, cid string, proof pushProof) error {
	for path, want := range map[string][]byte{siteidentity.BindingPath: proof.binding, siteidentity.SuccessionPath: proof.succession} {
		file, _, err := h.Engine.OpenFile(ctx, cid, path)
		if len(want) == 0 {
			if err == nil {
				file.Close()
				return fmt.Errorf("missing proof for %s", path)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("missing %s", path)
		}
		got, err := io.ReadAll(io.LimitReader(file, int64(len(want)+1)))
		file.Close()
		if err != nil || !bytes.Equal(got, want) {
			return fmt.Errorf("unexpected %s", path)
		}
	}
	return nil
}

// A succession is terminal for the source. Claimed aliases retain the old
// owner so it cannot be reclaimed and follow the same verified redirect.
func (h *Host) commit(ctx context.Context, name, cid string, seq uint64, parent string, rec []byte, proof pushProof, recordOnly bool) (string, int, error) {
	if err := h.checkFiles(ctx, cid, proof); err != nil {
		return "", 400, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if recordOnly {
		// commitLocked rechecks the parent and terminal moves. A record-only
		// push must also retain the exact pin and advance the sequence.
		e, pending := h.current(name), h.mirrorJobs[name]
		if seq <= e.Sequence || !bytes.Equal(e.Binding, proof.binding) || (pending != nil && pending.Sequence >= seq) {
			return "", 409, errors.New("record cannot advance current version")
		}
	}
	alias, status, err := h.commitLocked(name, cid, seq, parent, rec, proof)
	if pending := h.mirrorJobs[name]; err == nil && pending != nil && conflict(h.reg.Keys[name], pending.Sequence, pending.CID, "") != "" {
		h.dropMirror(pending)
		if active, ok := h.mirrorActive[name]; ok {
			active.cancel()
		}
		h.cleanMirrorStage(pending.CID)
		h.wakeMirrors()
	}
	return alias, status, err
}

// Direct pushes and completed mirror jobs recheck authority under the same lock.
func (h *Host) commitLocked(name, cid string, seq uint64, parent string, rec []byte, proof pushProof) (string, int, error) {
	e := h.current(name)
	move, err := h.checkProof(e, proof, cid, seq)
	if err != nil {
		return "", 409, err
	}
	if msg := conflict(h.reg.Keys[name], seq, cid, parent); msg != "" {
		return "", 409, errors.New(msg)
	}
	var entries []Entry
	if move != nil && e.MovedTo == "" {
		target := h.current(move.To)
		if target.MovedTo != "" || move.To == name || siteidentity.CheckBinding(move.To, target.Binding, move.ToBinding) != nil {
			return "", 409, errors.New("conflicting successor")
		}
		if !bytes.Equal(target.Binding, move.ToBinding) {
			target.Binding = move.ToBinding
			entries = append(entries, target)
		}
		e.Succession, e.MovedTo = proof.succession, move.To
	}
	if len(proof.binding) > 0 {
		if e.CID != cid || e.Sequence != seq || !siteidentity.SameBinding(name, proof.binding, e.Binding) {
			e.Record = nil
		} else if len(rec) > 0 && !bytes.Equal(e.Record, rec) && ipfs.HasIPNSProof(e.Record) {
			if !ipfs.HasIPNSProof(rec) || recordExpiry(rec).Before(recordExpiry(e.Record)) {
				return "", 409, errors.New("cannot downgrade co-signed record")
			}
		}
	}
	e.Binding = proof.binding
	e.CID, e.Sequence, e.Updated = cid, seq, time.Now()
	if len(rec) > 0 {
		e.Record = rec
	}
	if err := h.save(append(entries, e)...); err != nil {
		return "", 500, err
	}
	return e.Name, 200, nil
}

func (h *Host) redirectMove(w http.ResponseWriter, r *http.Request, name, sub string) bool {
	sub = strings.TrimPrefix(sub, "/")
	if sub == siteidentity.BindingPath || sub == siteidentity.SuccessionPath {
		return false
	}
	h.mu.Lock()
	to := h.current(name).MovedTo
	h.mu.Unlock()
	if to == "" {
		return false
	}
	target := url.URL{Path: "/ipns/" + to + "/" + sub, RawQuery: r.URL.RawQuery}
	if hostnameOf(r) != h.Domain && strings.HasSuffix(hostnameOf(r), "."+h.Domain) {
		target.Scheme = "https"
		target.Host = h.Domain
	}
	http.Redirect(w, r, target.String(), http.StatusPermanentRedirect)
	return true
}
