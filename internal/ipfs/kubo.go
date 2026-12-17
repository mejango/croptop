// Package ipfs downloads a pinned kubo, runs it as a child process, and
// wraps the CLI calls this program needs.
package ipfs

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const KuboVersion = "v0.43.0"
const distBase = "https://github.com/ipfs/kubo/releases/download/"

// From https://github.com/ipfs/kubo/releases/tag/v0.43.0 (*.sha512).
// Keep the version in each key so an unreviewed version bump fails closed.
var kuboSHA512 = map[string]string{
	"kubo_v0.43.0_darwin-amd64.tar.gz":  "7edd038e9208b8024ef14329102a8bc40827c21337bb2d38ea52400c57a04e3c092086a11c9d342b85083a71df4bf77130fd676bdb68628b2d9e8e6f511ee305",
	"kubo_v0.43.0_darwin-arm64.tar.gz":  "2377bc886b340087b20d5a9bdd025e5a6ed4b7e910ac04fa0d0e26f5b7e189b31a33f6cc682c0aaec2695a65b8a38d1f5bfce505c2948c0ea08ee64009034ef6",
	"kubo_v0.43.0_freebsd-amd64.tar.gz": "a98e1a8afaa5e4c07d8755be6605cce9e731621c35d70ac1e83e1bcf7ef2c6959e87df3881ee09f06f5c7ccc2e6111a230b91088d2e04c90c41eb0681fba0947",
	"kubo_v0.43.0_linux-amd64.tar.gz":   "6af21cd24a307d94326807b3d3827064c74fb7122f83b6940af250e6ae40da250e0ec0e1f3551256b78cd204623ed56c32ce735bbe28bdcc787b36943c52458a",
	"kubo_v0.43.0_linux-arm64.tar.gz":   "aae6c766ec2436f27bbd2d6ab5f8de7d2ced4dc83abc5b54b17bd58a80c28f1ea2e38840305e22f08bd01c55cf8263745675da1bbda2ac0bcde268e9e61e3818",
	"kubo_v0.43.0_linux-riscv64.tar.gz": "5c784e79f6a23ff6467fcd1de164fac0ef74e968579fce47595078feed9236dd0956568346e924c567ff9534d8f9836162bf133f4a9fa4b9e27087e1a70e1d7b",
	"kubo_v0.43.0_openbsd-amd64.tar.gz": "ebc1461d20fed98d3b4e016904450767110a671322692884414222616b9bcaef863dba299c7bd96805edd1d24463736b290bc55b184305f81d2db0f6b8666b34",
	"kubo_v0.43.0_windows-amd64.zip":    "0486721fc406d36c9d70d16dc3984e70c50d5f1d1c890de3864a6904564080adb3f73546162ad30a8e1ee43024a18bf900fbda2b6c131197351ff2e8b9782178",
	"kubo_v0.43.0_windows-arm64.zip":    "6d4bb67ca78219e45bb6375d3d46852e145fd293fe566be03380023d067c9edcccf7887d23bb1ce46152e45177b9a0af282fdd7b8b19a34d5df8fddc58412a75",
}

func assetName(goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return "kubo_" + KuboVersion + "_" + goos + "-" + goarch + ext
}

func binaryName() string {
	if runtime.GOOS == "windows" {
		return "ipfs.exe"
	}
	return "ipfs"
}

// EnsureKubo returns the path to a kubo binary of KuboVersion under dir,
// downloading and verifying it when absent. progress receives status lines.
func EnsureKubo(dir string, progress func(string)) (string, error) {
	if progress == nil {
		progress = func(string) {}
	}
	bin := filepath.Join(dir, binaryName())
	if v, err := os.ReadFile(filepath.Join(dir, "VERSION")); err == nil && strings.TrimSpace(string(v)) == KuboVersion {
		if _, err := os.Stat(bin); err == nil {
			return bin, nil
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	asset := assetName(runtime.GOOS, runtime.GOARCH)
	url := distBase + KuboVersion + "/" + asset
	want, ok := kuboSHA512[asset]
	if !ok {
		return "", fmt.Errorf("no pinned SHA-512 for %s", asset)
	}
	return installKubo(bin, url, want, progress)
}

func installKubo(bin, url, want string, progress func(string)) (string, error) {
	progress("downloading " + url)
	archive, err := fetch(url)
	if err != nil {
		return "", err
	}
	got := fmt.Sprintf("%x", sha512.Sum512(archive))
	if got != want {
		return "", fmt.Errorf("sha512 mismatch for %s: got %s want %s", url, got, want)
	}
	progress("verified sha512, extracting")
	var body []byte
	if strings.HasSuffix(url, ".zip") {
		body, err = extractZip(archive, "kubo/"+binaryName())
	} else {
		body, err = extractTarGz(archive, "kubo/"+binaryName())
	}
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(bin, body, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(bin), "VERSION"), []byte(KuboVersion+"\n"), 0o644); err != nil {
		return "", err
	}
	progress("kubo " + KuboVersion + " ready")
	return bin, nil
}

func fetch(url string) ([]byte, error) {
	resp, err := (&http.Client{Timeout: 5 * time.Minute}).Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func extractTarGz(archive []byte, name string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if h.Name == name || h.Name == "./"+name {
			return io.ReadAll(tr)
		}
	}
	return nil, fmt.Errorf("%s not in archive", name)
}

func extractZip(archive []byte, name string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("%s not in archive", name)
}
