// Package visual maintains the desktop's private index of owned attachments.
// The renderer consumes only the public labels and OCR from completed records.
package visual

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mejango/croptop/internal/store"
)

func CacheDir(root string) string {
	if dir := os.Getenv("CROPTOP_IMAGE_CACHE"); dir != "" {
		return dir
	}
	return filepath.Join(root, "cache", "images")
}

func useVision() bool { return runtime.GOOS == "darwin" && os.Getenv("CROPTOP_IMAGE_CACHE") != "" }

type key struct{ site, post, name string }
type entry struct {
	info, cached, vision os.FileInfo
	ocr                  bool
	analysis             store.ImageSearchOverride
	vector               []float32
}
type Index struct {
	mu       sync.RWMutex
	status   string
	rows     map[key]entry
	revision atomic.Uint64
	refresh  chan struct{}
	// Serialize text inference and shutdown independently from reads and indexing.
	query   sync.Mutex
	encoder *encoder
}

func Start(ctx context.Context, st *store.Store, cache string) *Index {
	idx := &Index{rows: make(map[key]entry), refresh: make(chan struct{}, 1)}

	dir, err := os.UserCacheDir()
	if err != nil {
		dir = filepath.Dir(cache)
	}
	dir = filepath.Join(dir, "top.crop.croptop", "siglip2")
	go idx.run(ctx, st, cache, dir)
	return idx
}

func (i *Index) Refresh() {
	if i != nil {
		select {
		case i.refresh <- struct{}{}:
		default:
		}
	}
}
func (i *Index) Status() string {
	if i == nil {
		return ""
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.status
}
func (i *Index) Revision() uint64 {
	if i == nil {
		return 0
	}
	return i.revision.Load()
}
func (i *Index) setStatus(s string) { i.mu.Lock(); i.status = s; i.mu.Unlock() }
func (i *Index) Analysis(site, post, name string) (store.ImageSearchOverride, bool) {
	if i == nil {
		return store.ImageSearchOverride{}, false
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	e, ok := i.rows[key{site, post, name}]
	return e.analysis, ok
}

func (i *Index) run(ctx context.Context, st *store.Store, cache, dir string) {
	for delay := time.Minute; ctx.Err() == nil; delay = min(2*delay, 30*time.Minute) {
		i.setStatus("Preparing image search…")
		lib, err := acquire(ctx, dir, func(n, total int64) {
			if total > 0 {
				i.setStatus(fmt.Sprintf("Downloading image search %d%%", 100*n/total))
			}
		})
		if err == nil {
			i.setStatus("Loading image search…")
			var enc *encoder
			enc, err = newEncoder(lib, dir)
			if err == nil {
				i.query.Lock()
				i.encoder = enc
				i.query.Unlock()
				defer func() { i.query.Lock(); i.encoder = nil; enc.close(); i.query.Unlock() }()
				i.index(ctx, st, cache, enc, dir)
				return
			}
		}
		if ctx.Err() != nil {
			return
		}
		fmt.Fprintln(os.Stderr, "Image search:", err)
		i.setStatus("Image search unavailable. Retrying automatically.")
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

type Match struct {
	Site, Post, Filename string
	Score                float32
}

func dot(a, b []float32) float32 {
	var sum float32
	for j, x := range a {
		sum += x * b[j]
	}
	return sum
}
func (i *Index) Matches(ctx context.Context, site, query string) []Match {
	query = strings.ToLower(strings.TrimSpace(query))
	if i == nil || len(query) > 512 || len([]rune(query)) < 2 {
		return nil
	}
	i.query.Lock()
	if ctx.Err() != nil || i.encoder == nil {
		i.query.Unlock()
		return nil
	}
	// Give short multilingual queries visual context. Publication uses bare
	// topic names and is calibrated separately.
	v, err := i.encoder.text("an image of " + query)
	i.query.Unlock()
	if err != nil || ctx.Err() != nil {
		return nil
	}
	return i.rank(site, v)
}

func (i *Index) rank(site string, v []float32) []Match {
	const minimum = 0.10
	var hits []Match
	var sum, squares float64
	n := 0
	i.mu.RLock()
	for k, e := range i.rows {
		if (site != "" && !strings.EqualFold(site, k.site)) || len(e.vector) != len(v) {
			continue
		}
		score := dot(v, e.vector)
		sum += float64(score)
		squares += float64(score) * float64(score)
		n++
		if score >= minimum {
			hits = append(hits, Match{k.site, k.post, k.name, score})
		}
	}
	i.mu.RUnlock()
	if len(hits) == 0 {
		return nil
	}
	sort.Slice(hits, func(a, b int) bool {
		x, y := hits[a], hits[b]
		if x.Score != y.Score {
			return x.Score > y.Score
		}
		if x.Site != y.Site {
			return x.Site < y.Site
		}
		if x.Post != y.Post {
			return x.Post < y.Post
		}
		return x.Filename < y.Filename
	})
	// A nearest neighbour exists even for nonsense. Require a strong outlier
	// relative to this library as well as an absolute floor for the pinned model.
	cutoff := float32(minimum)
	if n >= 20 {
		mean := sum / float64(n)
		spread := math.Sqrt(max(0, squares/float64(n)-mean*mean))
		cutoff = max(cutoff, float32(mean+max(0.03, 1.85*spread)))
	}
	for j, hit := range hits {
		if hit.Score < cutoff || j == 12 {
			return hits[:j]
		}
	}
	return hits
}
