package host

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ipfs/boxo/ipns"
	"github.com/ipfs/go-cid"
	"github.com/mejango/croptop/internal/atomicfile"
)

const (
	mirrorWorkers     = 2
	maxPendingMirrors = 64
	maxNewMirrors     = 48 // leave room for previously hosted sites
	maxMirrorAge      = 24 * time.Hour
)

// Only the latest signed version for each site needs the host's disk or workers.
type mirrorJob struct {
	IPNS, CID, Base, SigningHost string
	Sequence                     uint64
	Record                       []byte
	Files                        []string
	Binding, Succession          []byte
	Created, Next                time.Time
	Failures                     int
	Backoff                      time.Duration
}

type activeMirror struct {
	cid    string
	cancel context.CancelFunc
}

func (h *Host) mirrorFile(key string) string {
	return filepath.Join(h.DataDir, "host", "mirror-jobs", fmt.Sprintf("%x.json", sha256.Sum256([]byte(key))))
}

func (h *Host) saveMirror(j *mirrorJob) error {
	b, err := json.Marshal(j)
	if err != nil {
		return err
	}
	return atomicfile.Write(h.mirrorFile(j.IPNS), b)
}

func (h *Host) loadMirrors() error {
	h.mirrorJobs = make(map[string]*mirrorJob)
	h.mirrorActive = make(map[string]activeMirror)
	h.mirrorWake = make(chan struct{})
	dir := filepath.Dir(h.mirrorFile(""))
	files, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, f := range files {
		if filepath.Ext(f.Name()) != ".json" {
			continue
		}
		path := filepath.Join(dir, f.Name())
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		j := new(mirrorJob)
		if err := json.Unmarshal(b, j); err != nil {
			return fmt.Errorf("mirror job %s: %w", f.Name(), err)
		}
		if h.mirrorFile(j.IPNS) != path || !cidRe.MatchString(j.CID) {
			return fmt.Errorf("invalid mirror job %s", f.Name())
		}
		invalidRecord := len(j.Record) > 0 && checkHead(j.IPNS, j.CID, j.Sequence, j.Binding, j.Record) != nil
		if invalidRecord {
			h.log("discarding mirror with invalid signed record for %s", j.IPNS)
		}
		if invalidRecord || !h.canonicalMirrorBase(j.CID, j.Base, j.SigningHost) || time.Since(j.Created) >= maxMirrorAge || conflict(h.reg.Keys[j.IPNS], j.Sequence, j.CID, "") != "" || h.mirrored(j) {
			if err := os.Remove(path); err != nil {
				return err
			}
			continue
		}
		h.mirrorJobs[j.IPNS] = j
	}
	stage := filepath.Join(h.DataDir, "host", "mirror-staging")
	entries, err := os.ReadDir(stage)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, e := range entries {
		if cidRe.MatchString(e.Name()) {
			h.cleanMirrorStage(e.Name())
		}
	}
	return nil
}

// The signing host is trusted only when configured by the operator. The hostname
// supplied on an incoming request alone never grants a retry or block API access.
func (h *Host) canonicalMirrorBase(c, base, signingHost string) bool {
	trusted := strings.EqualFold(signingHost, h.Domain) || h.trustsForwarder(signingHost)
	return trusted && signingHost != "" && (base == "https://"+c+"."+signingHost+"/" || base == "https://"+c+"."+signingHost)
}

func validMirrorPath(rel string) bool {
	return fs.ValidPath(rel) && rel != "." && !strings.ContainsAny(rel, "\\\x00") && filepath.IsLocal(filepath.FromSlash(rel))
}

func (h *Host) mirrored(j *mirrorJob) bool {
	e := h.reg.Keys[j.IPNS]
	return e != nil && e.Sequence == j.Sequence && e.CID == j.CID && h.reg.Mirrored[j.IPNS] == j.CID
}

// mirrorNeeded is a cheap preflight for an already validated renewal.
func (h *Host) mirrorNeeded(key, c string, seq uint64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if e := h.reg.Keys[key]; e != nil && e.CID != "" && e.Sequence >= seq {
		return false
	}
	pending := h.mirrorJobs[key]
	return pending == nil || (pending.CID != c && pending.Sequence < seq)
}

func (h *Host) enqueueMirror(j *mirrorJob) (int, error) {
	if _, err := cid.Decode(j.CID); err != nil || !cidRe.MatchString(j.CID) {
		return 400, errors.New("bad cid")
	}
	u, err := url.Parse(j.Base)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return 400, errors.New("invalid mirror source")
	}
	if len(j.Files) > 100_000 || len(j.Record) > ipns.MaxRecordSize {
		return 400, errors.New("mirror inventory or record too large")
	}
	for i, rel := range j.Files {
		rel = strings.TrimPrefix(rel, "/") // older senders can name files relative to the root slash
		if len(rel) > 4096 || !validMirrorPath(rel) {
			return 400, errors.New("invalid mirror path")
		}
		j.Files[i] = rel
	}
	if len(j.Record) > 0 {
		if err := checkHead(j.IPNS, j.CID, j.Sequence, j.Binding, j.Record); err != nil {
			return 400, err
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, err := h.checkProof(h.current(j.IPNS), j.proof(), j.CID, j.Sequence); err != nil {
		return 409, err
	}
	if msg := conflict(h.reg.Keys[j.IPNS], j.Sequence, j.CID, ""); msg != "" {
		return 409, errors.New(msg)
	}
	old := h.mirrorJobs[j.IPNS]
	if old != nil {
		if old.Sequence > j.Sequence || old.Sequence == j.Sequence && old.CID != j.CID {
			return 409, fmt.Errorf("host is mirroring sequence %d", old.Sequence)
		}
		if old.Sequence == j.Sequence && (h.canonicalMirrorBase(old.CID, old.Base, old.SigningHost) || !h.canonicalMirrorBase(j.CID, j.Base, j.SigningHost)) {
			return 202, nil
		}
	} else if h.mirrored(j) {
		return 202, nil
	} else if h.mirrorQueueFull(j.IPNS) {
		return 503, errors.New("mirror queue is full")
	}
	j.Created = time.Now()
	if err := h.saveMirror(j); err != nil {
		h.log("journal mirror %s: %v", j.IPNS, err)
		return 500, errors.New("could not save mirror job")
	}
	h.mirrorJobs[j.IPNS] = j
	if active, ok := h.mirrorActive[j.IPNS]; ok {
		active.cancel()
	}
	if old != nil && old.CID != j.CID {
		h.cleanMirrorStage(old.CID)
	}
	h.wakeMirrors()
	return 202, nil
}

// Reserve part of the queue for hosted sites when first-time mirrors stall.
func (h *Host) mirrorQueueFull(key string) bool {
	if len(h.mirrorJobs) >= maxPendingMirrors {
		return true
	}
	if e := h.reg.Keys[key]; e != nil && e.CID != "" {
		return false
	}
	newSites := 0
	for key := range h.mirrorJobs {
		if e := h.reg.Keys[key]; e == nil || e.CID == "" {
			newSites++
		}
	}
	return newSites >= maxNewMirrors
}

// Called with mu held, or before startup. Several site keys may own one root.
func (h *Host) cleanMirrorStage(root string) {
	for _, j := range h.mirrorJobs {
		if j.CID == root {
			return
		}
	}
	for _, active := range h.mirrorActive {
		if active.cid == root {
			return
		}
	}
	if err := os.RemoveAll(filepath.Join(h.DataDir, "host", "mirror-staging", root)); err != nil {
		h.log("clean mirror staging %s: %v", root, err)
	}
}

func (h *Host) wakeMirrors() { close(h.mirrorWake); h.mirrorWake = make(chan struct{}) }

// nextMirror skips active sites and CIDs. A CID can be shared by multiple
// authors, and only one transfer may write its on-disk checkpoints at a time.
func (h *Host) nextMirror() *mirrorJob {
	var next *mirrorJob
	for _, j := range h.mirrorJobs {
		if _, ok := h.mirrorActive[j.IPNS]; ok {
			continue
		}
		shared := false
		for _, active := range h.mirrorActive {
			if active.cid == j.CID {
				shared = true
				break
			}
		}
		if !shared && (next == nil || j.Next.Before(next.Next)) {
			next = j
		}
	}
	return next
}

func (h *Host) mirrorWorker(ctx context.Context) {
	for ctx.Err() == nil {
		h.mu.Lock()
		j := h.nextMirror()
		if j == nil || time.Now().Before(j.Next) {
			var due <-chan time.Time
			if j != nil {
				due = time.After(time.Until(j.Next))
			}
			wake := h.mirrorWake
			h.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-wake:
			case <-due:
			}
			continue
		}
		work, cancel := context.WithTimeout(ctx, 30*time.Minute)
		h.mirrorActive[j.IPNS] = activeMirror{j.CID, cancel}
		h.mu.Unlock()
		err := h.materializeMirror(work, j.CID, j.Base, j.SigningHost, j.Files)
		if err == nil {
			err = h.checkFiles(work, j.CID, j.proof())
		}
		h.mu.Lock()
		committed := ctx.Err() == nil && h.finishMirror(j, err)
		h.mu.Unlock()
		if committed {
			h.log("mirrored %s: %d files, sequence %d -> %s", j.IPNS, len(j.Files), j.Sequence, j.CID)
			h.Engine.Provide(work, j.CID)
			if len(j.Record) > 0 {
				if err := h.Engine.PutRecord(work, j.IPNS, j.Record); err != nil {
					h.log("record for %s: %v", j.IPNS, err)
				}
			}
		}
		cancel()
		h.mu.Lock()
		delete(h.mirrorActive, j.IPNS)
		h.cleanMirrorStage(j.CID)
		h.wakeMirrors()
		h.mu.Unlock()
	}
}

// finishMirror rechecks both proposed and published heads under the registry
// lock. Neither a newer notification nor a direct push can be overwritten.
func (h *Host) finishMirror(j *mirrorJob, err error) bool {
	if h.mirrorJobs[j.IPNS] != j {
		return false
	}
	entry := h.reg.Keys[j.IPNS]
	if conflict(entry, j.Sequence, j.CID, "") != "" {
		h.dropMirror(j)
		return false
	}
	if err == nil {
		err = h.commitMirror(j)
	}
	if err == nil {
		h.dropMirror(j)
		return true
	}
	j.Failures++
	j.Backoff = min(max(30*time.Second, j.Backoff*2), 30*time.Minute)
	j.Next = time.Now().Add(j.Backoff)
	// Legacy pull bodies can name arbitrary sources. Never automatically retry
	// them. A missing site on a trusted host also has a finite retry budget.
	if !h.canonicalMirrorBase(j.CID, j.Base, j.SigningHost) || j.Next.Sub(j.Created) >= maxMirrorAge || ((entry == nil || entry.CID == "") && j.Failures >= 5) {
		h.log("pull %s stopped after %d attempt(s): %v", j.CID, j.Failures, err)
		h.dropMirror(j)
		return false
	}
	h.log("pull %s: %v; retry after %s", j.CID, err, j.Backoff)
	if err := h.saveMirror(j); err != nil {
		h.log("save mirror retry %s: %v", j.IPNS, err)
	}
	return false
}

func (h *Host) dropMirror(j *mirrorJob) {
	if err := os.Remove(h.mirrorFile(j.IPNS)); err != nil && !errors.Is(err, os.ErrNotExist) {
		h.log("remove mirror job %s: %v", j.IPNS, err)
	}
	delete(h.mirrorJobs, j.IPNS)
}

func (j *mirrorJob) proof() pushProof { return pushProof{binding: j.Binding, succession: j.Succession} }

// Both the old registry head and the new authenticated job are recoverable
// until the complete root is recorded in the registry.
func (h *Host) commitMirror(j *mirrorJob) error {
	if h.reg.Mirrored == nil {
		h.reg.Mirrored = make(map[string]string)
	}
	prior := h.reg.Mirrored[j.IPNS]
	h.reg.Mirrored[j.IPNS] = j.CID
	if _, _, err := h.commitLocked(j.IPNS, j.CID, j.Sequence, "", j.Record, j.proof()); err != nil {
		if prior == "" {
			delete(h.reg.Mirrored, j.IPNS)
		} else {
			h.reg.Mirrored[j.IPNS] = prior
		}
		return err
	}
	return nil
}
