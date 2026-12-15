package quiz

import (
	"bytes"
	"encoding/base64"
	"html"
	"image/jpeg"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

func (f *fixture) reportResponse(client *http.Client, path string, headers map[string]string) (*http.Response, string) {
	f.t.Helper()
	req, err := http.NewRequest("GET", f.http.URL+path, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		f.t.Fatal(err)
	}
	return resp, string(body)
}

// reportFixture plays three pictures: 1 resolved, 2 skipped, 3 resolved, with four participants.
func reportFixture(t *testing.T) (*fixture, *http.Client) {
	t.Helper()
	f := newFixture(t)
	persons := f.quiz.Persons
	f.upload(persons[0], "Sommer am See")
	f.upload(persons[1], "<b>Fett</b> & frech")
	f.upload(persons[2], "")
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/images/"+f.quiz.Images[0].ID+"/stickers",
		map[string]any{"stickers": []Sticker{{Kind: "smile", X: .5, Y: .5, Size: .7}}}, 200, &f.quiz)
	players := map[string]*http.Client{}
	for _, name := range []string{"Player A", "Player B", "Player C", "Player D"} {
		players[name] = f.openAndJoin(name)
	}
	ids := map[string]string{}
	for name, client := range players {
		ids[name] = f.state(client).OwnID
	}
	f.control("start")
	answers := func(round int, list ...Answer) {
		f.editQuiz(func(q *Quiz) { q.Rounds[round].Answers = list })
	}
	var q Quiz
	f.api("GET", "/quizzes/"+f.quiz.ID, nil, 200, &q)
	right := func(i int) string { return q.Images[i].PersonID }
	wrong := func(i int) string {
		for _, p := range q.Persons {
			if p.ID != right(i) {
				return p.ID
			}
		}
		return ""
	}
	answers(0, Answer{PlayerID: ids["Player A"], PersonID: right(0), Elapsed: 1500}, Answer{PlayerID: ids["Player B"], PersonID: right(0), Elapsed: 4200},
		Answer{PlayerID: ids["Player C"], PersonID: wrong(0), Elapsed: 900})
	f.control("reveal")
	f.control("next")
	answers(1, Answer{PlayerID: ids["Player A"], PersonID: right(1), Elapsed: 2000})
	f.control("skip")
	f.control("next")
	answers(2, Answer{PlayerID: ids["Player A"], PersonID: wrong(2), Elapsed: 700}, Answer{PlayerID: ids["Player B"], PersonID: right(2), Elapsed: 61000})
	f.control("reveal")
	return f, players["Player A"]
}

func TestReportRequiresAdminAndFinishedQuiz(t *testing.T) {
	f, player := reportFixture(t)
	token := map[string]string{"Authorization": "Bearer " + f.app.config.APIToken}
	apiPath, adminPath := "/api/v1/quizzes/"+f.quiz.ID+"/report", "/admin/api/quizzes/"+f.quiz.ID+"/report"
	f.request(f.admin, "GET", apiPath, nil, token, 409)
	f.control("next")
	for _, denied := range []struct {
		client  *http.Client
		path    string
		headers map[string]string
	}{
		{testClient(t), apiPath, nil}, {testClient(t), apiPath, map[string]string{"Authorization": "Bearer wrong"}},
		{player, apiPath, nil}, {player, adminPath, nil}, {testClient(t), adminPath, nil},
		{player, "/moderate/" + f.quiz.ID + "/report", nil}, {player, "/public/quizzes/" + f.quiz.ID + "/report", nil},
	} {
		resp, body := f.reportResponse(denied.client, denied.path, denied.headers)
		if resp.StatusCode != 401 && resp.StatusCode != 404 || strings.Contains(body, "Sommer am See") || strings.Contains(body, "data:image") {
			t.Fatalf("%s: status %d leaked %.60s", denied.path, resp.StatusCode, body)
		}
	}
	resp, body := f.reportResponse(f.admin, apiPath, token)
	if resp.StatusCode != 200 || !strings.Contains(body, "Sommer am See") {
		t.Fatalf("token access: %d", resp.StatusCode)
	}
	loginAdmin(f)
	resp, _ = f.reportResponse(f.admin, adminPath, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("session access: %d", resp.StatusCode)
	}
	f.request(player, "GET", "/play/"+f.quiz.ID, nil, nil, 200)
	for _, page := range []string{"/play/" + f.quiz.ID, "/assets/app.js"} {
		raw := f.request(player, "GET", page, nil, nil, 200)
		if bytes.Contains(raw, []byte("download-report")) && page == "/play/"+f.quiz.ID {
			t.Fatal("participants must not get the report button")
		}
	}
}

func TestReportContainsEveryPictureGuessAndTheRanking(t *testing.T) {
	f, _ := reportFixture(t)
	f.control("next")
	token := map[string]string{"Authorization": "Bearer " + f.app.config.APIToken}
	resp, body := f.reportResponse(f.admin, "/api/v1/quizzes/"+f.quiz.ID+"/report", token)
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("status %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	csp := resp.Header.Get("Content-Security-Policy")
	if !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") || strings.Contains(csp, "script-src") || !strings.Contains(csp, "img-src data:") ||
		strings.Contains(csp, "unsafe-eval") || strings.Contains(csp, "connect-src") || strings.Contains(csp, "frame-ancestors 'none'") == false {
		t.Fatalf("headers: %v", resp.Header)
	}
	for _, want := range []string{"Team Quiz", "Vertraulich – enthält Originalfotos", "Abschlussbericht", "Datum", "Teilnehmer", "Bilder",
		"Sommer am See", "&lt;b&gt;Fett&lt;/b&gt; &amp; frech", "Runde übersprungen – nicht gewertet", "Kein Tipp", "Richtig", "Falsch",
		"1 von 4", "Siegerpodest und Rangliste", "Trefferzeit", "Zeit aller Tipps", "Basispunkte", "Zeitbonus", "Gesamtpunkte", "data:image/svg&#43;xml;base64,"} {
		if !strings.Contains(body, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	for _, name := range append([]string{"Player A", "Player B", "Player C", "Player D"}, f.quiz.Persons[0].Name, f.quiz.Persons[1].Name, f.quiz.Persons[2].Name) {
		if !strings.Contains(body, name) {
			t.Errorf("report lacks %q", name)
		}
	}
	if strings.Contains(body, "<b>Fett</b>") || strings.Contains(body, "http://") || strings.Contains(body, "https://") {
		t.Fatal("report must escape texts and reference nothing external")
	}
	sections := strings.Split(body, `<section class="sheet round">`)
	if len(sections) != 4 || strings.Count(body, `<section class="sheet`) != 5 {
		t.Fatalf("expected a cover, one page per picture and the awards, got %d sections", strings.Count(body, `<section class="sheet`))
	}
	third := sections[3]
	order := []int{strings.Index(third, "Player B"), strings.Index(third, "Player A"), strings.Index(third, "Player C"), strings.Index(third, "Player D")}
	if order[0] < 0 || order[0] >= order[1] || order[1] >= order[2] || order[2] >= order[3] {
		t.Fatalf("correct guesses first, then wrong ones, then no guess: %v", order)
	}
	first := sections[1]
	if !strings.Contains(first, "1,5 s") || !strings.Contains(first, "4,2 s") || !strings.Contains(first, "0,9 s") || strings.Count(first, `class="correct"`) != 2 ||
		strings.Index(first, "Player A") > strings.Index(first, "Player B") || strings.Index(first, "Player B") > strings.Index(first, "Player C") {
		t.Fatalf("first page: %s", first)
	}
	if strings.Contains(sections[2], `class="correct"`) || !strings.Contains(sections[2], `class="skipped"`) || !strings.Contains(sections[2], "Runde übersprungen") {
		t.Fatal("a skipped round must be marked and not judged")
	}
	if strings.Contains(sections[2], "von 4</strong> richtig") {
		t.Fatal("a skipped round has no score line")
	}
	awards := sections[3][strings.Index(sections[3], `<section class="sheet finale">`):]
	if !strings.Contains(awards, "#1") || !strings.Contains(awards, "#3") || !strings.Contains(awards, "Player B") || strings.Count(awards, "<tr>") != 5 {
		t.Fatalf("podium and complete ranking expected: %s", awards)
	}
	for _, row := range []string{
		`<td>Player B</td><td class="num">2</td><td class="num">65,2 s</td><td class="num">65,2 s</td><td class="num">2000</td><td class="num">465</td><td class="num"><strong>2465</strong></td>`,
		`<td>Player A</td><td class="num">1</td><td class="num">1,5 s</td><td class="num">4,2 s</td><td class="num">1000</td><td class="num">488</td><td class="num"><strong>1488</strong></td>`,
		`<td>Player D</td><td class="num">0</td><td class="num">—</td><td class="num">—</td><td class="num">0</td><td class="num">0</td>`,
	} {
		if !strings.Contains(awards, row) {
			t.Errorf("ranking lacks %s", row)
		}
	}

	// Originals are embedded without stickers, as bounded JPEG.
	m := regexp.MustCompile(`data:image/jpeg;base64,((?:[A-Za-z0-9/=]|&#43;)+)`).FindStringSubmatch(first)
	if m == nil {
		t.Fatal("original picture not embedded")
	}
	raw, err := base64.StdEncoding.DecodeString(html.UnescapeString(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(50, 40).RGBA()
	if abs(int(r>>8)-100) > 12 || abs(int(g>>8)-120) > 12 || abs(int(b>>8)-100) > 12 {
		t.Fatalf("the embedded picture shows the sticker, not the original: %d %d %d", r>>8, g>>8, b>>8)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestReportDownloadAndLanguage(t *testing.T) {
	f, _ := reportFixture(t)
	f.control("next")
	token := map[string]string{"Authorization": "Bearer " + f.app.config.APIToken}
	path := "/api/v1/quizzes/" + f.quiz.ID + "/report"
	resp, view := f.reportResponse(f.admin, path, token)
	if resp.Header.Get("Content-Disposition") != "" || !strings.Contains(view, `href="report.pdf"`) || !strings.Contains(view, `?download=1`) || strings.Contains(view, "<script") {
		t.Fatal("the browser view offers the PDF and the HTML download, and needs no script")
	}
	resp, file := f.reportResponse(f.admin, path+"?download=1", token)
	if !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment; filename=\"quiz-") || strings.Contains(file, "<script") || strings.Contains(file, "report.pdf") ||
		!strings.Contains(file, "data:image/jpeg;base64,") || !strings.Contains(file, "<style>") {
		t.Fatalf("download must be a standalone file: %s", resp.Header.Get("Content-Disposition"))
	}
	_, english := f.reportResponse(f.admin, path, map[string]string{"Authorization": token["Authorization"], "Cookie": "quiz_language=en"})
	for _, want := range []string{"Final report", "Confidential – contains original photos", "1.5 s", "No guess", "Podium and ranking"} {
		if !strings.Contains(english, want) {
			t.Errorf("English report lacks %q", want)
		}
	}
}

func TestReportOfAnEndedQuizWithoutAllPicturesOrRounds(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	f.upload(f.quiz.Persons[1], "")
	f.openAndJoin("Solo")
	f.control("stop")
	_, empty := f.reportResponse(f.admin, "/api/v1/quizzes/"+f.quiz.ID+"/report", map[string]string{"Authorization": "Bearer " + f.app.config.APIToken})
	if !strings.Contains(empty, "Solo") || strings.Contains(empty, `<section class="sheet round">`) || !strings.Contains(empty, "0 von 2 gespielt") {
		t.Fatalf("report without rounds: %.400s", empty)
	}
}
