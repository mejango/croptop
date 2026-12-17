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
	"strconv"
	"strings"

	rm "github.com/mejango/croptop/internal/releasemanifest"
)

func main() {
	build, err := os.ReadFile("installer/macos-build-number")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	keys, err := rm.Pinned()
	if err == nil {
		err = verify(keys, os.Args[1:], strings.TrimSpace(string(build)))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// The complete release has two CLI architectures on three platforms,
// four Linux packages, two Windows installers and five Mac outputs.
func payloads(tag, commit, build string) []string {
	names := []string{"Croptop-" + build + ".dmg", "Croptop.dmg", "appcast.xml", "macos-provenance.json", "source-" + commit[:7] + ".tar.gz"}
	prefix := "croptop_" + strings.TrimPrefix(tag, "v") + "_"
	for _, arch := range []string{"arm64", "amd64"} {
		names = append(names, "croptop-setup-"+arch+".exe", prefix+"darwin_"+arch+".tar.gz", prefix+"windows_"+arch+".zip")
		for _, suffix := range []string{".tar.gz", ".deb", ".rpm"} {
			names = append(names, prefix+"linux_"+arch+suffix)
		}
	}
	return names
}

func verify(keys rm.PublicKeys, args []string, build string) error {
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
	} else {
		if n, err := strconv.Atoi(build); err != nil || n < 1 {
			return errors.New("invalid Mac build number")
		}
		want := payloads(tag, m.Commit, build)
		for _, name := range want {
			if m.SHA256[name] == "" {
				return fmt.Errorf("missing signed payload %s", name)
			}
		}
		if len(m.SHA256) != len(want) {
			return errors.New("unexpected release payloads")
		}
		if m.SHA256["Croptop.dmg"] != m.SHA256["Croptop-"+build+".dmg"] {
			return errors.New("Mac disk images differ")
		}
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
