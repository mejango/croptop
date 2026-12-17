package host

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/mejango/croptop/internal/siteidentity"
)

func TestBoundHost(t *testing.T) {
	const domain = "crop.test"
	ctx := context.Background()
	h := &Host{Domain: domain, Engine: offline(t), DataDir: t.TempDir()}
	if err := h.Start(); err != nil {
		t.Fatal(err)
	}
	siteNode := offline(t)
	keys := siteNode.Keystore()
	site := func(key string) (string, []byte) {
		t.Helper()
		ipns, err := keys.Generate(key)
		if err != nil {
			t.Fatal(err)
		}
		b, err := keys.Binding(key)
		if err != nil {
			t.Fatal(err)
		}
		return ipns, b
	}
	name, binding := site("old")
	to, next := site("new")
	other, otherBinding := site("other")
	now := time.Now().Unix()
	send := func(r *http.Request, code int) *httptest.ResponseRecorder {
		t.Helper()
		r.Host = domain
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s: expected %d, got %d %.120s", r.URL.Path, code, w.Code, w.Body.String())
		}
		return w
	}
	get := func(p string, code int) *httptest.ResponseRecorder {
		t.Helper()
		return send(httptest.NewRequest("GET", p, nil), code)
	}
	sign := func(domain string, b, msg []byte) ([]byte, []byte) {
		t.Helper()
		auth := siteidentity.Authorization(b, msg)
		sig, err := keys.Sign("old", auth)
		if err != nil {
			t.Fatal(err)
		}
		if len(b) == 0 {
			return sig, nil
		}
		pq, err := keys.SignMLDSA("old", domain, auth)
		if err != nil {
			t.Fatal(err)
		}
		return sig, pq
	}
	claim := func(alias string, ts int64, b []byte, strip bool, code int) {
		t.Helper()
		sig, pq := sign(siteidentity.ClaimDomain, b, ClaimMessage(domain, alias, name, ts))
		if strip {
			b, pq = nil, nil
		}
		raw, err := json.Marshal(map[string]any{"name": alias, "ipns": name, "time": ts, "sig": sig, "sig_mldsa": pq, "binding": b})
		if err != nil {
			t.Fatal(err)
		}
		send(httptest.NewRequest("POST", "/v0/host/names", bytes.NewReader(raw)), code)
	}
	claim("first", now, binding, true, 403)
	claim("first", now, nil, false, 200)
	claim("first", now, binding, false, 200)
	claim("second", now+1, binding, false, 200)
	claim("second", now+1, binding, false, 200)
	claim("first", now, binding, false, 409)
	claim("first", now+2, nil, false, 403)
	original := h.DataDir
	h.DataDir = h.file() // a regular file makes the registry write fail
	claim("first", now+2, binding, false, 500)
	h.DataDir = original
	get("/v0/host/names/first", 404)
	if !bytes.Contains(get("/v0/host/names/second", 200).Body.Bytes(), []byte(`"bound":true`)) {
		t.Fatal("name lost pin")
	}
	path := "/v0/host/keys/" + name
	if err := h.Start(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(get(path+"/binding", 200).Body.Bytes(), binding) {
		t.Fatal("lost pin on restart")
	}
	get(path+"/succession", 404)
	push := func(seq uint64, fileBinding, move []byte) *http.Request {
		t.Helper()
		dir := t.TempDir()
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		for rel, b := range map[string][]byte{siteidentity.BindingPath: fileBinding, siteidentity.SuccessionPath: move, "index.html": []byte("site")} {
			if len(b) == 0 {
				continue
			}
			p := filepath.Join(dir, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, b, 0644); err != nil {
				t.Fatal(err)
			}
			w, err := mw.CreateFormFile("file:"+rel, filepath.Base(rel))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write(b); err != nil {
				t.Fatal(err)
			}
		}
		if err := mw.Close(); err != nil {
			t.Fatal(err)
		}
		cid, err := h.Engine.AddDir(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		sig, pq := sign(siteidentity.PushDomain, binding, PushMessage(domain, name, cid, seq, now))
		r := httptest.NewRequest("POST", "/v0/host/push", &body)
		r.Header.Set("Content-Type", mw.FormDataContentType())
		r.Header.Set("X-Croptop-Ipns", name)
		r.Header.Set("X-Croptop-Cid", cid)
		r.Header.Set("X-Croptop-Seq", strconv.FormatUint(seq, 10))
		r.Header.Set("X-Croptop-Time", strconv.FormatInt(now, 10))
		for header, b := range map[string][]byte{"Sig": sig, "Sig-MLDSA": pq, "Binding": binding, "Succession": move} {
			if len(b) > 0 {
				r.Header.Set("X-Croptop-"+header, base64.StdEncoding.EncodeToString(b))
			}
		}
		return r
	}
	r := push(1, binding, nil)
	r.Header.Del("X-Croptop-Sig-MLDSA")
	send(r, 403)
	r = push(1, binding, nil)
	r.Header.Set("X-Croptop-Sig-MLDSA", push(2, binding, nil).Header.Get("X-Croptop-Sig-MLDSA"))
	r.URL.Path = "/v0/host/pull"
	send(r, 403)
	send(push(1, otherBinding, nil), 400)
	r = push(1, binding, nil)
	rec, err := siteNode.SignRecord("old", r.Header.Get("X-Croptop-Cid"), 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("X-Croptop-Record", base64.StdEncoding.EncodeToString(rec))
	send(r, 200)
	r = push(2, binding, nil)
	r.Header.Set("X-Croptop-Record", base64.StdEncoding.EncodeToString(rec))
	send(r, 403)
	send(push(0, binding, nil), 409)
	move, err := keys.Succession("old", to, next, "rotate")
	if err != nil {
		t.Fatal(err)
	}
	r = push(2, binding, move)
	r.Header.Del("X-Croptop-Succession")
	send(r, 400)
	send(push(2, binding, move), 200)
	send(push(2, binding, move), 200)
	if !bytes.Equal(get(path+"/succession", 200).Body.Bytes(), move) {
		t.Fatal("wrong move")
	}
	if !bytes.Equal(get("/v0/host/keys/"+to+"/binding", 200).Body.Bytes(), next) {
		t.Fatal("successor pin missing")
	}
	for _, p := range []string{"/second/post/?a=1", "/ipns/" + name + "/post/?a=1"} {
		if loc := get(p, 308).Header().Get("Location"); loc != "/ipns/"+to+"/post/?a=1" {
			t.Fatalf("redirect to %s", loc)
		}
	}
	if !bytes.Equal(get("/ipns/"+name+"/"+siteidentity.SuccessionPath, 200).Body.Bytes(), move) {
		t.Fatal("statement unavailable")
	}
	claim("first", now+2, binding, false, 403)
	send(push(3, binding, nil), 409)
	second, err := keys.Succession("old", other, otherBinding, "rotate")
	if err != nil {
		t.Fatal(err)
	}
	send(push(3, binding, second), 409)
	reloaded := &Host{Domain: domain, DataDir: h.DataDir, Engine: offline(t)}
	if err := reloaded.Start(); err != nil {
		t.Fatal(err)
	}
	h = reloaded
	get(path+"/succession", 409)
	if e := h.current(name); e.MovedTo != to || !bytes.Equal(e.Succession, move) {
		t.Fatal("first move replaced")
	}
}
