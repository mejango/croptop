package host

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestENSResource(t *testing.T) {
	h := Host{cache: map[string]cached{"/ipns/sub.site.eth": {at: time.Now(), cid: "/ipns/k51example"}}}
	for _, name := range []string{"sub.site.eth", "other.net", "bad/path.eth", "bad%2Fpath.eth"} {
		w := httptest.NewRecorder()
		h.serveAPI(w, httptest.NewRequest("GET", "/v0/host/ens/"+name, nil))
		if name == "sub.site.eth" {
			if w.Code != 200 || w.Body.String() != "/ipns/k51example" {
				t.Fatalf("got %d %s", w.Code, w.Body)
			}
		} else if w.Code != 400 {
			t.Errorf("%s status %d", name, w.Code)
		}
	}
}
