package visual

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
)

type encoder struct {
	ort
	vision, language *session
	bpe              tokenizer
}

func newEncoder(library, dir string) (*encoder, error) {
	e := new(encoder)
	if err := e.bpe.load(filepath.Join(dir, "tokenizer.json")); err != nil {
		return nil, err
	}
	err := e.init(library)
	if err == nil {
		e.vision, err = e.session(filepath.Join(dir, visionFile))
	}
	if err == nil {
		e.language, err = e.session(filepath.Join(dir, "text.onnx"))
	}
	if err != nil {
		e.close()
		return nil, err
	}
	return e, nil
}

func (e *encoder) close() {
	e.language.close()
	e.vision.close()
	if e.mem != 0 {
		e.freeMem(e.mem)
		e.mem = 0
	}
	if e.env != 0 {
		e.freeEnv(e.env)
		e.env = 0
	}
}

func (e *encoder) image(img image.Image) ([]float32, error) {
	const side = 224
	if img == nil || img.Bounds().Empty() {
		return nil, errors.New("empty image")
	}
	scaled := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.BiLinear.Scale(scaled, scaled.Bounds(), img, img.Bounds(), draw.Src, nil)
	pixels := make([]float32, 3*side*side)
	for i := range side * side {
		for c := range 3 {
			pixels[c*side*side+i] = float32(scaled.Pix[4*i+c])/127.5 - 1
		}
	}
	return embedding(e.vision.run("pixel_values", "pooler_output", []int64{1, 3, side, side}, pixels))
}

func (e *encoder) text(q string) ([]float32, error) {
	ids := e.bpe.encode(q)
	return embedding(runTensor(e.language, "input_ids", "pooler_output", []int64{1, 64}, ids, 7))
}

func embedding(v []float32, shape []int64, err error) ([]float32, error) {
	if err != nil {
		return nil, err
	}
	if len(shape) != 2 || shape[0] != 1 || shape[1] != 768 {
		return nil, errors.New("unexpected SigLIP embedding")
	}
	var ss float64
	for _, x := range v {
		ss += float64(x) * float64(x)
	}
	if ss == 0 || math.IsNaN(ss) || math.IsInf(ss, 0) {
		return nil, errors.New("invalid SigLIP embedding")
	}
	for i := range v {
		v[i] *= float32(1 / math.Sqrt(ss))
	}
	return v, nil
}

// Pinned SigLIP 2 Gemma BPE. Keep only numeric IDs in the merge table.
type tokenizer struct {
	vocab    map[string]int32
	merges   map[[2]int32]merge
	fallback [256]int32
}
type merge struct{ rank, id int32 }

func (t *tokenizer) load(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var config struct {
		Model struct {
			Vocab  map[string]int32
			Merges [][2]string
		}
	}
	if err := json.Unmarshal(b, &config); err != nil {
		return err
	}
	t.vocab = config.Model.Vocab
	if len(t.vocab) == 0 || len(config.Model.Merges) == 0 || t.vocab["<eos>"] != 1 {
		return errors.New("invalid SigLIP tokenizer")
	}
	t.merges = make(map[[2]int32]merge, len(config.Model.Merges))
	for i, p := range config.Model.Merges {
		t.merges[[2]int32{t.vocab[p[0]], t.vocab[p[1]]}] = merge{int32(i), t.vocab[p[0]+p[1]]}
	}
	for i := range t.fallback {
		t.fallback[i] = t.vocab[fmt.Sprintf("<0x%02X>", i)]
	}
	return nil
}

func (t *tokenizer) encode(query string) []int64 {
	// Bound quadratic pair selection even for very long pasted queries.
	tokens := make([]int32, 0, 256)
	for _, r := range strings.ToLower(strings.TrimSpace(query)) {
		if r == ' ' {
			r = '▁'
		}
		if id, ok := t.vocab[string(r)]; ok {
			tokens = append(tokens, id)
		} else {
			for _, b := range []byte(string(r)) {
				tokens = append(tokens, t.fallback[b])
			}
		}
		if len(tokens) >= 512 {
			break
		}
	}
	for {
		pos, best := -1, merge{rank: math.MaxInt32}
		for i := 1; i < len(tokens); i++ {
			if m, ok := t.merges[[2]int32{tokens[i-1], tokens[i]}]; ok && m.rank < best.rank {
				pos, best = i, m
			}
		}
		if pos < 0 {
			break
		}
		tokens[pos-1] = best.id
		tokens = append(tokens[:pos], tokens[pos+1:]...)
	}
	ids := make([]int64, 64)
	n := min(len(tokens), 63)
	for i := range n {
		ids[i] = int64(tokens[i])
	}
	ids[n] = 1
	return ids
}
