package server

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

const ConsoleHeader = "X-Croptop-Console"

func handleConsole(mux *http.ServeMux, pattern string, handler http.HandlerFunc) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		// Planet's pn client predates the console header. Keep its native POSTs
		// working, but require the header for browser requests and all deletes.
		nativePlanet := strings.HasPrefix(pattern, "POST /v0/planets/") &&
			r.Header.Get("Origin") == "" && r.Referer() == "" && r.Header.Get("Sec-Fetch-Site") == ""
		if !nativePlanet && !consoleRequestAllowed(r, ConsoleHeader, "/") {
			writeErr(w, http.StatusForbidden, errors.New("forbidden"))
			return
		}
		handler(w, r)
	})
}

// consoleRequestAllowed permits only a trusted console page (or a native
// client with the explicit header) to mutate sensitive console sessions.
func consoleRequestAllowed(r *http.Request, header string, paths ...string) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" || r.Header.Get("Sec-Fetch-Site") == "same-site" {
		return false
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host != r.Host || u.Scheme != scheme {
			return false
		}
	}
	if ref := r.Referer(); ref != "" {
		u, err := url.Parse(ref)
		if err != nil || u.Host != r.Host || u.Scheme != scheme || !slices.Contains(paths, u.Path) {
			return false
		}
	}
	return r.Header.Get(header) == "1"
}
