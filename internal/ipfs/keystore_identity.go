package ipfs

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mejango/croptop/internal/siteidentity"
)

// Keystore handles are short-lived. Serialize local creation, backup and removal
// across handles, and install complete files without replacing another writer.
var keyChanges sync.Mutex

var errMissingIdentity = errors.New("site identity missing, restore the backup containing both keys")

type siteKeys struct {
	ed      ed25519.PrivateKey
	pq      *mldsa.PrivateKey
	binding []byte
}

func (s siteKeys) ipns() string {
	return ipnsName(s.ed.Public().(ed25519.PublicKey))
}

// Keep the extra material out of Kubo's flat key namespace. A missing file
// inside an existing directory means key loss, not a pre-migration site.
func (k *Keystore) identityDir(name string) string {
	return filepath.Join(filepath.Clean(k.Dir)+".croptop", KeystoreFilename(name))
}

const bindingLabel = "CROPTOP BINDING"

func (s *siteKeys) decodeIdentity(data []byte) error {
	key, rest, err := decodeKey(data)
	if err != nil {
		return err
	}
	pq, ok := key.(*mldsa.PrivateKey)
	if !ok || pq.PublicKey().Parameters() != mldsa.MLDSA65() {
		return errors.New("expected ML-DSA-65 private key")
	}
	block, trailing, err := decodeBlock(rest, bindingLabel)
	if err != nil || len(trailing) != 0 {
		return errors.New("expected a single site binding after both keys")
	}
	verified, err := siteidentity.VerifyBinding(s.ipns(), block.Bytes)
	if err != nil {
		return fmt.Errorf("invalid site binding: %w", err)
	}
	if !bytes.Equal(verified.PublicKey, pq.PublicKey().Bytes()) {
		return errors.New("site binding does not match ML-DSA-65 key")
	}
	s.pq, s.binding = pq, block.Bytes
	return nil
}

func (s siteKeys) encodeIdentity() ([]byte, error) {
	key, err := encodeKey(s.pq)
	if err != nil {
		return nil, err
	}
	return append(key, pem.EncodeToMemory(&pem.Block{Type: bindingLabel, Bytes: s.binding})...), nil
}

func (s *siteKeys) generateIdentity() error {
	pq, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return err
	}
	binding, err := siteidentity.NewBinding(s.ed, pq, time.Now().Unix())
	if err != nil {
		return err
	}
	s.pq, s.binding = pq, binding
	return nil
}

func (k *Keystore) readIdentity(name string, ed ed25519.PrivateKey) (siteKeys, error) {
	s := siteKeys{ed: ed}
	dir := k.identityDir(name)
	data, err := os.ReadFile(filepath.Join(dir, "identity.pem"))
	if errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Lstat(dir); errors.Is(statErr, os.ErrNotExist) {
			return s, nil
		}
		return s, errMissingIdentity
	}
	if err != nil {
		return s, err
	}
	err = s.decodeIdentity(data)
	return s, err
}

func writePrivate(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".key-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Link(f.Name(), path)
}

func (k *Keystore) installIdentity(name string, s siteKeys) error {
	data, err := s.encodeIdentity()
	if err != nil {
		return err
	}
	dir := k.identityDir(name)
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".identity-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := writePrivate(filepath.Join(stage, "identity.pem"), data); err != nil {
		return err
	}
	// Renaming a complete directory cannot overwrite a populated directory.
	return os.Rename(stage, dir)
}

func (k *Keystore) keys(name string, ensure bool) (siteKeys, error) {
	keyChanges.Lock()
	defer keyChanges.Unlock()
	ed, err := k.private(name)
	if err != nil {
		return siteKeys{}, err
	}
	return k.keysLocked(name, ed, ensure)
}

func (k *Keystore) keysLocked(name string, ed ed25519.PrivateKey, ensure bool) (siteKeys, error) {
	s, err := k.readIdentity(name, ed)
	if err != nil || s.pq != nil || !ensure {
		return s, err
	}
	if err := s.generateIdentity(); err != nil {
		return siteKeys{}, err
	}
	if err := k.installIdentity(name, s); err != nil {
		// A concurrent process may have completed the same migration first.
		other, readErr := k.readIdentity(name, ed)
		if readErr == nil && other.pq != nil {
			return other, nil
		}
		return siteKeys{}, err
	}
	return s, nil
}

func (k *Keystore) Binding(name string) ([]byte, error) {
	s, err := k.keys(name, true)
	return s.binding, err
}

// StoredBinding never generates a key for an ephemeral legacy import.
func (k *Keystore) StoredBinding(name string) ([]byte, error) {
	s, err := k.keys(name, false)
	return s.binding, err
}

func (k *Keystore) SignMLDSA(name, domain string, msg []byte) ([]byte, error) {
	s, err := k.keys(name, true)
	if err != nil {
		return nil, err
	}
	return siteidentity.Sign(s.pq, domain, msg)
}

func (k *Keystore) Succession(name, to string, toBinding []byte, reason string) ([]byte, error) {
	s, err := k.keys(name, false)
	if err != nil {
		return nil, err
	}
	if s.pq == nil {
		return nil, errors.New("publish the site binding before moving")
	}
	return siteidentity.NewSuccession(s.ed, s.pq, to, toBinding, reason, time.Now().Unix())
}

func (k *Keystore) removeIdentity(name string) error {
	dir := k.identityDir(name)
	if err := os.Remove(filepath.Join(dir, "identity.pem")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (k *Keystore) install(name string, s siteKeys, exclusive bool) error {
	keyChanges.Lock()
	defer keyChanges.Unlock()
	if err := os.MkdirAll(k.Dir, 0700); err != nil {
		return err
	}
	existing, err := k.private(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if existing != nil && (exclusive || !existing.Equal(s.ed)) {
		return fmt.Errorf("key %s already exists", name)
	}
	stored, err := k.readIdentity(name, s.ed)
	if errors.Is(err, errMissingIdentity) && s.pq != nil && !exclusive {
		// Restore a missing companion only from a validated backup. Never
		// manufacture a replacement for an identity that might be pinned.
		if existing == nil {
			return err
		}
		data, encodeErr := s.encodeIdentity()
		if encodeErr != nil {
			return encodeErr
		}
		return writePrivate(filepath.Join(k.identityDir(name), "identity.pem"), data)
	} else if err != nil {
		return err
	}
	if s.pq != nil && stored.pq != nil && !bytes.Equal(stored.binding, s.binding) {
		return errors.New("different site binding already stored")
	}
	// Install the companion before exposing a new Kubo key. A legacy backup
	// of an existing key must never discard its post-quantum companion.
	created := s.pq != nil && stored.pq == nil
	if created {
		if err := k.installIdentity(name, s); err != nil {
			return err
		}
	}
	if existing != nil {
		return nil
	}
	if err := writePrivate(k.path(name), marshalPrivProto(s.ed)); err != nil {
		if created && !k.Has(name) {
			return errors.Join(err, k.removeIdentity(name))
		}
		return err
	}
	return nil
}
