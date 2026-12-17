package host

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/siteidentity"
)

type renewalTransport func(*http.Request) (*http.Response, error)

func (f renewalTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMirrorRenewalChecksOnlyLaggingKnownReplicas(t *testing.T) {
	const origin = "crop.test"
	const cid = "bafybeigdfeslmj3qh7cwiehrd5l4cfq6qhgctcxxlk6ou3y3ywq5wfqil4"
	node := ipfs.NewEmbedded(t.TempDir())
	name, err := node.Keystore().Generate("site")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := node.SignRecord("site", cid, 7)
	if err != nil {
		t.Fatal(err)
	}
	h := &Host{
		Domain: "node.test", Trust: []string{origin}, Engine: node, DataDir: t.TempDir(),
		reg: registry{Keys: make(map[string]*Entry)}, mirrorChecks: make(chan struct{}, 1), routingSlots: make(chan struct{}, 1),
	}
	if err := h.loadMirrors(); err != nil {
		t.Fatal(err)
	}
	var probes atomic.Int32
	started, finish := make(chan struct{}, 1), make(chan struct{})
	inventory, _ := json.Marshal(map[string]any{"ipns": name, "cid": cid, "sequence": 7, "files": []string{"index.html", "old/movie.mp4"}})
	h.mirrorTransport = renewalTransport(func(r *http.Request) (*http.Response, error) {
		probes.Add(1)
		if r.URL.Scheme != "https" || r.URL.Host != origin || r.URL.Path != "/v0/host/keys/"+name ||
			r.URL.Query().Get("mirror") != cid || r.URL.Query().Get("sequence") != "7" {
			return nil, fmt.Errorf("unexpected mirror lookup: %s", r.URL)
		}
		started <- struct{}{}
		<-finish
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(inventory))}, nil
	})
	h.reconcileRenewal(origin, name, rec) // never mirrored
	h.reg.Keys[name] = &Entry{IPNS: name, CID: cid, Sequence: 6}
	h.reconcileRenewal(origin, name, rec) // same content at a newer sequence
	h.reg.Keys[name].CID, h.reg.Keys[name].Sequence = "older", 9
	h.reconcileRenewal(origin, name, rec) // stale renewal
	h.reg.Keys[name].Sequence = 6
	for _, hint := range []string{"", "other.test", "node.test", origin + ":443", "https://" + origin, origin + "/foo", "user@" + origin} {
		h.reconcileRenewal(hint, name, rec)
	}
	if len(h.mirrorChecks) != 0 || probes.Load() != 0 {
		t.Fatal("already current, stale, unknown or untrusted renewals triggered a check")
	}
	put := func(b []byte) int {
		r := httptest.NewRequest("PUT", "/routing/v1/ipns/"+name, bytes.NewReader(b))
		r.Header.Set("X-Croptop-Mirror-Origin", origin)
		w := httptest.NewRecorder()
		h.serveRouting(w, r, name)
		return w.Code
	}
	if _, err := node.Keystore().Generate("other"); err != nil {
		t.Fatal(err)
	}
	wrong, err := node.SignRecord("other", cid, 7)
	if err != nil {
		t.Fatal(err)
	}
	if code := put(wrong); code != 400 || len(h.mirrorChecks) != 0 {
		t.Fatalf("record signed by another key triggered a check, status %d", code)
	}
	if code := put(rec); code != 200 {
		t.Fatalf("routing renewal: status %d", code)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("missing mirror lookup")
	}
	h.reconcileRenewal(origin, name, rec) // duplicate while the lookup is in progress
	close(finish)
	deadline := time.Now().Add(2 * time.Second)
	for len(h.mirrorChecks) > 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	h.mu.Lock()
	job := h.mirrorJobs[name]
	delete(h.mirrorCheckAfter, name) // simulate next cron, while queued
	h.mu.Unlock()
	if job == nil || job.CID != cid || job.Sequence != 7 || !bytes.Equal(job.Record, rec) ||
		job.SigningHost != origin || job.Base != "https://"+cid+"."+origin+"/" || len(job.Files) != 2 {
		t.Fatalf("missing confirmed head in queue: %+v", job)
	}
	h.reconcileRenewal(origin, name, rec)
	renewed, err := node.SignRecord("site", cid, 8)
	if err != nil {
		t.Fatal(err)
	}
	h.reconcileRenewal(origin, name, renewed)
	if probes.Load() != 1 || len(h.mirrorChecks) != 0 {
		t.Fatalf("duplicate or pending renewal repeated lookup, count=%d", probes.Load())
	}
}

func TestMirrorRenewalRejectsUnconfirmedInventory(t *testing.T) {
	job := mirrorJob{IPNS: "key", CID: "cid", Sequence: 3, SigningHost: "crop.test"}
	for _, tc := range []struct {
		label string
		code  int
		body  string
	}{
		{"old worker without inventory", 200, `{"ipns":"key","cid":"cid","sequence":3}`},
		{"wrong key", 200, `{"ipns":"other","cid":"cid","sequence":3,"files":["i"]}`},
		{"wrong root", 200, `{"ipns":"key","cid":"other","sequence":3,"files":["i"]}`},
		{"wrong sequence", 200, `{"ipns":"key","cid":"cid","sequence":4,"files":["i"]}`},
		{"missing sequence", 200, `{"ipns":"key","cid":"cid","files":["i"]}`},
		{"redirect", 302, ""},
		{"conflict", 409, ""},
		{"oversized", 200, strings.Repeat(" ", maxMirrorInventory+1)},
	} {
		t.Run(tc.label, func(t *testing.T) {
			var calls int
			h := &Host{mirrorTransport: renewalTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: tc.code, Header: http.Header{"Location": {"https://elsewhere.test"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			if err := h.confirmMirror(&job); err == nil || calls != 1 || job.Files != nil {
				t.Fatalf("unconfirmed inventory accepted or followed (%d requests): %v", calls, err)
			}
		})
	}
}

func TestBoundMirrorRenewalAndRecovery(t *testing.T) {
	const domain = "crop.test"
	const cid = "bafybeigdfeslmj3qh7cwiehrd5l4cfq6qhgctcxxlk6ou3y3ywq5wfqil4"
	h := &Host{Domain: domain, Engine: offline(t), DataDir: t.TempDir()}
	if err := h.Start(); err != nil {
		t.Fatal(err)
	}
	keys := h.Engine.Keystore()
	name, err := keys.Generate("bound")
	if err != nil {
		t.Fatal(err)
	}
	binding, err := keys.Binding("bound")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := h.Engine.SignRecord("bound", cid, 7)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.save(Entry{IPNS: name, Binding: binding, Name: "alias", ClaimTime: 12}); err != nil {
		t.Fatal(err)
	}
	inventory := map[string]any{"ipns": name, "cid": cid, "sequence": 7, "files": []string{siteidentity.BindingPath}}
	h.mirrorTransport = renewalTransport(func(*http.Request) (*http.Response, error) {
		b, _ := json.Marshal(inventory)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
	})
	attempt := func() error {
		return h.confirmMirror(&mirrorJob{IPNS: name, CID: cid, Record: rec, Sequence: 7, SigningHost: domain, Base: "https://" + cid + "." + domain + "/"})
	}
	if attempt() == nil {
		t.Fatal("accepted legacy proof after binding")
	}
	ts := time.Now().Add(-time.Hour).Unix()
	msg := siteidentity.Authorization(binding, PushMessage(domain, name, cid, 7, ts))
	inventory["time"], inventory["binding"] = ts, binding
	inventory["sig"], err = keys.Sign("bound", msg)
	if err != nil {
		t.Fatal(err)
	}
	if attempt() == nil {
		t.Fatal("accepted incomplete proof")
	}
	inventory["sig_mldsa"], err = keys.SignMLDSA("bound", siteidentity.PushDomain, msg)
	if err != nil {
		t.Fatal(err)
	}
	valid := rec
	rec = classicalUpdate(t, keys, "bound", cid, 7, true)
	if attempt() == nil {
		t.Fatal("malformed co-signature accepted for renewal")
	}
	rec = valid
	if err := attempt(); err != nil {
		t.Fatal(err)
	}
	bad := *h.mirrorJobs[name]
	bad.Record = classicalUpdate(t, keys, "bound", cid, 7, true)
	if err := h.saveMirror(&bad); err != nil {
		t.Fatal(err)
	}
	if err := h.Start(); err != nil {
		t.Fatal(err)
	}
	if h.mirrorJobs[name] != nil {
		t.Fatal("recovered invalid signed record")
	}
	// Recover a missed notification via the Worker's authenticated
	// inventory even though the replica already holds the same files.
	h.Trust = []string{domain}
	e := h.current(name)
	e.CID, e.Sequence = cid, 6
	if err := h.save(e); err != nil {
		t.Fatal(err)
	}
	h.reconcileRenewal(domain, name, rec)
	select {
	case h.mirrorChecks <- struct{}{}: // the single inventory check completed
		<-h.mirrorChecks
	case <-time.After(5 * time.Second):
		t.Fatal("missed update check timed out")
	}
	if h.mirrorJobs[name] == nil {
		t.Fatal("missed same-root update was not queued")
	}
	if err := h.Start(); err != nil {
		t.Fatal(err)
	}
	job := h.mirrorJobs[name]
	if job == nil || !bytes.Equal(job.Binding, binding) || !h.finishMirror(job, nil) {
		t.Fatal("lost verified job on restart")
	}
	if err := h.Start(); err != nil {
		t.Fatal(err)
	}
	e = h.current(name)
	if e.CID != cid || e.ClaimTime != 12 || e.Name != "alias" || !bytes.Equal(e.Binding, binding) || !h.mirrored(job) {
		t.Fatal("mirror lost identity or registry state")
	}
}
