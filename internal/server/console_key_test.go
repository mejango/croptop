package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/mejango/croptop/internal/config"
)

func TestConsoleKeyRoundTrip(t *testing.T) {
	s, site, _ := phoneTestServer(t)
	s.Cfg = &config.Config{}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	url := ts.URL + "/v0/croptop/sites/" + site.ID + "/key"
	code, out := do(t, "GET", url, nil, "")
	if code != 200 {
		t.Fatalf("export status %d", code)
	}
	ks := s.Node.Keystore()
	if _, err := ks.Generate("other"); err != nil {
		t.Fatal(err)
	}
	other, err := ks.ExportPEM("other")
	if err != nil {
		t.Fatal(err)
	}
	wrong, err := json.Marshal(map[string]string{"pem": string(other)})
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := do(t, "POST", url, bytes.NewReader(wrong), "application/json"); code != 400 {
		t.Fatalf("wrong backup status %d", code)
	}
	if code, after := do(t, "GET", url, nil, ""); code != 200 || after["_raw"] != out["_raw"] {
		t.Fatal("failed import changed site keys")
	}
	payload, err := json.Marshal(map[string]any{"pem": out["_raw"]})
	if err != nil {
		t.Fatal(err)
	}
	s.Node.Keystore().Delete(site.ID)
	if s.Node.Keystore().Has(site.ID) {
		t.Fatal("fixture key still present")
	}
	code, in := do(t, "POST", url, bytes.NewReader(payload), "application/json")
	if code != 200 || in["ipns"] != site.IPNS {
		t.Fatalf("import failed to restore site identity, status %d", code)
	}
}
