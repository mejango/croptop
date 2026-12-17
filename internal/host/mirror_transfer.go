package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	chunker "github.com/ipfs/boxo/chunker"
	"github.com/mejango/croptop/internal/ipfs"
	"golang.org/x/sync/errgroup"
)

var errNoMirrorDirectory = errors.New("host has no directory block")

// Old mirrors have no authenticated size until all files have been assembled.
// Above this provisional HTTP budget, fetch the signed CID through IPFS.
const legacyMirrorBudget = 8 << 30

var errMirrorBudget = errors.New("legacy mirror staging budget exceeded")

type mirrorBudgetWriter struct {
	io.Writer
	remaining *atomic.Int64
}

func (w mirrorBudgetWriter) Write(p []byte) (int, error) {
	if w.remaining.Add(-int64(len(p))) < 0 {
		return 0, errMirrorBudget
	}
	return w.Writer.Write(p)
}

func (h *Host) materializeMirror(ctx context.Context, c, base, signingHost string, files []string) error {
	complete, err := h.Engine.HasLocalTree(ctx, c)
	if err != nil || complete {
		return err
	}

	u, err := url.Parse(base)
	if err != nil {
		return err
	}
	if u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("invalid mirror source")
	}
	client := &http.Client{
		Transport: h.mirrorTransport, Timeout: 20 * time.Minute,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	get := func(ctx context.Context, source string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
		if err != nil {
			return nil, err
		}
		return client.Do(req)
	}
	fetchFile := func(ctx context.Context, rel string) (io.ReadCloser, error) {
		if !validMirrorPath(rel) {
			return nil, fmt.Errorf("invalid mirror path %q", rel)
		}
		fileURL := *u
		fileURL.Path = strings.TrimSuffix(u.Path, "/") + "/" + rel
		fileURL.RawPath = ""
		r, err := get(ctx, fileURL.String())
		if err != nil {
			return nil, err
		}
		if r.StatusCode != http.StatusOK {
			r.Body.Close()
			return nil, fmt.Errorf("mirror file %s: %s", rel, r.Status)
		}
		return r.Body, nil
	}
	stage := filepath.Join(h.DataDir, "host", "mirror-staging", c)
	if err := os.MkdirAll(stage, 0700); err != nil {
		return err
	}
	// A crash can leave an unfinished HTTP body behind. Only files which
	// were renamed under files/ are resumable. Workers serialize each CID.
	entries, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			if err := os.Remove(filepath.Join(stage, entry.Name())); err != nil {
				return err
			}
		}
	}
	if h.canonicalMirrorBase(c, base, signingHost) {
		block := func(ctx context.Context, cid string) ([]byte, error) {
			source := "https://" + signingHost + "/v0/host/blocks/" + cid + "?local=1"
			r, err := get(ctx, source)
			if err != nil {
				return nil, err
			}
			defer r.Body.Close()
			if r.StatusCode == http.StatusNotFound {
				return nil, errNoMirrorDirectory
			}
			if r.StatusCode != http.StatusOK {
				return nil, fmt.Errorf("mirror directory %s: %s", cid, r.Status)
			}
			// IPFS Bitswap exchanges blocks of up to 2 MiB. Standard Croptop
			// directories shard well before this threshold.
			const maxDirectory = chunker.BlockSizeLimit
			data, err := io.ReadAll(io.LimitReader(r.Body, int64(maxDirectory)+1))
			if len(data) > maxDirectory {
				return nil, fmt.Errorf("oversized mirror directory %s", cid)
			}
			return data, err
		}
		err := h.Engine.MirrorFiles(ctx, c, files, stage, block, fetchFile)
		if err == nil {
			return os.RemoveAll(stage)
		}
		if !errors.Is(err, errNoMirrorDirectory) {
			return err
		}
	}

	return h.materializeLegacyMirror(ctx, c, files, stage, fetchFile)
}

func (h *Host) materializeLegacyMirror(ctx context.Context, c string, files []string, stage string, fetchFile func(context.Context, string) (io.ReadCloser, error)) error {
	// Old hosts and versions without directory metadata still send the full
	// path list. Rename complete downloads into place so a retry or restart
	// can continue. The signed root verifies these provisional files together.
	dir := filepath.Join(stage, "files")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	var remaining atomic.Int64
	remaining.Store(legacyMirrorBudget)
	completed := make(map[string]bool)
	err := filepath.WalkDir(dir, func(p string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unexpected staged file %s", p)
		}
		remaining.Add(-info.Size())
		completed[p] = true
		return ctx.Err()
	})
	if err != nil {
		return err
	}
	for _, rel := range files {
		if !validMirrorPath(rel) {
			return fmt.Errorf("invalid mirror path %q", rel)
		}
	}
	group, work := errgroup.WithContext(ctx)
	group.SetLimit(4)
	for _, rel := range files {
		if work.Err() != nil {
			break
		}
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if completed[dst] {
			continue
		}
		completed[dst] = true
		group.Go(func() error {
			if remaining.Load() < 0 {
				return errMirrorBudget
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
				return err
			}
			body, err := fetchFile(work, rel)
			if err != nil {
				return err
			}
			defer body.Close()
			tmp, err := os.CreateTemp(stage, "download-*")
			if err != nil {
				return err
			}
			defer os.Remove(tmp.Name())
			_, err = io.Copy(mirrorBudgetWriter{tmp, &remaining}, body)
			closeErr := tmp.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			return os.Rename(tmp.Name(), dst)
		})
	}
	err = group.Wait()
	if err == nil && remaining.Load() < 0 {
		err = errMirrorBudget
	}
	if err != nil && !errors.Is(err, errMirrorBudget) {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		var got string
		got, err = ipfs.MirrorDirectoryCID(ctx, dir)
		if err != nil {
			return err
		}
		if got == c {
			got, err = h.Engine.AddDir(ctx, dir)
			if err != nil {
				return err
			}
		}
		if got != c {
			err = fmt.Errorf("files hash to %s, expected %s", got, c)
		}
	}
	if err != nil {
		// A historical snapshot can include empty directories absent from
		// its flat file list. The original mirror used IPFS for this case.
		if cleanupErr := os.RemoveAll(stage); cleanupErr != nil {
			return cleanupErr
		}
		if getErr := h.Engine.FetchMirrorTree(ctx, c); getErr != nil {
			return fmt.Errorf("%v: %w", err, getErr)
		}
	}
	complete, err := h.Engine.HasLocalTree(ctx, c)
	if err != nil {
		return err
	}
	if !complete {
		return fmt.Errorf("mirror lacks blocks of %s", c)
	}
	return os.RemoveAll(stage)
}
