package host

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ipfs/boxo/blockservice"
	offlineexchange "github.com/ipfs/boxo/exchange/offline"
	"github.com/ipfs/boxo/ipld/merkledag"
	"github.com/ipfs/go-cid"
	"github.com/mejango/croptop/internal/ipfs"
)

// Route production-shaped hostnames to a real HTTP origin on loopback.
type mirrorFixtureTransport struct{ origin *url.URL }

func (tr mirrorFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	req := r.Clone(r.Context())
	req.Host = req.URL.Host
	req.URL.Scheme, req.URL.Host = tr.origin.Scheme, tr.origin.Host
	return http.DefaultTransport.RoundTrip(req)
}

func TestMirrorResumesJANGOSizedPublication(t *testing.T) {
	ctx := context.Background()
	const publisherHost = "crop.test"
	siteDir := t.TempDir()
	paths := make([]string, 0, 6600)
	put := func(dir, path string, payload []byte) {
		t.Helper()
		local := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(local), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(local, payload, 0644); err != nil {
			t.Fatal(err)
		}
	}
	// Distinct files with a shape like 650 posts and 10 assets per post.
	for i := 0; i < 6500; i++ {
		p := fmt.Sprintf("post-%03d/file-%d.txt", i/10, i%10)
		put(siteDir, p, []byte(p))
		paths = append(paths, p)
	}
	replaced := []string{"index.html", "feed.json", "site.json"}
	for _, path := range replaced {
		put(siteDir, path, []byte("old "+path))
		paths = append(paths, path)
	}
	const media = "movie #1.mp4"
	put(siteDir, media, bytes.Repeat([]byte("previously hosted movie bytes"), 90000))
	paths = append(paths, media)
	const deleted = "unpublished.html"
	put(siteDir, deleted, []byte("removed in the missed publication"))

	engineDir, hostDir := t.TempDir(), t.TempDir()
	newEngine := func() *ipfs.Embedded {
		t.Helper()
		e := ipfs.NewEmbedded(engineDir)
		e.Offline = true
		if err := e.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { e.Stop() })
		return e
	}
	mirror := newEngine()
	oldRoot, err := mirror.AddDir(ctx, siteDir)
	if err != nil {
		t.Fatal(err)
	}
	oldPaths := append(append([]string(nil), paths...), deleted)

	publisher := offline(t)
	key, err := publisher.Keystore().Generate("author")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(siteDir, deleted)); err != nil {
		t.Fatal(err)
	}
	uploads := t.TempDir()
	files := make(map[string][]byte)
	fileCIDs := make(map[string]string)
	expectedBytes := 0
	for i := 0; i < 9; i++ {
		name := fmt.Sprintf("new-album/photo #%d.png", i)
		if i < len(replaced) {
			name = replaced[i]
		} else {
			paths = append(paths, name)
		}
		payload := bytes.Repeat([]byte{byte(i + 1)}, 245000+i)
		files[name] = payload
		dir := uploads
		if name == "index.html" { // Edited in the publication the receiver misses.
			dir = siteDir
		}
		put(dir, name, payload)
		fileCIDs[name], err = publisher.FileCID(ctx, filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		expectedBytes += len(payload)
	}
	middleRoot, err := publisher.AddDir(ctx, siteDir)
	if err != nil {
		t.Fatal(err)
	}
	latest, err := publisher.AddOver(ctx, middleRoot, uploads)
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := publisher.DirBlocks(ctx, latest)
	if err != nil {
		t.Fatal(err)
	}

	// Deliver three complete payloads, then hold the next until the receiver
	// stops. No response bytes flow from interrupted requests.
	var mu sync.Mutex
	interrupted := make(chan struct{})
	var interruptedOnce sync.Once
	duringFirstRun := true
	payloadBytes, metadataBytes, metadataReads := 0, 0, 0
	completed := make(map[string]int)
	payloadAttempts := 0
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == publisherHost && strings.HasPrefix(r.URL.Path, "/v0/host/blocks/") {
			if r.URL.Query().Get("local") != "1" {
				t.Errorf("metadata lookup can fall back to another host: %s", r.URL)
			}
			mu.Lock()
			metadataReads++
			mu.Unlock()
			b, ok := blocks[strings.TrimPrefix(r.URL.Path, "/v0/host/blocks/")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			mu.Lock()
			metadataBytes += len(b)
			mu.Unlock()
			w.Write(b)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		payload, ok := files[path]
		if !ok || r.Host != latest+"."+publisherHost {
			t.Errorf("unnecessary or unexpected content request %s%s", r.Host, r.URL.EscapedPath())
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		payloadAttempts++
		block := duringFirstRun && payloadAttempts > 3
		mu.Unlock()
		if block {
			interruptedOnce.Do(func() { close(interrupted) })
			<-r.Context().Done()
			return
		}
		n, _ := w.Write(payload)
		mu.Lock()
		completed[path]++
		payloadBytes += n
		mu.Unlock()
	}))
	t.Cleanup(origin.Close)
	originURL, err := url.Parse(origin.URL)
	if err != nil {
		t.Fatal(err)
	}

	startHost := func(e *ipfs.Embedded) (*Host, string, func()) {
		t.Helper()
		h := &Host{Domain: "node.test", Trust: []string{publisherHost}, DataDir: hostDir, Engine: e, mirrorTransport: mirrorFixtureTransport{originURL}, Log: func(s string) { t.Log(s) }}
		if err := h.Start(); err != nil {
			t.Fatal(err)
		}
		runCtx, cancel := context.WithCancel(ctx)
		stopped := make(chan struct{})
		go func() { defer close(stopped); h.Run(runCtx) }()
		node := httptest.NewServer(h)
		stop := sync.OnceFunc(func() { cancel(); node.Close(); <-stopped })
		t.Cleanup(stop)
		return h, node.URL, stop
	}
	send := func(node, root string, seq uint64, names []string) {
		t.Helper()
		body, err := json.Marshal(map[string]any{"base": "https://" + root + "." + publisherHost + "/", "files": names})
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().Unix()
		sig, err := publisher.Keystore().Sign("author", PushMessage(publisherHost, key, root, seq, now))
		if err != nil {
			t.Fatal(err)
		}
		record, err := publisher.SignRecord("author", root, seq)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest("POST", node+"/v0/host/pull", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "node.test"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Croptop-Signed-Host", publisherHost)
		req.Header.Set("X-Croptop-Ipns", key)
		req.Header.Set("X-Croptop-Cid", root)
		req.Header.Set("X-Croptop-Seq", strconv.FormatUint(seq, 10))
		req.Header.Set("X-Croptop-Time", strconv.FormatInt(now, 10))
		req.Header.Set("X-Croptop-Sig", base64.StdEncoding.EncodeToString(sig))
		req.Header.Set("X-Croptop-Record", base64.StdEncoding.EncodeToString(record))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, err := readAll(resp)
		if err != nil || resp.StatusCode != http.StatusAccepted {
			t.Fatalf("signed pull: %s %s %v", resp.Status, b, err)
		}
	}
	head := func(h *Host) string {
		h.mu.Lock()
		defer h.mu.Unlock()
		if e := h.reg.Keys[key]; e != nil {
			return e.CID
		}
		return ""
	}
	wait := func(what string, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(30 * time.Second)
		for !ready() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s", what)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	checkHomepage := func(node string, expected []byte) {
		t.Helper()
		resp, err := http.Get(node + "/ipns/" + key + "/index.html")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != 200 || !bytes.Equal(body, expected) {
			t.Fatalf("IPNS homepage: %s, %d bytes, err %v", resp.Status, len(body), err)
		}
	}

	h, node, stop := startHost(mirror)
	send(node, oldRoot, 1, oldPaths)
	wait("previous publication", func() bool { return head(h) == oldRoot })
	// No notification for the version that edited the home page and deleted a file.
	sort.Strings(paths)
	send(node, latest, 3, paths)
	select {
	case <-interrupted:
	case <-time.After(30 * time.Second):
		t.Fatal("did not reach the interrupted file request")
	}
	wait("three verified changed files on disk", func() bool {
		count := 0
		for path := range files {
			if _, err := mirror.Block(ctx, fileCIDs[path]); err == nil {
				count++
			}
		}
		return count == 3
	})
	if got := head(h); got != oldRoot {
		t.Fatalf("advanced with missing files: %s", got)
	}
	checkHomepage(node, []byte("old index.html"))
	stop()
	if err := mirror.Stop(); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	duringFirstRun = false
	mu.Unlock()
	// Both services reopen the persisted data. The author sends nothing again.
	mirror = newEngine()
	h, node, _ = startHost(mirror)
	wait("verified publication after restart", func() bool { return head(h) == latest })
	origin.Close()
	checkHomepage(node, files["index.html"])

	// Read every linked block with a strictly local exchange, including the
	// leaves of chunked media. Checking the root alone cannot prove this.
	bs := mirror.BlockService().Blockstore()
	local := merkledag.NewDAGService(blockservice.New(bs, offlineexchange.Exchange(bs)))
	root, err := cid.Decode(latest)
	if err != nil {
		t.Fatal(err)
	}
	seen := cid.NewSet()
	if err := merkledag.Walk(ctx, merkledag.GetLinksDirect(local), root, seen.Visit); err != nil {
		t.Fatalf("announced version cannot be read offline: %v", err)
	}
	target, err := mirror.Files(ctx, latest)
	if err != nil || len(target) != len(paths) {
		t.Fatalf("offline file list: got %d, want %d, err %v", len(target), len(paths), err)
	}
	for _, f := range target {
		if f.Path == deleted {
			t.Fatalf("removed file %s is still published", f.Path)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for p := range files {
		if completed[p] != 1 {
			t.Errorf("expected one complete transfer for %s; got %d", p, completed[p])
		}
	}
	if payloadBytes != expectedBytes {
		t.Fatalf("transferred %d payload bytes, want %d", payloadBytes, expectedBytes)
	}
	// One interrupted wave of at most four GETs may be reissued on restart.
	if payloadAttempts > len(files)+4 || metadataReads > 50 || metadataBytes > 256<<10 {
		t.Fatalf("excess requests: %d file GETs, %d metadata GETs (%d bytes)", payloadAttempts, metadataReads, metadataBytes)
	}
	t.Logf("%d files, %d local blocks, %d complete payloads (%d bytes), %d file request attempts including cancellation, %d metadata reads (%d bytes)", len(target), seen.Len(), len(completed), payloadBytes, payloadAttempts, metadataReads, metadataBytes)
}
