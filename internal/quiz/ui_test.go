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
	for _, action := range []string{"start", "reveal", "next", "skip", "stop", "restart", "reset"} {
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
