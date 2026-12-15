package quiz

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"image"
	"image/draw"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/daknoblo/quiz/internal/web"
	xdraw "golang.org/x/image/draw"
)

//go:embed report.html.tmpl
var reportSource string

//go:embed report.css
var reportCSS string

var reportTemplate = template.Must(template.New("report").Parse(reportSource))

// The pictures of a report are limited so that even a full quiz stays far below 10 MB.
const (
	reportBoxWidth, reportBoxHeight = 186.0, 80.0 // printed size limit of a picture in millimetres
	reportDPI                       = 400.0       // resolution at the printed size
	reportImageSize                 = 1600        // longest edge in pixels
	reportMinEdge                   = 640
	reportImageBudget               = 7 << 20 // all pictures together
	reportMinPicture                = 150 << 10
	reportMaxPicture                = 900 << 10
)

type reportRow struct {
	Name, Guess, Result, Class, Time string
	Points                           int
}

type reportRound struct {
	No           int
	Name, Text   string
	Skipped      bool
	Correct      int
	Total        int
	Rows         []reportRow
	Picture      reportPicture
	ImageMissing bool
	file         string
}

type reportPerson struct {
	Name   string
	Detail string
}

type reportPlace struct {
	Rank   int
	People []reportPerson
	Medal  template.URL
}

type reportStanding struct {
	Rank                int
	Name                string
	Hits                int
	HitTime, AllTime    string
	Base, Bonus, Points int
	Medal               template.URL
}

type reportData struct {
	Lang         string
	Title        string
	Date         string
	Generated    string
	Participants int
	Played       int
	Images       int
	Rounds       []reportRound
	Podium       []reportPlace
	Standings    []reportStanding
	CSS          template.CSS
	Interactive  bool
}

// T picks the German or English text of the report language.
func (d reportData) T(de, en string) string { return pick(d.Lang, de, en) }

func reportTime(ms int64, lang string) string {
	text := fmt.Sprintf("%.1f s", float64(ms)/1000)
	if lang != "en" {
		text = strings.Replace(text, ".", ",", 1)
	}
	return text
}

func medalURI(rank int) template.URL {
	if rank < 1 || rank > 3 {
		return ""
	}
	raw, err := web.Assets.ReadFile(fmt.Sprintf("assets/medal-%d.svg", rank))
	if err != nil {
		return ""
	}
	return template.URL("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(raw))
}

// reportRows lists every participant's guess for one round: correct before incorrect,
// then by time; missing guesses come last. Skipped rounds are not scored, so nothing is judged.
func (q *Quiz) reportRows(r Round, lang string) []reportRow {
	type entry struct {
		row   reportRow
		group int
		time  int64
	}
	t := func(de, en string) string { return pick(lang, de, en) }
	entries := make([]entry, 0, len(q.Participants))
	for _, p := range q.Participants {
		e := entry{row: reportRow{Name: p.Name, Guess: "—", Result: t("Kein Tipp", "No guess"), Class: "none", Time: "—"}, group: 2}
		for _, a := range r.Answers {
			if a.PlayerID != p.ID {
				continue
			}
			e.time, e.row.Time, e.group = a.Elapsed, reportTime(a.Elapsed, lang), 0
			if person := q.person(a.PersonID); person != nil {
				e.row.Guess = person.Name
			}
			e.row.Points = q.answerPoints(r, a)
			switch {
			case r.Status != "revealed":
				e.row.Result, e.row.Class = "—", "skipped"
			case e.row.Points > 0:
				e.row.Result, e.row.Class = t("Richtig", "Correct"), "correct"
			default:
				e.row.Result, e.row.Class, e.group = t("Falsch", "Incorrect"), "wrong", 1
			}
		}
		entries = append(entries, e)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.group != b.group {
			return a.group < b.group
		}
		if a.group < 2 && a.time != b.time {
			return a.time < b.time
		}
		return nameKey(a.row.Name) < nameKey(b.row.Name)
	})
	rows := make([]reportRow, len(entries))
	for i, e := range entries {
		rows[i] = e.row
	}
	return rows
}

// reportData collects the report from the stored state. It needs the server lock
// and touches no files; pictures are embedded afterwards.
func (q *Quiz) reportData(lang string, now time.Time) (reportData, error) {
	d := reportData{Lang: lang, Title: q.Title, Participants: len(q.Participants), Played: len(q.Rounds), Images: len(q.Images),
		CSS: template.CSS(reportCSS), Generated: reportStamp(now, lang), Date: reportDate(now, lang)}
	if len(q.Rounds) > 0 {
		d.Date = reportDate(time.UnixMilli(q.Rounds[0].Started), lang)
	}
	for i, r := range q.Rounds {
		p := q.photo(r.ImageID)
		if p == nil || q.person(p.PersonID) == nil {
			return d, problem(500, "Ungültige Bildzuordnung / invalid image assignment")
		}
		round := reportRound{No: i + 1, Name: q.person(p.PersonID).Name, Text: p.Text, Skipped: r.Status != "revealed",
			Total: len(q.Participants), Rows: q.reportRows(r, lang), file: p.Original}
		for _, row := range round.Rows {
			if row.Class == "correct" {
				round.Correct++
			}
		}
		d.Rounds = append(d.Rounds, round)
	}
	standings := q.standings()
	for _, s := range standings {
		d.Standings = append(d.Standings, reportStanding{Rank: s.Rank, Name: s.Name, Hits: s.Hits,
			HitTime: dash(s.Hits > 0, reportTime(s.Time, lang)), AllTime: dash(s.Attempts > 0, reportTime(s.TotalTime, lang)),
			Base: s.BasePoints, Bonus: s.BonusPoints, Points: s.Points, Medal: medalURI(s.Rank)})
	}
	ranks := []int{}
	switch {
	case len(standings) >= 3:
		ranks = []int{2, 1, 3}
	case len(standings) == 2:
		ranks = []int{2, 1}
	case len(standings) == 1:
		ranks = []int{1}
	}
	for _, rank := range ranks {
		place := reportPlace{Rank: rank, Medal: medalURI(rank)}
		for _, s := range standings {
			if s.Rank == rank {
				place.People = append(place.People, reportPerson{Name: s.Name,
					Detail: fmt.Sprintf("%d %s · %d %s", s.Points, pick(lang, "Punkte", "points"), s.Hits, pick(lang, "Treffer", "hits"))})
			}
		}
		d.Podium = append(d.Podium, place)
	}
	return d, nil
}

func pick(lang, de, en string) string {
	if lang == "en" {
		return en
	}
	return de
}

func dash(ok bool, text string) string {
	if ok {
		return text
	}
	return "—"
}

func reportDate(t time.Time, lang string) string {
	if lang == "en" {
		return t.Format("2006-01-02")
	}
	return t.Format("02.01.2006")
}

func reportStamp(t time.Time, lang string) string {
	if lang == "en" {
		return t.Format("2006-01-02 15:04")
	}
	return t.Format("02.01.2006 15:04")
}

// reportPicture is an original re-encoded for the report: a bounded baseline JPEG.
type reportPicture struct {
	JPEG []byte
	W, H int
}

// URI embeds the picture into the HTML report.
func (p reportPicture) URI() template.URL {
	return template.URL("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(p.JPEG))
}

// fitBox is the size in millimetres of a w×h picture scaled to fit into the box.
func fitBox(w, h int, boxW, boxH float64) (float64, float64) {
	scale := min(boxW/float64(w), boxH/float64(h))
	return float64(w) * scale, float64(h) * scale
}

func encodeJPEG(src image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func scaleTo(src image.Image, w, h int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, max(1, w), max(1, h)))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}

// loadPicture re-encodes an original (they carry no stickers) as JPEG. It is scaled to
// reportDPI at its printed size on the page, never beyond reportImageSize pixels, and
// recompressed with falling quality and then size until it fits the byte budget.
func loadPicture(path string, budget int) (reportPicture, error) {
	f, err := os.Open(path)
	if err != nil {
		return reportPicture{}, err
	}
	defer func() { _ = f.Close() }()
	src, _, err := image.Decode(f)
	if err != nil {
		return reportPicture{}, err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	boxW, boxH := fitBox(w, h, reportBoxWidth, reportBoxHeight)
	scale := min(1, float64(reportImageSize)/float64(max(w, h)), max(boxW, boxH)/25.4*reportDPI/float64(max(w, h)))
	for {
		tw, th := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
		img := src
		if tw != w || th != h {
			img = scaleTo(src, tw, th)
		}
		for _, quality := range []int{85, 78, 70, 62} {
			data, err := encodeJPEG(img, quality)
			if err != nil {
				return reportPicture{}, err
			}
			if len(data) <= budget || (quality == 62 && max(tw, th) <= reportMinEdge) {
				return reportPicture{JPEG: data, W: tw, H: th}, nil
			}
		}
		scale *= .8
	}
}

// embedPictures prepares the originals of all rounds, a few at a time, for a total of
// about reportImageBudget bytes.
func (s *Server) embedPictures(dir string, rounds []reportRound) {
	budget := max(reportMinPicture, min(reportMaxPicture, reportImageBudget/max(1, len(rounds))))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 3)
	for i := range rounds {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			pic, err := loadPicture(filepath.Join(dir, rounds[i].file), budget)
			if err != nil {
				s.log.Error("embed report picture", "error", err, "round", rounds[i].No)
				rounds[i].ImageMissing = true
				return
			}
			rounds[i].Picture = pic
		}()
	}
	wg.Wait()
}

// reportInput checks access and collects what both report formats are made of. It
// releases the server lock, so the pictures are loaded without holding it.
func (s *Server) reportInput(r *http.Request, now time.Time) (data reportData, shortID string, err error) {
	if !s.adminAccess(r) {
		return data, "", problem(401, "Anmeldung erforderlich / authentication required")
	}
	q, err := s.snapshot(r.PathValue("quiz"))
	if err != nil {
		return data, "", err
	}
	if q.Phase != "finished" {
		return data, "", problem(409, "Bericht erst nach Quizende / report available after the quiz has finished")
	}
	lang := "de"
	if cookieValue(r, "quiz_language") == "en" {
		lang = "en"
	}
	if data, err = q.reportData(lang, now); err != nil {
		return data, "", err
	}
	dir := s.imageDir(q.ID)
	shortID = q.ShortID
	s.unlock(r)
	s.embedPictures(dir, data.Rounds)
	return data, shortID, nil
}

// report serves the final report as HTML with the original pictures embedded, for the
// browser and as a download. The pictures are unmasked, hence admin or API token only
// and never cached. report.pdf is the print-ready version of the same content.
func (s *Server) report(w http.ResponseWriter, r *http.Request) error {
	download := r.URL.Query().Get("download") != ""
	data, shortID, err := s.reportInput(r, time.Now())
	if err != nil {
		return err
	}
	data.Interactive = !download
	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, data); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; object-src 'none'")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	if download {
		h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="quiz-%s-bericht.html"`, strings.ToLower(shortID)))
	}
	if _, err := w.Write(buf.Bytes()); err != nil {
		s.log.Error("write report", "error", err)
	}
	return nil
}
