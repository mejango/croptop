package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/mejango/croptop/internal/config"
)

func TestConsoleHost(t *testing.T) {
	s := &Server{Cfg: &config.Config{Listen: "desk.lan:8086"}, UI: fstest.MapFS{"index.html": {Data: []byte("ok")}}}
	h := s.Handler()
	for _, host := range []string{"127.0.0.1:8086", "localhost:8086", "[::1]:8086", "desk.lan:8086"} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Errorf("%s: %d", host, w.Code)
		}
	}
	for _, path := range []string{"/v0/croptop/status", "/v0/planets/my", "/v0/croptop/sites/test/key", "/f/test"} {
		for _, host := range []string{"other.invalid:8086", "localhost:8087", "localhost", ":8086"} {
			r := httptest.NewRequest("GET", path, nil)
			r.Host = host
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusMisdirectedRequest {
				t.Errorf("%s %s: %d", host, path, w.Code)
			}
		}
	}
}
