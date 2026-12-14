package quiz

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestPINRequiredAndNeverReturnedToGuests(t *testing.T) {
	f := newFixture(t)
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]any{"pin": "0123", "open": true}, 200, &f.quiz)
	base := "/public/quizzes/" + f.quiz.ID
	guest := testClient(t)
	for _, path := range []string{base, base + "/qr", base + "/share"} {
		raw := f.request(guest, "GET", path, nil, nil, 404)
		if bytes.Contains(raw, []byte(`"pin":`)) || bytes.Contains(raw, []byte("Team Quiz")) {
			t.Fatalf("public endpoint leaked quiz data: %s", raw)
		}
	}
	f.join(guest, "Player", "", 403)
	f.join(guest, "Player", "1234", 403)
	f.joinWith(guest, "", "Player", "0123", nil, 403)
	f.joinWith(guest, f.quiz.ID, "Player", "0123", nil, 403)
	f.request(guest, "POST", base+"/join", map[string]string{"name": "Player", "pin": "0123"}, nil, 404)
	adminQR := decodeQR(t, f.api("GET", "/quizzes/"+f.quiz.ID+"/qr", nil, 200, nil))
	if adminQR != f.http.URL+"/q/"+f.quiz.ShortID || strings.Contains(adminQR, "0123") {
		t.Fatalf("incorrect QR: %s", adminQR)
	}
	f.join(guest, "Player", "0123", 200)
	if f.state(guest).OwnID == "" {
		t.Fatal("valid PIN did not create participation")
	}
	for _, pin := range []string{"", "123", "12345", "abcd"} {
		f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]string{"pin": pin}, 400, nil)
	}
}

func TestPINAutomaticMigration(t *testing.T) {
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
	f.join(late, "Late", f.quiz.PIN, 200)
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

func sortedCopy(ids []string) []string {
	c := slices.Clone(ids)
	slices.Sort(c)
	return c
}

func imageIDs(q Quiz) []string {
	ids := make([]string, 0, len(q.Images))
	for _, image := range q.Images {
		ids = append(ids, image.ID)
	}
	return ids
}

func TestContentOrderOnlyContainsImages(t *testing.T) {
	f := newFixture(t)
	zelda, alice, bert := f.quiz.Persons[0], f.quiz.Persons[1], f.quiz.Persons[2]
	if len(f.quiz.ContentOrder) != 0 {
		t.Fatalf("people without image must not be in the order: %v", f.quiz.ContentOrder)
	}
	f.api("POST", "/quizzes/"+f.quiz.ID+"/content/shuffle", nil, 409, nil)
	f.upload(bert, "")
	f.api("POST", "/quizzes/"+f.quiz.ID+"/content/shuffle", nil, 409, nil)
	f.upload(zelda, "")
	if len(f.quiz.Persons) != 3 || len(f.quiz.ContentOrder) != 2 || f.quiz.ContentOrder[0] != f.quiz.Images[0].ID ||
		f.quiz.Images[0].PersonID != bert.ID || f.quiz.ContentOrder[1] != f.quiz.Images[1].ID {
		t.Fatalf("uploads must append images in upload order: %+v", f.quiz.ContentOrder)
	}
	if f.quiz.person(alice.ID) == nil {
		t.Fatal("a person without image must stay an answer option")
	}
	f.upload(alice, "")
	for range 12 {
		before := slices.Clone(f.quiz.ContentOrder)
		f.api("POST", "/quizzes/"+f.quiz.ID+"/content/shuffle", nil, 200, &f.quiz)
		if slices.Equal(before, f.quiz.ContentOrder) || !slices.Equal(sortedCopy(before), sortedCopy(f.quiz.ContentOrder)) {
			t.Fatalf("shuffle must permute the images only: %v -> %v", before, f.quiz.ContentOrder)
		}
		if !slices.Equal(f.quiz.ContentOrder, imageIDs(f.quiz)) {
			t.Fatal("images are not sorted by the shuffled order")
		}
	}
}

func TestContentOrderEndpointsAndImageLifecycle(t *testing.T) {
	f := newFixture(t)
	f.api("POST", "/quizzes/"+f.quiz.ID+"/persons", map[string]string{"name": "Dora Example"}, 200, &f.quiz)
	zelda, alice, bert, dora := f.quiz.Persons[0], f.quiz.Persons[1], f.quiz.Persons[2], f.quiz.Persons[3]
	f.upload(zelda, "")
	f.upload(alice, "")
	f.upload(bert, "")
	order := slices.Clone(f.quiz.ContentOrder)
	reversed := slices.Clone(order)
	slices.Reverse(reversed)
	// Clients written for the former shared order may still send people without image.
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/content/order", map[string]any{"ids": append([]string{dora.ID}, reversed...)}, 200, &f.quiz)
	if !slices.Equal(f.quiz.ContentOrder, reversed) || !slices.Equal(imageIDs(f.quiz), reversed) {
		t.Fatalf("order not applied: %v", f.quiz.ContentOrder)
	}
	var q Quiz
	if err := json.Unmarshal(f.api("GET", "/quizzes/"+f.quiz.ID, nil, 200, nil), &q); err != nil || !slices.Equal(q.ContentOrder, reversed) {
		t.Fatal("image order not persisted")
	}
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/content/order", map[string]any{"ids": reversed[:2]}, 400, nil)
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/content/order", map[string]any{"ids": []string{reversed[0], reversed[0], reversed[1]}}, 400, nil)
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/content/order", map[string]any{"ids": append([]string{"unknown"}, reversed...)}, 400, nil)
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/images/order", map[string]any{"ids": order}, 200, &f.quiz)
	if !slices.Equal(f.quiz.ContentOrder, order) {
		t.Fatal("images/order and content/order must agree")
	}

	middle := f.quiz.Images[1]
	f.api("DELETE", "/quizzes/"+f.quiz.ID+"/images/"+middle.ID, nil, 200, &f.quiz)
	if slices.Contains(f.quiz.ContentOrder, middle.ID) || slices.Contains(f.quiz.ContentOrder, middle.PersonID) ||
		f.quiz.person(middle.PersonID) == nil || len(f.quiz.ContentOrder) != 2 {
		t.Fatalf("deleting an image must leave its person as plain answer option: %v", f.quiz.ContentOrder)
	}
	f.upload(dora, "")
	if len(f.quiz.ContentOrder) != 3 || f.quiz.Images[2].PersonID != dora.ID || f.quiz.ContentOrder[2] != f.quiz.Images[2].ID {
		t.Fatalf("a newly illustrated person must move to the end: %v", f.quiz.ContentOrder)
	}
	f.api("DELETE", "/quizzes/"+f.quiz.ID+"/persons/"+middle.PersonID, nil, 200, &f.quiz)
	if len(f.quiz.ContentOrder) != 3 {
		t.Fatal("removing a person without image must not touch the order")
	}
}

func TestContentOrderMigrationDropsPeopleWithoutImage(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	q := &Quiz{QuizMeta: QuizMeta{ID: newID(), Title: "Legacy", Phase: "lobby"},
		Persons: []Person{{ID: "p1", Name: "Eins"}, {ID: "p2", Name: "Zwei"}, {ID: "p3", Name: "Drei"}, {ID: "p4", Name: "Vier"}},
		Images:  []Photo{{ID: "i1", PersonID: "p1", Order: 0}, {ID: "i2", PersonID: "p3", Order: 1}, {ID: "i3", PersonID: "p3", Order: 2}}}
	if err := store.Save(q); err != nil {
		t.Fatal(err)
	}
	legacy := q.QuizMeta
	legacy.ContentOrder = []string{"p2", "i3", "p4", "i1", "i2"}
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("UPDATE quiz SET data=? WHERE id=?; DELETE FROM schema_version WHERE version=4;", data, q.ID); err != nil {
		t.Fatal(err)
	}
	_ = store.Close()
	for range 2 {
		store, err = OpenStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		var stored []byte
		if err := store.db.QueryRow("SELECT data FROM quiz WHERE id=?", q.ID).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		var meta QuizMeta
		if err := json.Unmarshal(stored, &meta); err != nil || !slices.Equal(meta.ContentOrder, []string{"i3", "i1", "i2"}) {
			t.Fatalf("stored order was not migrated: %v %v", meta.ContentOrder, err)
		}
		got, err := store.Get(q.ID)
		if err != nil || len(got.Persons) != 4 || len(got.Images) != 3 || got.Images[0].ID != "i3" || got.Images[1].ID != "i1" || got.Images[2].ID != "i2" {
			t.Fatalf("migration lost data or image order: %+v %v", got, err)
		}
		_ = store.Close()
	}
}

func TestPeopleWithoutImageStayAnswerOptionsAndNeverBecomeRounds(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	player := f.openAndJoin("Player")
	f.control("start")
	state := f.state(player)
	if len(state.Options) != 3 {
		t.Fatalf("all people must be answer options, got %d", len(state.Options))
	}
	if f.quiz.Rounds[0].ImageID != f.quiz.Images[0].ID || len(f.quiz.ContentOrder) != 1 {
		t.Fatal("only images may become rounds")
	}
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/content/order", map[string]any{"ids": f.quiz.ContentOrder}, 409, nil)
	f.api("POST", "/quizzes/"+f.quiz.ID+"/content/shuffle", nil, 409, nil)
}
