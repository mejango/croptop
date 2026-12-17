package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConsoleOrigin(t *testing.T) {
	_, ts := testServer(t)
	for _, route := range []struct {
		method, path  string
		allowedStatus int
	}{
		{"GET", "/v0/croptop/sites/missing/key", 404},
		{"POST", "/v0/croptop/sites/missing/key", 404},
		{"POST", "/v0/croptop/adopt", 400},
		{"DELETE", "/v0/planets/my/missing", 404},
		{"DELETE", "/v0/planets/my/missing/articles/post", 404},
		{"DELETE", "/v0/croptop/quick/missing", 204},
		{"POST", "/v0/croptop/sites/missing/publish", 404},
		{"POST", "/v0/croptop/sites/missing/move", 400},
	} {
		for _, tc := range []struct {
			name, header, value string
			allow               bool
		}{
			{"missing", "", "", false},
			{"native", "", "", true},
			{"browser", "Origin", ts.URL, true},
			{"cross-site", "Sec-Fetch-Site", "cross-site", false},
			{"other origin", "Origin", "https://other.invalid", false},
			{"site page", "Referer", ts.URL + "/site/", false},
		} {
			req, err := http.NewRequest(route.method, ts.URL+route.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name != "missing" {
				req.Header.Set(ConsoleHeader, "1")
			}
			if tc.header != "" {
				req.Header.Set(tc.header, tc.value)
			}
			resp, err := ts.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			want := http.StatusForbidden
			if tc.allow {
				want = route.allowedStatus
			}
			if resp.StatusCode != want {
				t.Errorf("%s %s %s: %d", route.method, route.path, tc.name, resp.StatusCode)
			}
		}
	}
}

func TestPlanetPostCompatibility(t *testing.T) {
	mux := http.NewServeMux()
	handleConsole(mux, "POST /v0/planets/my", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	for _, tc := range []struct {
		origin string
		want   int
	}{{"", 204}, {"null", 403}, {"http://localhost", 403}} {
		r := httptest.NewRequest("POST", "/v0/planets/my", nil)
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("origin %q: %d", tc.origin, w.Code)
		}
	}
}
