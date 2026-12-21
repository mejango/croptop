package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mejango/croptop/internal/tpl"
)

type adoptionNode struct{ *collaborationNode }

func (n adoptionNode) Resolve(ctx context.Context, path string) (string, error) {
	rec, err := n.NetworkRecord(ctx, strings.TrimPrefix(path, "/ipns/"))
	if err != nil {
		return "", err
	}
	return rec.Value, nil
}

func TestAdoptThenChangeAccessAndPublish(t *testing.T) {
	original, source := testServer(t)
	body, ctype := multipartBody(t, map[string]string{"name": "Portable"}, nil)
	code, created := do(t, "POST", source.URL+"/v0/planets/my", body, ctype)
	if code != 200 {
		t.Fatal(code, created)
	}
	id := created["id"].(string)
	site, err := original.Store.Site(id)
	if err != nil {
		t.Fatal(err)
	}
	pem, err := original.Node.Keystore().ExportPEM(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := original.Tpl.Fork(id); err != nil {
		t.Fatal(err)
	}
	folder := original.Tpl.ForkDir(id)
	const marker = "custom sign-in and comments"
	file := filepath.Join(folder, "templates", "index.html")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, bytes.Replace(data, []byte("{% block main %}"), []byte("{% block main %}"+marker), 1), 0644); err != nil {
		t.Fatal(err)
	}
	if err := original.Pub.Render.Render(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	s, ts := testServer(t)
	s.Pub.Node = adoptionNode{&collaborationNode{
		Engine:  s.Node,
		roots:   map[string]string{"bafyOLD": original.Store.PublicDir(id)},
		records: map[string]string{site.IPNS: "bafyOLD"},
	}}
	if err := os.CopyFS(s.Tpl.InstalledDir("portable"), os.DirFS(folder)); err != nil {
		t.Fatal(err)
	}
	request, _ := json.Marshal(map[string]string{"name": site.IPNS, "pem": string(pem)})
	code, result := do(t, "POST", ts.URL+"/v0/croptop/adopt", bytes.NewReader(request), "application/json")
	if code != 200 {
		t.Fatal(code, result)
	}
	check := func(stage string) {
		t.Helper()
		saved, err := s.Store.Site(id)
		if err != nil {
			t.Fatal(err)
		}
		page, err := os.ReadFile(filepath.Join(s.Store.PublicDir(id), "index.html"))
		if err != nil || !bytes.Contains(page, []byte(marker)) || tpl.ChoiceOf(saved).CID != "portable" {
			t.Fatalf("%s lost template, choice=%+v err=%v", stage, tpl.ChoiceOf(saved), err)
		}
	}
	check("adopt")
	host := httptest.NewServer(http.NotFoundHandler())
	defer host.Close()
	settings, _ := json.Marshal(map[string]string{"storage": "hosted", "gateway": "crop.top", "host": host.URL})
	code, result = do(t, "PUT", ts.URL+"/v0/croptop/sites/"+id, bytes.NewReader(settings), "application/json")
	if code != 200 {
		t.Fatal(code, result)
	}
	if result["croptopStorage"] != "hosted" || result["croptopGateway"] != "crop.top" {
		t.Fatal("Access change did not take effect")
	}
	check("access")
	code, result = do(t, "POST", ts.URL+"/v0/planets/my/"+id+"/publish", nil, "")
	if code != 200 {
		t.Fatal(code, result)
	}
	check("publish")
}
