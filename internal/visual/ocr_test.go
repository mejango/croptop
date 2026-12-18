package visual

import (
	"image"
	"image/draw"
	"os"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

func TestOCR(t *testing.T) {
	mask := make([]float32, 400)
	for y := 5; y < 10; y++ {
		for x := 4; x < 13; x++ {
			mask[y*20+x] = .95
		}
	}
	mask[399] = 1
	boxes := textRegions(mask, 20, 20, image.Rect(1, 1, 41, 41))
	if len(boxes) != 1 || !image.Rect(9, 11, 27, 21).In(boxes[0]) {
		t.Fatal(boxes)
	}
	var scores []float32
	for _, r := range "BBO\x00OK" {
		row := make([]float32, len(latinAlphabet))
		row[slices.Index(latinAlphabet, r)] = .95
		scores = append(scores, row...)
	}
	if got := decodeLine(scores); got != "BOOK" {
		t.Fatal(got)
	}
	for i := range scores {
		scores[i] *= .5
	}
	if got := decodeLine(scores); got != "" {
		t.Fatal(got)
	}
}

func TestOCRModels(t *testing.T) {
	library, dir := os.Getenv("CT_TEST_ORT"), os.Getenv("CT_TEST_MODELS")
	if library == "" || dir == "" {
		t.Skip("set CT_TEST_ORT and CT_TEST_MODELS for native OCR test")
	}
	var enc encoder
	if err := enc.ort.init(library); err != nil {
		t.Fatal(err)
	}
	defer enc.close()
	o, err := newOCR(t.Context(), &enc, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer o.close()
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 36, DPI: 72})
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	img := image.NewRGBA(image.Rect(0, 0, 420, 140))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	d := font.Drawer{Dst: img, Src: image.Black, Face: face, Dot: fixed.P(32, 64)}
	d.DrawString("Orange juice")
	d.Dot = fixed.P(32, 118)
	d.DrawString("Café com pão")
	got, err := o.recognize(t.Context(), img)
	if err != nil || !strings.Contains(strings.ToLower(got), "orange") || !strings.Contains(got, "Café") {
		t.Fatal(got, err)
	}
	t.Log(got)
}
