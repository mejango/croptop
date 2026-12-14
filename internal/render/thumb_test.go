package render

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mejango/croptop/internal/store"
)

func writeTestPNG(t *testing.T, path string, w, h int, transparent bool) int64 {
	t.Helper()
	rng := rand.New(rand.NewSource(42))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := uint8(255)
			if transparent && x < w/4 {
				a = 0
			}
			// Low-frequency gradient + noise so PNG is realistically large (>120KB) while JPEG compresses well.
			r := uint8((x*255/max(1, w) + rng.Intn(24)) & 0xff)
			g := uint8((y*255/max(1, h) + rng.Intn(24)) & 0xff)
			b := uint8(((x+y)*127/max(1, w+h) + rng.Intn(24)) & 0xff)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

func TestEnsureFeedThumbnailOpaqueLargePNG(t *testing.T) {
	dir := t.TempDir()
	origSize := writeTestPNG(t, filepath.Join(dir, "screenshot.png"), 2000, 1200, false)
	if origSize < feedThumbMinBytes {
		t.Fatalf("expected large test PNG, got %d bytes", origSize)
	}

	got := EnsureFeedThumbnail(dir, "screenshot.png")
	if got != FeedThumbJPEG {
		t.Fatalf("got %q, want %q", got, FeedThumbJPEG)
	}

	thumbPath := filepath.Join(dir, got)
	info, err := os.Stat(thumbPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() >= origSize/2 {
		t.Fatalf("thumbnail not meaningfully smaller: thumb=%d orig=%d", info.Size(), origSize)
	}

	f, err := os.Open(thumbPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg, format, err := image.DecodeConfig(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if format != "jpeg" {
		t.Fatalf("got format %q, want jpeg", format)
	}
	if cfg.Width != feedThumbMaxWidth || cfg.Height != 576 {
		t.Fatalf("got %dx%d, want %dx576", cfg.Width, cfg.Height, feedThumbMaxWidth)
	}

	// Second call reuses cached file without rewriting.
	beforeBytes, _ := os.ReadFile(thumbPath)
	if again := EnsureFeedThumbnail(dir, "screenshot.png"); again != FeedThumbJPEG {
		t.Fatalf("cached call got %q", again)
	}
	afterBytes, _ := os.ReadFile(thumbPath)
	if len(beforeBytes) != len(afterBytes) {
		t.Fatal("cached thumbnail changed unexpectedly")
	}

	// Updating source mtime invalidates cache and regenerates.
	later := time.Now().Add(2 * time.Minute)
	if err := os.Chtimes(filepath.Join(dir, "screenshot.png"), later, later); err != nil {
		t.Fatal(err)
	}
	if regen := EnsureFeedThumbnail(dir, "screenshot.png"); regen != FeedThumbJPEG {
		t.Fatalf("regen got %q", regen)
	}
	regenInfo, _ := os.Stat(thumbPath)
	if !regenInfo.ModTime().Truncate(1e6).Equal(later.Truncate(1e6)) {
		t.Fatalf("expected regenerated thumb mtime %v, got %v", later, regenInfo.ModTime())
	}
}

func TestEnsureFeedThumbnailTransparentPNGPreservesAlpha(t *testing.T) {
	dir := t.TempDir()
	writeTestPNG(t, filepath.Join(dir, "logo.png"), 1800, 900, true)

	got := EnsureFeedThumbnail(dir, "logo.png")
	if got != FeedThumbPNG {
		t.Fatalf("got %q, want %q", got, FeedThumbPNG)
	}

	f, err := os.Open(filepath.Join(dir, got))
	if err != nil {
		t.Fatal(err)
	}
	img, format, err := image.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if format != "png" {
		t.Fatalf("got format %q, want png", format)
	}
	if img.Bounds().Dx() != feedThumbMaxWidth || img.Bounds().Dy() != 480 {
		t.Fatalf("got %dx%d, want %dx480", img.Bounds().Dx(), img.Bounds().Dy(), feedThumbMaxWidth)
	}
	if isOpaqueImage(img) {
		t.Fatal("expected transparent pixels to be preserved")
	}
}

func TestEnsureFeedThumbnailSkipsSmallAndSpecialFormats(t *testing.T) {
	dir := t.TempDir()
	writeTestPNG(t, filepath.Join(dir, "tiny.png"), 200, 100, false)
	if got := EnsureFeedThumbnail(dir, "tiny.png"); got != "" {
		t.Fatalf("expected small PNG to skip thumbnail, got %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "anim.gif"), make([]byte, 200*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := EnsureFeedThumbnail(dir, "anim.gif"); got != "" {
		t.Fatalf("expected GIF to skip thumbnail, got %q", got)
	}
	if got := EnsureFeedThumbnail(dir, "_cover.png"); got != "" {
		t.Fatalf("expected _cover.png to skip thumbnail, got %q", got)
	}
}

func TestRenderWritesHeroThumbnailWithoutMutatingAttachmentsOrNFT(t *testing.T) {
	r, s := fixtureRenderer(t)
	site, err := s.Site(fixtureID)
	if err != nil {
		t.Fatal(err)
	}
	postID := "11111111-2222-3333-4444-555555555555"
	postDir := s.PostDir(site.ID, postID)
	if err := os.MkdirAll(postDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestPNG(t, filepath.Join(postDir, "big.png"), 1920, 1080, false)

	hero := "big.png"
	post := &store.Post{
		ID:          postID,
		Title:       "Big Screenshot",
		Content:     "Hello",
		Created:     store.Now(),
		Attachments: []string{"big.png"},
		HeroImage:   &hero,
	}
	if err := s.SavePost(site.ID, post); err != nil {
		t.Fatal(err)
	}
	if err := r.Render(context.Background(), site.ID); err != nil {
		t.Fatal(err)
	}

	pubPostDir := filepath.Join(s.PublicDir(site.ID), postID)
	if _, err := os.Stat(filepath.Join(pubPostDir, FeedThumbJPEG)); err != nil {
		t.Fatalf("expected %s to be generated: %v", FeedThumbJPEG, err)
	}

	var article PublicPost
	b, err := os.ReadFile(filepath.Join(pubPostDir, "article.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &article); err != nil {
		t.Fatal(err)
	}
	if article.HeroThumbnailFilename == nil || *article.HeroThumbnailFilename != FeedThumbJPEG {
		t.Fatalf("expected heroThumbnailFilename=%q, got %v", FeedThumbJPEG, article.HeroThumbnailFilename)
	}
	if article.HeroImageFilename == nil || *article.HeroImageFilename != "big.png" {
		t.Fatalf("expected heroImageFilename=big.png, got %v", article.HeroImageFilename)
	}
	if len(article.Attachments) != 1 || article.Attachments[0] != "big.png" {
		t.Fatalf("thumbnail leaked into attachments: %v", article.Attachments)
	}
	if _, leaked := article.CIDs[FeedThumbJPEG]; leaked {
		t.Fatalf("thumbnail leaked into cids: %v", article.CIDs)
	}
}
