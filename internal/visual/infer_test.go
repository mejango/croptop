package visual

import (
	"image"
	"image/color"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestEmbeddingChecks(t *testing.T) {
	v := make([]float32, 768)
	shape := []int64{1, 768}
	if _, err := embedding(v, shape, nil); err == nil {
		t.Fatal("zero vector")
	}
	v[0] = float32(math.NaN())
	if _, err := embedding(v, shape, nil); err == nil {
		t.Fatal("nonfinite vector")
	}
	v[0], v[1] = 3, 4
	if _, err := embedding(v, shape, nil); err != nil || v[0] != 0.6 || v[1] != 0.8 {
		t.Fatal(err, v[:2])
	}
}

func TestSigLIP(t *testing.T) {
	library := os.Getenv("CT_TEST_ORT")
	dir := os.Getenv("CT_TEST_MODELS")
	if library == "" || dir == "" {
		t.Skip("set CT_TEST_ORT and CT_TEST_MODELS for pinned native model tests")
	}
	e, err := newEncoder(library, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer e.close()
	for q, want := range map[string][]int64{
		"orange":                          {22103, 1},
		"a cartoon fruit wearing glasses": {235250, 16279, 9471, 11967, 19906, 1},
		"laranja":                         {2596, 38292, 1},
		"雪 🍊":                             {236722, 235248, 243604, 1},
	} {
		if got := e.bpe.encode(q); !slices.Equal(got, append(want, make([]int64, 64-len(want))...)) {
			t.Errorf("%s %v", q, got)
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for i := range 32 {
		for j := range 32 {
			img.Set(i, j, color.RGBA{255, 0, 0, 255})
		}
	}
	v, err := e.image(img)
	if err != nil {
		t.Fatal(err)
	}
	score := func(q string) float32 {
		w, err := e.text(q)
		if err != nil {
			t.Fatal(err)
		}
		var result float32
		for i, x := range v {
			result += x * w[i]
		}
		return result
	}
	red, blue := score("red"), score("blue")
	if red <= blue {
		t.Fatal(red, blue)
	}
}

func TestGemmaMergeOrder(t *testing.T) {
	b := tokenizer{vocab: map[string]int32{"a": 2, "b": 3, "c": 4, "▁": 5}, merges: map[[2]int32]merge{{2, 3}: {2, 6}, {3, 4}: {1, 7}}}
	got := b.encode("ABC ab")
	if len(got) != 64 || !slices.Equal(got[:6], []int64{2, 7, 5, 6, 1, 0}) {
		t.Fatalf("ids %v", got)
	}
	if ids := b.encode(strings.Repeat("a", 600)); ids[63] != 1 {
		t.Fatal("missing EOS after truncation")
	}
}
