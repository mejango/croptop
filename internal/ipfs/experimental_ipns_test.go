package ipfs

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"encoding/base64"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ipfs/boxo/ipns"
	"github.com/ipfs/boxo/path"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/mejango/croptop/internal/siteidentity"
)

const vectorPath = "../../testdata/ipns-pq-v1.json"

type pqVector struct {
	Name     string    `json:"name"`
	Binding  []byte    `json:"binding"`
	PEM      string    `json:"pem"`
	CID      string    `json:"cid"`
	Sequence uint64    `json:"sequence,string"`
	Validity time.Time `json:"validity"`
	Record   []byte    `json:"record"`
	Legacy   []byte    `json:"legacy"`
}

func fixturePQ(t *testing.T, file string) (pqVector, siteKeys) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var f pqVector
	if err = json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	k, err := parseBackup(f.Name, []byte(f.PEM))
	if err != nil || !bytes.Equal(k.binding, f.Binding) {
		t.Fatal("invalid public fixture", err)
	}
	return f, k
}

func TestExperimentalIPNS(t *testing.T) {
	f, k := fixturePQ(t, "../../testdata/site-identity-v1.json")
	f.CID = mobileFixtureCID
	f.Sequence = 42
	f.Validity = time.Date(2099, 1, 2, 3, 4, 5, 0, time.UTC)
	head := PQHead{CID: f.CID, Sequence: f.Sequence}
	var err error
	f.Record, err = SignExperimentalIPNS(f.Name, f.Binding, k.ed, k.pq, head, f.Validity)
	if err != nil {
		t.Fatal(err)
	}
	unsigned, payload, err := newUnsignedRecordAt(f.Name, f.CID, f.Sequence, f.Validity)
	if err != nil {
		t.Fatal(err)
	}
	f.Legacy, err = CompleteRecord(f.Name, unsigned, ed25519.Sign(k.ed, payload))
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("CROPTOP_WRITE_IPNS_VECTOR") == "1" {
		data, err := json.MarshalIndent(f, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(vectorPath, append(data, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
	frozen, _ := fixturePQ(t, vectorPath)
	if frozen.Name != f.Name || frozen.PEM != f.PEM || frozen.Sequence != f.Sequence || frozen.CID != f.CID || !frozen.Validity.Equal(f.Validity) || !bytes.Equal(frozen.Binding, f.Binding) || !bytes.Equal(frozen.Legacy, f.Legacy) {
		t.Fatal("fixture drift")
	}
	for _, raw := range [][]byte{f.Record, frozen.Record} {
		if len(raw) > ipns.MaxRecordSize {
			t.Fatal("exceeds IPNS limit")
		}
		if err = ValidateRecord(f.Name, raw); err != nil {
			t.Fatal(err)
		}
		got, err := VerifyExperimentalIPNS(f.Name, f.Binding, raw, PQHead{})
		if err != nil || got != head {
			t.Fatalf("record failed: %v %v", got, err)
		}
	}
	if err = ValidateRecord(f.Name, f.Legacy); err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyExperimentalIPNS(f.Name, f.Binding, f.Legacy, PQHead{}); err == nil {
		t.Fatal("accepted downgrade")
	}
	t.Logf("standard %d bytes, dual %d bytes, budget %d", len(f.Legacy), len(f.Record), ipns.MaxRecordSize)
}

func TestExperimentalIPNSInterop(t *testing.T) {
	f, k := fixturePQ(t, vectorPath)
	encoded, err := os.ReadFile("../../testdata/ipns-pq-js.b64")
	if err != nil {
		t.Fatal(err)
	}
	js, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil {
		t.Fatal(err)
	}
	first := PQHead{f.CID, 42}
	next := PQHead{f.CID, 43}
	other := strings.Replace(f.CID, "kre", "ybe", 1)
	if err = ValidateRecord(f.Name, js); err != nil {
		t.Fatal(err)
	}
	for _, prev := range []PQHead{first, next} {
		got, err := VerifyExperimentalIPNS(f.Name, f.Binding, js, prev)
		if err != nil || got != next {
			t.Fatal(got, err)
		}
	}
	for _, floor := range []PQHead{next, {other, 42}, {f.CID, 0}} {
		if _, err := VerifyExperimentalIPNS(f.Name, f.Binding, f.Record, floor); err == nil {
			t.Fatal("invalid checkpoint accepted", floor)
		}
	}
	pq, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	otherPin, err := siteidentity.NewBinding(k.ed, pq, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	for _, pin := range [][]byte{nil, otherPin, f.Binding[1:]} {
		if _, err := VerifyExperimentalIPNS(f.Name, pin, f.Record, PQHead{}); err == nil {
			t.Fatal("untrusted update")
		}
	}
	if _, err := SignExperimentalIPNS(f.Name, f.Binding, k.ed, pq, first, f.Validity); err == nil {
		t.Fatal("wrong ML-DSA key")
	}
	wrongEd := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{91}, 32))
	if _, err := SignExperimentalIPNS(f.Name, f.Binding, wrongEd, k.pq, first, f.Validity); err == nil {
		t.Fatal("wrong Ed25519 key")
	}
	if _, err := VerifyExperimentalIPNS(ipnsName(wrongEd.Public().(ed25519.PublicKey)), f.Binding, f.Record, PQHead{}); err == nil {
		t.Fatal("wrong name")
	}
	for _, raw := range [][]byte{nil, js[1:], append(bytes.Clone(js), 0x50, 1), append(bytes.Clone(js), js[:66]...), make([]byte, ipns.MaxRecordSize+1)} {
		if _, err := VerifyExperimentalIPNS(f.Name, f.Binding, raw, PQHead{}); err == nil {
			t.Fatal("malformed envelope")
		}
	}
	for _, bad := range []PQHead{{f.CID, 0}, {f.CID, 1 << 63}, {f.CID + "/path", 43}} {
		if _, err := SignExperimentalIPNS(f.Name, f.Binding, k.ed, k.pq, bad, f.Validity); err == nil {
			t.Fatal("bad head", bad)
		}
	}
	if _, err := SignExperimentalIPNS(f.Name, f.Binding, k.ed, k.pq, first, time.Unix(1, 0)); err == nil {
		t.Fatal("expired")
	}
	for _, h := range []PQHead{next, {other, math.MaxInt64}} {
		raw, err := SignExperimentalIPNS(f.Name, f.Binding, k.ed, k.pq, h, f.Validity.Add(123456789))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := VerifyExperimentalIPNS(f.Name, f.Binding, raw, next); err != nil || got != h {
			t.Fatal(got, err)
		}
	}
}

func TestExperimentalIPNSClassicalSelection(t *testing.T) {
	f, k := fixturePQ(t, vectorPath)
	rec, err := ipns.UnmarshalRecord(f.Record)
	if err != nil {
		t.Fatal(err)
	}
	field, err := rec.Metadata(pqRecordField)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := field.AsBytes()
	if err != nil {
		t.Fatal(err)
	}
	ed, err := crypto.UnmarshalEd25519PrivateKey(k.ed)
	if err != nil {
		t.Fatal(err)
	}
	n, err := ipns.NameFromString(f.Name)
	if err != nil {
		t.Fatal(err)
	}
	key := string(n.RoutingKey())
	validator := ipns.Validator{}
	if err = validator.Validate(key, f.Record); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"CID", "subpath", "sequence", "expiry", "TTL", "proof", "extra"} {
		t.Run(change, func(t *testing.T) {
			value, seq, expiry, ttl := "/ipfs/"+f.CID, f.Sequence, f.Validity, ipnsTTL
			meta := map[string]any{pqRecordField: proof}
			switch change {
			case "CID":
				value = strings.Replace(value, "kre", "ybe", 1)
			case "subpath":
				value += "/other"
			case "sequence":
				seq++
			case "expiry":
				expiry = expiry.Add(time.Hour)
			case "TTL":
				ttl += time.Second
			case "proof":
				bad := bytes.Clone(proof)
				bad[0] ^= 1
				meta[pqRecordField] = bad
			case "extra":
				meta["_extra"] = []byte("x")
			}
			dest, err := path.NewPath(value)
			if err != nil {
				t.Fatal(err)
			}
			alt, err := ipns.NewRecord(ed, dest, seq, expiry, ttl, ipns.WithV1Compatibility(false), ipns.WithMetadata(meta))
			if err != nil {
				t.Fatal(err)
			}
			raw, err := ipns.MarshalRecord(alt)
			if err != nil {
				t.Fatal(err)
			}
			if err = validator.Validate(key, raw); err != nil {
				t.Fatal("expected classical validation", err)
			}
			if change == "sequence" {
				i, err := validator.Select(key, [][]byte{f.Record, raw})
				if err != nil || i != 1 {
					t.Fatal("expected higher classical record", err)
				}
			}
			if _, err = VerifyExperimentalIPNS(f.Name, f.Binding, raw, PQHead{}); err == nil {
				t.Fatal("accepted classical edit")
			}
		})
	}
}

func TestExperimentalIPNSOfflineRouting(t *testing.T) {
	f, _ := fixturePQ(t, vectorPath)
	ctx := t.Context()
	node := NewEmbedded(t.TempDir())
	node.Offline = true
	if err := node.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer node.Stop()
	// Offline PutRecord can report a remote delivery error after local storage.
	_ = node.PutRecord(ctx, f.Name, f.Record)
	got, err := node.GetRecord(ctx, f.Name)
	if err != nil || !bytes.Equal(got, f.Record) {
		t.Fatalf("offline round trip: %v", err)
	}
	if _, err := VerifyExperimentalIPNS(f.Name, f.Binding, got, PQHead{}); err != nil {
		t.Fatal(err)
	}
}

// These records were emitted by the native signers using the public site
// fixture and the same five-field proposal that the phone service retains.
func TestNativeSignedProposals(t *testing.T) {
	f, _ := fixturePQ(t, vectorPath)
	unsigned, _, err := newUnsignedRecordAt(f.Name, f.CID, f.Sequence, f.Validity)
	if err != nil {
		t.Fatal(err)
	}
	for _, platform := range []string{"ios", "android"} {
		t.Run(platform, func(t *testing.T) {
			b, err := os.ReadFile("../../testdata/ipns-pq-" + platform + ".b64")
			if err != nil {
				t.Fatal(err)
			}
			raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifySignedProposal(f.Name, f.Binding, unsigned, raw); err != nil {
				t.Fatal(err)
			}
		})
	}
}
