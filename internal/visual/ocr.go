package visual

import (
	"context"
	"errors"
	"image"
	"math"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
)

// PaddlePaddle PP-OCRv5 mobile, Apache-2.0. The detector locates text
// regions and the Latin recognizer decodes each horizontal line.
var ocrAssets = []asset{
	{"detect-v5.onnx", "https://huggingface.co/PaddlePaddle/PP-OCRv5_mobile_det_onnx/resolve/e6f4fa85f00e168c862bc462aebca69eef9b3d3d/inference.onnx", 4826518, "a431985659dc921974177a95adcfbb90fd9e51989a5e04d70d0b75f597b6e61d"},
	{"latin-v5.onnx", "https://huggingface.co/PaddlePaddle/latin_PP-OCRv5_mobile_rec_onnx/resolve/89d3a50e2c27e2e7cceeab0e944c25c807d5db4f/inference.onnx", 8042023, "7888113072263cb471b93f66dd5e2ad70548dc526fa1ace760d0d973dd121498"},
}

type ocrEngine struct{ det, rec *session }

func newOCR(ctx context.Context, enc *encoder, dir string) (*ocrEngine, error) {
	if err := acquireAssets(ctx, dir, ocrAssets, nil); err != nil {
		return nil, err
	}
	det, err := enc.session(filepath.Join(dir, ocrAssets[0].name))
	if err != nil {
		return nil, err
	}
	rec, err := enc.session(filepath.Join(dir, ocrAssets[1].name))
	if err != nil {
		det.close()
		return nil, err
	}
	return &ocrEngine{det, rec}, nil
}
func (o *ocrEngine) close() { o.det.close(); o.rec.close() }

func ocrInput(src image.Image, box image.Rectangle, w, h int, detect bool) []float32 {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.BiLinear.Scale(dst, dst.Bounds(), src, box, draw.Over, nil)
	mean, std := [3]float32{.5, .5, .5}, [3]float32{.5, .5, .5}
	if detect {
		mean, std = [3]float32{.485, .456, .406}, [3]float32{.229, .224, .225}
	}
	data := make([]float32, w*h*3)
	for c := range 3 {
		for p := range w * h {
			data[c*w*h+p] = (float32(dst.Pix[p*4+2-c])/255 - mean[c]) / std[c]
		}
	}
	return data
}

// Group connected detector pixels before expanding each box to include
// the strokes beyond the high-confidence core. Bound work on noisy images.
func textRegions(mask []float32, w, h int, b image.Rectangle) []image.Rectangle {
	var boxes []image.Rectangle
	var queue []int
	for i, prob := range mask {
		if !(prob > .3) {
			continue
		}
		queue = append(queue[:0], i)
		mask[i] = 0
		x, y := i%w, i/w
		r := image.Rect(x, y, x+1, y+1)
		sum := prob
		for n := 0; n < len(queue); n++ {
			p := queue[n]
			x, y = p%w, p/w
			r = r.Union(image.Rect(x, y, x+1, y+1))
			for _, j := range [4]int{p - w, p + w, p - 1, p + 1} {
				if j >= 0 && j < len(mask) && j%w >= x-1 && j%w <= x+1 && mask[j] > .3 {
					queue = append(queue, j)
					sum += mask[j]
					mask[j] = 0
				}
			}
		}
		if r.Dx() < 3 || r.Dy() < 2 || sum < float32(len(queue))*.6 {
			continue
		}
		pad := max(1, 3*r.Dx()*r.Dy()/(4*(r.Dx()+r.Dy())))
		r = r.Inset(-pad)
		r = image.Rect(r.Min.X*b.Dx()/w, r.Min.Y*b.Dy()/h, r.Max.X*b.Dx()/w, r.Max.Y*b.Dy()/h).Add(b.Min).Intersect(b)
		if !r.Empty() {
			boxes = append(boxes, r)
		}
		if len(boxes) >= 64 {
			break
		}
	}
	return boxes
}

// PostProcess.character_dict from the pinned Latin inference.yml,
// bracketed by the CTC blank and trailing space classes.
var latinAlphabet = []rune("\u00000123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyzÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖ×ØÙÚÛÜÝÞßàáâãäåæçèéêëìíîïðñòóôõö÷øùúûüýþÿĀāĂăĄąĆćĈĉĊċČčĎďĐđĒēĔĕĖėĘęĚěĜĝĞğĠġĢģĤĥĦħĨĩĪīĬĭĮįİıĲĳĴĵĶķĸĹĺĻļĽľĿŀŁłŃńŅņŇňŉŊŋŌōŎŏŐőŒœŔŕŖŗŘřŚśŜŝŞşŠšŢţŤťŦŧŨũŪūŬŭŮůŰűŲųŴŵŶŷŸŹźŻżŽžſƀƁƂƃƄƅƆƇƈƉƊƋƌƍƎƏƐƑƒƓƔƕƖƗƘƙƚƛƜƝƞƟƠơƢƣƤƥƦƧƨƩƪƫƬƭƮƯưƱƲƳƴƵƶƷƸƹƺƻƼƽƾƿǀǁǂǃǄǅǆǇǈǉǊǋǌǍǎǏǐǑǒǓǔǕǖǗǘǙǚǛǜǝǞǟǠǡǢǣǤǥǦǧǨǩǪǫǬǭǮǯǰǱǲǳǴǵǶǷǸǹǺǻǼǽǾǿȀȁȂȃȄȅȆȇȈȉȊȋȌȍȎȏȐȑȒȓȔȕȖȗȘșȚțȜȝȞȟȠȡȢȣȤȥȦȧȨȩȪȫȬȭȮȯȰȱȲȳȴȵȶȷȸȹȺȻȼȽȾȿɀɁɂɃɄɅɆɇɈɉɊɋɌɍɎɏ!\"#$%&'()*+,-./:;<=>?@[\\]_`{|}^~©®℉№Ω℮™∆✓✔✗✘✕☑☒●▪▫◼▶◀⬆¤¦§¨ª«¬¯°²³´µ¶¸¹º»¼½¾¿×‐‑‒—―‖‗‘’‚‛“”„‟†‡‣․…‧‰‴‵‶‷‸‹›※‼‽‾−₤₡₹₽₴₿¢€£¥ⅠⅡⅢⅣⅤⅥⅦⅧⅨⅩⅪⅫⅰⅱⅲⅳⅴⅵⅶⅷⅸⅹⅺⅻ➀➁➂➃➄➅➆➇➈➉➊➋➌➍➎➏➐➑➒➓❶❷❸❹❺❻❼❽❾❿①②③④⑤⑥⑦⑧⑨⑩↑→↓↕←↔⇒⇐⇔∀∃∄∴∵∝∞∩∪∂∫∬∭∮∯∰∑∏√∛∜∱∲∳∶∷∼∖∗≈≠≡≤≥⊂⊃⊥⊾⊿□∥∋ƒ′″ÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖØÙÚÛÜÝÞàáâãäåæçèéêëìíîïðñòóôõöøùúûüýþÿΑΒΓΔΕΖΗΘΙΚΛΜΝΞΟΠΡΣΤΥΦΧΨΩαβγδεζηθικλμνξοπρσςτυφχψωÅℏ⌀⍺⍵𝑢𝜓०‥︽﹥•÷∕∙⋅\u00b7±∓∟∠∡∢℧☺ ")

func decodeLine(values []float32) string {
	var result []rune
	var sum float32
	prev := 0
	for len(values) >= len(latinAlphabet) {
		best := 0
		for i, v := range values[:len(latinAlphabet)] {
			if v > values[best] {
				best = i
			}
		}
		if best != 0 && best != prev {
			result = append(result, latinAlphabet[best])
			sum += values[best]
		}
		prev = best
		values = values[len(latinAlphabet):]
	}
	if len(result) < 2 || !(sum >= float32(len(result))*.8) {
		return ""
	}
	return strings.TrimSpace(string(result))
}

func (o *ocrEngine) recognize(ctx context.Context, img image.Image) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	b := img.Bounds()
	if b.Empty() {
		return "", nil
	}
	ratio := min(2., 960./float64(max(b.Dx(), b.Dy())))
	dimension := func(n int) int { return max(1, int(math.Round(float64(n)*ratio/32))) * 32 }
	w, h := dimension(b.Dx()), dimension(b.Dy())
	scores, _, err := o.det.run("x", "fetch_name_0", []int64{1, 3, int64(h), int64(w)}, ocrInput(img, b, w, h, true))
	if err != nil {
		return "", err
	}
	if len(scores) != w*h {
		return "", errors.New("unexpected OCR detection dimensions")
	}
	var lines []string
	for _, r := range textRegions(scores, w, h, b) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		width := min(1600, max(32, 48*r.Dx()/r.Dy()))
		probs, shape, err := o.rec.run("x", "fetch_name_0", []int64{1, 3, 48, int64(width)}, ocrInput(img, r, width, 48, false))
		if err != nil {
			return "", err
		}
		if len(shape) != 3 || shape[2] != int64(len(latinAlphabet)) {
			return "", errors.New("unexpected OCR alphabet")
		}
		if line := decodeLine(probs); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n"), nil
}
