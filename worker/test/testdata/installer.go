// From the repository root, run
// go run worker/test/testdata/installer.go > worker/test/testdata/installer.json
// Only disposable keys are used. Do not persist the private seeds.
package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	rm "github.com/mejango/croptop/internal/releasemanifest"
)

func main() {
	seeds := make([]byte, rm.SeedSize)
	rand.Read(seeds)
	signer, err := rm.NewSigner(seeds)
	if err != nil {
		panic(err)
	}
	files := map[string]string{}
	for _, platform := range []string{"darwin_arm64", "darwin_amd64", "linux_arm64", "linux_amd64", "windows_arm64", "windows_amd64"} {
		ext := ".tar.gz"
		if strings.HasPrefix(platform, "windows") {
			ext = ".zip"
		}
		files["croptop_0.13.38_"+platform+ext] = fmt.Sprintf("%064x", len(files)+1)
	}
	raw, sig, err := signer.Sign(rm.Manifest{Repository: rm.Repo, Tag: "v0.13.38", Commit: strings.Repeat("a", 40), SHA256: files})
	if err != nil {
		panic(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"keys": signer.Public(), "body": string(raw), "proof": string(sig)}); err != nil {
		panic(err)
	}
}
