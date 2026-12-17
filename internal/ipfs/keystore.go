package ipfs

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base32"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"github.com/ipfs/boxo/ipns"
)

// Keystore reads and writes kubo's on-disk keystore directly, so keys can be
// moved without the daemon and while another kubo (the Mac app's) holds its
// repo lock. Kubo stores each key as a libp2p protobuf PrivateKey:
//
//	08 01        field 1 varint  Type = Ed25519
//	12 40 <64B>  field 2 bytes   seed || public key
//
// named "key_" + lowercase unpadded base32 of the key name.
type Keystore struct {
	Dir string
}

func KeystoreFilename(name string) string {
	enc := base32.StdEncoding.WithPadding(base32.NoPadding)
	return "key_" + strings.ToLower(enc.EncodeToString([]byte(name)))
}

func (k *Keystore) path(name string) string { return filepath.Join(k.Dir, KeystoreFilename(name)) }

func (k *Keystore) Has(name string) bool {
	_, err := os.Stat(k.path(name))
	return err == nil
}

func (k *Keystore) private(name string) (ed25519.PrivateKey, error) {
	b, err := os.ReadFile(k.path(name))
	if err != nil {
		return nil, err
	}
	return parsePrivProto(b)
}

// ImportRaw copies a kubo keystore file's bytes under name.
func (k *Keystore) ImportRaw(name string, protobuf []byte) error {
	priv, err := parsePrivProto(protobuf)
	if err != nil {
		return err
	}
	return k.install(name, siteKeys{ed: priv}, false)
}

func decodeBlock(data []byte, label string) (*pem.Block, []byte, error) {
	data = bytes.TrimSpace(data)
	block, rest := pem.Decode(data)
	if block == nil || block.Type != label || len(block.Headers) != 0 ||
		!bytes.HasPrefix(data, []byte("-----BEGIN "+label+"-----")) ||
		bytes.Count(data[:len(data)-len(rest)], []byte("-----BEGIN ")) != 1 {
		return nil, nil, fmt.Errorf("expected PEM block %s", label)
	}
	return block, bytes.TrimSpace(rest), nil
}

func decodeKey(data []byte) (any, []byte, error) {
	block, rest, err := decodeBlock(data, "PRIVATE KEY")
	if err != nil {
		return nil, nil, err
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("parse PKCS8: %w", err)
	}
	return key, rest, nil
}

func encodeKey(key any) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

func (k *Keystore) ImportPEM(name string, pemBytes []byte) error {
	return k.importPEM(name, "", pemBytes)
}

// ImportSitePEM checks the supplied site's IPNS name before writing either key.
func (k *Keystore) ImportSitePEM(name, expectedIPNS string, pemBytes []byte) error {
	if expectedIPNS == "" {
		return errors.New("missing expected IPNS name")
	}
	return k.importPEM(name, expectedIPNS, pemBytes)
}

func (k *Keystore) importPEM(name, expectedIPNS string, pemBytes []byte) error {
	s, err := parseBackup(expectedIPNS, pemBytes)
	if err != nil {
		return err
	}
	return k.install(name, s, false)
}

func parseBackup(expectedIPNS string, pemBytes []byte) (siteKeys, error) {
	key, rest, err := decodeKey(pemBytes)
	if err != nil {
		return siteKeys{}, err
	}
	priv, ok := key.(ed25519.PrivateKey)
	if !ok {
		return siteKeys{}, errors.New("IPNS keys must be ed25519")
	}
	s := siteKeys{ed: priv}
	if expectedIPNS != "" && s.ipns() != expectedIPNS {
		return siteKeys{}, errors.New("backup key does not match site IPNS name")
	}
	if len(rest) > 0 {
		if err := s.decodeIdentity(rest); err != nil {
			return siteKeys{}, err
		}
	}
	return s, nil
}

func (k *Keystore) ExportPEM(name string) ([]byte, error) {
	s, err := k.keys(name, true)
	if err != nil {
		return nil, err
	}
	first, err := encodeKey(s.ed)
	if err != nil {
		return nil, err
	}
	extra, err := s.encodeIdentity()
	if err != nil {
		return nil, err
	}
	return append(first, extra...), nil
}

// Name returns the IPNS name (k51...) for the key.
func (k *Keystore) Name(name string) (string, error) {
	priv, err := k.private(name)
	if err != nil {
		return "", err
	}
	return ipnsName(priv.Public().(ed25519.PublicKey)), nil
}

func (k *Keystore) Generate(name string) (string, error) {
	if k.Has(name) {
		return "", fmt.Errorf("key %s already exists", name)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	s := siteKeys{ed: priv}
	if err := s.generateIdentity(); err != nil {
		return "", err
	}
	if err := k.install(name, s, true); err != nil {
		return "", err
	}
	return ipnsName(pub), nil
}

func (k *Keystore) Delete(name string) error {
	keyChanges.Lock()
	defer keyChanges.Unlock()
	if err := os.Remove(k.path(name)); err != nil {
		return err
	}
	return k.removeIdentity(name)
}

func marshalPrivProto(priv ed25519.PrivateKey) []byte {
	return append([]byte{0x08, 0x01, 0x12, 0x40}, priv...)
}

func parsePrivProto(b []byte) (ed25519.PrivateKey, error) {
	if len(b) != 68 || b[0] != 0x08 || b[1] != 0x01 || b[2] != 0x12 || b[3] != 0x40 {
		return nil, errors.New("not an ed25519 kubo key file")
	}
	key := ed25519.NewKeyFromSeed(b[4 : 4+ed25519.SeedSize])
	if !bytes.Equal(key, b[4:]) {
		return nil, errors.New("inconsistent ed25519 key")
	}
	return key, nil
}

// ipnsName encodes the public key the way kubo names IPNS keys: protobuf
// PublicKey -> identity multihash -> CIDv1 libp2p-key -> base36 "k...".
func ipnsName(pub ed25519.PublicKey) string {
	pubProto := append([]byte{0x08, 0x01, 0x12, 0x20}, pub...)
	mh := append([]byte{0x00, byte(len(pubProto))}, pubProto...)
	cid := append([]byte{0x01, 0x72}, mh...)
	return "k" + new(big.Int).SetBytes(cid).Text(36)
}

// Sign signs msg with the site's ed25519 key, for host requests.
func (k *Keystore) Sign(name string, msg []byte) ([]byte, error) {
	priv, err := k.private(name)
	if err != nil {
		return nil, err
	}
	return ed25519.Sign(priv, msg), nil
}

// VerifyIPNS checks a signature against the public key inside an IPNS name.
func VerifyIPNS(ipnsName string, msg, sig []byte) bool {
	pub, err := PublicKeyOf(ipnsName)
	if err != nil {
		return false
	}
	return ed25519.Verify(pub, msg, sig)
}

// PublicKeyOf extracts the ed25519 public key an IPNS name (k51...) embeds.
func PublicKeyOf(ipnsName string) (ed25519.PublicKey, error) {
	n, err := ipns.NameFromString(strings.TrimPrefix(ipnsName, "/ipns/"))
	if err != nil {
		return nil, err
	}
	pk, err := n.Peer().ExtractPublicKey()
	if err != nil {
		return nil, err
	}
	raw, err := pk.Raw()
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("not an ed25519 key")
	}
	return ed25519.PublicKey(raw), nil
}
