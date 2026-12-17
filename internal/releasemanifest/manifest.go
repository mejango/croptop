// Package releasemanifest authenticates Croptop release assets independently
// of the server distributing the archives and checksums.
package releasemanifest

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

const (
	Repo         = "mejango/croptop"
	domain       = "croptop-release-manifest-v1"
	MaxManifest  = 64 << 10
	MaxSignature = 8 << 10
)

type PublicKeys struct {
	Ed []byte `json:"ed25519"`
	PQ []byte `json:"ml-dsa-65"`
}
type signatures struct {
	Ed []byte `json:"ed25519"`
	PQ []byte `json:"ml-dsa-65"`
}
type Manifest struct {
	Repository string            `json:"repository"`
	Tag        string            `json:"tag"`
	Commit     string            `json:"commit"`
	SHA256     map[string]string `json:"sha256"`
}

var tagPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
var filePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,199}$`)
var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (m Manifest) validate() error {
	if m.Repository != Repo || !tagPattern.MatchString(m.Tag) || !commitPattern.MatchString(m.Commit) || len(m.SHA256) == 0 {
		return errors.New("invalid release identity or empty inventory")
	}
	for name, hash := range m.SHA256 {
		if !ValidName(name) || !digestPattern.MatchString(hash) {
			return fmt.Errorf("invalid release entry %q", name)
		}
	}
	return nil
}
func ValidName(name string) bool {
	return filePattern.MatchString(name) && name != "manifest.json" && name != "manifest.json.sig"
}

// Require the signer's exact encoding, including sorted keys. Duplicate or
// unknown fields cannot be interpreted differently by another verifier.
func decode(raw []byte, v any) error {
	if err := json.Unmarshal(raw, v); err != nil {
		return err
	}
	canonical, err := json.Marshal(v)
	if err != nil || !bytes.Equal(raw, canonical) {
		return errors.New("noncanonical release metadata")
	}
	return nil
}

func message(raw []byte) []byte { return append([]byte(domain+"\x00"), raw...) }

// Verify uses keys supplied by the trusted caller, never keys in the download.
func (k PublicKeys) Verify(tag string, raw, detached []byte) (Manifest, error) {
	var empty Manifest
	if len(raw) > MaxManifest || len(detached) > MaxSignature || len(k.Ed) != ed25519.PublicKeySize {
		return empty, errors.New("invalid release metadata size or key")
	}
	var sig signatures
	if err := decode(detached, &sig); err != nil {
		return empty, err
	}
	msg := message(raw)
	if !ed25519.Verify(k.Ed, msg, sig.Ed) {
		return empty, errors.New("invalid Ed25519 release signature")
	}
	pub, err := mldsa.NewPublicKey(mldsa.MLDSA65(), k.PQ)
	if err != nil {
		return empty, err
	}
	if err := mldsa.Verify(pub, msg, sig.PQ, &mldsa.Options{Context: domain}); err != nil {
		return empty, errors.New("invalid ML-DSA-65 release signature")
	}
	var m Manifest
	if err := decode(raw, &m); err != nil {
		return empty, err
	}
	if err := m.validate(); err != nil {
		return empty, err
	}
	if m.Tag != tag {
		return empty, errors.New("signed release tag does not match requested version")
	}
	return m, nil
}

func (m Manifest) Check(name string, data []byte) error {
	sum := sha256.Sum256(data)
	if m.SHA256[name] != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("%s does not match signed release", name)
	}
	return nil
}
