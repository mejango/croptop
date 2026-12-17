package ipfs

import (
	"crypto/ed25519"
	"errors"
	"io"
	"os"

	"github.com/mejango/croptop/internal/siteidentity"
)

// An unpublished site or pre-migration tree can legitimately have no binding.
// A present but unreadable or empty binding must never authorize migration.
func publishedBinding(publicDir string) ([]byte, error) {
	root, err := os.OpenRoot(publicDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(siteidentity.BindingPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected a regular site binding file")
	}
	file, err := root.Open(siteidentity.BindingPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	const maxBinding = 16 << 10
	b, err := io.ReadAll(io.LimitReader(file, maxBinding+1))
	if err != nil {
		return nil, err
	}
	if len(b) == 0 || len(b) > maxBinding {
		return nil, errors.New("invalid published site binding size")
	}
	return b, nil
}

// EnsureSite only backfills legacy keys when no published binding is present.
func (k *Keystore) EnsureSite(name, expectedIPNS, publicDir string) ([]byte, error) {
	pinned, err := publishedBinding(publicDir)
	if err != nil {
		return nil, err
	}
	keyChanges.Lock()
	defer keyChanges.Unlock()
	ed, err := k.private(name)
	if err != nil {
		return nil, err
	}
	if ipnsName(ed.Public().(ed25519.PublicKey)) != expectedIPNS {
		return nil, errors.New("local key does not match site IPNS name")
	}
	s, err := k.keysLocked(name, ed, pinned == nil)
	if err != nil {
		return nil, err
	}
	if pinned != nil && s.pq == nil {
		return nil, errMissingIdentity
	}
	if err := siteidentity.CheckBinding(expectedIPNS, pinned, s.binding); err != nil {
		return nil, err
	}
	return s.binding, nil
}

// RestoreSite checks the backup against both the site and its published binding
// before install checks the local keys and writes any files.
func (k *Keystore) RestoreSite(name, expectedIPNS, publicDir string, pemBytes []byte) error {
	if expectedIPNS == "" {
		return errors.New("missing expected IPNS name")
	}
	s, err := parseBackup(expectedIPNS, pemBytes)
	if err != nil {
		return err
	}
	pinned, err := publishedBinding(publicDir)
	if err != nil {
		return err
	}
	if err := siteidentity.CheckBinding(expectedIPNS, pinned, s.binding); err != nil {
		return err
	}
	return k.install(name, s, false)
}
