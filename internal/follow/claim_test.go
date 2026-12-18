package follow

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

const peelIPNS = "k51qzi5uqu5djzjtviks7eb0tc6xkmipnsn8v0m9oxjfkd96d1s4o35ew255hn"

func TestFollowClaim(t *testing.T) {
	eng := &fakeEngine{cid: "bafyONE", title: "Peel"}
	calls := 0
	s := Store{Root: t.TempDir(), Engine: eng, transport: hostResponse(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://crop.top/v0/host/names/peel" {
			t.Fatalf("unexpected lookup %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ipns":"` + peelIPNS + `"}`))}, nil
	})}
	for _, address := range []string{" https://crop.top/peel/ ", "crop.top/peel", "https://crop.top/peel/?ref=test#post", "/ipns/" + peelIPNS, peelIPNS} {
		e, err := s.Follow(t.Context(), address)
		if err != nil || e.IPNS != peelIPNS || e.Name != "crop.top/peel" {
			t.Fatalf("%s: %+v %v", address, e, err)
		}
	}
	if eng.gets != 1 {
		t.Fatal("duplicate download")
	}
	eng.cid = "bafyTWO"
	if changed, err := s.Refresh(t.Context(), peelIPNS); !changed || err != nil || calls != 3 {
		t.Fatalf("refresh %v %v, lookups %d", changed, err, calls)
	}
}

func TestClaimErrors(t *testing.T) {
	for _, addr := range []string{"https://example.org/peel", "https://a@crop.top/peel", "crop.top/peel/second", "crop.top/%2e%2e", "crop.top/", "crop.top/-a", "crop.top//peel"} {
		if _, err := claimLabel(addr); err == nil {
			t.Errorf("accepted %q", addr)
		}
	}
	for _, tc := range []struct {
		status int
		body   string
	}{{404, ""}, {302, ""}, {500, ""}, {200, `{"ipns":"k51bad"}`}, {200, "{}"}, {200, strings.Repeat(" ", 65537)}} {
		s := Store{Root: t.TempDir(), transport: hostResponse(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": []string{"https://other.example"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		if _, err := s.Follow(context.Background(), "crop.top/peel"); err == nil {
			t.Fatal("expected lookup error")
		}
		if list, err := s.List(); err != nil || len(list) > 0 {
			t.Fatalf("failed lookup saved a subscription: %v %v", list, err)
		}
	}
}
