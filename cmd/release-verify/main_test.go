package main

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rm "github.com/mejango/croptop/internal/releasemanifest"
)

func TestStageApproval(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	b := make([]byte, rm.SeedSize)
	rand.Read(b)
	s, err := rm.NewSigner(b)
	if err != nil {
		t.Fatal(err)
	}
	tag, commit := "v1.0.0", strings.Repeat("a", 40)
	sums := []byte("reviewed checksums")
	hash := fmt.Sprintf("%x", sha256.Sum256(sums))
	sign := func(names ...string) {
		hashes := map[string]string{}
		for _, name := range names {
			hashes[name] = hash
			write(name, sums)
		}
		t.Helper()
		raw, sig, err := s.Sign(rm.Manifest{Repository: rm.Repo, Tag: tag, Commit: commit, SHA256: hashes})
		if err != nil {
			t.Fatal(err)
		}
		for _, base := range []string{"windows-inputs.json", "manifest.json"} {
			write(base, raw)
			write(base+".sig", sig)
		}
	}
	check := func(mode, sha string, ok bool) {
		t.Helper()
		if err := verify(s.Public(), []string{mode, tag, sha, dir}, "123"); (err == nil) != ok {
			t.Fatalf("%s wanted %v: %v", mode, ok, err)
		}
	}
	sign("checksums.txt")
	check("stage", commit, true)
	check("stage", strings.Repeat("b", 40), false)
	check("release", commit, false)
	write("checksums.txt", []byte("other"))
	check("stage", commit, false)
	sign("cli.zip")
	check("stage", commit, false)
	check("release", commit, false)
	names := payloads(tag, commit, "123")
	if len(names) != 17 {
		t.Fatal("wrong number of required payloads")
	}
	for i := range names {
		remaining := append([]string{}, names[:i]...)
		sign(append(remaining, names[i+1:]...)...)
		check("release", commit, false)
	}
	sign(append(names, "extra.txt")...)
	check("release", commit, false)
	sign(names...)
	check("release", commit, true)
	write("manifest.json.sig", nil)
	check("release", commit, false)
}
