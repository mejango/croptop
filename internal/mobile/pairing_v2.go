package mobile

import (
	"crypto/ecdh"
	"crypto/mlkem"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
)

const hybridVersion = 2

// PairingOffer is the desktop's public request. V1 omitted the version field.
type PairingOffer struct {
	Version         int    `json:"v,omitempty"`
	SenderPublicKey string `json:"senderPublicKey"`
	KEMPublicKey    string `json:"kemPublicKey,omitempty"`
}

// PairingSender owns both ephemeral keys for one desktop connection.
type PairingSender struct {
	private *ecdh.PrivateKey
	kem     *mlkem.DecapsulationKey768
}

func NewPairingSender(hybrid bool) (*PairingSender, error) {
	curve := ecdh.P256()
	var kem *mlkem.DecapsulationKey768
	if hybrid {
		curve = ecdh.X25519()
		var err error
		kem, err = mlkem.GenerateKey768()
		if err != nil {
			return nil, err
		}
	}
	private, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &PairingSender{private, kem}, nil
}

func (s *PairingSender) Offer() PairingOffer {
	offer := PairingOffer{SenderPublicKey: base64.StdEncoding.EncodeToString(s.private.PublicKey().Bytes())}
	if s.kem != nil {
		offer.Version = hybridVersion
		offer.KEMPublicKey = base64.StdEncoding.EncodeToString(s.kem.EncapsulationKey().Bytes())
	}
	return offer
}

func (i PairingInfo) Offer() PairingOffer {
	return PairingOffer{Version: i.Version, SenderPublicKey: i.SenderPublicKey, KEMPublicKey: i.KEMPublicKey}
}

func (o PairingOffer) Matches(i PairingInfo) bool {
	return o == i.Offer()
}

func canonicalBytes(value string, size int) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(b) != size || base64.StdEncoding.EncodeToString(b) != value {
		return nil, errors.New("invalid pairing key material")
	}
	return b, nil
}

func hybridTranscript(i PairingInfo) []byte {
	return []byte(strings.Join([]string{"croptop-pairing-v2", i.Origin, i.ID, i.IPNS, strconv.FormatInt(i.ExpiresAt, 10), i.SenderPublicKey, i.KEMPublicKey, i.ReceiverPublicKey, i.KEMCiphertext}, "\n"))
}

func (s *PairingSender) Secrets(i PairingInfo) ([]byte, string, error) {
	if !s.Offer().Matches(i) {
		return nil, "", errors.New("pairing offer changed")
	}
	if s.kem == nil {
		return PairingSecrets(s.private, i.ReceiverPublicKey, i)
	}
	if i.ID == "" || i.IPNS == "" || i.Origin == "" || i.ExpiresAt <= 0 || strings.ContainsAny(i.Origin+i.ID+i.IPNS, "\r\n") {
		return nil, "", errors.New("invalid pairing context")
	}
	raw, err := canonicalBytes(i.ReceiverPublicKey, 32)
	if err != nil {
		return nil, "", err
	}
	peer, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return nil, "", err
	}
	classic, err := s.private.ECDH(peer)
	if err != nil {
		return nil, "", err
	}
	ct, err := canonicalBytes(i.KEMCiphertext, mlkem.CiphertextSize768)
	if err != nil {
		return nil, "", err
	}
	pq, err := s.kem.Decapsulate(ct)
	if err != nil {
		return nil, "", err
	}
	return derivePairing(append(classic, pq...), hybridTranscript(i), "v2")
}

func (s *PairingSender) Encrypt(i PairingInfo, plaintext []byte) (string, string, error) {
	key, _, err := s.Secrets(i)
	if err != nil {
		return "", "", err
	}
	return sealPairing(key, PairingTranscript(i), plaintext)
}
