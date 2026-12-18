package visual

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mejango/croptop/internal/atomicfile"
	"github.com/mejango/croptop/internal/render"
	"github.com/mejango/croptop/internal/store"
	_ "golang.org/x/image/webp"
)

// Only labels and text may leave the machine, via render.ReadImageAnalysis.
type analysis struct {
	Vector []float32 `json:"vector"`
	Labels []string  `json:"labels"`
	Text   string    `json:"text"`
	OCR    bool      `json:"ocr"`
}
type worker struct {
	enc    *encoder
	ocr    *ocrEngine
	topics []topic
	cache  string
}

func (i *Index) index(ctx context.Context, st *store.Store, cache string, enc *encoder, dir string) {
	w := worker{enc: enc, cache: cache}
	for _, name := range topicNames {
		if ctx.Err() != nil {
			return
		}
		v, err := enc.text(name)
		if err == nil {
			w.topics = append(w.topics, topic{name, v})
		}
	}
	var retry time.Time
	for ctx.Err() == nil {
		if !useVision() && w.ocr == nil && time.Now().After(retry) {
			i.setStatus("Preparing text recognition…")
			var err error
			w.ocr, err = newOCR(ctx, enc, dir)
			if err != nil {
				fmt.Fprintln(os.Stderr, "Image text recognition:", err)
				retry = time.Now().Add(5 * time.Minute)
			} else {
				defer w.ocr.close()
			}
		}
		i.scan(ctx, st, &w)
		if !useVision() && w.ocr == nil {
			i.setStatus("Text recognition unavailable. Retrying automatically.")
		}
		select {
		case <-ctx.Done():
			return
		case <-i.refresh:
		case <-time.After(5 * time.Minute):
		}
	}
}

type job struct {
	key
	path string
	info os.FileInfo
	edit store.ImageSearchOverride
}

func (i *Index) scan(ctx context.Context, st *store.Store, w *worker) {
	sites, err := st.Sites()
	if err != nil {
		i.setStatus("Couldn’t read sites. Retrying automatically.")
		return
	}
	var jobs []job
	live := map[key]bool{}
	for _, site := range sites {
		if site.IsArchived() || !component(site.ID) {
			continue
		}
		posts, err := st.Posts(site.ID)
		if err != nil {
			continue
		}
		for _, p := range posts {
			if ctx.Err() != nil {
				return
			}
			if p.ArticleType != 0 || !component(p.ID) {
				continue
			}
			for _, name := range p.Attachments {
				if !render.IsSearchImage(name) || !store.IsImage(name) {
					continue
				}
				k := key{site.ID, p.ID, name}
				path := filepath.Join(st.PostDir(site.ID, p.ID), name)
				info, err := os.Lstat(path)
				if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > render.MaxSearchImageBytes {
					continue
				}
				live[k] = true
				jobs = append(jobs, job{k, path, info, p.ImageSearchOverrides[name]})
			}
		}
	}
	i.mu.Lock()
	for k := range i.rows {
		if !live[k] {
			delete(i.rows, k)
			i.revision.Add(1)
		}
	}
	i.mu.Unlock()
	failed := 0
	for n, j := range jobs {
		if ctx.Err() != nil {
			return
		}
		i.mu.RLock()
		prev := i.rows[j.key]
		i.mu.RUnlock()
		digest := ""
		if prev.info != nil && sameFile(prev.info, j.info) {
			digest = prev.analysis.Digest
		}
		if digest == "" {
			if prev.info != nil {
				prev = entry{}
				i.mu.Lock()
				delete(i.rows, j.key)
				i.revision.Add(1)
				i.mu.Unlock()
			}
			digest = render.SearchImageDigest(j.path)
		}
		if digest == "" {
			continue
		}
		path := filepath.Join(w.cache, render.VisualPrefix+digest)
		cached, _ := os.Lstat(path)
		vision, _ := os.Lstat(filepath.Join(w.cache, render.VisionPrefix+digest))
		edited := j.edit.Digest == digest
		if prev.analysis.Digest == digest && cached != nil && sameFile(prev.cached, cached) && sameFile(prev.vision, vision) && (w.ocr == nil || prev.ocr) && edited == (prev.vector == nil) {
			continue
		}
		result, ok := w.cached(digest)
		if !ok {
			i.setStatus(fmt.Sprintf("Indexing images %d of %d", n+1, len(jobs)))
			result, err = w.process(ctx, j, digest)
			cached, _ = os.Lstat(path)
			if err != nil {
				failed++
				continue
			}
		}
		a, _ := render.ReadImageAnalysis(w.cache, digest)
		if edited {
			// A deliberate correction (including clearing all labels) wins over inference.
			result.Vector = nil
		}
		if a.Digest == "" {
			continue
		}
		i.mu.Lock()
		i.rows[j.key] = entry{info: j.info, cached: cached, vision: vision, ocr: result.OCR, analysis: a, vector: result.Vector}
		if prev.analysis.Digest != digest || !slices.Equal(prev.analysis.Labels, a.Labels) || prev.analysis.Text != a.Text || len(prev.vector) != len(result.Vector) {
			i.revision.Add(1)
		}
		i.mu.Unlock()
	}
	if failed > 0 {
		i.setStatus(fmt.Sprintf("Couldn’t index %d of %d images", failed, len(jobs)))
	} else {
		i.setStatus("")
	}
}
func component(s string) bool {
	return s != "" && s != "." && s != ".." && filepath.IsLocal(s) && !strings.ContainsAny(s, "/\\")
}
func sameFile(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (w *worker) cached(digest string) (analysis, bool) {
	var a analysis
	path := filepath.Join(w.cache, render.VisualPrefix+digest)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return a, false
	}
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &a) != nil || len(a.Vector) != 768 || !a.OCR && w.ocr != nil {
		return analysis{}, false
	}
	return a, true
}

func (w *worker) process(ctx context.Context, j job, digest string) (analysis, error) {
	var a analysis
	f, err := os.Open(j.path)
	if err != nil {
		return a, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, render.MaxSearchImageBytes+1))
	if err != nil {
		return a, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Height <= 0 || cfg.Width <= 0 || cfg.Width > 40_000_000/cfg.Height {
		return a, fmt.Errorf("invalid or oversized image")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return a, err
	}
	a.Vector, err = w.enc.image(img)
	if err != nil {
		return a, err
	}
	a.Labels = labels(img, a.Vector, w.topics)
	if w.ocr != nil {
		a.Text, err = w.ocr.recognize(ctx, img)
		if err != nil {
			return a, err
		}
		a.OCR = true
	}
	if ctx.Err() != nil {
		return a, ctx.Err()
	}
	info, err := os.Lstat(j.path)
	if err != nil || !sameFile(info, j.info) || render.SearchImageDigest(j.path) != digest {
		return a, fmt.Errorf("image changed")
	}
	b, err := json.Marshal(a)
	if err != nil {
		return a, err
	}
	target := filepath.Join(w.cache, render.VisualPrefix+digest)
	if err := atomicfile.Write(target, b); err != nil {
		// Directory sync may be unavailable on Windows. Only accept an exact
		// readback of this disposable cache entry after a failed sync.
		if saved, readErr := os.ReadFile(target); readErr != nil || !bytes.Equal(saved, b) {
			return a, err
		}
	}
	return a, nil
}
