package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/siteidentity"
	"github.com/mejango/croptop/internal/store"
)

func TestEncryptedKeyBackup(t *testing.T) {
	root := t.TempDir()
	a := &app{engine: ipfs.NewEmbedded(root), store: &store.Store{Root: root}}
	ks := a.keystore()
	name, err := ks.Generate("site")
	if err != nil {
		t.Fatal(err)
	}
	site := &store.Site{ID: "site", IPNS: name}
	path := filepath.Join(root, "site.age")
	const pass = "disposable test passphrase"
	if err := a.keyBackupWithPassphrase(site, path, false, pass); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		t.Fatalf("expected private backup file, got %v (%v)", info, err)
	}
	if err := a.keyBackupWithPassphrase(site, path, false, pass); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected overwrite refusal, got %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(data, []byte("age-encryption.org/v1\n")) || bytes.Contains(data, []byte("PRIVATE KEY")) {
		t.Fatalf("invalid age backup: %v", err)
	}
	original, err := ks.ExportPEM(site.ID)
	if err != nil {
		t.Fatal(err)
	}
	adoption, err := adoptionKey(path, func(string) ([]byte, error) { return []byte(pass), nil })
	if err != nil || !bytes.Equal(adoption, original) {
		t.Fatalf("encrypted adoption lost site keys: %v", err)
	}
	binding, err := ks.StoredBinding(site.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := ks.Delete(site.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.keyBackupWithPassphrase(site, path, true, "wrong"); err == nil || ks.Has(site.ID) {
		t.Fatal("accepted incorrect passphrase")
	}
	damaged := filepath.Join(root, "damaged.age")
	if err := os.WriteFile(damaged, data[:len(data)-1], 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.keyBackupWithPassphrase(site, damaged, true, pass); err == nil || ks.Has(site.ID) {
		t.Fatal("restored unauthenticated backup")
	}
	other, err := ks.Generate("other")
	if err != nil {
		t.Fatal(err)
	}
	wrong := &store.Site{ID: site.ID, IPNS: other}
	if err := a.keyBackupWithPassphrase(wrong, path, true, pass); err == nil || ks.Has(site.ID) {
		t.Fatal("restored another site's keys")
	}
	pub := filepath.Join(a.store.PublicDir(site.ID), siteidentity.BindingPath)
	if err := os.MkdirAll(filepath.Dir(pub), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pub, []byte("invalid binding"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := a.keyBackupWithPassphrase(site, path, true, pass); err == nil || ks.Has(site.ID) {
		t.Fatal("ignored invalid published binding")
	}
	if err := os.WriteFile(pub, binding, 0644); err != nil {
		t.Fatal(err)
	}
	if err := a.keyBackupWithPassphrase(site, path, true, pass); err != nil {
		t.Fatal(err)
	}
	if got, err := ks.ExportPEM(site.ID); err != nil || !bytes.Equal(got, original) {
		t.Fatalf("restore changed identity: %v", err)
	}
	failed := filepath.Join(root, "failed.age")
	if err := a.keyBackupWithPassphrase(wrong, failed, false, pass); err == nil {
		t.Fatal("backed up a mismatched identity")
	}
	if _, err := os.Stat(failed); !os.IsNotExist(err) {
		t.Fatal("failed backup left a partial file")
	}
}
