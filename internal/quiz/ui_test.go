package quiz

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func TestModerationControlsAreIconButtonsWithLabels(t *testing.T) {
	f := newFixture(t)
	loginAdmin(f)
	page := string(f.request(f.admin, "GET", "/moderate/"+f.quiz.ID, nil, nil, 200))
	section := page[strings.Index(page, `class="card controls"`):strings.Index(page, `id="quiz-overview"`)]
	for _, action := range []string{"start", "back", "reveal", "next", "stop", "restart", "reset"} {
		button := regexp.MustCompile(`<button data-control="` + action + `"[^>]*>.*?</button>`).FindString(section)
		if !strings.Contains(button, "<svg") || !strings.Contains(button, `title="`) || !strings.Contains(button, `aria-label="`) {
			t.Errorf("control %s lacks icon, title or aria-label: %q", action, button)
		}
	}
	if toggle := regexp.MustCompile(`<button id="toggle-original"[^>]*>.*?</button>`).FindString(section); !strings.Contains(toggle, "<svg") || !strings.Contains(toggle, `aria-label="`) {
		t.Errorf("original toggle lacks icon or label: %q", toggle)
	}
	if strings.Count(section, "<div class=\"control-row\">") != 1 || strings.Contains(section, "style=") || strings.Contains(section, "<script") {
		t.Fatal("controls must be a single row without inline style or script (CSP)")
	}
	if !strings.Contains(section, `control-btn danger`) || !strings.Contains(section, `control-danger`) {
		t.Fatal("destructive actions are not grouped")
	}
	if strings.Contains(section, `data-control="skip"`) {
		t.Fatal("skipping is the job of the next-picture button")
	}
}

func TestModerationControlsAreArrangedLeftCenterRight(t *testing.T) {
	f := newFixture(t)
	loginAdmin(f)
	page := string(f.request(f.admin, "GET", "/moderate/"+f.quiz.ID, nil, nil, 200))
	section := page[strings.Index(page, `class="card controls"`):strings.Index(page, `id="quiz-overview"`)]
	at := func(marker string) int {
		i := strings.Index(section, marker)
		if i < 0 {
			t.Fatalf("controls lack %s", marker)
		}
		return i
	}
	start, nav, danger := at(`control-start`), at(`control-nav`), at(`control-danger`)
	order := []int{start, at(`data-control="start"`), nav, at(`data-control="back"`), at(`data-control="reveal"`), at(`id="toggle-original"`),
		at(`data-control="next"`), danger, at(`data-control="stop"`), at(`data-control="restart"`), at(`data-control="reset"`)}
	for i := 1; i < len(order); i++ {
		if order[i-1] >= order[i] {
			t.Fatalf("expected start | back, reveal, original, next | stop, restart, reset, got positions %v", order)
		}
	}
	for _, label := range []string{"Zurück", "Nächstes Bild", "Auflösen", "Original anzeigen"} {
		if !strings.Contains(section, `aria-label="`+label+`"`) || !strings.Contains(section, `title="`+label+`"`) {
			t.Errorf("%s lacks tooltip or aria-label", label)
		}
	}
	if !strings.Contains(page, `id="download-report"`) || !strings.Contains(page, "PDF herunterladen") {
		t.Fatal("the moderator needs the report button in the awards")
	}
	css := string(f.request(f.admin, "GET", "/assets/app.css", nil, nil, 200))
	for _, want := range []string{"grid-template-columns: minmax(max-content, 1fr) auto minmax(max-content, 1fr)", ".control-nav .label"} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %q", want)
		}
	}
	script := string(f.request(f.admin, "GET", "/assets/app.js", nil, nil, 200))
	for _, want := range []string{"Runde ohne Auflösung überspringen?", `"advance" : b.dataset.control`} {
		if !strings.Contains(script, want) {
			t.Errorf("app.js lacks %q", want)
		}
	}
}

func TestMedalsAreLocalSVGsForPlacesOneToThree(t *testing.T) {
	f := newFixture(t)
	for place := 1; place <= 3; place++ {
		resp, err := f.admin.Get(f.http.URL + fmt.Sprintf("/assets/medal-%d.svg", place))
		if err != nil {
			t.Fatal(err)
		}
		var body bytes.Buffer
		_, _ = body.ReadFrom(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/svg+xml") ||
			!strings.Contains(body.String(), fmt.Sprintf("<title id=\"title\">Platz %d</title>", place)) ||
			strings.Contains(body.String(), "<text") {
			t.Fatalf("medal %d: %d %s", place, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
	}
}

func TestShareDialogOffersTileAndStaysCSPStrict(t *testing.T) {
	f := newFixture(t)
	guest := testClient(t)
	page := string(f.request(guest, "GET", "/admin/quizzes/"+f.quiz.ID, nil, nil, 200))
	for _, want := range []string{`id="tile-preview"`, `id="copy-tile"`, `id="copy-image"`, `id="copy-share"`, `id="filter-uncovered"`, `id="coverage-summary"`} {
		if !strings.Contains(page, want) {
			t.Errorf("admin page lacks %s", want)
		}
	}
	row := page[strings.Index(page, `href="/moderate/`):]
	row = row[:strings.Index(row, `id="delete-quiz"`)]
	if !strings.Contains(row, "Teilen …") || strings.Contains(page, "Teilnahmelink") || strings.Index(row, "Teilen …") > strings.Index(row, `id="restart-round"`) {
		t.Error("the admin button row offers Share next to Moderation and no join link")
	}
	if !strings.Contains(page, "/assets/tile.js") || strings.Index(page, "/assets/tile.js") > strings.Index(page, "/assets/app.js") {
		t.Error("tile.js must be loaded before app.js")
	}
	if strings.Contains(page, "style=") || strings.Contains(page, "<script>") {
		t.Fatal("page uses inline style or script (CSP)")
	}
	resp, err := guest.Get(f.http.URL + "/admin")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	csp := resp.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "img-src 'self' blob:") || !strings.Contains(csp, "style-src 'self';") || !strings.Contains(csp, "script-src 'self';") ||
		strings.Contains(csp, "unsafe") || strings.Contains(csp, "data:") {
		t.Fatalf("CSP was loosened: %s", csp)
	}
	script := string(f.request(guest, "GET", "/assets/tile.js", nil, nil, 200))
	if strings.Contains(script, "http://") || strings.Contains(script, "https://") || strings.Contains(script, "fetch(") {
		t.Fatal("the tile must not reference external resources")
	}
}

func TestAdminPageSeparatesPeopleWithoutImage(t *testing.T) {
	f := newFixture(t)
	guest := testClient(t)
	page := string(f.request(guest, "GET", "/admin/quizzes/"+f.quiz.ID, nil, nil, 200))
	order := strings.Index(page, `id="image-list"`)
	names := strings.Index(page, `id="names-only"`)
	if order < 0 || names < order || !strings.Contains(page, `id="names-only-title"`) || !strings.Contains(page, `id="names-only-list"`) {
		t.Fatal("the answer-only names must follow the picture order in their own section")
	}
	if !regexp.MustCompile(`<details[^>]*id="names-only"`).MatchString(page) {
		t.Fatal("the answer-only section must be collapsible")
	}
	for _, want := range []string{`id="add-image-person"`, `id="new-image-name"`, `id="new-image-file"`, `id="new-image-text"`, `id="person-suggestions"`, `id="add-persons"`} {
		if !strings.Contains(page, want) {
			t.Errorf("admin page lacks %s", want)
		}
	}
	if strings.Index(page, `id="add-image-person"`) > strings.Index(page, `id="image-list"`) || strings.Index(page, `id="add-persons"`) > strings.Index(page, `id="image-list"`) {
		t.Error("both add forms belong above the picture list")
	}
	script := string(f.request(guest, "GET", "/assets/admin.js", nil, nil, 200))
	for _, want := range []string{"quiz.content_order.map", "names-only-list", `form.append("person_id"`, `form.append("person_name"`} {
		if !strings.Contains(script, want) {
			t.Errorf("admin.js lacks %q", want)
		}
	}
	if strings.Contains(script, "image ? image.person_id : id") {
		t.Fatal("the order list must not contain entries without picture")
	}
}
