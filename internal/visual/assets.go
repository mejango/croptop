package visual

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type asset struct {
	name, url string
	size      int64
	sha256    string
}

const siglipURL = "https://huggingface.co/onnx-community/siglip2-base-patch16-224-ONNX/resolve/dedd1e35000301332db9d8d769b3c0f9d5af72ad/"

// A new image encoder also requires a fresh render.VisualPrefix and Mac cache prefix.
const visionFile = "vision-q4.onnx"

var encoderAssets = []asset{
	{visionFile, siglipURL + "onnx/vision_model_q4.onnx", 63267466, "03e61be280fb24114facd87a1e1e6b2b654aad49845686da2f930c72740914aa"},
	{"text.onnx", siglipURL + "onnx/text_model_quantized.onnx", 283438275, "3a0603d3a00c05a80a6ded4743c16aaac7b1e62cdcc7e362e7ce418659b96400"},
	{"tokenizer.json", siglipURL + "tokenizer.json", 34363039, "cb9140fae3ac5122c972d37adf83e1248471a38147ad76f8215c8872c6fd8322"},
}

const runtimeURL = "https://github.com/microsoft/onnxruntime/releases/download/v1.23.2/"
const macLibrary = "libonnxruntime.1.23.2.dylib"

// Verify the manufacturer's archive before parsing and the extracted library
// again on each launch. No other archive entry is installed.
type runtimeAssets struct{ archive, library asset }

func runtimeArchive(name string, size int64, digest string) asset {
	return asset{name, runtimeURL + name, size, digest}
}

var runtimes = map[string]runtimeAssets{
	"linux/arm64": {
		archive: runtimeArchive("onnxruntime-linux-aarch64-1.23.2.tgz", 7254068, "7c63c73560ed76b1fac6cff8204ffe34fe180e70d6582b5332ec094810241e5c"),
		library: asset{"libonnxruntime.so.1.23.2", "", 18693384, "648ffa64fbe027ae27139109410900cf776a030dec2dbbac51053318cc44c286"},
	},
	"linux/amd64": {
		archive: runtimeArchive("onnxruntime-linux-x64-1.23.2.tgz", 8309231, "1fa4dcaef22f6f7d5cd81b28c2800414350c10116f5fdd46a2160082551c5f9b"),
		library: asset{"libonnxruntime.so.1.23.2", "", 22326072, "13ab8084954fa4a47c777880180b90810d6020f021441395712b48a75b74c68b"},
	},
	"darwin/arm64": {
		archive: runtimeArchive("onnxruntime-osx-arm64-1.23.2.tgz", 9999931, "b4d513ab2b26f088c66891dbbc1408166708773d7cc4163de7bdca0e9bbb7856"),
		library: asset{macLibrary, "", 35138784, "d306d2bc768540766c7ed8a1e0ff05d2870c77a934ebeee4a7bafa1b732ef299"},
	},
	"darwin/amd64": {
		archive: runtimeArchive("onnxruntime-osx-x86_64-1.23.2.tgz", 11676322, "d10359e16347b57d9959f7e80a225a5b4a66ed7d7e007274a15cae86836485a6"),
		library: asset{macLibrary, "", 39742608, "8c9c78de65ea3786f987c0d980e9c1b13a3a5fbc6b3e2965ba05b450e6e4c054"},
	},
	"windows/arm64": {
		archive: runtimeArchive("onnxruntime-win-arm64-1.23.2.zip", 78932411, "1cfe88b6435df3b5fb0e9f6bd7d6f5df1e887b6174de7f6e2a47bab956f3f168"),
		library: asset{"onnxruntime.dll", "", 14868512, "99a11bb077f723a81d100fd98099f332e4178bbb7025ac10fd40699a0b82c2f0"},
	},
	"windows/amd64": {
		archive: runtimeArchive("onnxruntime-win-x64-1.23.2.zip", 78127794, "0b38df9af21834e41e73d602d90db5cb06dbd1ca618948b8f1d66d607ac9f3cd"),
		library: asset{"onnxruntime.dll", "", 14186016, "dec964ab1ee36cc9b0ae247d13b376627992fc57dec0454354017ab8fd84f1ea"},
	},
}

func acquire(ctx context.Context, dir string, progress func(done, total int64)) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	rt, ok := runtimes[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return "", fmt.Errorf("unsupported image search platform")
	}
	lib := filepath.Join(dir, rt.library.name)
	bundled := false
	if runtime.GOOS == "darwin" {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		if strings.HasSuffix(exe, ".app/Contents/Resources/croptop") {
			// The installer checks the upstream digest before signing. The app seal
			// authenticates the signed bytes, and hardened library validation checks
			// the matching team at load time. Never substitute a cache file here.
			contents := filepath.Dir(filepath.Dir(exe))
			bundled = true
			lib = filepath.Join(contents, "Frameworks", macLibrary)
			if err := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--strict", "--deep", filepath.Dir(contents)).Run(); err != nil {
				return "", fmt.Errorf("verify Croptop bundle: %w", err)
			}
			if _, err := os.Stat(lib); err != nil {
				return "", err
			}
		}
	}
	installRuntime := !bundled && !rt.library.valid(lib)
	assets := encoderAssets
	if installRuntime {
		assets = append(assets, rt.archive)
	}
	if err := acquireAssets(ctx, dir, assets, progress); err != nil {
		return "", err
	}
	if installRuntime {
		archive := filepath.Join(dir, rt.archive.name)
		defer os.Remove(archive)
		if err := rt.extract(ctx, archive, lib); err != nil {
			return "", err
		}
	}
	return lib, ctx.Err()
}

func (a asset) valid(file string) bool {
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() != a.size {
		return false
	}
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, a.size+1))
	return err == nil && n == a.size && fmt.Sprintf("%x", h.Sum(nil)) == a.sha256
}

func acquireAssets(ctx context.Context, dir string, assets []asset, progress func(done, total int64)) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	var done, total int64
	for _, a := range assets {
		total += a.size
	}
	report := func(n int64) {
		if progress != nil {
			progress(done+n, total)
		}
	}
	report(0)
	for _, a := range assets {
		if err := ctx.Err(); err != nil {
			return err
		}
		dst := filepath.Join(dir, a.name)
		if !a.valid(dst) {
			if err := a.download(ctx, dst, report); err != nil {
				return fmt.Errorf("download %s: %w", a.name, err)
			}
		}
		done += a.size
		report(0)
	}
	return ctx.Err()
}

func (a asset) download(ctx context.Context, dst string, report func(int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.url, nil)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 45 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return a.install(ctx, dst, resp.Body, report)
}

// Stream into a sibling temporary file, publishing only a complete verified
// copy. Retrying reuses every successfully installed asset.
func (a asset) install(ctx context.Context, dst string, r io.Reader, report func(int64)) error {
	f, err := os.CreateTemp(filepath.Dir(dst), ".asset-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	h := sha256.New()
	w := io.MultiWriter(f, h)
	for written := int64(0); written < a.size; {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.CopyN(w, r, min(1<<20, a.size-written))
		if err != nil {
			return err
		}
		written += n
		if report != nil {
			report(written)
		}
	}
	if _, err := io.ReadFull(r, make([]byte, 1)); err != io.EOF || fmt.Sprintf("%x", h.Sum(nil)) != a.sha256 {
		return fmt.Errorf("invalid size or checksum for %s", a.name)
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), dst)
}

func (rt runtimeAssets) extract(ctx context.Context, archive, dst string) error {
	if strings.HasSuffix(archive, ".zip") {
		z, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer z.Close()
		r, err := z.Open(strings.TrimSuffix(rt.archive.name, ".zip") + "/lib/" + rt.library.name)
		if err != nil {
			return err
		}
		defer r.Close()
		return rt.library.install(ctx, dst, r, nil)
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeReg && path.Base(hdr.Name) == rt.library.name {
			return rt.library.install(ctx, dst, tr, nil)
		}
	}
}
