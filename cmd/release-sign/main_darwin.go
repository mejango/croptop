//go:build darwin && cgo

// Operator-only Mac tool. The only key material written to stdout is public.
package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	rm "github.com/mejango/croptop/internal/releasemanifest"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func stored() (*rm.Signer, error) {
	b, err := loadSeeds()
	if err != nil {
		return nil, err
	}
	defer clear(b)
	return rm.NewSigner(b)
}

func run(args []string) error {
	if len(args) == 1 && (args[0] == "init" || args[0] == "public") {
		if args[0] == "init" {
			b := make([]byte, rm.SeedSize)
			defer clear(b)
			rand.Read(b)
			candidate, err := rm.NewSigner(b)
			if err != nil {
				return err
			}
			if err := storeSeeds(b); err != nil {
				return err
			}
			saved, err := loadSeeds()
			if err != nil {
				return err
			}
			defer clear(saved)
			if !bytes.Equal(saved, b) {
				return errors.New("Keychain readback mismatch")
			}
			return json.NewEncoder(os.Stdout).Encode(candidate.Public())
		}
		key, err := stored()
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(key.Public())
	}
	trial := len(args) == 4 && args[0] == "rehearse"
	if !trial && !(len(args) == 5 && args[0] == "sign") {
		return errors.New("usage: release-sign init | public | rehearse TAG COMMIT STAGE | sign TAG COMMIT STAGE TRUSTED-PUBLIC-KEYS")
	}
	tag, commit, dir := args[1], args[2], args[3]
	m, err := inventory(tag, commit, dir)
	if err != nil {
		return err
	}
	var signer *rm.Signer
	if trial {
		seeds := make([]byte, rm.SeedSize)
		defer clear(seeds)
		rand.Read(seeds)
		signer, err = rm.NewSigner(seeds)
	} else {
		signer, err = stored()
	}
	if err != nil {
		return err
	}
	pub := signer.Public()
	if !trial {
		pin, err := os.ReadFile(args[4])
		if err != nil {
			return err
		}
		expected, err := json.Marshal(pub)
		if err != nil || !bytes.Equal(bytes.TrimSpace(pin), expected) {
			return errors.New("release keys do not match public pin")
		}
	}
	raw, sig, err := signer.Sign(m)
	if err != nil {
		return err
	}
	verified, err := pub.Verify(tag, raw, sig)
	if err != nil {
		return err
	}
	if trial {
		fmt.Printf("Disposable signatures verified for %s, %d payloads\\n", tag, len(verified.SHA256))
		return nil
	}
	for _, name := range []string{"manifest.json", "manifest.json.sig"} {
		path := filepath.Join(dir, name)
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return fmt.Errorf("refusing to replace %s", path)
		}
	}
	for name, data := range map[string][]byte{"manifest.json": raw, "manifest.json.sig": sig} {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

// Only sign the exact files in the reviewed release inventory.
func inventory(tag, commit, dir string) (rm.Manifest, error) {
	m := rm.Manifest{Repository: rm.Repo, Tag: tag, Commit: commit, SHA256: map[string]string{}}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return m, err
	}
	defer root.Close()
	sums, err := root.Open("SHA256SUMS.txt")
	if err != nil {
		return m, err
	}
	defer sums.Close()
	lines := bufio.NewScanner(sums)
	for lines.Scan() {
		digest, name, ok := strings.Cut(lines.Text(), "  ")
		if !ok || !rm.ValidName(name) || m.SHA256[name] != "" {
			return m, errors.New("invalid or duplicate release filename")
		}
		info, err := root.Lstat(name)
		if err != nil || !info.Mode().IsRegular() {
			return m, fmt.Errorf("expected regular release file %q", name)
		}
		f, err := root.Open(name)
		if err != nil {
			return m, err
		}
		hash := sha256.New()
		_, err = io.Copy(hash, f)
		f.Close()
		if err != nil {
			return m, err
		}
		if digest != hex.EncodeToString(hash.Sum(nil)) {
			return m, fmt.Errorf("unexpected hash for %s", name)
		}
		m.SHA256[name] = digest
	}
	return m, lines.Err()
}
