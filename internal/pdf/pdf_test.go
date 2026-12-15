package pdf_test

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"testing"
	"time"

	"github.com/daknoblo/quiz/internal/pdf"
	"github.com/daknoblo/quiz/internal/pdf/pdftest"
)

func TestDocumentHasTextFooterAndEmbeddedJPEGUnchanged(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := range 30 {
		for x := range 40 {
			img.Set(x, y, color.RGBA{R: uint8(x * 6), G: uint8(y * 8), B: 90, A: 255})
		}
	}
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, img, nil); err != nil {
		t.Fatal(err)
	}
	d := pdf.New()
	d.Title, d.Lang, d.Created = "Größe · Ärger", "de", time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	d.Footer = func(d *pdf.Doc, page, pages int) {
		d.TextCenter(pdf.PageWidth/2, 288, pdf.Regular, 8, pdf.Color{}, "Seite "+string(rune('0'+page))+" von "+string(rune('0'+pages)))
	}
	id := d.AddImage(raw.Bytes(), 40, 30)
	d.AddPage()
	d.Text(12, 20, pdf.Bold, 12, pdf.Color{}, "Müller-Lüdenscheidt, Zoë Ångström, Łukasz, Борис, ß € „–“ 😀")
	d.Image(id, 12, 30, 40, 30)
	d.AddPage()
	d.RoundRect(12, 12, 50, 20, [4]float64{3, 3, 3, 3}, &pdf.Color{R: 200}, &pdf.Color{}, .3)
	d.Circle(40, 40, 4, &pdf.Color{G: 200}, nil, 0)
	data := d.Bytes()
	if !bytes.Contains(data, raw.Bytes()) {
		t.Fatal("the JPEG must be embedded as it is")
	}
	pages, err := pdftest.Pages(data)
	if err != nil || len(pages) != 2 {
		t.Fatalf("pages %d: %v", len(pages), err)
	}
	if !strings.Contains(pages[0], "Müller-Lüdenscheidt, Zoë Ångström, Łukasz, Борис, ß € „–“ ?") ||
		!strings.Contains(pages[0], "Seite 1 von 2") || !strings.Contains(pages[1], "Seite 2 von 2") {
		t.Fatalf("text lost: %q", pages)
	}
	if w := d.TextWidth(pdf.Regular, 10, "Seite"); w < 5 || w > 15 {
		t.Fatalf("implausible text width %.1f mm", w)
	}
	if got := d.Wrap(pdf.Regular, 10, 20, "Ein langer Satz mit Donaudampfschifffahrtsgesellschaft"); len(got) < 3 {
		t.Fatalf("wrapping: %q", got)
	}
	if got := d.Ellipsize(pdf.Regular, 10, 15, "Ein sehr langer Name"); !strings.HasSuffix(got, "…") || d.TextWidth(pdf.Regular, 10, got) > 15 {
		t.Fatalf("ellipsis: %q", got)
	}
}
