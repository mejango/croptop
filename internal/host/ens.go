package host

import (
	"io"
	"net/http"
	"strings"
)

// serveENS exposes just the Ethereum contenthash lookup to the gateway Worker.
// The caller resolves IPNS separately so a current signed push takes priority.
func (h *Host) serveENS(w http.ResponseWriter, r *http.Request, name string) {
	if len(name) > 1024 || strings.ContainsAny(name, "/\\") || !strings.HasSuffix(strings.ToLower(name), ".eth") {
		http.Error(w, "invalid ENS name", http.StatusBadRequest)
		return
	}
	target, err := h.resolveCached(r.Context(), "/ipns/"+name)
	if err != nil {
		http.Error(w, "ENS resolution failed", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	io.WriteString(w, target)
}
