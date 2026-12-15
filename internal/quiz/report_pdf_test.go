package quiz

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"math/rand/v2"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/daknoblo/quiz/internal/pdf/pdftest"
	xdraw "golang.org/x/image/draw"
)

func reportPDFPath(f *fixture) string { return "/api/v1/quizzes/" + f.quiz.ID + "/report.pdf" }

func TestReportPDFRequiresAdminAndFinishedQuiz(t *testing.T) {
	f, player := reportFixture(t)
	token := map[string]string{"Authorization": "Bearer " + f.app.config.APIToken}
	adminPath := "/admin/api/quizzes/" + f.quiz.ID + "/report.pdf"
	f.request(f.admin, "GET", reportPDFPath(f), nil, token, 409)
	f.control("next")
	for _, denied := range []struct {
		client  *http.Client
		path    string
		headers map[string]string
	}{
		{testClient(t), reportPDFPath(f), nil}, {testClient(t), reportPDFPath(f), map[string]string{"Authorization": "Bearer wrong"}},
		{player, reportPDFPath(f), nil}, {player, adminPath, nil}, {testClient(t), adminPath, nil},
		{player, "/moderate/" + f.quiz.ID + "/report.pdf", nil}, {player, "/public/quizzes/" + f.quiz.ID + "/report.pdf", nil},
	} {
		resp, body := f.reportResponse(denied.client, denied.path, denied.headers)
		if resp.StatusCode != 401 && resp.StatusCode != 404 || strings.HasPrefix(body, "%PDF") || strings.Contains(body, "Sommer am See") {
			t.Fatalf("%s: status %d leaked %.60s", denied.path, resp.StatusCode, body)
		}
	}
	resp, body := f.reportResponse(f.admin, reportPDFPath(f), token)
	if resp.StatusCode != 200 || !strings.HasPrefix(body, "%PDF-") || resp.Header.Get("Content-Type") != "application/pdf" {
		t.Fatalf("token access: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") || !strings.HasPrefix(resp.Header.Get("Content-Disposition"), `attachment; filename="quiz-`) ||
		!strings.HasSuffix(resp.Header.Get("Content-Disposition"), `-bericht.pdf"`) || !strings.Contains(resp.Header.Get("X-Robots-Tag"), "noindex") {
		t.Fatalf("headers: %v", resp.Header)
	}
	loginAdmin(f)
	if resp, _ = f.reportResponse(f.admin, adminPath, nil); resp.StatusCode != 200 {
		t.Fatalf("session access: %d", resp.StatusCode)
	}
}

func TestReportPDFHasOwnFooterAndNothingFromTheBrowser(t *testing.T) {
	f, _ := reportFixture(t)
	f.control("next")
	token := map[string]string{"Authorization": "Bearer " + f.app.config.APIToken}
	_, body := f.reportResponse(f.admin, reportPDFPath(f), token)
	pages, err := pdftest.Pages([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 5 {
		t.Fatalf("expected a cover, one page per picture and the awards, got %d pages", len(pages))
	}
	for i, page := range pages {
		footer := fmt.Sprintf("Seite %d von 5", i+1)
		if !strings.HasSuffix(page, footer) || strings.Count(page, "Seite ") != 1 || !strings.Contains(page, "Vertraulich – enthält Originalfotos") {
			t.Errorf("page %d lacks its footer %q: %.80q", i+1, footer, page[max(0, len(page)-120):])
		}
		for _, foreign := range []string{"http", "://", "www.", "localhost", "127.0.0.1", "/api/", "/admin", f.quiz.ID} {
			if strings.Contains(page, foreign) {
				t.Errorf("page %d contains %q", i+1, foreign)
			}
		}
	}
	if !strings.Contains(body, "/DisplayDocTitle true") || strings.Contains(strings.ToLower(body), "/uri") || strings.Contains(body, "/Annots") {
		t.Fatal("no links or annotations expected")
	}
	all := strings.Join(pages, "\n")
	for _, want := range []string{"Team Quiz", "ABSCHLUSSBERICHT", "DATUM", "TEILNEHMER", "Sommer am See", "<b>Fett</b> & frech", "Runde übersprungen – nicht gewertet",
		"Kein Tipp", "Richtig", "Falsch", "1 von 4", "Siegerpodest und Rangliste", "TREFFERZEIT", "ZEIT ALLER TIPPS", "BASISPUNKTE", "ZEITBONUS", "GESAMTPUNKTE",
		"1,5 s", "4,2 s", "65,2 s", "2465", "1488", "#1", "#3"} {
		if !strings.Contains(all, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	for _, name := range append([]string{"Player A", "Player B", "Player C", "Player D"}, f.quiz.Persons[0].Name, f.quiz.Persons[1].Name, f.quiz.Persons[2].Name) {
		if !strings.Contains(all, name) {
			t.Errorf("report lacks %q", name)
		}
	}
	if strings.Contains(pages[2], "von 4 richtig") || strings.Contains(pages[2], "Richtig") || !strings.Contains(pages[2], "Runde übersprungen") {
		t.Fatalf("a skipped round is marked and not judged: %q", pages[2])
	}
	third := pages[3]
	order := []int{strings.Index(third, "Player B"), strings.Index(third, "Player A"), strings.Index(third, "Player C"), strings.Index(third, "Player D")}
	if order[0] < 0 || order[0] >= order[1] || order[1] >= order[2] || order[2] >= order[3] {
		t.Fatalf("correct guesses first, then wrong ones, then no guess: %v", order)
	}

	images, err := pdftest.Images([]byte(body))
	if err != nil || len(images) != 3 {
		t.Fatalf("expected the three originals, got %d: %v", len(images), err)
	}
	img, err := jpeg.Decode(bytes.NewReader(images[0]))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(50, 40).RGBA()
	if abs(int(r>>8)-100) > 12 || abs(int(g>>8)-120) > 12 || abs(int(b>>8)-100) > 12 {
		t.Fatalf("the embedded picture shows the sticker, not the original: %d %d %d", r>>8, g>>8, b>>8)
	}

	_, english := f.reportResponse(f.admin, reportPDFPath(f), map[string]string{"Authorization": token["Authorization"], "Cookie": "quiz_language=en"})
	englishPages, err := pdftest.Pages([]byte(english))
	if err != nil || len(englishPages) != 5 || !strings.HasSuffix(englishPages[2], "Page 3 of 5") || !strings.Contains(strings.Join(englishPages, "\n"), "Podium and ranking") {
		t.Fatalf("English report: %v %q", err, englishPages)
	}
}

// noisyPhoto is a worst case for compression: smooth colors with fine grain everywhere.
func noisyPhoto(t *testing.T, seed uint64, w, h int) []byte {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, seed+1))
	coarse := image.NewRGBA(image.Rect(0, 0, 24, 18))
	for i := 0; i < len(coarse.Pix); i += 4 {
		coarse.Pix[i], coarse.Pix[i+1], coarse.Pix[i+2], coarse.Pix[i+3] = uint8(rng.IntN(256)), uint8(rng.IntN(256)), uint8(rng.IntN(256)), 255
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.BiLinear.Scale(img, img.Bounds(), coarse, coarse.Bounds(), xdraw.Src, nil)
	for i := 0; i < len(img.Pix); i += 4 {
		n := int(rng.Uint32()%41) - 20
		img.Pix[i], img.Pix[i+1], img.Pix[i+2] = clamp8(int(img.Pix[i])+n), clamp8(int(img.Pix[i+1])+n), clamp8(int(img.Pix[i+2])+n)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func clamp8(v int) uint8 { return uint8(min(255, max(0, v))) }

// Noisy photos are the worst case for JPEG. Larger ones change nothing: the report scales
// every picture to at most 1600 px, whatever the stored original (at most 2000 px) looks like.
func TestReportPDFStaysSmallWithManyLargePicturesAndBreaksLongTables(t *testing.T) {
	f := newFixture(t)
	f.admin.Timeout = time.Minute
	names := make([]string, 0, 20)
	for i := range 20 {
		names = append(names, fmt.Sprintf("Person %02d", i))
	}
	f.api("POST", "/quizzes/"+f.quiz.ID+"/persons/bulk", map[string]any{"names": names}, 200, &f.quiz)
	const pictures, participants = 18, 40
	f.uploadData(f.quiz.Persons[0], "", noisyPhoto(t, 1, 1600, 1200))
	// One real upload is enough: the other pictures reuse its stored file.
	f.editQuiz(func(q *Quiz) {
		for i := range participants {
			q.Participants = append(q.Participants, Participant{ID: fmt.Sprintf("p%02d", i), TokenHash: fmt.Sprintf("h%02d", i), Name: fmt.Sprintf("Teilnehmer %02d", i)})
		}
		for i := len(q.Images); i < pictures; i++ {
			clone := q.Images[0]
			clone.ID, clone.PersonID, clone.Order = newID(), q.Persons[i].ID, i
			q.Images = append(q.Images, clone)
		}
		q.Phase, q.Rounds, q.ContentOrder = "finished", nil, nil
		for i, img := range q.Images {
			round := Round{ID: newID(), ImageID: img.ID, Media: newID(), Status: "revealed", Started: int64(1_700_000_000_000 + i*60_000), BonusSeconds: q.BonusSeconds}
			for j, p := range q.Participants {
				round.Answers = append(round.Answers, Answer{PlayerID: p.ID, PersonID: q.Persons[(i+j)%len(q.Persons)].ID, Elapsed: int64(1000 + j*173 + i*31)})
			}
			q.Rounds = append(q.Rounds, round)
			q.ContentOrder = append(q.ContentOrder, img.ID)
		}
	})
	token := map[string]string{"Authorization": "Bearer " + f.app.config.APIToken}
	start := time.Now()
	resp, body := f.reportResponse(f.admin, reportPDFPath(f), token)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	t.Logf("%d pictures, %d participants: %.2f MB in %s", pictures, participants, float64(len(body))/1e6, time.Since(start).Round(time.Millisecond))
	if len(body) >= 10_000_000 {
		t.Fatalf("report is %d bytes, the goal is below 10 MB", len(body))
	}
	pages, err := pdftest.Pages([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	continued := 0
	for i, page := range pages {
		if !strings.HasSuffix(page, fmt.Sprintf("Seite %d von %d", i+1, len(pages))) {
			t.Fatalf("page %d lacks its counter", i+1)
		}
		if strings.Contains(page, "FORTSETZUNG") {
			continued++
			if !strings.Contains(page, "TEILNEHMER") {
				t.Fatalf("a continued table repeats its header: %q", page)
			}
		}
	}
	if continued < pictures || len(pages) < 2*pictures {
		t.Fatalf("%d participants do not fit on one page per picture: %d pages, %d continued", participants, len(pages), continued)
	}
	images, err := pdftest.Images([]byte(body))
	if err != nil || len(images) != pictures {
		t.Fatalf("expected %d pictures, got %d: %v", pictures, len(images), err)
	}
	for _, raw := range images {
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
		if err != nil || max(cfg.Width, cfg.Height) > reportImageSize || max(cfg.Width, cfg.Height) < 640 {
			t.Fatalf("picture %dx%d: %v", cfg.Width, cfg.Height, err)
		}
	}
}
