package update

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"path"
	"runtime"
	"strings"
	"testing"

	rm "github.com/mejango/croptop/internal/releasemanifest"
)

func TestSignedDownload(t *testing.T) {
	seeds := make([]byte, rm.SeedSize)
	rand.Read(seeds)
	key, err := rm.NewSigner(seeds)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("croptop_1.2.3_%s_%s.zip", runtime.GOOS, runtime.GOARCH)
	const tag = "v1.2.3"
	const base = "https://github.com/" + Repo + "/releases/download/" + tag + "/"
	archive := []byte("archive")
	hash := fmt.Sprintf("%x", sha256.Sum256(archive))
	body, sig, err := key.Sign(rm.Manifest{Repository: Repo, Tag: tag, Commit: strings.Repeat("a", 40), SHA256: map[string]string{name: hash}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []string{"valid", "duplicate", "wrong version", "missing signature", "wrong key", "corrupt signature", "swapped archive and checksum", "wrong checksum", "unexpected origin"} {
		t.Run(tc, func(t *testing.T) {
			files := map[string][]byte{name: archive, "checksums.txt": []byte(hash + "  " + name), "manifest.json": body, "manifest.json.sig": sig}
			release := &Release{Tag: tag}
			keys := key.Public()
			switch tc {
			case "missing signature":
				delete(files, "manifest.json.sig")
			case "wrong version":
				release.Tag = "v1.2.4"
			case "wrong key":
				keys, err = rm.Pinned()
				if err != nil {
					t.Fatal(err)
				}
			case "duplicate":
				release.Assets = append(release.Assets, Asset{Name: name, URL: base + name})
			case "corrupt signature":
				files["manifest.json.sig"] = sig[:len(sig)-1]
			case "swapped archive and checksum":
				files[name] = []byte("unapproved")
				files["checksums.txt"] = []byte(fmt.Sprintf("%x  %s", sha256.Sum256(files[name]), name))
			case "wrong checksum":
				files["checksums.txt"] = []byte("incorrect")
			}
			for filename := range files {
				url := base + filename
				if tc == "unexpected origin" {
					url = "https://example.org/" + filename
				}
				release.Assets = append(release.Assets, Asset{Name: filename, URL: url})
			}
			var fetched bool
			data, err := download(t.Context(), release, ".zip", func(string) {}, keys, func(_ context.Context, url string, limit int64) ([]byte, error) {
				f := path.Base(url)
				if f == name {
					fetched = true
				}
				return files[f], nil
			})
			if tc == "valid" {
				if err != nil || string(data) != "archive" {
					t.Fatal(err)
				}
			} else if err == nil || data != nil {
				t.Fatal("accepted invalid download")
			}
			if fetched && tc != "valid" && tc != "swapped archive and checksum" && tc != "wrong checksum" {
				t.Fatal("downloaded before verification")
			}
		})
	}
}
