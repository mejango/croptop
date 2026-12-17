package siteidentity

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"testing"
)

// Deterministic seeds and signatures are restricted to public interop vectors.
func fixtureKeys(t *testing.T, seed byte) (string, ed25519.PrivateKey, *mldsa.PrivateKey) {
	t.Helper()
	ed := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, 32))
	pq, err := mldsa.NewPrivateKey(params, bytes.Repeat([]byte{seed + 1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	n, err := signer(ed)
	if err != nil {
		t.Fatal(err)
	}
	return n.String(), ed, pq
}

func TestVector(t *testing.T) {
	name, ed, pq := fixtureKeys(t, 11)
	to, dest, target := fixtureKeys(t, 21)
	must := func(b []byte, err error) []byte {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	sign := func(key *mldsa.PrivateKey, domain string, msg []byte) []byte {
		return must(key.SignDeterministic(prefix(domain, msg), &mldsa.Options{Context: domain}))
	}
	freeze := func(key *mldsa.PrivateKey, domain string, raw []byte) []byte {
		var e envelope
		if err := decode(raw, &e); err != nil {
			t.Fatal(err)
		}
		e.PQ = sign(key, domain, e.Body)
		return must(enc.Marshal(e))
	}
	const stamp = 1770000000
	binding := freeze(pq, BindingDomain, must(NewBinding(ed, pq, stamp)))
	targetBinding := freeze(target, BindingDomain, must(NewBinding(dest, target, stamp)))
	move := freeze(pq, SuccessionDomain, must(NewSuccession(ed, pq, to, targetBinding, "rotate", stamp+1)))
	if s, err := VerifySuccession(name, binding, move); err != nil || s.To != to {
		t.Fatal(err)
	}
	msg := []byte("croptop test push")
	payload := Authorization(binding, msg)
	backup := new(bytes.Buffer)
	for _, k := range []any{ed, pq} {
		if err := pem.Encode(backup, &pem.Block{Type: "PRIVATE KEY", Bytes: must(x509.MarshalPKCS8PrivateKey(k))}); err != nil {
			t.Fatal(err)
		}
	}
	if err := pem.Encode(backup, &pem.Block{Type: "CROPTOP BINDING", Bytes: binding}); err != nil {
		t.Fatal(err)
	}
	v := map[string]any{"name": name, "to": to, "binding": binding, "toBinding": targetBinding, "succession": move, "msg": msg, "pem": backup.String(), "pushEd": ed25519.Sign(ed, payload), "pushMLDSA": sign(pq, PushDomain, payload)}
	got := append(must(json.MarshalIndent(v, "", "  ")), '\n')
	const file = "../../testdata/site-identity-v1.json"
	if os.Getenv("CROPTOP_WRITE_SITE_VECTOR") == "1" {
		if err := os.WriteFile(file, got, 0644); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(got, must(os.ReadFile(file))) {
		t.Fatal("site identity wire format changed")
	}
}

func TestBindingContinuity(t *testing.T) {
	name, ed, pq := fixtureKeys(t, 1)
	other, _, next := fixtureKeys(t, 3)
	_, _, different := fixtureKeys(t, 5)
	b, err := NewBinding(ed, pq, 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckBinding(name, nil, b); err != nil {
		t.Fatal(err)
	}
	same, _ := NewBinding(ed, pq, 10)
	if err := CheckBinding(name, b, same); err != nil {
		t.Fatal(err)
	}
	replacement, _ := NewBinding(ed, next, 11)
	unauthorized, _ := bind(ed, next, different, 12, 2)
	rotated, err := Rebind(ed, pq, next, b, 12)
	if err != nil || CheckBinding(name, b, rotated) != nil {
		t.Fatal("rotation failed", err)
	}
	if _, err := VerifyBinding(other, b); err == nil {
		t.Fatal("wrong site")
	}
	for _, pair := range [][2][]byte{{b, nil}, {b, replacement}, {b, unauthorized}, {rotated, b}, {rotated, replacement}} {
		if CheckBinding(name, pair[0], pair[1]) == nil {
			t.Fatal("accepted an invalid transition")
		}
	}
	var e envelope
	if err := decode(b, &e); err != nil {
		t.Fatal(err)
	}
	e.PQ[1] ^= 1
	bad, _ := enc.Marshal(e)
	for _, invalid := range [][]byte{nil, bad, b[:len(b)-1], append(bytes.Clone(b), 0), append([]byte{0xb8, 3}, b[1:]...)} {
		if _, err := VerifyBinding(name, invalid); err == nil {
			t.Fatal("accepted malformed binding")
		}
	}
	msg := []byte("hello")
	signed := Authorization(b, msg)
	sig, err := Sign(pq, SessionDomain, signed)
	if err != nil || Verify(name, b, SessionDomain, signed, sig) != nil {
		t.Fatal("bad session signature", err)
	}
	if Verify(name, b, PushDomain, signed, sig) == nil || Verify(name, b, SessionDomain, msg, sig) == nil || Verify(name, b, SessionDomain, Authorization(same, msg), sig) == nil {
		t.Fatal("authorization replay")
	}
}

func TestMoveRequiresPinnedKeys(t *testing.T) {
	from, ed, pq := fixtureKeys(t, 1)
	to, target, next := fixtureKeys(t, 4)
	b, _ := NewBinding(ed, pq, 10)
	dest, _ := NewBinding(target, next, 11)
	valid, err := NewSuccession(ed, pq, to, dest, "upgrade", 12)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifySuccession(from, nil, valid); err == nil {
		t.Fatal("trusted unpinned move")
	}
	if _, err := NewSuccession(ed, pq, from, b, "rotate", 12); err == nil {
		t.Fatal("self move")
	}
	if _, err := NewSuccession(ed, pq, to, b, "rotate", 12); err == nil {
		t.Fatal("substituted destination")
	}
	wrong, _ := NewSuccession(ed, next, to, dest, "rotate", 12)
	if _, err := VerifySuccession(from, b, wrong); err == nil {
		t.Fatal("wrong PQ signer")
	}
	for _, field := range []string{"ed", "pq", "body"} {
		var e envelope
		if err := decode(valid, &e); err != nil {
			t.Fatal(err)
		}
		map[string][]byte{"ed": e.Ed, "pq": e.PQ, "body": e.Body}[field][0] ^= 1
		bad, _ := enc.Marshal(e)
		if _, err := VerifySuccession(from, b, bad); err == nil {
			t.Fatal("accepted altered " + field)
		}
	}
}
