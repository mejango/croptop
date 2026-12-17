package ipfs

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/mejango/croptop/internal/siteidentity"
	"github.com/mejango/croptop/internal/store"
)

func TestKeystoreFilename(t *testing.T) {
	got := KeystoreFilename("7B0816A5-9162-421E-AA21-88A5097CBA99")
	want := "key_g5bdaobrgzatkljzge3deljugiyuklkbiezdcljyhbatkmbzg5bueqjzhe"
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestPEMRoundTripAndName(t *testing.T) {
	ks := &Keystore{Dir: filepath.Join(t.TempDir(), "keystore")}
	_, priv, _ := ed25519.GenerateKey(nil)
	der, _ := x509.MarshalPKCS8PrivateKey(priv)
	p := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err := ks.ImportPEM("site", p); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(ks.Dir, KeystoreFilename("site")))
	if len(raw) != 68 || raw[0] != 0x08 || raw[1] != 0x01 || raw[2] != 0x12 || raw[3] != 0x40 {
		t.Fatalf("bad protobuf: %x", raw[:4])
	}
	out, err := ks.ExportPEM("site")
	if err != nil || !bytes.HasPrefix(out, p) || len(out) <= len(p) {
		t.Fatalf("legacy key was not preserved in upgraded backup: %v", err)
	}
	name, err := ks.Name("site")
	if err != nil || len(name) != 62 || name[:3] != "k51" {
		t.Fatalf("bad name %q %v", name, err)
	}
	if !ks.Has("site") || ks.Has("other") {
		t.Fatal("Has wrong")
	}
	gen, err := ks.Generate("other")
	if err != nil || gen[:3] != "k51" {
		t.Fatalf("generate: %q %v", gen, err)
	}
	if _, err := ks.Generate("other"); err == nil {
		t.Fatal("generate must not overwrite")
	}
}

// TestNameMatchesKubo checks name derivation against a key the Mac app made,
// when that library is present on this machine. Skipped elsewhere.
func TestNameMatchesKubo(t *testing.T) {
	home, _ := os.UserHomeDir()
	ks := &Keystore{Dir: filepath.Join(home, "Library/Containers/xyz.planetable.Lite/Data/Library/Application Support/ipfs/keystore")}
	const id = "FF5F456D-904F-4EE6-8BB5-AD175C65319A"
	if !ks.Has(id) {
		t.Skip("no local Croptop library")
	}
	name, err := ks.Name(id)
	if err != nil {
		t.Fatal(err)
	}
	if name != "k51qzi5uqu5dhxiwvl4xx3sco13y50yoo28rbhe3sneirnj2qatinx75qpsqtb" {
		t.Fatalf("derived %s", name)
	}
}

func TestKeystoreDualBackup(t *testing.T) {
	ks := &Keystore{Dir: filepath.Join(t.TempDir(), "keystore")}
	name, err := ks.Generate("site")
	if err != nil {
		t.Fatal(err)
	}
	binding, err := ks.StoredBinding("site")
	if err != nil || len(binding) == 0 {
		t.Fatalf("missing binding: %v", err)
	}
	backup, err := ks.ExportPEM("site")
	if err != nil || len(backup) > 12288 {
		t.Fatalf("backup size %d: %v", len(backup), err)
	}
	dst := &Keystore{Dir: filepath.Join(t.TempDir(), "keystore")}
	if err := dst.ImportSitePEM("restored", name, backup); err != nil {
		t.Fatal(err)
	}
	ed, rest := pem.Decode(backup)
	pq, pin := pem.Decode(rest)
	if ed.Type != "PRIVATE KEY" || pq.Type != "PRIVATE KEY" || len(pin) == 0 {
		t.Fatal("missing backup material")
	}
	if err := dst.ImportPEM("restored", pem.EncodeToMemory(ed)); err != nil {
		t.Fatal(err)
	}
	copyBackup, err := dst.ExportPEM("restored")
	if err != nil || !bytes.Equal(backup, copyBackup) {
		t.Fatalf("changed on restore: %v", err)
	}
	msg := siteidentity.Authorization(binding, []byte("claim"))
	sig, err := dst.SignMLDSA("restored", siteidentity.ClaimDomain, msg)
	if err != nil || siteidentity.Verify(name, binding, siteidentity.ClaimDomain, msg, sig) != nil {
		t.Fatalf("invalid restored signature: %v", err)
	}
	to, err := ks.Generate("next")
	if err != nil {
		t.Fatal(err)
	}
	next, err := ks.Binding("next")
	if err != nil {
		t.Fatal(err)
	}
	move, err := dst.Succession("restored", to, next, "rotate")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := siteidentity.VerifySuccession(name, binding, move); err != nil {
		t.Fatal(err)
	}
	other, err := ks.ExportPEM("next")
	if err != nil {
		t.Fatal(err)
	}
	_, otherRest := pem.Decode(other)
	otherPQ, _ := pem.Decode(otherRest)
	for _, bad := range [][]byte{
		other,
		append(pem.EncodeToMemory(ed), otherRest...),
		append(append(pem.EncodeToMemory(ed), pem.EncodeToMemory(otherPQ)...), pin...),
		append(pem.EncodeToMemory(ed), pem.EncodeToMemory(pq)...),
		append(bytes.Clone(backup), '!'),
		backup[:len(backup)-60],
	} {
		if err := dst.ImportSitePEM("new", name, bad); err == nil || dst.Has("new") {
			t.Fatal("imported invalid or mismatched backup")
		}
		if _, err := os.Stat(dst.identityDir("new")); !os.IsNotExist(err) {
			t.Fatal("rejected import left companion files")
		}
		if err := dst.ImportPEM("restored", bad); err == nil {
			t.Fatal("accepted invalid or conflicting backup")
		}
		if after, err := dst.ExportPEM("restored"); err != nil || !bytes.Equal(backup, after) {
			t.Fatalf("failed import damaged existing identity: %v", err)
		}
	}
	file := filepath.Join(dst.identityDir("restored"), "identity.pem")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.Binding("restored"); err == nil {
		t.Fatal("generated a replacement after key loss")
	}
	if err := dst.ImportPEM("restored", backup); err != nil {
		t.Fatal(err)
	}
	if err := dst.Delete("restored"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) || dst.Has("restored") {
		t.Fatal("incomplete deletion")
	}
}

func TestKeystoreConcurrentBackfill(t *testing.T) {
	ks := &Keystore{Dir: filepath.Join(t.TempDir(), "keystore")}
	_, ed, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := ks.ImportRaw("site", marshalPrivProto(ed)); err != nil {
		t.Fatal(err)
	}
	if b, err := ks.StoredBinding("site"); err != nil || b != nil {
		t.Fatal("raw import changed authority")
	}
	var wg sync.WaitGroup
	var bindings [8][]byte
	for i := range bindings {
		wg.Go(func() {
			k := &Keystore{Dir: ks.Dir}
			b, err := k.Binding("site")
			if err != nil {
				t.Error(err)
			}
			bindings[i] = b
		})
	}
	wg.Wait()
	for _, b := range bindings {
		if len(b) == 0 || !bytes.Equal(bindings[0], b) {
			t.Fatal("concurrent migration changed identity")
		}
	}
	if err := os.WriteFile(filepath.Join(ks.identityDir("site"), "identity.pem"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ks.ExportPEM("site"); err == nil {
		t.Fatal("damaged sidecar silently replaced")
	}
}

func TestKeystoreGenerateNoOverwrite(t *testing.T) {
	ks := &Keystore{Dir: filepath.Join(t.TempDir(), "keystore")}
	var wg sync.WaitGroup
	var names [8]string
	for i := range names {
		wg.Go(func() {
			k := &Keystore{Dir: ks.Dir}
			name, err := k.Generate("site")
			if err == nil {
				names[i] = name
			}
		})
	}
	wg.Wait()
	name, err := ks.Name("site")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, created := range names {
		if created == "" {
			continue
		}
		count++
		if created != name {
			t.Fatal("concurrent generation replaced Kubo key")
		}
	}
	if count != 1 {
		t.Fatalf("%d creators succeeded", count)
	}
	if _, err := ks.StoredBinding("site"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{ks.path("site"), ks.identityDir("site"), filepath.Join(ks.identityDir("site"), "identity.pem")} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
			t.Errorf("insecure permissions on %s", path)
		}
	}
}

func TestKeystoreGenerateFailureLeavesNoKuboKey(t *testing.T) {
	ks := &Keystore{Dir: filepath.Join(t.TempDir(), "keystore")}
	if err := os.WriteFile(filepath.Dir(ks.identityDir("site")), []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ks.Generate("site"); err == nil || ks.Has("site") {
		t.Fatal("registered a partial identity")
	}
}

func TestKeystorePublishedBinding(t *testing.T) {
	root := t.TempDir()
	public := filepath.Join(root, "public")
	ks := &Keystore{Dir: filepath.Join(root, "keystore")}
	_, ed, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := encodeKey(ed)
	if err != nil {
		t.Fatal(err)
	}
	name := (siteKeys{ed: ed}).ipns()
	site := &store.Site{ID: "site", IPNS: name}
	if err := ks.RestoreSite(site, public, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := ks.EnsureSite(&store.Site{ID: "site", IPNS: "wrong"}, public); err == nil {
		t.Fatal("accepted IPNS mismatch")
	}
	binding, err := ks.EnsureSite(site, public)
	if err != nil || len(binding) == 0 {
		t.Fatalf("legacy backfill failed: %v", err)
	}
	backup, err := ks.ExportPEM("site")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(public, siteidentity.BindingPath)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	other := siteKeys{ed: ed}
	if err := other.generateIdentity(); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range [][]byte{nil, []byte("bad"), make([]byte, 16385), other.binding} {
		if err := os.WriteFile(path, invalid, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := ks.EnsureSite(site, public); err == nil {
			t.Fatal("accepted invalid or conflicting public binding")
		}
		if err := ks.RestoreSite(&store.Site{ID: "new", IPNS: name}, public, backup); err == nil || ks.Has("new") {
			t.Fatal("installed keys despite invalid or conflicting public binding")
		}
	}
	if err := os.WriteFile(path, binding, 0644); err != nil {
		t.Fatal(err)
	}
	if err := ks.removeIdentity("site"); err != nil {
		t.Fatal(err)
	}
	if _, err := ks.EnsureSite(site, public); err == nil {
		t.Fatal("generated a key for an already-bound site")
	}
	if stored, err := ks.StoredBinding("site"); err != nil || stored != nil {
		t.Fatal("failed migration wrote a replacement key")
	}
	if err := ks.RestoreSite(site, public, legacy); err == nil {
		t.Fatal("accepted legacy backup after binding")
	}
	if err := ks.RestoreSite(site, public, backup); err != nil {
		t.Fatal(err)
	}
	if got, err := ks.EnsureSite(site, public); err != nil || !bytes.Equal(got, binding) {
		t.Fatalf("failed to recover original identity: %v", err)
	}
}
