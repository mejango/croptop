package releasemanifest

import (
	"bytes"
	_ "embed"
)

//go:embed public.json
var pinned []byte

// Pinned returns a fresh copy of the keys delivered with this installation.
func Pinned() (PublicKeys, error) {
	var k PublicKeys
	err := decode(bytes.TrimSpace(pinned), &k)
	return k, err
}
