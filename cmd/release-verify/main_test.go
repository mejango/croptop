package main

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	rm "github.com/mejango/croptop/internal/releasemanifest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	sign := func(name string) {
		t.Helper()
		raw, sig, err := s.Sign(rm.Manifest{Repository: rm.Repo, Tag: tag, Commit: commit, SHA256: map[string]string{name: hash}})
		if err != nil {
			t.Fatal(err)
		}
		for _, base := range []string{"windows-inputs.json", "manifest.json"} {
			write(base, raw)
			write(base+".sig", sig)
		}
		write(name, sums)
	}
	check := func(mode, sha string, ok bool) {
		t.Helper()
		if err := verify(s.Public(), []string{mode, tag, sha, dir}); (err == nil) != ok {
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
	check("release", commit, true)
	write("manifest.json.sig", nil)
	check("release", commit, false)
}
