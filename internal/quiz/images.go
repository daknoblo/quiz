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
	"net/http"
	"os"
	"path/filepath"

	stickerart "github.com/daknoblo/quiz/internal/stickers"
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
	return stickerart.Valid(v.Kind) &&
		!math.IsNaN(v.X) && !math.IsNaN(v.Y) && !math.IsNaN(v.Size) &&
		v.X >= 0 && v.X <= 1 && v.Y >= 0 && v.Y <= 1 && v.Size >= .03 && v.Size <= 1
}

func renderStickers(src image.Image, stickers []Sticker) (*image.RGBA, error) {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Over)
	for _, s := range stickers {
		cx, cy := s.X*float64(b.Dx()), s.Y*float64(b.Dy())
		radius := s.Size * float64(min(b.Dx(), b.Dy())) / 2
		if err := stickerart.Draw(dst, s.Kind, cx, cy, radius); err != nil {
			return nil, err
		}
	}
	return dst, nil
}

func (s *Server) stickerImage(w http.ResponseWriter, r *http.Request) error {
	kind := r.PathValue("kind")
	if !stickerart.Valid(kind) {
		return problem(404, "Sticker nicht gefunden / sticker not found")
	}
	data, err := stickerart.PNG(kind)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "image/png")
	if _, err := w.Write(data); err != nil {
		s.log.Error("write sticker image", "error", err)
	}
	return nil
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
	rendered, err := renderStickers(img, nil)
	if err != nil {
		return p, files, err
	}
	if p.Rendered, err = write(rendered); err != nil {
		return p, files, err
	}
	p.Thumb, err = write(thumbnail(img))
	return p, files, err
}

func thumbnail(img image.Image) *image.RGBA {
	b := img.Bounds()
	scale := math.Min(1, 400/float64(max(b.Dx(), b.Dy())))
	thumb := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(b.Dx())*scale)), max(1, int(float64(b.Dy())*scale))))
	xdraw.CatmullRom.Scale(thumb, thumb.Bounds(), img, b, draw.Src, nil)
	return thumb
}

// rerender writes the game image with the current stickers and an admin
// thumbnail of that same result, so the management list shows the coverage.
func (s *Server) rerender(qid string, p *Photo) (rendered, thumb string, err error) {
	f, err := os.Open(filepath.Join(s.imageDir(qid), p.Original))
	if err != nil {
		return "", "", err
	}
	img, _, decodeErr := image.Decode(f)
	closeErr := f.Close()
	if decodeErr != nil {
		return "", "", decodeErr
	}
	if closeErr != nil {
		return "", "", closeErr
	}
	covered, err := renderStickers(img, p.Stickers)
	if err != nil {
		return "", "", err
	}
	if rendered, err = writePNG(s.imageDir(qid), covered); err != nil {
		return "", "", err
	}
	if thumb, err = writePNG(s.imageDir(qid), thumbnail(covered)); err != nil {
		_ = os.Remove(filepath.Join(s.imageDir(qid), rendered))
		return "", "", err
	}
	return rendered, thumb, nil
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
