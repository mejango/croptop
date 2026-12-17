package siteidentity

import (
	"crypto/ed25519"
	"crypto/mldsa"

	"github.com/ipfs/boxo/ipns"
)

type Succession struct {
	From, To, Reason string
	Created          int64
	ToBinding        []byte
}

type moveBody struct {
	Version   uint64 `cbor:"1,keyasint"`
	From      []byte `cbor:"2,keyasint"`
	To        []byte `cbor:"3,keyasint"`
	ToBinding []byte `cbor:"4,keyasint"`
	Created   int64  `cbor:"5,keyasint"`
	Reason    string `cbor:"6,keyasint"`
}

func validDestination(from, to string, raw []byte, reason string, created int64) bool {
	if from == to || (reason != "rotate" && reason != "compromise" && reason != "upgrade") {
		return false
	}
	next, err := VerifyBinding(to, raw)
	return err == nil && next.Created <= created
}

func NewSuccession(ed ed25519.PrivateKey, pq *mldsa.PrivateKey, to string, toBinding []byte, reason string, created int64) ([]byte, error) {
	from, err := signer(ed)
	if err != nil || !validDestination(from.String(), to, toBinding, reason, created) {
		return nil, errInvalid
	}
	dest, err := ipns.NameFromString(to)
	if err != nil {
		return nil, errInvalid
	}
	return seal(ed, pq, nil, SuccessionDomain, moveBody{1, from.Cid().Bytes(), dest.Cid().Bytes(), toBinding, created, reason})
}

// VerifySuccession never bootstraps trust from the same document that requests
// a move. The caller must supply the previous local or registered binding.
func VerifySuccession(from string, pinned, raw []byte) (*Succession, error) {
	previous, err := VerifyBinding(from, pinned)
	if err != nil {
		return nil, err
	}
	var env envelope
	var body moveBody
	if decode(raw, &env) != nil || len(env.Previous) != 0 || decode(env.Body, &body) != nil || body.Version != 1 || body.Created < previous.Created {
		return nil, errInvalid
	}
	n, pub, err := parseName(body.From)
	if err != nil || n != from || !ed25519.Verify(pub, prefix(SuccessionDomain, env.Body), env.Ed) {
		return nil, errInvalid
	}
	if verifyPQ(previous.PublicKey, SuccessionDomain, env.Body, env.PQ) != nil {
		return nil, errInvalid
	}
	to, _, err := parseName(body.To)
	if err != nil || !validDestination(from, to, body.ToBinding, body.Reason, body.Created) {
		return nil, errInvalid
	}
	return &Succession{from, to, body.Reason, body.Created, body.ToBinding}, nil
}
