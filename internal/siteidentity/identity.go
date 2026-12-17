// Package siteidentity verifies the durable authority behind a Croptop site.
// IPNS still uses its original Ed25519 key. Keep trust decisions separate from
// self-signature checks: VerifyBinding cannot identify a replacement by itself.
package siteidentity

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"

	"github.com/fxamacker/cbor/v2"
	"github.com/ipfs/boxo/ipns"
	"github.com/ipfs/go-cid"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
)

const (
	BindingPath      = ".well-known/croptop/binding.cbor"
	SuccessionPath   = ".well-known/croptop/succession.cbor"
	BindingDomain    = "croptop-site-binding-v1"
	SuccessionDomain = "croptop-site-succession-v1"
	ClaimDomain      = "croptop-site-claim-v1"
	PushDomain       = "croptop-site-push-v1"
	SessionDomain    = "croptop-site-session-v1"
)

var (
	params      = mldsa.MLDSA65()
	errInvalid  = errors.New("invalid Croptop site identity")
	errConflict = errors.New("site identity differs from the saved binding")
	enc         = encoding()
	dec         = decoding()
)

func encoding() cbor.EncMode {
	m, err := cbor.CoreDetEncOptions().EncMode()
	if err != nil {
		panic(err)
	}
	return m
}

func decoding() cbor.DecMode {
	m, err := (cbor.DecOptions{
		DupMapKey: cbor.DupMapKeyEnforcedAPF, IndefLength: cbor.IndefLengthForbidden,
		TagsMd: cbor.TagsForbidden, ExtraReturnErrors: cbor.ExtraDecErrorUnknownField,
		MaxNestedLevels: 4, MaxArrayElements: 16, MaxMapPairs: 16,
	}).DecMode()
	if err != nil {
		panic(err)
	}
	return m
}

func decode(raw []byte, dst any) error {
	if len(raw) == 0 || len(raw) > 16384 {
		return errInvalid
	}
	if err := dec.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("%w: %v", errInvalid, err)
	}
	canonical, err := enc.Marshal(dst)
	if err != nil || !bytes.Equal(raw, canonical) {
		return errInvalid
	}
	return nil
}

type envelope struct {
	Body     []byte `cbor:"1,keyasint"`
	Ed       []byte `cbor:"2,keyasint"`
	PQ       []byte `cbor:"3,keyasint"`
	Previous []byte `cbor:"4,keyasint,omitempty"`
}

type bindingBody struct {
	Version   uint64 `cbor:"1,keyasint"`
	Name      []byte `cbor:"2,keyasint"`
	Algorithm string `cbor:"3,keyasint"`
	PublicKey []byte `cbor:"4,keyasint"`
	Created   int64  `cbor:"5,keyasint"`
	Seq       uint64 `cbor:"6,keyasint"`
}

type Binding struct {
	Name      string
	PublicKey []byte
	Created   int64
	Seq       uint64
}

func address(pub ed25519.PublicKey) (ipns.Name, error) {
	pk, err := crypto.UnmarshalEd25519PublicKey(pub)
	if err != nil {
		return ipns.Name{}, err
	}
	id, err := peer.IDFromPublicKey(pk)
	if err != nil {
		return ipns.Name{}, err
	}
	return ipns.NameFromPeer(id), nil
}

func signer(ed ed25519.PrivateKey) (ipns.Name, error) {
	if len(ed) != ed25519.PrivateKeySize || !ed.Equal(ed25519.NewKeyFromSeed(ed.Seed())) {
		return ipns.Name{}, errInvalid
	}
	return address(ed.Public().(ed25519.PublicKey))
}

func parseName(raw []byte) (string, ed25519.PublicKey, error) {
	c, err := cid.Cast(raw)
	if err != nil {
		return "", nil, errInvalid
	}
	n, err := ipns.NameFromCid(c)
	if err != nil {
		return "", nil, errInvalid
	}
	pk, err := n.Peer().ExtractPublicKey()
	if err != nil {
		return "", nil, errInvalid
	}
	pub, err := pk.Raw()
	if err != nil {
		return "", nil, errInvalid
	}
	expected, err := address(pub)
	if err != nil || !bytes.Equal(expected.Cid().Bytes(), raw) {
		return "", nil, errInvalid
	}
	return expected.String(), pub, nil
}

func prefix(domain string, msg []byte) []byte {
	return append([]byte(domain+"\x00"), msg...)
}

// Authorization binds both signatures to the precise bundle. Stripping both
// new fields from a bound request must also invalidate its Ed25519 signature.
func Authorization(binding, msg []byte) []byte {
	if len(binding) == 0 {
		return msg
	}
	digest := sha256.Sum256(binding)
	return append(prefix("croptop-site-auth-v1", digest[:]), msg...)
}

func Sign(pq *mldsa.PrivateKey, domain string, msg []byte) ([]byte, error) {
	if pq == nil || pq.PublicKey().Parameters() != params {
		return nil, errInvalid
	}
	return pq.Sign(nil, prefix(domain, msg), &mldsa.Options{Context: domain})
}

func verifyPQ(key []byte, domain string, msg, sig []byte) error {
	pub, err := mldsa.NewPublicKey(params, key)
	if err != nil {
		return errInvalid
	}
	return mldsa.Verify(pub, prefix(domain, msg), sig, &mldsa.Options{Context: domain})
}

func Verify(name string, binding []byte, domain string, msg, sig []byte) error {
	b, err := VerifyBinding(name, binding)
	if err != nil {
		return err
	}
	return verifyPQ(b.PublicKey, domain, msg, sig)
}

func seal(ed ed25519.PrivateKey, pq, previous *mldsa.PrivateKey, domain string, body any) ([]byte, error) {
	raw, err := enc.Marshal(body)
	if err != nil {
		return nil, err
	}
	env := envelope{Body: raw, Ed: ed25519.Sign(ed, prefix(domain, raw))}
	if env.PQ, err = Sign(pq, domain, raw); err != nil {
		return nil, err
	}
	if previous != nil {
		if env.Previous, err = Sign(previous, domain, raw); err != nil {
			return nil, err
		}
	}
	return enc.Marshal(env)
}

func NewBinding(ed ed25519.PrivateKey, pq *mldsa.PrivateKey, created int64) ([]byte, error) {
	return bind(ed, pq, nil, created, 1)
}

func bind(ed ed25519.PrivateKey, pq, previous *mldsa.PrivateKey, created int64, seq uint64) ([]byte, error) {
	n, err := signer(ed)
	if err != nil || pq == nil || created <= 0 {
		return nil, errInvalid
	}
	return seal(ed, pq, previous, BindingDomain, bindingBody{1, n.Cid().Bytes(), "ML-DSA-65", pq.PublicKey().Bytes(), created, seq})
}

// Rebind requires proof from the previous PQ key as well as both current keys.
func Rebind(ed ed25519.PrivateKey, old, next *mldsa.PrivateKey, pinned []byte, created int64) ([]byte, error) {
	n, err := signer(ed)
	if err != nil {
		return nil, err
	}
	b, err := VerifyBinding(n.String(), pinned)
	if err != nil || old == nil || next == nil || !bytes.Equal(old.PublicKey().Bytes(), b.PublicKey) || b.Seq == math.MaxUint64 || created < b.Created {
		return nil, errConflict
	}
	return bind(ed, next, old, created, b.Seq+1)
}

func VerifyBinding(name string, raw []byte) (*Binding, error) {
	var env envelope
	var b bindingBody
	if len(raw) > 9216 || decode(raw, &env) != nil || decode(env.Body, &b) != nil {
		return nil, errInvalid
	}
	if b.Version != 1 || b.Algorithm != "ML-DSA-65" || b.Created <= 0 || b.Seq == 0 || (b.Seq == 1 && len(env.Previous) != 0) || (b.Seq > 1 && len(env.Previous) != params.SignatureSize()) {
		return nil, errInvalid
	}
	n, pub, err := parseName(b.Name)
	if err != nil || n != name || !ed25519.Verify(pub, prefix(BindingDomain, env.Body), env.Ed) {
		return nil, errInvalid
	}
	if err := verifyPQ(b.PublicKey, BindingDomain, env.Body, env.PQ); err != nil {
		return nil, errInvalid
	}
	return &Binding{n, b.PublicKey, b.Created, b.Seq}, nil
}

// CheckBinding verifies transitions against the last trusted local statement.
// A nil incoming binding is legal only when there is no established pin.
func CheckBinding(name string, pinned, incoming []byte) error {
	if len(incoming) == 0 {
		if len(pinned) != 0 {
			return errConflict
		}
		return nil
	}
	next, err := VerifyBinding(name, incoming)
	if err != nil {
		return err
	}
	if len(pinned) == 0 || bytes.Equal(pinned, incoming) {
		return nil
	}
	old, err := VerifyBinding(name, pinned)
	if err != nil {
		return err
	}
	if old.Seq == next.Seq && old.Created == next.Created && bytes.Equal(old.PublicKey, next.PublicKey) {
		return nil
	}
	if next.Seq <= old.Seq || next.Created < old.Created {
		return errConflict
	}
	var env envelope
	if decode(incoming, &env) != nil || verifyPQ(old.PublicKey, BindingDomain, env.Body, env.Previous) != nil {
		return errConflict
	}
	return nil
}

// SameBinding requires equivalent authority in both directions. A valid
// rotation is a transition, even when both bindings share an IPNS address.
func SameBinding(name string, a, b []byte) bool {
	return CheckBinding(name, a, b) == nil && (bytes.Equal(a, b) || CheckBinding(name, b, a) == nil)
}
