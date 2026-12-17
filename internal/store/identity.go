package store

import (
	"encoding/json"
	"errors"

	"github.com/mejango/croptop/internal/siteidentity"
)

// PublishedBindingKey is private site metadata. Preserve the pin across
// deletion or regeneration of the rendered public directory.
const PublishedBindingKey = "croptopPublishedBinding"

// CheckPublishedBinding protects a local publisher's last accepted
// identity, even when the rendered tree is absent.
func (site *Site) CheckPublishedBinding(incoming []byte) error {
	raw := site.Raw[PublishedBindingKey]
	if len(raw) == 0 {
		return nil
	}
	var pin []byte
	if err := json.Unmarshal(raw, &pin); err != nil {
		return err
	}
	if len(pin) == 0 {
		return errors.New("empty saved site binding")
	}
	return siteidentity.CheckBinding(site.IPNS, pin, incoming)
}
