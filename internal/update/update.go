// Package update checks GitHub releases and replaces the running binary.
package update

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mejango/croptop/internal/releasemanifest"
)

const Repo = releasemanifest.Repo

type Release struct {
	Tag    string  `json:"tag_name"`
	Assets []Asset `json:"assets"`
}

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

// Version is a tag without its "v".
func (r Release) Version() string { return strings.TrimPrefix(r.Tag, "v") }

// Latest asks GitHub for the newest release.
func Latest(ctx context.Context) (*Release, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+Repo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "croptop")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("github: %s", resp.Status)
	}
	var r Release
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

// Newer reports whether candidate is a higher version than current.
// Development builds ("dev") never update themselves.
func Newer(current, candidate string) bool {
	if current == "dev" || current == "" {
		return false
	}
	a, b := parts(current), parts(candidate)
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return b[i] > a[i]
		}
	}
	return false
}

func parts(v string) [3]int {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	for i, p := range strings.SplitN(v, ".", 3) {
		out[i], _ = strconv.Atoi(p)
	}
	return out
}

// errAppBundle is returned when the running binary lives inside a macOS .app;
// replacing it would break the app's code signature, so the whole app updates instead.
var errAppBundle = errors.New("the Croptop app updates itself; download the newest version from https://crop.top")

// InsideAppBundle reports whether exe lives inside a macOS application bundle.
func InsideAppBundle(exe string) bool {
	return strings.Contains(exe, ".app/Contents/")
}

// Apply requires both release signatures and checks the platform archive
// against the signed inventory and checksums.txt before replacement. It returns the
// executable path; the caller restarts.
func Apply(ctx context.Context, r *Release, log func(string)) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", err
	}
	if InsideAppBundle(exe) {
		return "", errAppBundle
	}
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	keys, err := releasemanifest.Pinned()
	if err != nil {
		return "", err
	}
	archive, err := download(ctx, r, ext, log, keys, fetch)
	if err != nil {
		return "", err
	}
	bin, err := extract(archive, ext)
	if err != nil {
		return "", err
	}
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		// a running exe cannot be overwritten, but it can be renamed
		old := exe + ".old"
		os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			os.Remove(tmp)
			return "", err
		}
	}
	if err := os.Rename(tmp, exe); err != nil {
		return "", err
	}
	log("installed croptop " + r.Version())
	return exe, nil
}

func download(ctx context.Context, r *Release, ext string, log func(string), keys releasemanifest.PublicKeys, get func(context.Context, string, int64) ([]byte, error)) ([]byte, error) {
	want := fmt.Sprintf("croptop_%s_%s_%s%s", r.Version(), runtime.GOOS, runtime.GOARCH, ext)
	assets := make(map[string]string)
	for _, a := range r.Assets {
		if _, found := assets[a.Name]; found {
			return nil, fmt.Errorf("duplicate release asset %q", a.Name)
		}
		assets[a.Name] = a.URL
	}
	for _, name := range []string{want, "checksums.txt", "manifest.json", "manifest.json.sig"} {
		if _, ok := assets[name]; !ok {
			return nil, fmt.Errorf("release %s has no %s", r.Tag, name)
		}
	}
	if !releasemanifest.ValidName(r.Tag) {
		return nil, errors.New("invalid release tag")
	}
	read := func(name string, limit int64) ([]byte, error) {
		url := "https://github.com/" + Repo + "/releases/download/" + r.Tag + "/" + name
		if assets[name] != url {
			return nil, fmt.Errorf("unexpected release URL for %s", name)
		}
		return get(ctx, url, limit)
	}
	raw, err := read("manifest.json", releasemanifest.MaxManifest)
	if err != nil {
		return nil, err
	}
	sig, err := read("manifest.json.sig", releasemanifest.MaxSignature)
	if err != nil {
		return nil, err
	}
	m, err := keys.Verify(r.Tag, raw, sig)
	if err != nil {
		return nil, err
	}
	if m.SHA256[want] == "" {
		return nil, fmt.Errorf("missing signed digest for %s", want)
	}
	log("downloading " + want)
	archive, err := read(want, 200<<20)
	if err != nil {
		return nil, err
	}
	if err := m.Check(want, archive); err != nil {
		return nil, err
	}
	list, err := read("checksums.txt", 1<<20)
	if err != nil {
		return nil, err
	}
	if !checksumMatches(list, archive, want) {
		return nil, fmt.Errorf("checksum of %s does not match the release", want)
	}
	return archive, nil
}

func checksumMatches(list, archive []byte, name string) bool {
	want := fmt.Sprintf("%x  %s", sha256.Sum256(archive), name)
	lines := bufio.NewScanner(bytes.NewReader(list))
	found := false
	for lines.Scan() {
		line := lines.Text()
		if strings.HasSuffix(line, "  "+name) {
			if found || line != want {
				return false
			}
			found = true
		}
	}
	return found && lines.Err() == nil
}

// Restart replaces the current process with exe, keeping the arguments.
func Restart(exe string) error {
	if runtime.GOOS == "windows" {
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
		if err := cmd.Start(); err != nil {
			return err
		}
		os.Exit(0)
	}
	return execSelf(exe, os.Args, os.Environ())
}

func fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("User-Agent", "croptop")
	resp, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("release file exceeds size limit")
	}
	return data, err
}

// extract pulls the croptop binary out of a release archive.
func extract(archive []byte, ext string) ([]byte, error) {
	if ext == ".zip" {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if filepath.Base(f.Name) == "croptop.exe" {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(rc)
			}
		}
		return nil, fmt.Errorf("croptop.exe not in archive")
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, fmt.Errorf("croptop not in archive")
		}
		if err != nil {
			return nil, err
		}
		if filepath.Base(h.Name) == "croptop" && h.Typeflag == tar.TypeReg {
			return io.ReadAll(tr)
		}
	}
}
