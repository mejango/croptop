package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestMirrorJournalAndOrdering(t *testing.T) {
	engine := offline(t)
	dir := t.TempDir()
	roots := make([]string, 3)
	for i := range roots {
		if err := os.WriteFile(filepath.Join(dir, "page.txt"), []byte(strconv.Itoa(i)), 0600); err != nil {
			t.Fatal(err)
		}
		var err error
		roots[i], err = engine.AddDir(context.Background(), dir)
		if err != nil {
			t.Fatal(err)
		}
	}
	hostDir := t.TempDir()
	start := func() *Host {
		h := &Host{Engine: engine, DataDir: hostDir, Domain: "node.test", Trust: []string{"publish.test"}}
		if err := h.Start(); err != nil {
			t.Fatal(err)
		}
		return h
	}
	job := func(key string, index int, seq uint64) *mirrorJob {
		return &mirrorJob{IPNS: key, CID: roots[index], Base: "https://" + roots[index] + ".publish.test/", SigningHost: "publish.test", Sequence: seq, Files: []string{"page.txt"}}
	}
	submit := func(h *Host, j *mirrorJob, want int) {
		t.Helper()
		code, err := h.enqueueMirror(j)
		if code != want || (err == nil) != (want == 202) {
			t.Fatalf("submit code %d, err %v, want %d", code, err, want)
		}
	}
	h := start()
	old := job("a", 0, 4)
	submit(h, old, 202)
	active, cancel := context.WithCancel(context.Background())
	h.mirrorActive["a"] = activeMirror{cid: old.CID, cancel: cancel}
	newest := job("a", 1, 6)
	submit(h, newest, 202)
	if active.Err() == nil || h.finishMirror(old, nil) || h.reg.Keys["a"] != nil {
		t.Fatal("superseded completion advanced the registry")
	}
	delete(h.mirrorActive, "a")
	submit(h, job("a", 2, 5), 409)
	submit(h, job("a", 2, 6), 409)
	if h.finishMirror(newest, errors.New("temporarily unavailable")) || newest.Backoff != 30*time.Second {
		t.Fatal("missing first retry")
	}
	submit(h, job("a", 1, 6), 202)
	if h.mirrorJobs["a"] != newest {
		t.Fatal("duplicate reset retry")
	}
	legacy := job("b", 2, 2)
	legacy.Base = "https://legacy.example.com/files/"
	submit(h, legacy, 202)
	h = start()
	stored := h.mirrorJobs["a"]
	if stored == nil || stored.CID != newest.CID || !stored.Next.Equal(newest.Next) || h.mirrorJobs["b"] != nil {
		t.Fatal("wrong recovery of trusted retry or legacy URL")
	}
	if !h.finishMirror(stored, nil) {
		t.Fatal("verified completion did not commit")
	}
	if _, err := os.Stat(h.mirrorFile("a")); !os.IsNotExist(err) {
		t.Fatalf("completed job on disk: %v", err)
	}
	h = start()
	submit(h, job("a", 1, 6), 202)
	if len(h.mirrorJobs) != 0 || h.reg.Keys["a"].CID != newest.CID {
		t.Fatal("duplicate repeated completed work")
	}
	submit(h, job("a", 0, 6), 409)
	submit(h, job("a", 0, 5), 409)
	newer := job("a", 2, 7)
	submit(h, newer, 202)
	// Another source can have committed an equal-sequence competing head.
	h.reg.Keys["a"] = &Entry{IPNS: "a", CID: roots[0], Sequence: 7}
	if h.finishMirror(newer, nil) || h.reg.Keys["a"].CID != roots[0] || len(h.mirrorJobs) != 0 {
		t.Fatal("mirror overwrote competing direct publication")
	}
	// Publishing a durable job must fail if the journal is inaccessible.
	blocked := filepath.Dir(h.mirrorFile("c"))
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	submit(h, job("c", 1, 1), 500)
	if len(h.mirrorJobs) != 0 {
		t.Fatal("accepted volatile work after journal failure")
	}
}

func TestMirrorCapacityAndRetryLimits(t *testing.T) {
	h := &Host{DataDir: t.TempDir(), Domain: "node.test", reg: registry{Keys: map[string]*Entry{"hosted": {CID: "existing"}}}}
	if err := h.loadMirrors(); err != nil {
		t.Fatal(err)
	}
	for i := range maxNewMirrors {
		key := strconv.Itoa(i)
		h.mirrorJobs[key] = &mirrorJob{IPNS: key, CID: "shared"}
	}
	if !h.mirrorQueueFull("new") || h.mirrorQueueFull("hosted") {
		t.Fatal("missing capacity reservation for hosted sites")
	}
	for i := maxNewMirrors; i < maxPendingMirrors; i++ {
		key := strconv.Itoa(i)
		h.mirrorJobs[key] = &mirrorJob{IPNS: key, CID: "shared"}
	}
	if !h.mirrorQueueFull("hosted") {
		t.Fatal("queue is unbounded")
	}
	h.mirrorActive["1"] = activeMirror{cid: "shared"}
	if h.nextMirror() != nil {
		t.Fatal("multiple concurrent transfers for shared CID")
	}
	// Known sites can retry through a transient host outage for a day. New
	// sites have a smaller budget to release capacity if the root never exists.
	for _, tc := range []struct {
		key      string
		age      time.Duration
		failures int
		keep     bool
	}{
		{"hosted", time.Hour, 5, true}, {"new", time.Hour, 4, false}, {"hosted", 24 * time.Hour, 1, false},
	} {
		j := &mirrorJob{IPNS: tc.key, Sequence: 1, CID: "bafyfixture", Base: "https://bafyfixture.node.test/", SigningHost: h.Domain, Created: time.Now().Add(-tc.age), Failures: tc.failures, Backoff: 20 * time.Minute}
		h.mirrorJobs[tc.key] = j
		h.finishMirror(j, errors.New("unavailable"))
		if (h.mirrorJobs[tc.key] != nil) != tc.keep || j.Backoff != 30*time.Minute {
			t.Fatalf("retry policy: %+v", tc)
		}
	}
}
