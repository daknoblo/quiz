package quiz

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

func normalizedImage(data []byte) (*image.RGBA, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") {
		return nil, problem(400, "Nur JPEG, PNG oder WebP / JPEG, PNG or WebP only")
	}
	if cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 30_000_000 {
		return nil, problem(400, "Bild zu groß (max. 30 Megapixel) / image exceeds 30 megapixels")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, problem(400, "Bild kann nicht dekodiert werden / cannot decode image")
	}
	w, h := cfg.Width, cfg.Height
	if max(w, h) > 2000 {
		scale := 2000 / float64(max(w, h))
		w, h = max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst, nil
}

func validSticker(v Sticker) bool {
	return (v.Kind == "smile" || v.Kind == "cool" || v.Kind == "neutral") &&
		!math.IsNaN(v.X) && !math.IsNaN(v.Y) && !math.IsNaN(v.Size) &&
		v.X >= 0 && v.X <= 1 && v.Y >= 0 && v.Y <= 1 && v.Size >= .03 && v.Size <= 1
}

func renderStickers(src image.Image, stickers []Sticker) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Over)
	for _, s := range stickers {
		cx, cy := s.X*float64(b.Dx()), s.Y*float64(b.Dy())
		radius := s.Size * float64(min(b.Dx(), b.Dy())) / 2
		left, right := max(0, int(cx-radius)), min(b.Dx(), int(cx+radius)+1)
		top, bottom := max(0, int(cy-radius)), min(b.Dy(), int(cy+radius)+1)
		for y := top; y < bottom; y++ {
			for x := left; x < right; x++ {
				nx, ny := (float64(x)-cx)/radius, (float64(y)-cy)/radius
				if nx*nx+ny*ny > 1 {
					continue
				}
				pixel := color.RGBA{R: 255, G: 205, B: 40, A: 255}
				eye := ny > -.38 && ny < -.1 && (math.Abs(nx-.34) < .12 || math.Abs(nx+.34) < .12)
				if s.Kind == "cool" {
					eye = ny > -.4 && ny < -.02 && math.Abs(nx) < .78
				}
				mouth := math.Abs(ny-(.48-.5*nx*nx)) < .07 && math.Abs(nx) < .5
				if s.Kind == "neutral" {
					mouth = math.Abs(ny-.4) < .06 && math.Abs(nx) < .4
				}
				if eye || mouth {
					pixel = color.RGBA{R: 32, G: 28, B: 20, A: 255}
				}
				dst.SetRGBA(x, y, pixel)
			}
		}
	}
	return dst
}

func (s *Server) imageDir(qid string) string {
	return filepath.Join(s.config.DataDir, "images", qid)
}

func writePNG(dir string, img image.Image) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	name := newID() + ".png"
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	encodeErr := png.Encode(f, img)
	closeErr := f.Close()
	if encodeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("write image: encode=%v close=%v", encodeErr, closeErr)
	}
	return name, nil
}

func (s *Server) uploadImage(qid string, data io.Reader) (Photo, []string, error) {
	raw, err := io.ReadAll(io.LimitReader(data, MaxUpload+1))
	if err != nil {
		return Photo{}, nil, err
	}
	if len(raw) > MaxUpload {
		return Photo{}, nil, problem(413, "Maximal 12 MiB pro Bild / maximum 12 MiB per image")
	}
	img, err := normalizedImage(raw)
	if err != nil {
		return Photo{}, nil, err
	}
	p := Photo{ID: newID(), Stickers: []Sticker{}}
	dir := s.imageDir(qid)
	files := []string{}
	write := func(img image.Image) (string, error) {
		name, err := writePNG(dir, img)
		if err == nil {
			files = append(files, name)
		}
		return name, err
	}
	if p.Original, err = write(img); err != nil {
		return p, files, err
	}
	if p.Rendered, err = write(renderStickers(img, nil)); err != nil {
		return p, files, err
	}
	scale := math.Min(1, 400/float64(max(img.Bounds().Dx(), img.Bounds().Dy())))
	thumb := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(img.Bounds().Dx())*scale)), max(1, int(float64(img.Bounds().Dy())*scale))))
	xdraw.CatmullRom.Scale(thumb, thumb.Bounds(), img, img.Bounds(), draw.Src, nil)
	p.Thumb, err = write(thumb)
	return p, files, err
}

func (s *Server) rerender(qid string, p *Photo) (string, error) {
	f, err := os.Open(filepath.Join(s.imageDir(qid), p.Original))
	if err != nil {
		return "", err
	}
	img, _, decodeErr := image.Decode(f)
	closeErr := f.Close()
	if decodeErr != nil {
		return "", decodeErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	return writePNG(s.imageDir(qid), renderStickers(img, p.Stickers))
}

func (s *Server) removeFiles(qid string, files []string) error {
	for _, name := range files {
		if name == "" {
			continue
		}
		if err := os.Remove(filepath.Join(s.imageDir(qid), name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
