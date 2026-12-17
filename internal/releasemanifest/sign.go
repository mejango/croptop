package releasemanifest

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"encoding/json"
	"errors"
)

const SeedSize = ed25519.SeedSize + mldsa.PrivateKeySize

type Signer struct {
	ed ed25519.PrivateKey
	pq *mldsa.PrivateKey
}

func NewSigner(seeds []byte) (*Signer, error) {
	if len(seeds) != SeedSize {
		return nil, errors.New("invalid release seed size")
	}
	pq, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seeds[ed25519.SeedSize:])
	if err != nil {
		return nil, err
	}
	return &Signer{ed25519.NewKeyFromSeed(seeds[:ed25519.SeedSize]), pq}, nil
}

func (s *Signer) Public() PublicKeys {
	return PublicKeys{s.ed.Public().(ed25519.PublicKey), s.pq.PublicKey().Bytes()}
}

func (s *Signer) Sign(m Manifest) ([]byte, []byte, error) {
	if err := m.validate(); err != nil {
		return nil, nil, err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, nil, err
	}
	if len(raw) > MaxManifest {
		return nil, nil, errors.New("release manifest too large")
	}
	msg := message(raw)
	pq, err := s.pq.Sign(nil, msg, &mldsa.Options{Context: domain})
	if err != nil {
		return nil, nil, err
	}
	detached, err := json.Marshal(signatures{ed25519.Sign(s.ed, msg), pq})
	return raw, detached, err
}
