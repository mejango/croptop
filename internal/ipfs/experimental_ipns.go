package ipfs

// IPNS co-signature profile for embedded publishers and upgraded readers.
// The caller supplies an independently trusted binding.
import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"errors"
	"math"
	"time"

	"github.com/ipfs/boxo/ipns"
	ipnspb "github.com/ipfs/boxo/ipns/pb"
	"github.com/ipfs/boxo/path"
	"github.com/ipfs/go-cid"
	"github.com/mejango/croptop/internal/siteidentity"
	mh "github.com/multiformats/go-multihash"
	"google.golang.org/protobuf/proto"
)

const (
	pqRecordField  = "_ipnsMLDSA65v1"
	pqRecordDomain = "ipns-ml-dsa-65-v1"
)

var errPQRecord = errors.New("invalid experimental co-signed IPNS record")

// PQHead is the per-name checkpoint retained by an upgraded reader.
// The zero value represents a first observation with a trusted binding.
type PQHead struct {
	CID      string
	Sequence uint64
}

func (h PQHead) root() (cid.Cid, error) {
	id, err := cid.Decode(h.CID)
	if err != nil || id.Version() != 1 || id.String() != h.CID || h.Sequence == 0 || h.Sequence > math.MaxInt64 {
		return cid.Undef, errPQRecord
	}
	p := id.Prefix()
	if (p.Codec != cid.Raw && p.Codec != cid.DagProtobuf) || p.MhType != mh.SHA2_256 || p.MhLength != 32 {
		return cid.Undef, errPQRecord
	}
	return id, nil
}

// Generate both signing payloads using the same Boxo machinery as the mobile
// publisher. The inner payload omits the proof to avoid signing itself.
func (h PQHead) inner(name string, expiry time.Time) ([]byte, error) {
	n, _, err := mobileRecordKey(name)
	if err != nil || n.String() != name {
		return nil, errPQRecord
	}
	if _, err = h.root(); err != nil {
		return nil, err
	}
	_, payload, err := newUnsignedRecordAt(name, h.CID, h.Sequence, expiry)
	if err != nil {
		return nil, err
	}
	return append(n.Cid().Bytes(), payload...), nil
}

func (h PQHead) envelope(name string, expiry time.Time, proof []byte) (*ipnspb.IpnsRecord, []byte, error) {
	_, pk, err := mobileRecordKey(name)
	if err != nil {
		return nil, nil, err
	}
	id, err := h.root()
	if err != nil {
		return nil, nil, err
	}
	capture := &recordSigningCapture{public: pk}
	rec, err := ipns.NewRecord(capture, path.FromCid(id), h.Sequence, expiry, ipnsTTL, ipns.WithV1Compatibility(false), ipns.WithMetadata(map[string]any{pqRecordField: proof}))
	if err != nil {
		return nil, nil, err
	}
	raw, err := ipns.MarshalRecord(rec)
	if err != nil {
		return nil, nil, err
	}
	var pb ipnspb.IpnsRecord
	if err = proto.Unmarshal(raw, &pb); err != nil {
		return nil, nil, err
	}
	return &pb, capture.payload, nil
}

// SignExperimentalIPNS signs only the narrow profile accepted below. Callers
// cannot accidentally publish a record for a different binding.
func SignExperimentalIPNS(name string, pin []byte, ed ed25519.PrivateKey, pq *mldsa.PrivateKey, h PQHead, expiry time.Time) ([]byte, error) {
	if len(ed) != ed25519.PrivateKeySize || !ed.Equal(ed25519.NewKeyFromSeed(ed.Seed())) || ipnsName(ed.Public().(ed25519.PublicKey)) != name {
		return nil, errPQRecord
	}
	msg, err := h.inner(name, expiry)
	if err != nil {
		return nil, err
	}
	proof, err := siteidentity.Sign(pq, pqRecordDomain, msg)
	if err != nil {
		return nil, err
	}
	pb, payload, err := h.envelope(name, expiry, proof)
	if err != nil {
		return nil, err
	}
	pb.SignatureV2 = ed25519.Sign(ed, payload)
	raw, err := proto.Marshal(pb)
	if err != nil {
		return nil, err
	}
	if _, err = VerifyExperimentalIPNS(name, pin, raw, PQHead{}); err != nil {
		return nil, err
	}
	return raw, nil
}

// VerifyExperimentalIPNS never falls back to Ed25519. On success the caller
// must persist the returned head before treating the destination as current.
func VerifyExperimentalIPNS(name string, pin, raw []byte, floor PQHead) (PQHead, error) {
	h, _, err := verifyPQCandidate(name, pin, raw)
	if err != nil {
		return PQHead{}, err
	}
	if err = h.checkFloor(floor); err != nil {
		return PQHead{}, err
	}
	return h, nil
}

func (h PQHead) checkFloor(floor PQHead) error {
	if floor == (PQHead{}) {
		return nil
	}
	if _, err := floor.root(); err != nil {
		return ErrPQCheckpoint
	}
	if h.Sequence < floor.Sequence {
		return ErrPQUnavailable
	}
	if h.Sequence == floor.Sequence && h.CID != floor.CID {
		return ErrPQConflict
	}
	return nil
}

func verifyPQCandidate(name string, pin, raw []byte) (PQHead, time.Time, error) {
	var empty PQHead
	n, _, err := mobileRecordKey(name)
	if err != nil || len(pin) == 0 || len(raw) > ipns.MaxRecordSize {
		return empty, time.Time{}, errPQRecord
	}
	rec, err := ipns.UnmarshalRecord(raw)
	if err != nil || ipns.ValidateWithName(rec, n) != nil {
		return empty, time.Time{}, errPQRecord
	}
	v, err := rec.Value()
	if err != nil || v.Namespace() != path.IPFSNamespace || len(v.Segments()) != 2 {
		return empty, time.Time{}, errPQRecord
	}
	seq, err := rec.Sequence()
	if err != nil {
		return empty, time.Time{}, err
	}
	h := PQHead{CID: v.Segments()[1], Sequence: seq}
	expiry, err := rec.Validity()
	if err != nil || !expiry.After(time.Now()) {
		return empty, time.Time{}, errPQRecord
	}
	field, err := rec.Metadata(pqRecordField)
	if err != nil {
		return empty, time.Time{}, errPQRecord
	}
	proof, err := field.AsBytes()
	if err != nil {
		return empty, time.Time{}, errPQRecord
	}
	msg, err := h.inner(name, expiry)
	if err != nil {
		return empty, time.Time{}, err
	}
	if err = siteidentity.Verify(name, pin, pqRecordDomain, msg, proof); err != nil {
		return empty, time.Time{}, err
	}
	// Enforce an exact V2-only wire format. Also rejects duplicate protobuf
	// fields, alternate path spellings, subpaths, changed TTL and extra metadata.
	pb, _, err := h.envelope(name, expiry, proof)
	if err != nil {
		return empty, time.Time{}, err
	}
	var received ipnspb.IpnsRecord
	if proto.Unmarshal(raw, &received) != nil {
		return empty, time.Time{}, errPQRecord
	}
	pb.SignatureV2 = received.SignatureV2
	canonical, err := proto.Marshal(pb)
	if err != nil || !bytes.Equal(canonical, raw) {
		return empty, time.Time{}, errPQRecord
	}
	return h, expiry, nil
}

// HasIPNSProof reports field presence only. Callers must validate the record
// and verify the proof against the site's authenticated binding.
func HasIPNSProof(raw []byte) bool {
	rec, err := ipns.UnmarshalRecord(raw)
	return err == nil && rec.MetadataExists(pqRecordField)
}

// SignBoundRecord is used for an authenticated site move as well as publishing.
func (k *Keystore) SignBoundRecord(key, name, root string, sequence uint64) ([]byte, error) {
	keys, err := k.keys(key, false)
	if err != nil {
		return nil, err
	}
	if keys.pq == nil {
		return nil, errMissingIdentity
	}
	return keys.signUpdate(name, root, sequence)
}

func (keys siteKeys) signUpdate(name, root string, sequence uint64) ([]byte, error) {
	return SignExperimentalIPNS(name, keys.binding, keys.ed, keys.pq, PQHead{CID: root, Sequence: sequence}, time.Now().Add(ipnsLifetime))
}
