package visual

import (
	"image"
	"sort"
)

type topic struct {
	name   string
	vector []float32
}

// Keep automatic publication to broad visual subjects. Open-ended search
// uses the image vector directly, independent of this vocabulary.
var topicNames = []string{"illustration", "cartoon", "drawing", "painting", "photograph", "landscape", "mountains", "ocean", "forest", "flowers", "architecture", "city", "food", "animal", "sports", "music", "map", "diagram", "chart", "screenshot", "document", "typography", "logo", "computer code"}

func labels(img image.Image, v []float32, topics []topic) []string {
	out := colors(img)
	type candidate struct {
		name  string
		score float32
	}
	var hits []candidate
	for _, t := range topics {
		// UI screenshots also score highly for code. Require stronger evidence
		// before automatically publishing those labels.
		floor := float32(0.092)
		switch t.name {
		case "screenshot":
			floor = 0.10
		case "computer code":
			floor = 0.125
		}
		if score := dot(v, t.vector); score >= floor {
			hits = append(hits, candidate{t.name, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	for _, h := range hits[:min(2, len(hits))] {
		out = append(out, h.name)
	}
	return out
}

// Sample visible, saturated pixels so paper, whitespace and transparency
// do not overwhelm a small colored subject.
func colors(img image.Image) []string {
	names := []string{"red", "orange", "yellow", "green", "cyan", "blue", "purple", "pink"}
	counts := make([]int, len(names))
	b := img.Bounds()
	total := 0
	for y := b.Min.Y; y < b.Max.Y; y += max(1, b.Dy()/80) {
		for x := b.Min.X; x < b.Max.X; x += max(1, b.Dx()/80) {
			r, g, bl, a := img.At(x, y).RGBA()
			if a < 32768 {
				continue
			}
			total++
			hi, lo := max(r, g, bl), min(r, g, bl)
			if hi < a/3 || hi-lo < hi*4/10 {
				continue
			}
			d := int(hi - lo)
			var hue int
			switch hi {
			case r:
				hue = (360 + 60*(int(g)-int(bl))/d) % 360
			case g:
				hue = 120 + 60*(int(bl)-int(r))/d
			default:
				hue = 240 + 60*(int(r)-int(g))/d
			}
			j := sort.SearchInts([]int{14, 44, 69, 164, 194, 254, 289, 344}, hue)
			counts[j%len(names)]++
		}
	}
	var out []string
	for len(out) < 2 {
		best := 0
		for n, c := range counts {
			if c > counts[best] {
				best = n
			}
		}
		if counts[best] < 8 || counts[best]*100 < total*8 {
			break
		}
		out = append(out, names[best])
		counts[best] = 0
	}
	return out
}
