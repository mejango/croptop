package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/mejango/croptop/internal/config"
	"github.com/mejango/croptop/internal/follow"
	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/publish"
	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/internal/store"
	"github.com/mejango/croptop/internal/tpl"
	"github.com/mejango/croptop/templates"
)

func testServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake ipfs is a shell script")
	}
	root := t.TempDir()
	t.Setenv("FAKE_LOG", filepath.Join(root, "calls.log"))
	script, _ := filepath.Abs("../publish/testdata/fake-ipfs")
	node := ipfs.NewNode(script, filepath.Join(root, "ipfs"))
	st := &store.Store{Root: root}
	resolver := &tpl.Resolver{DataDir: root, Store: st, Default: templates.FS, Engine: node}
	r := &render.Renderer{Store: st, Templates: templates.FS, TemplateFor: resolver.TemplateFor, CIDs: node}
	pub := &publish.Publisher{Store: st, Node: node, Render: r, SkipPrewarm: true}
	s := &Server{
		Store: st, Pub: pub, Node: node, Follow: &follow.Store{Root: root, Engine: node},
		Tpl: resolver,
		Cfg: &config.Config{Listen: config.DefaultListen},
		UI:  fstest.MapFS{"index.html": {Data: []byte("<h1>ui</h1>")}}, Templates: templates.FS, Version: "test",
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return s, ts
}

func multipartBody(t *testing.T, fields map[string]string, files map[string][]byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	for name, data := range files {
		fw, _ := mw.CreateFormFile("attachments", name)
		fw.Write(data)
	}
	mw.Close()
	return &buf, mw.FormDataContentType()
}

func do(t *testing.T, method, url string, body io.Reader, ctype string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, body)
	req.Header.Set(ConsoleHeader, "1")
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var m map[string]any
	json.Unmarshal(b, &m)
	if m == nil {
		m = map[string]any{"_raw": string(b)}
	}
	return resp.StatusCode, m
}

func TestAPIFlow(t *testing.T) {
	s, ts := testServer(t)
	if code, m := do(t, "GET", ts.URL+"/v0/ping", nil, ""); code != 200 || m["_raw"] != "pong" {
		t.Fatalf("ping %d %v", code, m)
	}
	body, ctype := multipartBody(t, map[string]string{"name": "Test Site", "about": "hi", "template": "Croptop"}, nil)
	code, site := do(t, "POST", ts.URL+"/v0/planets/my", body, ctype)
	if code != 200 || site["id"] == nil || !strings.HasPrefix(site["ipns"].(string), "k51") {
		t.Fatalf("create %d %v", code, site)
	}
	id := site["id"].(string)
	if _, err := os.Stat(filepath.Join(s.Store.PublicDir(id), "index.html")); err != nil {
		t.Fatal("new site not rendered")
	}

	body, ctype = multipartBody(t, map[string]string{"title": "First", "content": "hello **world**", "tags": "a, b"}, map[string][]byte{"photo.png": pngBytes()})
	code, post := do(t, "POST", ts.URL+"/v0/planets/my/"+id+"/articles", body, ctype)
	if code != 200 {
		t.Fatalf("create article %d %v", code, post)
	}
	pid := post["id"].(string)
	if _, err := os.Stat(filepath.Join(s.Store.PostDir(id, pid), "photo.png")); err != nil {
		t.Fatal("attachment not stored")
	}
	if cids, _ := post["cids"].(map[string]any); cids["photo.png"] == nil {
		t.Fatalf("cid not computed: %v", post)
	}
	if _, err := os.Stat(filepath.Join(s.Store.PublicDir(id), pid, "nft.json.cid.txt")); err != nil {
		t.Fatal("nft metadata not generated")
	}
	code, list := do(t, "GET", ts.URL+"/v0/planets/my/"+id+"/articles", nil, "")
	if code != 200 {
		t.Fatalf("list %d", code)
	}
	_ = list
	code, _ = do(t, "GET", ts.URL+"/"+id+"/"+pid+"/", nil, "")
	if code != 200 {
		t.Fatalf("public post page %d", code)
	}
	code, pub := do(t, "POST", ts.URL+"/v0/planets/my/"+id+"/publish", nil, "")
	if code != 200 || pub["cid"] != "bafyFAKE" {
		t.Fatalf("publish %d %v", code, pub)
	}
	code, _ = do(t, "DELETE", ts.URL+"/v0/planets/my/"+id+"/articles/"+pid, nil, "")
	if code != 200 {
		t.Fatalf("delete %d", code)
	}
	if _, err := s.Store.Post(id, pid); err == nil {
		t.Fatal("post still exists")
	}
}

func TestAuth(t *testing.T) {
	s, ts := testServer(t)
	s.Cfg.SetPasscode("secret")
	code, _ := do(t, "GET", ts.URL+"/v0/planets/my", nil, "")
	if code != 401 {
		t.Fatalf("want 401 got %d", code)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/v0/planets/my", nil)
	req.SetBasicAuth("Croptop", "secret")
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != 200 {
		t.Fatalf("want 200 got %d", resp.StatusCode)
	}
	req.SetBasicAuth("Croptop", "wrong")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 401 {
		t.Fatalf("wrong passcode: want 401 got %d", resp.StatusCode)
	}
	// public trees stay open
	os.MkdirAll(s.Store.PublicDir("FF5F456D-904F-4EE6-8BB5-AD175C65319A"), 0o755)
	os.WriteFile(filepath.Join(s.Store.PublicDir("FF5F456D-904F-4EE6-8BB5-AD175C65319A"), "index.html"), []byte("site"), 0o644)
	code, _ = do(t, "GET", ts.URL+"/FF5F456D-904F-4EE6-8BB5-AD175C65319A/", nil, "")
	if code != 200 {
		t.Fatalf("public tree should be open: %d", code)
	}
}

// pngBytes is a 2x2 PNG.
func pngBytes() []byte {
	return []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x02\x00\x00\x00\x02\x08\x02\x00\x00\x00\xfd\xd4\x9as\x00\x00\x00\x12IDATx\x9cc\xfc\xcf\xc0\xc0\xc0\xc0\xc4\xc0\xc0\xc0\x00\x00\x0b\x08\x01\x03\xb0\xb1\x8d\xa4\x00\x00\x00\x00IEND\xaeB`\x82")
}

func TestPostControls(t *testing.T) {
	s, ts := testServer(t)
	body, ctype := multipartBody(t, map[string]string{"name": "Ctl"}, nil)
	_, site := do(t, "POST", ts.URL+"/v0/planets/my", body, ctype)
	id := site["id"].(string)
	body, ctype = multipartBody(t, map[string]string{"title": "A", "content": "x", "pinned": "true", "includeInNavigation": "true", "navigationWeight": "2"}, map[string][]byte{"b.png": pngBytes(), "a.png": pngBytes()})
	_, post := do(t, "POST", ts.URL+"/v0/planets/my/"+id+"/articles", body, ctype)
	pid := post["id"].(string)
	if post["pinned"] == nil || post["isIncludedInNavigation"] != true || post["navigationWeight"] != float64(2) {
		t.Fatalf("placement missing at creation: %v", post)
	}
	if post["heroImageWidth"] == nil {
		t.Fatalf("hero dims not computed: %v", post)
	}
	body, ctype = multipartBody(t, map[string]string{"pinned": "true", "includeInNavigation": "true", "navigationWeight": "3", "heroImage": "b.png"}, nil)
	code, upd := do(t, "POST", ts.URL+"/v0/planets/my/"+id+"/articles/"+pid, body, ctype)
	if code != 200 || upd["pinned"] != post["pinned"] || upd["isIncludedInNavigation"] != true || upd["navigationWeight"] != float64(3) || upd["heroImage"] != "b.png" {
		t.Fatalf("controls not saved: %d %v", code, upd)
	}
	var pj struct {
		Articles []map[string]any `json:"articles"`
	}
	b, _ := os.ReadFile(filepath.Join(s.Store.PublicDir(id), "planet.json"))
	json.Unmarshal(b, &pj)
	if hf, _ := pj.Articles[0]["heroImageFilename"].(string); hf != "b.png" {
		t.Fatalf("published hero %q", hf)
	}
	body, ctype = multipartBody(t, map[string]string{"pinned": "false", "heroImage": ""}, nil)
	_, upd = do(t, "POST", ts.URL+"/v0/planets/my/"+id+"/articles/"+pid, body, ctype)
	if upd["pinned"] != nil || upd["heroImage"] != nil {
		t.Fatalf("controls not cleared: %v", upd)
	}
	code, m := do(t, "POST", ts.URL+"/v0/croptop/markdown", strings.NewReader("**b**"), "text/plain")
	if code != 200 || !strings.Contains(m["_raw"].(string), "<strong>b</strong>") {
		t.Fatalf("markdown preview: %d %v", code, m)
	}
	if _, err := os.Stat(filepath.Join(s.Store.PublicDir(id), "rss.xml")); err != nil {
		t.Fatal("rss.xml not written for a new site")
	}
}

func TestFollowRoutes(t *testing.T) {
	_, ts := testServer(t)
	// the fake ipfs answers "name get" with bafyOLD and "get" writes a tree
	code, e := do(t, "POST", ts.URL+"/v0/croptop/following", strings.NewReader(`{"name":"k51followed"}`), "application/json")
	if code != 200 || e["ipns"] != "k51followed" || e["cid"] != "bafyOLD" {
		t.Fatalf("follow %d %v", code, e)
	}
	code, _ = do(t, "GET", ts.URL+"/f/k51followed/planet.json", nil, "")
	if code != 200 {
		t.Fatalf("followed tree not served: %d", code)
	}
	code, list := do(t, "GET", ts.URL+"/v0/croptop/following", nil, "")
	if code != 200 || list["_raw"] == nil && len(list) == 0 {
		t.Fatalf("list %d %v", code, list)
	}
	code, _ = do(t, "DELETE", ts.URL+"/v0/croptop/following/k51followed", nil, "")
	if code != 200 {
		t.Fatalf("unfollow %d", code)
	}
	code, _ = do(t, "GET", ts.URL+"/f/k51followed/planet.json", nil, "")
	if code != 404 {
		t.Fatalf("tree should be gone: %d", code)
	}
}

func TestTemplateForkEdit(t *testing.T) {
	s, ts := testServer(t)
	body, ctype := multipartBody(t, map[string]string{"name": "Tpl"}, nil)
	_, site := do(t, "POST", ts.URL+"/v0/planets/my", body, ctype)
	id := site["id"].(string)
	code, info := do(t, "GET", ts.URL+"/v0/croptop/sites/"+id+"/template", nil, "")
	if code != 200 || info["source"] != "default" {
		t.Fatalf("template info %d %v", code, info)
	}
	if code, _ := do(t, "POST", ts.URL+"/v0/croptop/sites/"+id+"/template/fork", nil, ""); code != 200 {
		t.Fatalf("fork %d", code)
	}
	css := "body{background:hotpink}"
	code, _ = do(t, "PUT", ts.URL+"/v0/croptop/sites/"+id+"/template/file?path=assets/style.css", strings.NewReader(css), "text/plain")
	if code != 200 {
		t.Fatalf("save %d", code)
	}
	b, _ := os.ReadFile(filepath.Join(s.Store.PublicDir(id), "assets", "style.css"))
	if string(b) != css {
		t.Fatalf("rendered site does not use the fork: %q", b)
	}
	if code, _ := do(t, "POST", ts.URL+"/v0/croptop/sites/"+id+"/template/reset", nil, ""); code != 200 {
		t.Fatalf("reset %d", code)
	}
	b, _ = os.ReadFile(filepath.Join(s.Store.PublicDir(id), "assets", "style.css"))
	if string(b) == css {
		t.Fatal("reset did not restore the default template")
	}
	code, list := do(t, "GET", ts.URL+"/v0/croptop/templates", nil, "")
	if code != 200 {
		t.Fatalf("templates %d %v", code, list)
	}
}

func TestWidgetPostRenders(t *testing.T) {
	s, ts := testServer(t)
	body, ctype := multipartBody(t, map[string]string{"name": "W"}, nil)
	_, site := do(t, "POST", ts.URL+"/v0/planets/my", body, ctype)
	id := site["id"].(string)
	content := "<div id=\"x\"></div>\n<script type=\"module\" src=\"widget.js\"></script>"
	body, ctype = multipartBody(t, map[string]string{"title": "Widget", "content": content}, map[string][]byte{"widget.js": []byte("document.getElementById('x').textContent='hi'")})
	code, post := do(t, "POST", ts.URL+"/v0/planets/my/"+id+"/articles", body, ctype)
	if code != 200 {
		t.Fatalf("create %d %v", code, post)
	}
	pid := post["id"].(string)
	if _, err := os.Stat(filepath.Join(s.Store.PublicDir(id), pid, "widget.js")); err != nil {
		t.Fatal("widget.js not in the published post folder")
	}
	// the template renders content client-side from article.json
	art, _ := os.ReadFile(filepath.Join(s.Store.PublicDir(id), pid, "article.json"))
	if !strings.Contains(string(art), `src=\"widget.js\"`) {
		t.Fatalf("script tag not in article.json content: %s", art)
	}
	page, _ := os.ReadFile(filepath.Join(s.Store.PublicDir(id), pid, "index.html"))
	if !strings.Contains(string(page), "assets/scripts/croptop.js") || !strings.Contains(string(page), `name="croptop-post" content="`+pid+`"`) {
		t.Fatal("runtime or post meta not included by the template")
	}
}

func TestPlausibleSettingsPersistAndRender(t *testing.T) {
	s, ts := testServer(t)
	body, ctype := multipartBody(t, map[string]string{"name": "Analytics test"}, nil)
	code, created := do(t, "POST", ts.URL+"/v0/planets/my", body, ctype)
	if code != 200 {
		t.Fatalf("create: %d %v", code, created)
	}
	id := created["id"].(string)
	code, result := do(t, "PUT", ts.URL+"/v0/croptop/sites/"+id, strings.NewReader(`{"custom":{"plausibleEnabled":true,"plausibleDomain":"example.test","plausibleAPIServer":"plausible.io","twitterUsername":"example","unrecognized":"ignored"}}`), "application/json")
	if code != 200 || result["plausibleEnabled"] != true || result["plausibleDomain"] != "example.test" || result["plausibleAPIServer"] != "plausible.io" {
		t.Fatalf("save: %d %v", code, result)
	}
	site, err := s.Store.Site(id)
	if err != nil {
		t.Fatal(err)
	}
	if string(site.Raw["plausibleDomain"]) != `"example.test"` || string(site.Raw["twitterUsername"]) != `"example"` {
		t.Fatal("settings were not persisted")
	}
	if _, ok := site.Raw["unrecognized"]; ok {
		t.Fatal("unknown setting was accepted")
	}
	html, err := os.ReadFile(filepath.Join(s.Store.PublicDir(id), "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), `data-domain="example.test"`) || !strings.Contains(string(html), "https://plausible.io/js/plausible.local.js") {
		t.Fatal("Plausible script not rendered")
	}
}

func TestSettingsQueuedBehindPublish(t *testing.T) {
	s, ts := testServer(t)
	body, ctype := multipartBody(t, map[string]string{"name": "Original", "template": "Croptop"}, nil)
	_, site := do(t, "POST", ts.URL+"/v0/planets/my", body, ctype)
	id := site["id"].(string)
	save := func(ctx context.Context) <-chan int {
		req := httptest.NewRequest("PUT", "/v0/croptop/sites/"+id, strings.NewReader(`{"name":"Saved","storage":"hosted"}`)).WithContext(ctx)
		req.Host = "127.0.0.1:8086"
		req.Header.Set(ConsoleHeader, "1")
		req.Header.Set("Content-Type", "application/json")
		done := make(chan int, 1)
		go func() {
			w := httptest.NewRecorder()
			ts.Config.Handler.ServeHTTP(w, req)
			done <- w.Code
		}()
		return done
	}
	s.mu.Lock()
	ctx, cancel := context.WithCancel(context.Background())
	cancelled := save(ctx)
	cancel()
	select {
	case code := <-cancelled:
		if code != http.StatusRequestTimeout {
			s.mu.Unlock()
			t.Fatalf("cancelled status %d", code)
		}
	case <-time.After(time.Second):
		s.mu.Unlock()
		<-cancelled
		t.Fatal("cancelled settings still waiting behind publish")
	}
	before, err := s.Store.Site(id)
	queued := save(context.Background())
	select {
	case code := <-queued:
		s.mu.Unlock()
		t.Fatalf("save bypassed publish lock: %d", code)
	case <-time.After(50 * time.Millisecond):
	}
	s.mu.Unlock()
	if err != nil || before.Name != "Original" {
		t.Fatal("cancelled save changed site", err)
	}
	if code := <-queued; code != 200 {
		t.Fatalf("queued status %d", code)
	}
	after, err := s.Store.Site(id)
	if err != nil || after.Name != "Saved" || !after.HostingEnabled() {
		t.Fatal("queued settings not saved", err)
	}
}

// Save & publish saves with render=skip (the publish renders right after), and
// a plain save with render=later: both answer at once, even while a publish
// holds the render lock, and the deferred render lands once the lock is free.
func TestSaveCanSkipOrDeferTheRender(t *testing.T) {
	s, ts := testServer(t)
	body, ctype := multipartBody(t, map[string]string{"name": "Test Site", "template": "Croptop"}, nil)
	_, site := do(t, "POST", ts.URL+"/v0/planets/my", body, ctype)
	id := site["id"].(string)
	page := func(pid string) string { return filepath.Join(s.Store.PublicDir(id), pid, "index.html") }
	client := &http.Client{Timeout: 5 * time.Second} // a save that waits for the lock times out instead of hanging
	save := func(render, title string) string {
		body, ctype := multipartBody(t, map[string]string{"title": title, "content": "x"}, nil)
		req, _ := http.NewRequest("POST", ts.URL+"/v0/planets/my/"+id+"/articles?render="+render, body)
		req.Header.Set("Content-Type", ctype)
		start := time.Now()
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("render=%s: %v", render, err)
		}
		defer resp.Body.Close()
		var post map[string]any
		json.NewDecoder(resp.Body).Decode(&post)
		if resp.StatusCode != 200 || time.Since(start) > 2*time.Second {
			t.Fatalf("render=%s: %d after %s", render, resp.StatusCode, time.Since(start))
		}
		return post["id"].(string)
	}

	s.mu.Lock() // a publish in progress
	held := true
	unlock := func() {
		if held {
			held = false
			s.mu.Unlock()
		}
	}
	t.Cleanup(unlock) // runs before ts.Close, so a failed save cannot hang the server's shutdown
	skipped := save("skip", "Skipped")
	later := save("later", "Later")
	_, errSkipped := os.Stat(page(skipped))
	_, errLater := os.Stat(page(later))
	unlock()
	if errSkipped == nil || errLater == nil {
		t.Fatal("a skipped or deferred save rendered while a publish held the lock")
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(page(later)); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("render=later never rendered")
		}
		time.Sleep(50 * time.Millisecond)
	}

	s.mu.Lock() // the deferred render holds s.mu until it has written everything
	s.mu.Unlock()
}

// A post saved ahead of its render (Save and publish) must already show its
// image in the app's grid, which asks for the public path.
func TestUnrenderedAttachmentIsServed(t *testing.T) {
	_, ts := testServer(t)
	body, ctype := multipartBody(t, map[string]string{"name": "Test Site", "template": "Croptop"}, nil)
	_, site := do(t, "POST", ts.URL+"/v0/planets/my", body, ctype)
	id := site["id"].(string)
	body, ctype = multipartBody(t, map[string]string{"title": "", "content": "x"}, map[string][]byte{"Screenshot at 20.09.07.png": []byte("png-bytes")})
	_, post := do(t, "POST", ts.URL+"/v0/planets/my/"+id+"/articles?render=skip", body, ctype)
	base := ts.URL + "/" + id + "/" + post["id"].(string) + "/"
	if code, m := do(t, "GET", base+"Screenshot%20at%2020.09.07.png", nil, ""); code != 200 || m["_raw"] != "png-bytes" {
		t.Fatalf("unrendered attachment: %d %v", code, m)
	}
	if code, _ := do(t, "GET", base+"missing.png", nil, ""); code != 404 {
		t.Fatalf("missing attachment: %d", code)
	}
}

func TestSiteExtensions(t *testing.T) {
	s, ts := testServer(t)
	body, ct := multipartBody(t, map[string]string{"name": "Site with extensions"}, nil)
	code, created := do(t, "POST", ts.URL+"/v0/planets/my", body, ct)
	if code != 200 {
		t.Fatal(created)
	}
	id := created["id"].(string)
	save := func(items string, want int) {
		t.Helper()
		code, result := do(t, "PUT", ts.URL+"/v0/croptop/sites/"+id, strings.NewReader(`{"custom":{"croptopExtensions":`+items+`}}`), "application/json")
		if code != want {
			t.Fatalf("save: %d %v", code, result)
		}
	}
	pkg, err := os.ReadFile("../../examples/extensions/announcement.json")
	if err != nil {
		t.Fatal(err)
	}
	save("["+string(pkg)+"]", 200)
	for _, invalid := range []string{"null", "[" + string(pkg) + "," + string(pkg) + "]", "[" + strings.Replace(string(pkg), `"origins": []`, `"origins": ["https://example.com/any"]`, 1) + "]", `[{}]`} {
		save(invalid, 400)
	}
	for _, present := range []bool{true, false} {
		if !present {
			save("[]", 200)
		}
		site, err := s.Store.Site(id)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := site.Raw["croptopExtensions"]; ok != present {
			t.Fatal("unexpected stored packages")
		}
		for _, file := range []string{"planet.json", "index.html"} {
			b, err := os.ReadFile(filepath.Join(s.Store.PublicDir(id), file))
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(b, []byte("croptopExtensions")) != present {
				t.Errorf("unexpected packages in %s, want present %t", file, present)
			}
		}
	}
}
