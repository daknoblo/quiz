package quiz

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStatsSummarizeAllQuizzesAndNeedAdmin(t *testing.T) {
	f, _ := reportFixture(t)
	token := map[string]string{"Authorization": "Bearer " + f.app.config.APIToken}
	other := testClient(t)
	f.request(other, "GET", "/api/v1/stats", nil, nil, 401)
	f.request(other, "GET", "/admin/api/stats", nil, nil, 401)
	f.request(f.admin, "GET", "/api/v1/stats", nil, map[string]string{"Authorization": "Bearer wrong"}, 401)

	var second Quiz
	f.api("POST", "/quizzes", map[string]string{"title": "Zweites Quiz"}, 201, &second)
	var s Stats
	if err := json.Unmarshal(f.request(f.admin, "GET", "/api/v1/stats", nil, token, 200), &s); err != nil {
		t.Fatal(err)
	}
	if s.Quizzes != 2 || s.NotStarted != 1 || s.Running != 1 || s.Finished != 0 {
		t.Fatalf("quizzes: %+v", s)
	}
	if s.Images != 3 || s.Persons != 3 || s.Participants != 4 || s.Rounds != 3 || s.Answers != 6 {
		t.Fatalf("rows: %+v", s)
	}
	// Every upload stores an original, a rendered and a thumbnail file.
	if s.ImageFiles != 9 || s.ImageBytes <= 0 || s.DatabaseSize <= 0 || s.TotalBytes != s.ImageBytes+s.DatabaseSize {
		t.Fatalf("disk usage: %+v", s)
	}
	if s.Version == "" || s.Channel == "" {
		t.Fatalf("the build version is part of the statistics: %+v", s)
	}
	f.control("stop")
	if err := json.Unmarshal(f.request(f.admin, "GET", "/api/v1/stats", nil, token, 200), &s); err != nil || s.Finished != 1 || s.Running != 0 {
		t.Fatalf("after the end: %+v %v", s, err)
	}
	page := string(f.request(testClient(t), "GET", "/admin", nil, nil, 200))
	if !strings.Contains(page, `id="admin-stats"`) || !strings.Contains(page, "Übersicht aller Quizze") {
		t.Fatal("the quiz list shows the overview tile")
	}
}
