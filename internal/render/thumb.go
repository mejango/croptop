package render

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
)

const (
	FeedThumbJPEG     = "_feedThumbnail.jpg"
	FeedThumbPNG      = "_feedThumbnail.png"
	feedThumbMaxWidth = 960
	feedThumbMinBytes = 120 * 1024
	feedThumbQuality  = 82
	feedThumbMaxRatio = 0.75
)

// EnsureFeedThumbnail creates a smaller feed preview alongside a large hero
// image in dir and returns its filename, or "" when the original is already
// compact or should be served directly (GIF, SVG, undecodable format).
func EnsureFeedThumbnail(dir, hero string) string {
	clearStale := func(keep string) {
		for _, name := range []string{FeedThumbJPEG, FeedThumbPNG} {
			if name != keep {
				os.Remove(filepath.Join(dir, name))
			}
		}
	}
	if hero == "" || hero == "_cover.png" || hero == "_audioThumbnail.png" {
		clearStale("")
		return ""
	}
	ext := strings.ToLower(filepath.Ext(hero))
	if ext == ".gif" || ext == ".svg" {
		clearStale("")
		return ""
	}
	srcPath := filepath.Join(dir, hero)
	srcInfo, err := os.Stat(srcPath)
	if err != nil || srcInfo.IsDir() || srcInfo.Size() == 0 {
		clearStale("")
		return ""
	}
	srcMod := srcInfo.ModTime().Truncate(1e6) // filesystem-safe mtime comparison
	for _, candidate := range []string{FeedThumbJPEG, FeedThumbPNG} {
		if info, err := os.Stat(filepath.Join(dir, candidate)); err == nil && info.Size() > 0 && info.Size() < srcInfo.Size() {
			if info.ModTime().Truncate(1e6).Equal(srcMod) {
				clearStale(candidate)
				return candidate
			}
		}
	}

	// Cheap header check before decoding full pixel data.
	cf, err := os.Open(srcPath)
	if err != nil {
		clearStale("")
		return ""
	}
	cfg, _, cfgErr := image.DecodeConfig(cf)
	cf.Close()
	if cfgErr != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		clearStale("")
		return ""
	}
	if srcInfo.Size() < feedThumbMinBytes && cfg.Width <= feedThumbMaxWidth {
		clearStale("")
		return ""
	}

	f, err := os.Open(srcPath)
	if err != nil {
		clearStale("")
		return ""
	}
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		clearStale("")
		return ""
	}

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := img
	resized := false
	if w > feedThumbMaxWidth {
		newW := feedThumbMaxWidth
		newH := max(1, (h*newW+w/2)/w)
		dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
		out = dst
		resized = true
	}

	opaque := isOpaqueImage(out)
	var buf bytes.Buffer
	var name string
	if opaque {
		if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: feedThumbQuality}); err != nil {
			clearStale("")
			return ""
		}
		name = FeedThumbJPEG
	} else if resized {
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&buf, out); err != nil {
			clearStale("")
			return ""
		}
		name = FeedThumbPNG
	} else {
		clearStale("")
		return ""
	}

	if buf.Len() == 0 || float64(buf.Len()) >= float64(srcInfo.Size())*feedThumbMaxRatio {
		clearStale("")
		return ""
	}

	dstPath := filepath.Join(dir, name)
	if err := os.WriteFile(dstPath, buf.Bytes(), 0o644); err != nil {
		clearStale("")
		return ""
	}
	_ = os.Chtimes(dstPath, srcMod, srcMod)
	clearStale(name)
	return name
}

func isOpaqueImage(img image.Image) bool {
	if o, ok := img.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a != 0xffff {
				return false
			}
		}
	}
	return true
}
