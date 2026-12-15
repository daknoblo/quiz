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

// reportImageSize bounds the embedded pictures, so a report of a full quiz stays a few megabytes.
const reportImageSize = 1600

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
	Image        template.URL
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

// embedPicture re-encodes an original as a bounded JPEG data URI. Originals carry no stickers.
func embedPicture(path string) (template.URL, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	src, _, err := image.Decode(f)
	if err != nil {
		return "", err
	}
	b := src.Bounds()
	if longest := max(b.Dx(), b.Dy()); longest > reportImageSize {
		scale := float64(reportImageSize) / float64(longest)
		dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(b.Dx())*scale)), max(1, int(float64(b.Dy())*scale))))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
		src = dst
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 85}); err != nil {
		return "", err
	}
	return template.URL("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())), nil
}

func (s *Server) embedPictures(dir string, rounds []reportRound) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i := range rounds {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			uri, err := embedPicture(filepath.Join(dir, rounds[i].file))
			if err != nil {
				s.log.Error("embed report picture", "error", err, "round", rounds[i].No)
				rounds[i].ImageMissing = true
				return
			}
			rounds[i].Image = uri
		}()
	}
	wg.Wait()
}

// report serves the final report: print-optimized HTML with the original pictures
// embedded, so it works as a browser print view, as a download and over the API alike.
// The pictures are unmasked, hence admin or API token only and never cached.
func (s *Server) report(w http.ResponseWriter, r *http.Request) error {
	if !s.adminAccess(r) {
		return problem(401, "Anmeldung erforderlich / authentication required")
	}
	q, err := s.snapshot(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	if q.Phase != "finished" {
		return problem(409, "Bericht erst nach Quizende / report available after the quiz has finished")
	}
	lang := "de"
	if cookieValue(r, "quiz_language") == "en" {
		lang = "en"
	}
	download := r.URL.Query().Get("download") != ""
	data, err := q.reportData(lang, time.Now())
	if err != nil {
		return err
	}
	data.Interactive = !download
	dir, shortID := s.imageDir(q.ID), q.ShortID
	s.unlock(r)
	s.embedPictures(dir, data.Rounds)
	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, data); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; object-src 'none'")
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
