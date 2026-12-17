// Verify signed release files against the keys shipped in the trusted checkout.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	rm "github.com/mejango/croptop/internal/releasemanifest"
)

func main() {
	keys, err := rm.Pinned()
	if err == nil {
		err = verify(keys, os.Args[1:])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func verify(keys rm.PublicKeys, args []string) error {
	if len(args) != 4 || (args[0] != "stage" && args[0] != "release") {
		return errors.New("usage: release-verify stage|release TAG COMMIT DIRECTORY")
	}
	mode, tag, commit, dir := args[0], args[1], args[2], args[3]
	base := "manifest.json"
	if mode == "stage" {
		base = "windows-inputs.json"
	}
	read := func(name string, limit int64) ([]byte, error) {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, limit+1))
	}
	raw, err := read(base, rm.MaxManifest)
	if err != nil {
		return err
	}
	detached, err := read(base+".sig", rm.MaxSignature)
	if err != nil {
		return err
	}
	m, err := keys.Verify(tag, raw, detached)
	if err != nil {
		return err
	}
	if m.Commit != commit {
		return errors.New("manifest commit differs from checkout")
	}
	// Staging approves only the CLI checksum file. A staged signature can
	// never authorize a binary directly or serve as the final manifest.
	if mode == "stage" {
		if len(m.SHA256) != 1 || m.SHA256["checksums.txt"] == "" {
			return errors.New("expected only the staging checksum file")
		}
	} else if m.SHA256["checksums.txt"] != "" {
		return errors.New("staging inventory cannot be used for a release")
	}
	for name, want := range m.SHA256 {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("missing regular file %s", name)
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return err
		}
		if hex.EncodeToString(h.Sum(nil)) != want {
			return fmt.Errorf("digest mismatch for %s", name)
		}
	}
	return nil
}
