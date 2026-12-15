package quiz

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/daknoblo/quiz/internal/pdf"
)

var (
	pdfInk     = pdf.Color{R: 17, G: 24, B: 39}
	pdfGray    = pdf.Color{R: 75, G: 85, B: 99}
	pdfMuted   = pdf.Color{R: 107, G: 114, B: 128}
	pdfLine    = pdf.Color{R: 209, G: 213, B: 219}
	pdfHead    = pdf.Color{R: 243, G: 244, B: 246}
	pdfRed     = pdf.Color{R: 185, G: 28, B: 28}
	pdfGreen   = pdf.Color{R: 22, G: 101, B: 52}
	pdfAmber   = pdf.Color{R: 180, G: 83, B: 9}
	pdfAmberBg = pdf.Color{R: 254, G: 243, B: 199}
	pdfAmberFg = pdf.Color{R: 146, G: 64, B: 14}
	pdfBlue    = pdf.Color{R: 29, G: 78, B: 216}
	pdfBlueBg  = pdf.Color{R: 219, G: 234, B: 254}
	pdfWhite   = pdf.Color{R: 255, G: 255, B: 255}
	pdfMedals  = map[int]pdf.Color{1: {R: 202, G: 138, B: 4}, 2: {R: 107, G: 114, B: 128}, 3: {R: 180, G: 83, B: 9}}
)

const (
	pdfLeft   = 12.0
	pdfTop    = 12.0
	pdfWidth  = pdf.PageWidth - 2*pdfLeft
	pdfBottom = 274.0 // content ends here; the footer lives below
	rowHeight = 4.6
	headRow   = 5.4
	tableSize = 8.0
)

type pdfCell struct {
	text  string
	font  pdf.Font
	color pdf.Color
}

type pdfColumn struct {
	width float64
	right bool
	label string
}

type reportPDF struct {
	d    *pdf.Doc
	data reportData
	y    float64
}

// report renders the report as A4 PDF with its own footer ("Seite x von y"). The only
// text in the file is the report; there is no URL, date or title added by a browser.
func (data reportData) pdf(now time.Time) []byte {
	d := pdf.New()
	d.Title = data.Title + " · " + data.T("Abschlussbericht", "Final report")
	d.Lang, d.Created = data.Lang, now
	d.Footer = func(d *pdf.Doc, page, pages int) {
		d.TextCenter(pdf.PageWidth/2, 282.5, pdf.Bold, 8, pdfRed, data.T("Vertraulich – enthält Originalfotos", "Confidential – contains original photos"))
		d.TextCenter(pdf.PageWidth/2, 288.5, pdf.Regular, 8.5, pdfGray, fmt.Sprintf("%s %d %s %d", data.T("Seite", "Page"), page, data.T("von", "of"), pages))
	}
	r := &reportPDF{d: d, data: data}
	r.cover()
	for _, round := range data.Rounds {
		r.round(round)
	}
	r.finale()
	return d.Bytes()
}

func (r *reportPDF) page() {
	r.d.AddPage()
	r.y = pdfTop
}

// header prints the small caption and the headline of a page.
func (r *reportPDF) header(eyebrow, title string) {
	r.d.Text(pdfLeft, r.y+3, pdf.Bold, 9, pdfGray, strings.ToUpper(eyebrow))
	r.y += 6
	for _, line := range r.d.Wrap(pdf.Bold, 17, pdfWidth, title) {
		r.d.Text(pdfLeft, r.y+5.4, pdf.Bold, 17, pdfInk, line)
		r.y += 7.4
	}
	r.y += 1.5
}

func (r *reportPDF) cover() {
	d, data := r.d, r.data
	d.AddPage()
	title := d.Wrap(pdf.Bold, 30, pdfWidth, data.Title)
	pictures := fmt.Sprint(data.Images)
	if data.Played != data.Images {
		pictures = fmt.Sprintf("%d %s %d %s", data.Played, data.T("von", "of"), data.Images, data.T("gespielt", "played"))
	}
	facts := [][2]string{{data.T("Datum", "Date"), data.Date}, {data.T("Teilnehmer", "Participants"), fmt.Sprint(data.Participants)}, {data.T("Bilder", "Pictures"), pictures}}
	const gap, factHeight = 12.0, 19.5
	block := 4 + gap + float64(len(title))*12.2 + gap + factHeight + gap + 4.5 + gap + 3
	y := pdfTop + (pdfBottom-pdfTop-block)/2
	d.TextCenter(pdf.PageWidth/2, y+3, pdf.Bold, 9, pdfGray, strings.ToUpper(data.T("Abschlussbericht", "Final report")))
	y += 4 + gap
	for _, line := range title {
		d.TextCenter(pdf.PageWidth/2, y+9, pdf.Bold, 30, pdfInk, line)
		y += 12.2
	}
	y += gap
	widths, total := make([]float64, len(facts)), 0.0
	for i, f := range facts {
		widths[i] = max(34, d.TextWidth(pdf.Bold, 18, f[1])+12, d.TextWidth(pdf.Regular, 9, strings.ToUpper(f[0]))+12)
		total += widths[i]
	}
	x := (pdf.PageWidth - total - 14*float64(len(facts)-1)) / 2
	for i, f := range facts {
		d.RoundRect(x, y, widths[i], factHeight, [4]float64{3, 3, 3, 3}, nil, &pdfLine, .25)
		d.TextCenter(x+widths[i]/2, y+7.5, pdf.Regular, 9, pdfGray, strings.ToUpper(f[0]))
		d.TextCenter(x+widths[i]/2, y+15.5, pdf.Bold, 18, pdfInk, f[1])
		x += widths[i] + 14
	}
	y += factHeight + gap
	d.TextCenter(pdf.PageWidth/2, y+3.2, pdf.Regular, 10, pdfMuted, data.T("Erstellt am", "Created on")+" "+data.Generated)
}

func (r *reportPDF) tableHead(cols []pdfColumn) {
	d, x := r.d, pdfLeft
	d.Rect(pdfLeft, r.y, pdfWidth, headRow, &pdfHead, nil, 0)
	d.Line(pdfLeft, r.y+headRow, pdfLeft+pdfWidth, r.y+headRow, pdfLine, .2)
	for _, c := range cols {
		label := strings.ToUpper(c.label)
		if c.right {
			d.TextRight(x+c.width-2, r.y+3.7, pdf.Bold, 7.5, pdfInk, label)
		} else {
			d.Text(x+2, r.y+3.7, pdf.Bold, 7.5, pdfInk, label)
		}
		x += c.width
	}
	r.y += headRow
}

func (r *reportPDF) tableRow(cols []pdfColumn, cells []pdfCell, size float64) {
	d, x := r.d, pdfLeft
	for i, c := range cols {
		text := d.Ellipsize(cells[i].font, size, c.width-4, cells[i].text)
		if c.right {
			d.TextRight(x+c.width-2, r.y+3.2, cells[i].font, size, cells[i].color, text)
		} else {
			d.Text(x+2, r.y+3.2, cells[i].font, size, cells[i].color, text)
		}
		x += c.width
	}
	d.Line(pdfLeft, r.y+rowHeight, pdfLeft+pdfWidth, r.y+rowHeight, pdfLine, .2)
	r.y += rowHeight
}

// widen gives the flexible columns the width the fixed ones leave over, in proportion to weights.
func widen(cols []pdfColumn, weights []float64, fixed func(i int) float64) {
	rest, sum := pdfWidth, 0.0
	for i := range cols {
		if weights[i] == 0 {
			cols[i].width = fixed(i)
			rest -= cols[i].width
		}
		sum += weights[i]
	}
	for i := range cols {
		if weights[i] > 0 {
			cols[i].width = rest * weights[i] / sum
		}
	}
}

func (r *reportPDF) round(rd reportRound) {
	d, data := r.d, r.data
	caption := fmt.Sprintf("%s %d / %d", data.T("Bild", "Picture"), rd.No, data.Played)
	r.page()
	r.header(caption, rd.Name)
	if rd.Skipped {
		label := data.T("Runde übersprungen – nicht gewertet", "Round skipped – not scored")
		w := d.TextWidth(pdf.Bold, 9, label) + 6
		d.RoundRect(pdfLeft, r.y, w, 5.6, [4]float64{2.8, 2.8, 2.8, 2.8}, &pdfAmberBg, &pdfAmber, .25)
		d.Text(pdfLeft+3, r.y+3.9, pdf.Bold, 9, pdfAmberFg, label)
		r.y += 5.6 + 2
	}
	if rd.Picture.JPEG != nil {
		w, h := fitBox(rd.Picture.W, rd.Picture.H, reportBoxWidth, reportBoxHeight)
		d.Image(d.AddImage(rd.Picture.JPEG, rd.Picture.W, rd.Picture.H), pdf.PageWidth/2-w/2, r.y, w, h)
		r.y += h + 3
	} else {
		d.TextCenter(pdf.PageWidth/2, r.y+4, pdf.Regular, 10, pdfMuted, data.T("Bild nicht verfügbar", "Picture unavailable"))
		r.y += 9
	}
	r.quote(rd.Text, caption+" · "+rd.Name)
	if !rd.Skipped {
		count := fmt.Sprintf("%d %s %d", rd.Correct, data.T("von", "of"), rd.Total)
		d.Text(pdfLeft, r.y+3.6, pdf.Bold, 10, pdfInk, count)
		d.Text(pdfLeft+d.TextWidth(pdf.Bold, 10, count)+1.2, r.y+3.6, pdf.Regular, 10, pdfInk, data.T("richtig", "correct"))
		r.y += 6
	}
	cols := []pdfColumn{{label: data.T("Teilnehmer", "Participant")}, {label: data.T("Tipp", "Guess")}, {label: data.T("Ergebnis", "Result")},
		{label: data.T("Antwortzeit", "Answer time"), right: true}, {label: data.T("Punkte", "Points"), right: true}}
	widen(cols, []float64{1, 1, 0, 0, 0}, func(i int) float64 {
		wide := d.TextWidth(pdf.Bold, 7.5, strings.ToUpper(cols[i].label)) + 5
		if i == 2 {
			return max(wide, d.TextWidth(pdf.Bold, tableSize, data.T("Richtig", "Correct"))+5, d.TextWidth(pdf.Bold, tableSize, data.T("Kein Tipp", "No guess"))+5)
		}
		return wide
	})
	r.tableHead(cols)
	if len(rd.Rows) == 0 {
		d.Text(pdfLeft+2, r.y+3.2, pdf.Regular, tableSize, pdfMuted, data.T("Keine Teilnehmer", "No participants"))
	}
	for _, row := range rd.Rows {
		if r.y+rowHeight > pdfBottom {
			r.page()
			r.header(caption+" · "+data.T("Fortsetzung", "continued"), rd.Name)
			r.tableHead(cols)
		}
		result := pdfCell{row.Result, pdf.Regular, pdfInk}
		switch row.Class {
		case "correct":
			result = pdfCell{row.Result, pdf.Bold, pdfGreen}
		case "wrong":
			result = pdfCell{row.Result, pdf.Bold, pdfRed}
		}
		rest := pdf.Regular
		color := pdfInk
		if row.Class == "none" || row.Class == "skipped" {
			color = pdfMuted
			result.color = pdfMuted
		}
		r.tableRow(cols, []pdfCell{{row.Name, rest, color}, {row.Guess, rest, color}, result, {row.Time, rest, color}, {fmt.Sprint(row.Points), rest, color}}, tableSize)
	}
}

// quote prints the caption of a picture on a gray bar; very long ones continue on the next page.
func (r *reportPDF) quote(text, continued string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	const size, line, inset = 10.0, 4.6, 5.2
	lines := r.d.Wrap(pdf.Regular, size, pdfWidth-inset-4, text)
	for len(lines) > 0 {
		fit := int((pdfBottom - r.y - 3) / line)
		if fit < 1 {
			r.page()
			r.header(continued, "")
			continue
		}
		part := lines[:min(fit, len(lines))]
		lines = lines[len(part):]
		h := float64(len(part))*line + 3
		r.d.Rect(pdfLeft, r.y, pdfWidth, h, &pdfHead, nil, 0)
		r.d.Rect(pdfLeft, r.y, 1.2, h, &pdfMuted, nil, 0)
		for i, l := range part {
			r.d.Text(pdfLeft+inset, r.y+1.5+float64(i)*line+3.4, pdf.Regular, size, pdfInk, l)
		}
		r.y += h + 2
	}
}

func (r *reportPDF) medal(cx, cy, radius float64, rank int, numeral bool) {
	color, ok := pdfMedals[rank]
	if !ok {
		return
	}
	r.d.Circle(cx, cy, radius, &color, nil, 0)
	if numeral {
		r.d.TextCenter(cx, cy+radius*.36, pdf.Bold, radius*2.7, pdfWhite, fmt.Sprint(rank))
	}
}

func (r *reportPDF) finale() {
	d, data := r.d, r.data
	r.page()
	r.header(data.T("Siegerehrung", "Awards"), data.T("Siegerpodest und Rangliste", "Podium and ranking"))
	r.y += 2
	r.podium()
	cols := []pdfColumn{{label: "#", right: true}, {label: data.T("Teilnehmer", "Participant")}, {label: data.T("Treffer", "Hits"), right: true},
		{label: data.T("Trefferzeit", "Correct-guess time"), right: true}, {label: data.T("Zeit aller Tipps", "All-guess time"), right: true},
		{label: data.T("Basispunkte", "Base points"), right: true}, {label: data.T("Zeitbonus", "Speed bonus"), right: true}, {label: data.T("Gesamtpunkte", "Total points"), right: true}}
	widen(cols, []float64{0, 1, 0, 0, 0, 0, 0, 0}, func(i int) float64 {
		if i == 0 {
			return 12
		}
		return max(d.TextWidth(pdf.Bold, 7.5, strings.ToUpper(cols[i].label)), d.TextWidth(pdf.Regular, 8.5, "000,0 s")) + 4
	})
	r.tableHead(cols)
	if len(data.Standings) == 0 {
		d.Text(pdfLeft+2, r.y+3.2, pdf.Regular, 8.5, pdfMuted, data.T("Keine Teilnehmer", "No participants"))
		r.y += rowHeight
	}
	for _, s := range data.Standings {
		if r.y+rowHeight > pdfBottom {
			r.page()
			r.header(data.T("Siegerehrung", "Awards")+" · "+data.T("Fortsetzung", "continued"), data.T("Siegerpodest und Rangliste", "Podium and ranking"))
			r.tableHead(cols)
		}
		r.medal(pdfLeft+3.6, r.y+rowHeight/2, 1.6, s.Rank, false)
		cells := []pdfCell{{fmt.Sprint(s.Rank), pdf.Regular, pdfInk}, {s.Name, pdf.Regular, pdfInk}, {fmt.Sprint(s.Hits), pdf.Regular, pdfInk}, {s.HitTime, pdf.Regular, pdfInk},
			{s.AllTime, pdf.Regular, pdfInk}, {fmt.Sprint(s.Base), pdf.Regular, pdfInk}, {fmt.Sprint(s.Bonus), pdf.Regular, pdfInk}, {fmt.Sprint(s.Points), pdf.Bold, pdfInk}}
		r.tableRow(cols, cells, 8.5)
	}
	note := d.Wrap(pdf.Regular, 8.5, pdfWidth, data.T("Für die Rangfolge zählt bei gleicher Treffer- und Punktzahl nur die Zeit richtiger Tipps.", "When hits and points are equal, only correct-guess time affects ranking."))
	if r.y+3+float64(len(note))*4 > pdfBottom {
		r.page()
	}
	for _, l := range note {
		d.Text(pdfLeft, r.y+6.5, pdf.Regular, 8.5, pdfMuted, l)
		r.y += 4
	}
}

// podium draws the three steps, the winners standing on platforms of different height.
func (r *reportPDF) podium() {
	d, data := r.d, r.data
	n := len(data.Podium)
	if n == 0 {
		return
	}
	const gap = 4.0
	stepW := min(60.0, (pdfWidth-gap*float64(n-1))/float64(n))
	platform := map[int]float64{1: 38, 2: 30, 3: 22}
	type block struct{ names, detail []string }
	type step struct {
		place              reportPlace
		blocks             []block
		content, box, full float64
	}
	steps, tallest := make([]step, n), 0.0
	for i, place := range data.Podium {
		s := step{place: place}
		for _, p := range place.People {
			s.blocks = append(s.blocks, block{names: d.Wrap(pdf.Bold, 11, stepW-6, p.Name), detail: []string{p.Detail}})
		}
		if len(s.blocks) == 0 {
			s.blocks = []block{{detail: d.Wrap(pdf.Regular, 8.5, stepW-6, data.T("Rang entfällt bei Gleichstand", "Place omitted due to a tie"))}}
		}
		for _, b := range s.blocks {
			s.content += float64(len(b.names))*5 + float64(len(b.detail))*4 + 2
		}
		s.box = max(22, s.content+4)
		s.full = s.box + platform[place.Rank]
		steps[i], tallest = s, max(tallest, s.full)
	}
	x := (pdf.PageWidth - stepW*float64(n) - gap*float64(n-1)) / 2
	for _, s := range steps {
		top := r.y + tallest - s.full
		d.RoundRect(x, top, stepW, s.box, [4]float64{3, 3, 0, 0}, nil, &pdfLine, .25)
		cy := top + (s.box-s.content+2)/2
		for _, b := range s.blocks {
			for _, l := range b.names {
				d.TextCenter(x+stepW/2, cy+3.8, pdf.Bold, 11, pdfInk, l)
				cy += 5
			}
			for _, l := range b.detail {
				d.TextCenter(x+stepW/2, cy+3, pdf.Regular, 8.5, pdfGray, l)
				cy += 4
			}
			cy += 2
		}
		pTop, pH := top+s.box, platform[s.place.Rank]
		d.RoundRect(x, pTop, stepW, pH, [4]float64{0, 0, 2, 2}, &pdfBlueBg, &pdfBlue, .25)
		gy := pTop + (pH-15)/2
		r.medal(x+stepW/2, gy+4, 4, s.place.Rank, true)
		d.TextCenter(x+stepW/2, gy+14, pdf.Bold, 16, pdfBlue, fmt.Sprintf("#%d", s.place.Rank))
		x += stepW + gap
	}
	r.y += tallest + 8
}

// reportPDF serves the final report as a PDF file: the same content as the HTML
// report, but rendered here, so no browser adds headers, footers or a bloated image copy.
func (s *Server) reportPDF(w http.ResponseWriter, r *http.Request) error {
	now := time.Now()
	// Preparing many large pictures can take longer than the default write timeout allows.
	_ = http.NewResponseController(w).SetWriteDeadline(now.Add(3 * time.Minute))
	data, shortID, err := s.reportInput(r, now)
	if err != nil {
		return err
	}
	body := data.pdf(now)
	h := w.Header()
	h.Set("Content-Type", "application/pdf")
	h.Set("Content-Length", fmt.Sprint(len(body)))
	h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="quiz-%s-bericht.pdf"`, strings.ToLower(shortID)))
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	if _, err := w.Write(body); err != nil {
		s.log.Error("write report pdf", "error", err)
	}
	return nil
}
