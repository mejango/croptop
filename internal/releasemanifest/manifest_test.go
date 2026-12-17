package releasemanifest

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func testSigner(t *testing.T) *Signer {
	t.Helper()
	b := make([]byte, SeedSize)
	rand.Read(b)
	s, err := NewSigner(b)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSignedRelease(t *testing.T) {
	s, other := testSigner(t), testSigner(t)
	m := Manifest{Repo, "v1.2.3", strings.Repeat("1", 40), map[string]string{"cli.zip": fmt.Sprintf("%x", sha256.Sum256([]byte("cli")))}}
	body, sig, err := s.Sign(m)
	if err != nil {
		t.Fatal(err)
	}
	pub := s.Public()
	got, err := pub.Verify(m.Tag, body, sig)
	if err != nil || got.Check("cli.zip", []byte("cli")) != nil || got.Check("cli.zip", []byte("other")) == nil || got.Check("other.zip", []byte("cli")) == nil {
		t.Fatal("incorrect artifact verification", err)
	}
	reject := func(keys PublicKeys, tag string, data, proof []byte) {
		t.Helper()
		if _, err := keys.Verify(tag, data, proof); err == nil {
			t.Fatal("accepted invalid release")
		}
	}
	reject(pub, "v1.2.4", body, sig)
	reject(pub, m.Tag, append(body, ' '), sig)
	reject(pub, m.Tag, body, nil)
	reject(pub, m.Tag, body, append(sig, ' '))
	reject(PublicKeys{other.Public().Ed, pub.PQ}, m.Tag, body, sig)
	reject(PublicKeys{pub.Ed, other.Public().PQ}, m.Tag, body, sig)
	var proof signatures
	if err := json.Unmarshal(sig, &proof); err != nil {
		t.Fatal(err)
	}
	for _, partial := range []signatures{{Ed: proof.Ed}, {PQ: proof.PQ}} {
		b, _ := json.Marshal(partial)
		reject(pub, m.Tag, body, b)
	}
	var decoded Manifest
	if decode(append([]byte(`{"tag":"v1.2.3",`), body[1:]...), &decoded) == nil {
		t.Fatal("accepted duplicate tag")
	}
	for _, bad := range []string{"../cli", "", "manifest.json", "manifest.json.sig", "foo/bar", "foo\\bar"} {
		m.SHA256[bad] = m.SHA256["cli.zip"]
		if _, _, err := s.Sign(m); err == nil {
			t.Fatal(bad)
		}
		delete(m.SHA256, bad)
	}
}

func TestRecoverReleaseKeys(t *testing.T) {
	seeds := make([]byte, SeedSize)
	rand.Read(seeds)
	backup := append([]byte(nil), seeds...)
	original, err := NewSigner(seeds)
	if err != nil {
		t.Fatal(err)
	}
	pinned := original.Public()
	clear(seeds)
	original = nil
	restored, err := NewSigner(backup)
	if err != nil {
		t.Fatal(err)
	}
	clear(backup)
	body, sig, err := restored.Sign(Manifest{Repo, "v1.2.3", strings.Repeat("a", 40), map[string]string{"checksums.txt": strings.Repeat("0", 64)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pinned.Verify("v1.2.3", body, sig); err != nil {
		t.Fatal(err)
	}
	if _, err := NewSigner(backup[:32]); err == nil {
		t.Fatal("accepted incomplete recovery data")
	}
}
