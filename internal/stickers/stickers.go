package stickers

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"sync"
)

type Style struct {
	Kind, DE, EN string
}

var catalog = []Style{
	{"smile", "Lächeln", "Smile"},
	{"cool", "Sonnenbrille", "Sunglasses"},
	{"neutral", "Neutral", "Neutral"},
	{"laugh", "Lachen", "Laugh"},
	{"wink", "Zwinkern", "Wink"},
	{"hearts", "Herzaugen", "Heart eyes"},
	{"surprise", "Überrascht", "Surprised"},
	{"sad", "Traurig", "Sad"},
	{"angry", "Wütend", "Angry"},
	{"sleep", "Schlafend", "Sleeping"},
	{"tongue", "Zunge", "Tongue"},
	{"party", "Party", "Party"},
	{"mask", "Mundschutz", "Face mask"},
	{"robot", "Roboter", "Robot"},
	{"anonymous", "Anonym", "Anonymous"},
	{"question", "Fragezeichen", "Question mark"},
	{"circle", "Schwarzer Kreis", "Black circle"},
	{"square", "Schwarzes Quadrat", "Black square"},
	{"bar", "Schwarzer Balken", "Black bar"},
	{"mosaic", "Mosaikabdeckung", "Mosaic cover"},
}

func All() []Style { return slices.Clone(catalog) }

func Valid(kind string) bool {
	return slices.ContainsFunc(catalog, func(s Style) bool { return s.Kind == kind })
}

func (s Style) Shape() string {
	switch s.Kind {
	case "robot", "square", "mosaic":
		return "square"
	case "bar":
		return "bar"
	default:
		return "circle"
	}
}

var (
	yellow = color.RGBA{R: 255, G: 205, B: 40, A: 255}
	ink    = color.RGBA{R: 32, G: 28, B: 20, A: 255}
	white  = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	red    = color.RGBA{R: 226, G: 47, B: 78, A: 255}
	blue   = color.RGBA{R: 63, G: 155, B: 231, A: 255}
)

func oval(x, y, cx, cy, rx, ry float64) bool {
	dx, dy := (x-cx)/rx, (y-cy)/ry
	return dx*dx+dy*dy < 1
}

func heart(x, y float64) bool {
	x, y = x/.2, -y/.2
	if math.Abs(x) > 1.3 || math.Abs(y) > 1.3 {
		return false
	}
	a := x*x + y*y - 1
	return a*a*a-x*x*y*y*y <= 0
}

func pixel(kind string, x, y float64) (color.RGBA, bool) {
	switch kind {
	case "square", "bar", "mosaic", "robot":
		if math.Abs(x) > 1 || math.Abs(y) > 1 || (kind == "bar" && math.Abs(y) > .28) {
			return color.RGBA{}, false
		}
	default:
		if x*x+y*y > 1 {
			return color.RGBA{}, false
		}
	}
	base := yellow
	eye := y > -.38 && y < -.1 && (math.Abs(x-.34) < .12 || math.Abs(x+.34) < .12)
	mouth := math.Abs(y-(.48-.5*x*x)) < .07 && math.Abs(x) < .5
	switch kind {
	case "smile":
	case "cool":
		eye = y > -.4 && y < -.02 && math.Abs(x) < .78
	case "neutral":
		mouth = math.Abs(y-.4) < .06 && math.Abs(x) < .4
	case "laugh":
		eye = math.Abs(y+.22+.6*math.Pow(math.Abs(x)-.34, 2)) < .055 && math.Abs(x) > .14 && math.Abs(x) < .58
		mouth = oval(x, y, 0, .35, .48, .3)
		if mouth && y < .24 {
			return white, true
		}
	case "wink":
		eye = (x < 0 && eye) || (x > .14 && x < .55 && math.Abs(y+.22) < .055)
	case "hearts":
		eye = false
		if heart(x-.34, y+.22) || heart(x+.34, y+.22) {
			return red, true
		}
	case "surprise":
		eye = oval(x, y, -.34, -.25, .11, .16) || oval(x, y, .34, -.25, .11, .16)
		mouth = oval(x, y, 0, .38, .18, .25)
	case "sad":
		mouth = math.Abs(y-(.28+.5*x*x)) < .065 && math.Abs(x) < .45
		if oval(x, y, .55, .1, .1, .2) {
			return blue, true
		}
	case "angry":
		base = color.RGBA{R: 245, G: 123, B: 73, A: 255}
		eye = eye || (math.Abs(y-(-.28-.5*math.Abs(x))) < .055 && math.Abs(x) > .1 && math.Abs(x) < .65)
		mouth = math.Abs(y-(.25+.5*x*x)) < .065 && math.Abs(x) < .45
	case "sleep":
		eye = math.Abs(y+.22) < .055 && math.Abs(x) > .15 && math.Abs(x) < .55
		mouth = oval(x, y, 0, .4, .11, .15)
		if x > .15 && x < .62 && (math.Abs(y+.67) < .04 || math.Abs(y+.43) < .04 || math.Abs(y-(-.43-.5*(x-.15))) < .04) {
			return ink, true
		}
	case "tongue":
		mouth = oval(x, y, 0, .35, .45, .22)
		if oval(x, y, .15, .55, .2, .24) {
			return red, true
		}
	case "party":
		mouth = oval(x, y, 0, .38, .38, .22)
		if y < -.43 && math.Abs(x) < y+1 {
			if int(math.Floor((x+y)*12))%2 == 0 {
				return blue, true
			}
			return red, true
		}
	case "mask":
		if math.Abs(x) < .72 && y > .08 && y < .65 {
			if math.Abs(y-.26) < .025 || math.Abs(y-.46) < .025 {
				return blue, true
			}
			return color.RGBA{R: 189, G: 229, B: 245, A: 255}, true
		}
		mouth = false
	case "robot":
		base = color.RGBA{R: 181, G: 192, B: 208, A: 255}
		eye = (math.Abs(x-.38) < .18 || math.Abs(x+.38) < .18) && y > -.5 && y < -.15
		mouth = math.Abs(x) < .58 && y > .22 && y < .58
		if math.Abs(x) > .9 || math.Abs(y) > .9 || (mouth && int((x+1)*12)%2 == 0) {
			return ink, true
		}
		if eye || mouth {
			return white, true
		}
		eye, mouth = false, false
	case "anonymous":
		if oval(x, y, 0, -.26, .28, .31) || oval(x, y, 0, .72, .62, .5) {
			return color.RGBA{R: 171, G: 178, B: 188, A: 255}, true
		}
		return ink, true
	case "question":
		base = color.RGBA{R: 75, G: 85, B: 100, A: 255}
		radius := math.Hypot(x, y+.35)
		if (math.Abs(radius-.29) < .07 && (y < -.32 || x > .12)) ||
			(math.Abs(x) < .07 && y > -.06 && y < .24) || oval(x, y, 0, .52, .085, .085) ||
			(math.Abs(y-(.2-x)) < .07 && x > 0 && x < .28) {
			return white, true
		}
		eye, mouth = false, false
	case "circle", "square", "bar":
		return ink, true
	case "mosaic":
		shade := uint8(45 + 26*((int((x+1)*4)+3*int((y+1)*4))%5))
		return color.RGBA{R: shade, G: shade, B: shade, A: 255}, true
	default:
		panic("missing sticker renderer: " + kind)
	}
	if eye || mouth {
		return ink, true
	}
	return base, true
}

func Draw(dst *image.RGBA, kind string, cx, cy, radius float64) error {
	if !Valid(kind) || radius <= 0 || math.IsNaN(radius) || math.IsInf(radius, 0) ||
		math.IsNaN(cx) || math.IsInf(cx, 0) || math.IsNaN(cy) || math.IsInf(cy, 0) {
		return fmt.Errorf("invalid sticker style or radius: %s", kind)
	}
	b := dst.Bounds()
	for y := max(b.Min.Y, int(cy-radius)); y < min(b.Max.Y, int(cy+radius)+1); y++ {
		for x := max(b.Min.X, int(cx-radius)); x < min(b.Max.X, int(cx+radius)+1); x++ {
			if c, covered := pixel(kind, (float64(x)-cx)/radius, (float64(y)-cy)/radius); covered {
				dst.SetRGBA(x, y, c)
			}
		}
	}
	return nil
}

var (
	pngMu    sync.Mutex
	pngCache = map[string][]byte{}
)

func PNG(kind string) ([]byte, error) {
	if !Valid(kind) {
		return nil, fmt.Errorf("unknown sticker: %s", kind)
	}
	pngMu.Lock()
	defer pngMu.Unlock()
	if data, ok := pngCache[kind]; ok {
		return data, nil
	}
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	if err := Draw(img, kind, 128, 128, 128); err != nil {
		return nil, err
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		return nil, err
	}
	pngCache[kind] = data.Bytes()
	return data.Bytes(), nil
}
