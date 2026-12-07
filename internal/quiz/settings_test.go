package quiz

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestPINRateLimiterFailsClosedWhenFull(t *testing.T) {
	f := newFixture(t)
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]bool{"open": true}, 200, &f.quiz)
	f.app.mu.Lock()
	until := time.Now().Add(time.Hour)
	f.app.limits["join:127.0.0.1"] = bucket{Until: until}
	for i := range 8191 {
		f.app.limits[fmt.Sprintf("occupied:%d", i)] = bucket{Until: until}
	}
	f.app.mu.Unlock()
	f.request(testClient(t), "POST", "/public/quizzes/"+f.quiz.ID+"/join",
		map[string]string{"name": "Player", "pin": "wrong"}, nil, 429)
}

func TestPINRequiredAndNeverReturnedToGuests(t *testing.T) {
	f := newFixture(t)
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]any{"pin": "0123", "open": true}, 200, &f.quiz)
	base := "/public/quizzes/" + f.quiz.ID
	guest := testClient(t)
	for _, path := range []string{"/public/quizzes", base} {
		raw := f.request(guest, "GET", path, nil, nil, 200)
		if bytes.Contains(raw, []byte(`"pin":`)) || bytes.Contains(raw, []byte(`"0123"`)) {
			t.Fatalf("public endpoint leaked PIN: %s", raw)
		}
	}
	f.request(guest, "POST", base+"/join", map[string]string{"name": "Player"}, nil, 403)
	f.request(guest, "POST", base+"/join", map[string]string{"name": "Player", "pin": "1234"}, nil, 403)
	f.request(guest, "GET", base+"/qr?include_pin=1", nil, nil, 403)
	decode := func(data []byte) string {
		t.Helper()
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
		if err != nil {
			t.Fatal(err)
		}
		code, err := qrcode.NewQRCodeReader().Decode(bitmap, map[gozxing.DecodeHintType]any{
			gozxing.DecodeHintType_PURE_BARCODE: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		return code.GetText()
	}
	publicQR := decode(f.request(guest, "GET", base+"/qr", nil, nil, 200))
	if strings.Contains(publicQR, "pin") {
		t.Fatal("public QR bypasses PIN")
	}
	adminQR := decode(f.api("GET", "/quizzes/"+f.quiz.ID+"/qr?include_pin=1", nil, 200, nil))
	link, err := url.Parse(adminQR)
	if err != nil {
		t.Fatal(err)
	}
	fragment, err := url.ParseQuery(link.Fragment)
	if err != nil {
		t.Fatal(err)
	}
	if link.Scheme+"://"+link.Host+link.Path != f.http.URL+"/play/"+f.quiz.ID ||
		fragment.Get("pin") != "" || len(fragment.Get("invite")) != 43 {
		t.Fatalf("incorrect private QR: %s", adminQR)
	}
	f.request(guest, "POST", base+"/join", map[string]string{"name": "Player", "pin": "0123"}, nil, 200)
	if f.state(guest).OwnID == "" {
		t.Fatal("valid PIN did not create participation")
	}
	for _, pin := range []string{"", "123", "12345", "abcd"} {
		f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]string{"pin": pin}, 400, nil)
	}
}

func TestPINRateLimitAndAutomaticMigration(t *testing.T) {
	f := newFixture(t)
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]any{"pin": "0123", "open": true}, 200, &f.quiz)
	base := "/public/quizzes/" + f.quiz.ID
	guest := testClient(t)
	for range 10 {
		f.request(guest, "POST", base+"/join", map[string]string{"name": "Player", "pin": "9999"}, nil, 403)
	}
	f.request(guest, "POST", base+"/join", map[string]string{"name": "Player", "pin": "0123"}, nil, 429)
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.db.Exec(`DELETE FROM schema_version WHERE version=2;
INSERT INTO quiz(id,data) VALUES ('old','{"id":"old","title":"Legacy","phase":"lobby","open":true}');`)
	if err != nil {
		t.Fatal(err)
	}
	_ = store.Close()
	store, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	q, err := store.Get("old")
	if err != nil {
		t.Fatal(err)
	}
	pin := q.PIN
	if !validPIN(pin) || q.BonusSeconds != 60 {
		t.Fatalf("missing migration defaults: %+v", q.QuizMeta)
	}
	_ = store.Close()
	store, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	q, err = store.Get("old")
	if err != nil || q.PIN != pin {
		t.Fatalf("PIN changed on restart: %v", err)
	}
}

func TestConfiguredBonusDuration(t *testing.T) {
	for _, tc := range []struct {
		elapsed int64
		want    int
	}{{0, 1500}, {15000, 1250}, {30000, 1000}, {60000, 1000}} {
		if got := points(tc.elapsed, 30); got != tc.want {
			t.Errorf("30s bonus: %dms gives %d, want %d", tc.elapsed, got, tc.want)
		}
	}
	f := newFixture(t)
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]int{"bonus_seconds": 30}, 200, &f.quiz)
	f.upload(f.quiz.Persons[0], "")
	player := f.openAndJoin("Player")
	f.control("start")
	if state := f.state(player); state.BonusSeconds != 30 || f.quiz.round().BonusSeconds != 30 {
		t.Fatal("configured bonus duration not sent or frozen in round")
	}
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]int{"bonus_seconds": 60}, 409, nil)
	for _, seconds := range []int{0, -1, 601} {
		f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]int{"bonus_seconds": seconds}, 400, nil)
	}
}

func TestLateJoinRestartAndFullReset(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	f.upload(f.quiz.Persons[1], "")
	player := f.openAndJoin("Player")
	ownID := f.state(player).OwnID
	answer := func() {
		t.Helper()
		state := f.state(player)
		person := f.quiz.person(f.quiz.photo(f.quiz.round().ImageID).PersonID)
		f.request(player, "POST", "/public/quizzes/"+f.quiz.ID+"/answers",
			map[string]string{"round_id": state.RoundID, "choice": person.Choice}, nil, 200)
	}
	f.control("start")
	answer()
	f.control("reveal")
	firstID := f.quiz.Rounds[0].ID
	firstPoints := f.quiz.standings()[0].Points
	f.control("next")
	current := f.state(player)
	late := testClient(t)
	f.request(late, "POST", "/public/quizzes/"+f.quiz.ID+"/join",
		map[string]string{"name": "Late", "pin": f.quiz.PIN}, nil, 200)
	if state := f.state(late); !state.WaitingForRelease || state.Phase != "lobby" || state.ImageURL != "" || state.RoundID != "" {
		t.Fatalf("late participant escaped lobby: %+v", state)
	}
	f.request(late, "GET", current.ImageURL, nil, nil, 404)
	f.request(late, "POST", "/public/quizzes/"+f.quiz.ID+"/answers",
		map[string]string{"round_id": current.RoundID, "choice": current.Options[0].Key}, nil, 409)
	answer()
	f.control("reveal")
	if f.quiz.standings()[0].Hits != 2 || f.state(late).Reveal != nil {
		t.Fatal("bad scoring or reveal leaked to waiting player")
	}
	f.control("restart")
	if f.quiz.Rounds[0].ID != firstID || f.quiz.standings()[0].Points != firstPoints || f.quiz.standings()[0].Hits != 1 {
		t.Fatal("round restart removed previous round's score")
	}
	if next := f.state(late); next.Phase != "question" || next.ImageURL == "" || next.RoundID == current.RoundID {
		t.Fatal("restart did not release waiting players")
	}
	f.request(player, "GET", current.ImageURL, nil, nil, 404)
	f.request(player, "POST", "/public/quizzes/"+f.quiz.ID+"/answers",
		map[string]string{"round_id": current.RoundID, "choice": current.Options[0].Key}, nil, 409)
	f.control("reset")
	state := f.state(player)
	if state.Phase != "lobby" || state.ImageURL != "" || state.OwnID != ownID || len(f.quiz.Rounds) != 0 || len(f.quiz.Participants) != 2 {
		t.Fatalf("full reset did not preserve lobby membership: %+v", state)
	}
	for _, row := range f.quiz.standings() {
		if row.Hits != 0 || row.Points != 0 {
			t.Fatal("full reset left points behind")
		}
	}
	f.control("start")
	if f.state(late).Phase != "question" {
		t.Fatal("reset participants did not receive synchronized start")
	}
}

func TestUnifiedContentOrderAndShuffle(t *testing.T) {
	f := newFixture(t)
	person := f.quiz.Persons[1]
	position := slices.Index(f.quiz.ContentOrder, person.ID)
	f.upload(person, "")
	image := f.quiz.Images[0]
	if f.quiz.ContentOrder[position] != image.ID {
		t.Fatal("upload did not replace person's placeholder in place")
	}
	for range 12 {
		before := slices.Clone(f.quiz.ContentOrder)
		f.api("POST", "/quizzes/"+f.quiz.ID+"/content/shuffle", nil, 200, &f.quiz)
		if slices.Equal(before, f.quiz.ContentOrder) {
			t.Fatal("shuffle did not change order")
		}
		a, b := slices.Clone(before), slices.Clone(f.quiz.ContentOrder)
		slices.Sort(a)
		slices.Sort(b)
		if !slices.Equal(a, b) {
			t.Fatal("shuffle lost a person or image")
		}
	}
	position = slices.Index(f.quiz.ContentOrder, image.ID)
	f.api("DELETE", "/quizzes/"+f.quiz.ID+"/images/"+image.ID, nil, 200, &f.quiz)
	if f.quiz.ContentOrder[position] != person.ID {
		t.Fatal("deleting last image did not restore placeholder in place")
	}
	reversed := slices.Clone(f.quiz.ContentOrder)
	slices.Reverse(reversed)
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/content/order", map[string]any{"ids": reversed}, 200, &f.quiz)
	raw := f.api("GET", "/quizzes/"+f.quiz.ID, nil, 200, nil)
	var q Quiz
	if err := json.Unmarshal(raw, &q); err != nil || !slices.Equal(q.ContentOrder, reversed) {
		t.Fatal("unified order not persisted")
	}
}
