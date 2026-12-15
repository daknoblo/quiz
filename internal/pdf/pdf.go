// Package pdf writes small A4 documents without third-party code: text in the embedded
// Go fonts (full Unicode of WGL4), vector shapes and JPEG pictures that are embedded
// as they are. Coordinates are millimetres from the top left corner of the page.
package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

const (
	// PageWidth and PageHeight are the A4 sheet in millimetres.
	PageWidth, PageHeight = 210.0, 297.0
	point                 = 25.4 / 72 // one PDF point in millimetres
)

// Font selects one of the embedded typefaces.
type Font int

const (
	Regular Font = iota
	Bold
)

// Color is an sRGB color.
type Color struct{ R, G, B uint8 }

type fontFace struct {
	name   string
	ttf    []byte
	sfnt   *sfnt.Font
	buf    sfnt.Buffer
	upem   fixed.Int26_6
	glyphs map[rune]uint16
	widths map[uint16]float64 // advance per used glyph in 1/1000 em
	runes  map[uint16]rune
}

func newFace(name string, ttf []byte) *fontFace {
	f, err := sfnt.Parse(ttf)
	if err != nil {
		panic("pdf: embedded font is invalid: " + err.Error())
	}
	return &fontFace{name: name, ttf: ttf, sfnt: f, upem: fixed.I(int(f.UnitsPerEm())),
		glyphs: map[rune]uint16{}, widths: map[uint16]float64{}, runes: map[uint16]rune{}}
}

// glyph maps r to its glyph index; characters the font lacks become a question mark.
func (f *fontFace) glyph(r rune) uint16 {
	if g, ok := f.glyphs[r]; ok {
		return g
	}
	idx, err := f.sfnt.GlyphIndex(&f.buf, r)
	if err != nil || idx == 0 {
		if r == '?' {
			return 0
		}
		g := f.glyph('?')
		f.glyphs[r] = g
		return g
	}
	adv, err := f.sfnt.GlyphAdvance(&f.buf, idx, f.upem, font.HintingNone)
	if err != nil {
		adv = f.upem / 2
	}
	g := uint16(idx)
	f.glyphs[r], f.widths[g], f.runes[g] = g, float64(adv)/float64(f.upem)*1000, r
	return g
}

func (f *fontFace) width(r rune) float64 {
	return f.widths[f.glyph(r)]
}

type image struct {
	data          []byte
	width, height int
}

type page struct {
	content bytes.Buffer
	fonts   map[Font]bool
	images  map[int]bool
}

// Doc is a document under construction. Footer, when set, runs once per page when the
// document is written, so it can print "page x of y".
type Doc struct {
	Title, Author, Lang string
	Created             time.Time
	Footer              func(d *Doc, page, pages int)

	faces  [2]*fontFace
	images []image
	pages  []*page
	cur    *page
}

// New returns an empty document.
func New() *Doc {
	return &Doc{faces: [2]*fontFace{newFace("GoRegular", goregular.TTF), newFace("GoBold", gobold.TTF)}}
}

// AddPage starts a new page and makes it current.
func (d *Doc) AddPage() {
	d.cur = &page{fonts: map[Font]bool{}, images: map[int]bool{}}
	d.pages = append(d.pages, d.cur)
}

// Pages is the number of pages so far.
func (d *Doc) Pages() int { return len(d.pages) }

func pt(mm float64) float64 { return mm / point }

func num(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-0" {
		return "0"
	}
	return s
}

func (d *Doc) y(mm float64) float64 { return pt(PageHeight - mm) }

func color(c Color) string {
	return fmt.Sprintf("%s %s %s", num(float64(c.R)/255), num(float64(c.G)/255), num(float64(c.B)/255))
}

// TextWidth is the width of s in millimetres.
func (d *Doc) TextWidth(f Font, size float64, s string) float64 {
	face, total := d.faces[f], 0.0
	for _, r := range s {
		total += face.width(r)
	}
	return total / 1000 * size * point
}

// Text draws s with its baseline at y, starting at x.
func (d *Doc) Text(x, y float64, f Font, size float64, c Color, s string) {
	face := d.faces[f]
	var hex strings.Builder
	for _, r := range s {
		if r < ' ' {
			continue
		}
		fmt.Fprintf(&hex, "%04X", face.glyph(r))
	}
	if hex.Len() == 0 {
		return
	}
	d.cur.fonts[f] = true
	fmt.Fprintf(&d.cur.content, "BT /F%d %s Tf %s rg %s %s Td <%s> Tj ET\n", f+1, num(size), color(c), num(pt(x)), num(d.y(y)), hex.String())
}

// TextRight draws s so that it ends at x.
func (d *Doc) TextRight(x, y float64, f Font, size float64, c Color, s string) {
	d.Text(x-d.TextWidth(f, size, s), y, f, size, c, s)
}

// TextCenter draws s centered on x.
func (d *Doc) TextCenter(x, y float64, f Font, size float64, c Color, s string) {
	d.Text(x-d.TextWidth(f, size, s)/2, y, f, size, c, s)
}

// Ellipsize shortens s with an ellipsis until it fits into width millimetres.
func (d *Doc) Ellipsize(f Font, size, width float64, s string) string {
	if d.TextWidth(f, size, s) <= width {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		if cut := strings.TrimRight(string(runes), " ") + "…"; d.TextWidth(f, size, cut) <= width {
			return cut
		}
	}
	return ""
}

// Wrap breaks s into lines of at most width millimetres, keeping explicit line breaks.
func (d *Doc) Wrap(f Font, size, width float64, s string) []string {
	var lines []string
	for _, paragraph := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		line := ""
		for _, word := range strings.Fields(paragraph) {
			for d.TextWidth(f, size, word) > width {
				// A single word wider than the line is broken at the character that overflows.
				cut := 1
				for cut < len([]rune(word)) && d.TextWidth(f, size, string([]rune(word)[:cut+1])) <= width {
					cut++
				}
				if line != "" {
					lines, line = append(lines, line), ""
				}
				lines = append(lines, string([]rune(word)[:cut]))
				word = string([]rune(word)[cut:])
			}
			switch {
			case word == "":
			case line == "":
				line = word
			case d.TextWidth(f, size, line+" "+word) <= width:
				line += " " + word
			default:
				lines, line = append(lines, line), word
			}
		}
		lines = append(lines, line)
	}
	return lines
}

func (d *Doc) paint(path string, fill, stroke *Color, lineWidth float64) {
	var op string
	switch {
	case fill != nil && stroke != nil:
		op = "B"
	case fill != nil:
		op = "f"
	case stroke != nil:
		op = "S"
	default:
		return
	}
	var b strings.Builder
	b.WriteString("q ")
	if fill != nil {
		b.WriteString(color(*fill) + " rg ")
	}
	if stroke != nil {
		b.WriteString(color(*stroke) + " RG " + num(pt(lineWidth)) + " w ")
	}
	b.WriteString(path + " " + op + " Q\n")
	d.cur.content.WriteString(b.String())
}

// Rect draws a rectangle; nil fill or stroke leaves that part out.
func (d *Doc) Rect(x, y, w, h float64, fill, stroke *Color, lineWidth float64) {
	d.paint(fmt.Sprintf("%s %s %s %s re", num(pt(x)), num(d.y(y+h)), num(pt(w)), num(pt(h))), fill, stroke, lineWidth)
}

// RoundRect draws a rectangle with the given corner radii (top left, top right, bottom right, bottom left).
func (d *Doc) RoundRect(x, y, w, h float64, r [4]float64, fill, stroke *Color, lineWidth float64) {
	const k = 0.5523
	var p strings.Builder
	pnt := func(px, py float64) string { return num(pt(px)) + " " + num(d.y(py)) }
	fmt.Fprintf(&p, "%s m ", pnt(x+r[0], y))
	fmt.Fprintf(&p, "%s l ", pnt(x+w-r[1], y))
	fmt.Fprintf(&p, "%s %s %s c ", pnt(x+w-r[1]+r[1]*k, y), pnt(x+w, y+r[1]-r[1]*k), pnt(x+w, y+r[1]))
	fmt.Fprintf(&p, "%s l ", pnt(x+w, y+h-r[2]))
	fmt.Fprintf(&p, "%s %s %s c ", pnt(x+w, y+h-r[2]+r[2]*k), pnt(x+w-r[2]+r[2]*k, y+h), pnt(x+w-r[2], y+h))
	fmt.Fprintf(&p, "%s l ", pnt(x+r[3], y+h))
	fmt.Fprintf(&p, "%s %s %s c ", pnt(x+r[3]-r[3]*k, y+h), pnt(x, y+h-r[3]+r[3]*k), pnt(x, y+h-r[3]))
	fmt.Fprintf(&p, "%s l ", pnt(x, y+r[0]))
	fmt.Fprintf(&p, "%s %s %s c h", pnt(x, y+r[0]-r[0]*k), pnt(x+r[0]-r[0]*k, y), pnt(x+r[0], y))
	d.paint(p.String(), fill, stroke, lineWidth)
}

// Circle draws a circle around (cx, cy).
func (d *Doc) Circle(cx, cy, radius float64, fill, stroke *Color, lineWidth float64) {
	d.RoundRect(cx-radius, cy-radius, 2*radius, 2*radius, [4]float64{radius, radius, radius, radius}, fill, stroke, lineWidth)
}

// Line draws a straight line.
func (d *Doc) Line(x1, y1, x2, y2 float64, c Color, lineWidth float64) {
	d.paint(fmt.Sprintf("%s %s m %s %s l", num(pt(x1)), num(d.y(y1)), num(pt(x2)), num(d.y(y2))), nil, &c, lineWidth)
}

// AddImage registers a baseline JPEG with three color components and returns its handle.
// The bytes are embedded unchanged, so their size is the size in the document.
func (d *Doc) AddImage(jpeg []byte, width, height int) int {
	d.images = append(d.images, image{data: jpeg, width: width, height: height})
	return len(d.images) - 1
}

// Image draws a registered picture into the given box.
func (d *Doc) Image(id int, x, y, w, h float64) {
	d.cur.images[id] = true
	fmt.Fprintf(&d.cur.content, "q %s 0 0 %s %s %s cm /Im%d Do Q\n", num(pt(w)), num(pt(h)), num(pt(x)), num(d.y(y+h)), id)
}

type writer struct {
	buf     bytes.Buffer
	offsets []int
}

func (w *writer) reserve() int {
	w.offsets = append(w.offsets, 0)
	return len(w.offsets)
}

func (w *writer) object(n int, body string) {
	w.offsets[n-1] = w.buf.Len()
	fmt.Fprintf(&w.buf, "%d 0 obj\n%s\nendobj\n", n, body)
}

func (w *writer) stream(n int, dict string, data []byte) {
	w.offsets[n-1] = w.buf.Len()
	fmt.Fprintf(&w.buf, "%d 0 obj\n<< %s /Length %d >>\nstream\n", n, dict, len(data))
	w.buf.Write(data)
	w.buf.WriteString("\nendstream\nendobj\n")
}

func deflate(data []byte) []byte {
	var b bytes.Buffer
	z, _ := zlib.NewWriterLevel(&b, zlib.BestCompression)
	_, _ = z.Write(data)
	_ = z.Close()
	return b.Bytes()
}

// textString encodes s as a PDF text string (UTF-16BE with byte order mark).
func textString(s string) string {
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, u := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&b, "%04X", u)
	}
	return b.String() + ">"
}

func (f *fontFace) toUnicode() []byte {
	gids := make([]int, 0, len(f.runes))
	for g := range f.runes {
		gids = append(gids, int(g))
	}
	sort.Ints(gids)
	var b strings.Builder
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n" +
		"/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n" +
		"1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	for start := 0; start < len(gids); start += 100 {
		chunk := gids[start:min(start+100, len(gids))]
		fmt.Fprintf(&b, "%d beginbfchar\n", len(chunk))
		for _, g := range chunk {
			fmt.Fprintf(&b, "<%04X> <", g)
			for _, u := range utf16.Encode([]rune{f.runes[uint16(g)]}) {
				fmt.Fprintf(&b, "%04X", u)
			}
			b.WriteString(">\n")
		}
		b.WriteString("endbfchar\n")
	}
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return []byte(b.String())
}

func (d *Doc) writeFont(w *writer, f Font) int {
	face := d.faces[f]
	type0, cid, desc, file, uni := w.reserve(), w.reserve(), w.reserve(), w.reserve(), w.reserve()
	gids := make([]int, 0, len(face.widths))
	for g := range face.widths {
		gids = append(gids, int(g))
	}
	sort.Ints(gids)
	var widths strings.Builder
	for _, g := range gids {
		fmt.Fprintf(&widths, "%d [%s] ", g, num(math.Round(face.widths[uint16(g)])))
	}
	metrics, _ := face.sfnt.Metrics(&face.buf, face.upem, font.HintingNone)
	bounds, _ := face.sfnt.Bounds(&face.buf, face.upem, font.HintingNone)
	scale := func(v fixed.Int26_6) string { return num(math.Round(float64(v) / float64(face.upem) * 1000)) }
	w.object(type0, fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>", face.name, cid, uni))
	w.object(cid, fmt.Sprintf("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /%s /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /FontDescriptor %d 0 R /CIDToGIDMap /Identity /DW 500 /W [%s] >>", face.name, desc, widths.String()))
	flags := 32
	if f == Bold {
		flags |= 1 << 18
	}
	w.object(desc, fmt.Sprintf("<< /Type /FontDescriptor /FontName /%s /Flags %d /FontBBox [%s %s %s %s] /ItalicAngle 0 /Ascent %s /Descent -%s /CapHeight %s /StemV 80 /FontFile2 %d 0 R >>",
		face.name, flags, scale(bounds.Min.X), scale(-bounds.Max.Y), scale(bounds.Max.X), scale(-bounds.Min.Y),
		scale(metrics.Ascent), scale(metrics.Descent), scale(metrics.CapHeight), file))
	w.stream(file, fmt.Sprintf("/Filter /FlateDecode /Length1 %d", len(face.ttf)), deflate(face.ttf))
	w.stream(uni, "/Filter /FlateDecode", deflate(face.toUnicode()))
	return type0
}

// Bytes renders the finished document.
func (d *Doc) Bytes() []byte {
	if d.Footer != nil {
		for i, p := range d.pages {
			d.cur = p
			d.Footer(d, i+1, len(d.pages))
		}
	}
	w := &writer{}
	w.buf.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	catalog, pages, info := w.reserve(), w.reserve(), w.reserve()
	fontObj := map[Font]int{}
	for _, f := range []Font{Regular, Bold} {
		for _, p := range d.pages {
			if p.fonts[f] {
				fontObj[f] = d.writeFont(w, f)
				break
			}
		}
	}
	imageObj := make([]int, len(d.images))
	for i, img := range d.images {
		used := false
		for _, p := range d.pages {
			used = used || p.images[i]
		}
		if !used {
			continue
		}
		imageObj[i] = w.reserve()
		w.stream(imageObj[i], fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode", img.width, img.height), img.data)
	}
	kids := make([]string, len(d.pages))
	for i, p := range d.pages {
		pageObj, content := w.reserve(), w.reserve()
		kids[i] = fmt.Sprintf("%d 0 R", pageObj)
		w.stream(content, "/Filter /FlateDecode", deflate(p.content.Bytes()))
		var res strings.Builder
		res.WriteString("/Font <<")
		for _, f := range []Font{Regular, Bold} {
			if obj, ok := fontObj[f]; ok {
				fmt.Fprintf(&res, " /F%d %d 0 R", f+1, obj)
			}
		}
		res.WriteString(" >>")
		if len(p.images) > 0 {
			res.WriteString(" /XObject <<")
			ids := make([]int, 0, len(p.images))
			for id := range p.images {
				ids = append(ids, id)
			}
			sort.Ints(ids)
			for _, id := range ids {
				fmt.Fprintf(&res, " /Im%d %d 0 R", id, imageObj[id])
			}
			res.WriteString(" >>")
		}
		w.object(pageObj, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %s %s] /Resources << %s >> /Contents %d 0 R >>",
			pages, num(pt(PageWidth)), num(pt(PageHeight)), res.String(), content))
	}
	lang := ""
	if d.Lang != "" {
		lang = " /Lang (" + d.Lang + ")"
	}
	w.object(catalog, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R /ViewerPreferences << /DisplayDocTitle true >>%s >>", pages, lang))
	w.object(pages, fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(d.pages), strings.Join(kids, " ")))
	created := d.Created.UTC().Format("20060102150405")
	w.object(info, fmt.Sprintf("<< /Title %s /Author %s /Producer %s /CreationDate (D:%sZ) >>", textString(d.Title), textString(d.Author), textString("Quiz"), created))
	xref := w.buf.Len()
	fmt.Fprintf(&w.buf, "xref\n0 %d\n0000000000 65535 f \n", len(w.offsets)+1)
	for _, off := range w.offsets {
		fmt.Fprintf(&w.buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&w.buf, "trailer\n<< /Size %d /Root %d 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(w.offsets)+1, catalog, info, xref)
	return w.buf.Bytes()
}
