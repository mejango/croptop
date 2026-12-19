package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const ExtensionsKey = "croptopExtensions"

type Extension struct {
	BridgeReviewType bridgeMessageType `json:"bridgeReviewType,omitempty"`
	BridgeResultType bridgeMessageType `json:"bridgeResultType,omitempty"`
	SignInOrigin     string            `json:"signInOrigin,omitempty"`
	SignInPath       *string           `json:"signInPath,omitempty"`
	SignInEnabled    bool              `json:"signInEnabled,omitempty"`
	IdentityEnabled  bool              `json:"identityEnabled,omitempty"`
	ShareIdentity    bool              `json:"shareIdentity,omitempty"`
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Version          string            `json:"version"`
	Slot             string            `json:"slot"`
	Height           int               `json:"height"`
	HTML             string            `json:"html"`
	Origins          []string          `json:"origins"`
	Storage          string            `json:"storage,omitempty"`
	Fields           []ExtensionField  `json:"fields"`
}

type ExtensionField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
}

// Omission selects defaults. Explicit null and empty names are invalid.
type bridgeMessageType string

var bridgeMessageName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*:[a-z0-9][a-z0-9._-]*$`)

func (name *bridgeMessageType) UnmarshalJSON(data []byte) error {
	var value string
	if json.Unmarshal(data, &value) != nil || len(value) > 128 || !bridgeMessageName.MatchString(value) {
		return fmt.Errorf("invalid provider message type")
	}
	*name = bridgeMessageType(value)
	return nil
}

var extensionKey = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]{0,63}$`)
var signInPath = regexp.MustCompile(`^/[A-Za-z0-9._~/-]*$`)
var extensionOrigin = regexp.MustCompile(`^https://[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// Normalize installed packages before they become public site data. The
// browser only receives the fields supported by this version of the host.
func ExtensionSettings(raw json.RawMessage) (json.RawMessage, error) {
	var items []Extension
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&items); err != nil || items == nil || len(items) > 16 {
		return nil, fmt.Errorf("choose a list of up to 16 valid extensions")
	}
	ids := map[string]bool{}
	for i, x := range items {
		if !extensionKey.MatchString(x.ID) || ids[x.ID] || strings.TrimSpace(x.Name) == "" || len(x.Name) > 128 || strings.TrimSpace(x.Version) == "" || len(x.Version) > 64 {
			return nil, fmt.Errorf("extension %d needs a unique ID, name and version", i+1)
		}
		ids[x.ID] = true
		if x.Storage != "" && x.Storage != "memory" && x.Storage != "local" {
			return nil, fmt.Errorf("%s requests unknown storage", x.ID)
		}
		switch x.Slot {
		case "site-header", "above-feed", "post-header", "post-footer", "site-footer":
		default:
			return nil, fmt.Errorf("%s has an unknown location", x.ID)
		}
		if x.Height < 32 || x.Height > 1200 || strings.TrimSpace(x.HTML) == "" || len(x.HTML) > 80<<10 {
			return nil, fmt.Errorf("%s needs a height of 32 to 1200 pixels and up to 80 KiB of HTML", x.ID)
		}
		if x.Origins == nil || len(x.Origins) > 8 || x.Fields == nil || len(x.Fields) > 16 {
			return nil, fmt.Errorf("%s needs lists of up to 8 origins and 16 settings", x.ID)
		}
		for _, origin := range x.Origins {
			if len(origin) > 261 || !extensionOrigin.MatchString(origin) {
				return nil, fmt.Errorf("%s requires HTTPS origins like https://example.org", x.ID)
			}
		}
		if (x.SignInEnabled || x.SignInOrigin != "" || x.SignInPath != nil) && !slices.Contains(x.Origins, x.SignInOrigin) {
			return nil, fmt.Errorf("%s needs a declared HTTPS connection for sign-in", x.ID)
		}
		if x.IdentityEnabled && !x.SignInEnabled {
			return nil, fmt.Errorf("%s requires sign-in for identity and action approvals", x.ID)
		}
		if x.ShareIdentity && !x.IdentityEnabled {
			return nil, fmt.Errorf("%s requires the provider dialog to share identity", x.ID)
		}
		if x.SignInPath != nil {
			route := *x.SignInPath
			segments := strings.Split(route, "/")
			if len(route) > 256 || !signInPath.MatchString(route) || strings.Contains(route, "//") || slices.Contains(segments, ".") || slices.Contains(segments, "..") {
				return nil, fmt.Errorf("%s needs a fixed sign-in path like /auth/start", x.ID)
			}
		}
		keys := map[string]bool{}
		for _, f := range x.Fields {
			if !extensionKey.MatchString(f.Key) || keys[f.Key] || strings.TrimSpace(f.Label) == "" || len(f.Label) > 128 || len(f.Value) > 4096 {
				return nil, fmt.Errorf("%s needs unique field keys, labels and values up to 4096 bytes", x.ID)
			}
			keys[f.Key] = true
		}
	}
	normalized, err := json.Marshal(items)
	if len(normalized) > 512<<10 {
		return nil, fmt.Errorf("extensions exceed 512 KiB together")
	}
	return normalized, err
}
