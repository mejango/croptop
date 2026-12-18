package follow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mejango/croptop/internal/gateway"
	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/publish"
)

// A claimed path is a registry name. A subdomain is a different site.
// Keep only the canonical site link, never a pasted query or fragment.
func claimLabel(address string) (string, error) {
	if !strings.Contains(address, "/") {
		return "", nil
	}
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	if err == nil && u.Scheme == "https" && strings.EqualFold(u.Host, gateway.Default) && u.User == nil {
		label := strings.TrimSuffix(strings.TrimPrefix(u.EscapedPath(), "/"), "/")
		if gateway.ValidClaimLabel(label) {
			return label, nil
		}
	}
	return "", fmt.Errorf("enter a site link like crop.top/peel, an ENS domain or an IPNS name")
}

// Resolve only at subscription time. Refresh uses the saved IPNS identity,
// including its existing binding and move checks, even if the label is reassigned.
func (s *Store) claimIPNS(ctx context.Context, label string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, publish.DefaultHost+"/v0/host/names/"+label, nil)
	if err != nil {
		return "", err
	}
	client := http.Client{Transport: s.transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("look up crop.top/%s: %w", label, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("no site registered at crop.top/%s", label)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("crop.top name lookup returned HTTP %d", resp.StatusCode)
	}
	var entry struct {
		IPNS string `json:"ipns"`
	}
	const max = 64 << 10
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return "", err
	}
	if len(b) <= max && json.Unmarshal(b, &entry) == nil && strings.HasPrefix(entry.IPNS, "k51") {
		if _, err := ipfs.PublicKeyOf(entry.IPNS); err == nil {
			return entry.IPNS, nil
		}
	}
	return "", fmt.Errorf("crop.top/%s has no valid IPNS address", label)
}
