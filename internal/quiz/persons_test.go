package quiz

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// uploadFields posts a multipart upload with arbitrary form fields.
func (f *fixture) uploadFields(fields map[string]string, status int) []byte {
	f.t.Helper()
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	file, err := form.CreateFormFile("file", "photo.jpg")
	if err != nil {
		f.t.Fatal(err)
	}
	_, _ = file.Write(sourceJPEG(f.t, "upload by name"))
	for key, value := range fields {
		_ = form.WriteField(key, value)
	}
	if err := form.Close(); err != nil {
		f.t.Fatal(err)
	}
	req, err := http.NewRequest("POST", f.http.URL+"/api/v1/quizzes/"+f.quiz.ID+"/images", &b)
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+f.app.config.APIToken)
	resp, err := f.admin.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var data bytes.Buffer
	_, _ = data.ReadFrom(resp.Body)
	if resp.StatusCode != status {
		f.t.Fatalf("upload %v: got %d want %d: %s", fields, resp.StatusCode, status, data.String())
	}
	if status == 200 {
		if err := json.Unmarshal(data.Bytes(), &f.quiz); err != nil {
			f.t.Fatal(err)
		}
	}
	return data.Bytes()
}

type uploadResult struct {
	ImageID       string `json:"image_id"`
	PersonID      string `json:"person_id"`
	PersonCreated bool   `json:"person_created"`
}

func (f *fixture) uploadByName(name string) uploadResult {
	f.t.Helper()
	var result uploadResult
	if err := json.Unmarshal(f.uploadFields(map[string]string{"person_name": name, "text": "Hinweis"}, 200), &result); err != nil {
		f.t.Fatal(err)
	}
	return result
}

func TestImageUploadByPersonName(t *testing.T) {
	f := newFixture(t)
	created := f.uploadByName("  Carla Neu ")
	if !created.PersonCreated || len(f.quiz.Persons) != 4 || f.quiz.person(created.PersonID).Name != "Carla Neu" ||
		f.quiz.photo(created.ImageID) == nil || f.quiz.photo(created.ImageID).PersonID != created.PersonID {
		t.Fatalf("new person was not created with its picture: %+v", created)
	}
	existing := f.uploadByName("  zelda SECRET")
	if existing.PersonCreated || existing.PersonID != f.quiz.Persons[0].ID || len(f.quiz.Persons) != 4 {
		t.Fatalf("existing name must reuse the person: %+v", existing)
	}
	again := f.uploadByName("zelda secret")
	if again.PersonID != existing.PersonID || len(f.quiz.Images) != 3 {
		t.Fatal("a person may have several pictures")
	}
	if !slices.Equal(f.quiz.ContentOrder, []string{created.ImageID, existing.ImageID, again.ImageID}) {
		t.Fatalf("pictures must be appended in upload order: %v", f.quiz.ContentOrder)
	}
	f.uploadFields(map[string]string{"person_id": f.quiz.Persons[0].ID, "person_name": "Zelda Secret"}, 400)
	f.uploadFields(map[string]string{"text": "no person"}, 400)
	f.uploadFields(map[string]string{"person_name": "Bad<Name>"}, 400)
	f.uploadFields(map[string]string{"person_id": "unknown"}, 400)
	f.uploadFields(map[string]string{"person_id": f.quiz.Persons[1].ID}, 200)
	if len(f.quiz.Persons) != 4 {
		t.Fatal("failed uploads must not create people")
	}
}

func TestBulkPersonsAreIdempotentAndReportImages(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	f.upload(f.quiz.Persons[0], "")
	var result struct {
		Created []Person `json:"created"`
		Skipped []string `json:"skipped"`
	}
	raw := f.api("POST", "/quizzes/"+f.quiz.ID+"/persons/bulk",
		map[string]any{"names": []string{"alice example", " Dora Neu", "dora neu", "Emil Neu"}}, 200, &f.quiz)
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Created) != 2 || result.Created[0].Name != "Dora Neu" || result.Created[1].Name != "Emil Neu" ||
		!slices.Equal(result.Skipped, []string{"alice example", "dora neu"}) || len(f.quiz.Persons) != 5 {
		t.Fatalf("bulk is not idempotent: %+v", result)
	}
	raw = f.api("POST", "/quizzes/"+f.quiz.ID+"/persons/bulk", map[string]any{"names": []string{"Dora Neu"}}, 200, nil)
	if err := json.Unmarshal(raw, &result); err != nil || len(result.Created) != 0 || len(result.Skipped) != 1 || len(f.quiz.Persons) != 5 {
		t.Fatalf("repeating a bulk request must change nothing: %s", raw)
	}
	f.api("POST", "/quizzes/"+f.quiz.ID+"/persons/bulk", map[string]any{"names": []string{"Bad<Name>"}}, 400, nil)
	f.api("POST", "/quizzes/"+f.quiz.ID+"/persons", map[string]string{"name": "ALICE example"}, 409, nil)

	var persons []struct {
		Person
		ImageCount int  `json:"image_count"`
		HasImage   bool `json:"has_image"`
	}
	f.api("GET", "/quizzes/"+f.quiz.ID+"/persons", nil, 200, &persons)
	counts := map[string]int{}
	for _, p := range persons {
		counts[p.Name] = p.ImageCount
		if p.HasImage != (p.ImageCount > 0) {
			t.Fatalf("has_image disagrees with image_count: %+v", p)
		}
	}
	if len(persons) != 5 || counts["Zelda Secret"] != 2 || counts["Alice Example"] != 0 || counts["Emil Neu"] != 0 {
		t.Fatalf("unexpected counts: %v", counts)
	}
	var one struct {
		ImageCount int  `json:"image_count"`
		HasImage   bool `json:"has_image"`
	}
	f.api("GET", "/quizzes/"+f.quiz.ID+"/persons/"+f.quiz.Persons[0].ID, nil, 200, &one)
	if one.ImageCount != 2 || !one.HasImage {
		t.Fatalf("single person lacks image count: %+v", one)
	}
}

func TestDeletingPeopleAndPictures(t *testing.T) {
	f := newFixture(t)
	zelda, alice := f.quiz.Persons[0], f.quiz.Persons[1]
	f.upload(zelda, "")
	f.upload(zelda, "")
	f.upload(alice, "")
	f.api("DELETE", "/quizzes/"+f.quiz.ID+"/persons/"+zelda.ID, nil, 409, nil)
	f.api("DELETE", "/quizzes/"+f.quiz.ID+"/persons/"+zelda.ID+"?with_images=0", nil, 409, nil)
	if len(f.quiz.Images) != 3 {
		t.Fatal("refused deletion changed data")
	}
	f.api("DELETE", "/quizzes/"+f.quiz.ID+"/images/"+f.quiz.Images[2].ID, nil, 200, &f.quiz)
	if f.quiz.person(alice.ID) == nil || len(f.quiz.Images) != 2 {
		t.Fatal("deleting a picture must keep the person as answer option")
	}
	keep := f.quiz.Images[0].ID
	f.upload(alice, "")
	f.api("DELETE", "/quizzes/"+f.quiz.ID+"/persons/"+zelda.ID+"?with_images=1", nil, 200, &f.quiz)
	if f.quiz.person(zelda.ID) != nil || len(f.quiz.Images) != 1 || f.quiz.Images[0].PersonID != alice.ID ||
		len(f.quiz.ContentOrder) != 1 || f.quiz.ContentOrder[0] != f.quiz.Images[0].ID || f.quiz.Images[0].ID == keep {
		t.Fatalf("person and their pictures must go together: %+v", f.quiz.ContentOrder)
	}
	f.api("DELETE", "/quizzes/"+f.quiz.ID+"/persons/"+f.quiz.Persons[1].ID, nil, 200, &f.quiz)
	if len(f.quiz.Persons) != 1 {
		t.Fatal("a person without picture is removed without confirmation")
	}
}

func TestAddingWhileQuizRuns(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	player := f.openAndJoin("Player")
	f.control("start")
	round := f.quiz.Rounds[0]
	before := f.state(player)

	// An open round must not change: only pictures of existing people may come in.
	f.api("POST", "/quizzes/"+f.quiz.ID+"/persons", map[string]string{"name": "Neu Eins"}, 409, nil)
	f.api("POST", "/quizzes/"+f.quiz.ID+"/persons/bulk", map[string]any{"names": []string{"Neu Eins"}}, 409, nil)
	f.uploadFields(map[string]string{"person_name": "Neu Eins"}, 409)
	f.api("POST", "/quizzes/"+f.quiz.ID+"/persons/bulk", map[string]any{"names": []string{"alice example"}}, 200, nil)
	f.uploadFields(map[string]string{"person_name": "ALICE example", "text": "Spätes Bild"}, 200)
	if len(f.quiz.Persons) != 3 || len(f.quiz.Images) != 2 || f.quiz.Rounds[0].ID != round.ID || f.quiz.Rounds[0].ImageID != round.ImageID {
		t.Fatalf("the open round was affected: %+v", f.quiz.Rounds)
	}
	during := f.state(player)
	if during.RoundID != before.RoundID || !slices.Equal(during.Options, before.Options) || during.RoundCount != 2 {
		t.Fatalf("players saw a change in the open round: %+v", during)
	}
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/persons/"+f.quiz.Persons[0].ID, map[string]string{"name": "Renamed"}, 409, nil)
	f.api("DELETE", "/quizzes/"+f.quiz.ID+"/images/"+f.quiz.Images[1].ID, nil, 409, nil)

	// Between rounds new names and pictures apply to the next round.
	f.control("reveal")
	f.api("POST", "/quizzes/"+f.quiz.ID+"/persons/bulk", map[string]any{"names": []string{"Neu Eins"}}, 200, &f.quiz)
	created := f.uploadByName("Neu Zwei")
	if len(f.quiz.Persons) != 5 || len(f.quiz.Images) != 3 {
		t.Fatalf("additions between rounds were refused: %d persons, %d images", len(f.quiz.Persons), len(f.quiz.Images))
	}
	f.control("next")
	if len(f.quiz.Rounds) != 2 || f.quiz.Rounds[1].ImageID != f.quiz.Images[1].ID {
		t.Fatalf("the new picture must be played in the next round: %+v", f.quiz.Rounds)
	}
	next := f.state(player)
	names := make([]string, 0, len(next.Options))
	for _, option := range next.Options {
		names = append(names, option.Name)
	}
	if len(names) != 5 || !slices.Contains(names, "Neu Eins") || !slices.Contains(names, "Neu Zwei") || f.quiz.person(created.PersonID) == nil {
		t.Fatalf("new answer options missing in the next round: %v", names)
	}
	for _, leaked := range []string{"image_count", "has_image", "person_created"} {
		raw := f.request(player, "GET", "/public/quizzes/"+f.quiz.ID+"/state", nil, nil, 200)
		if strings.Contains(string(raw), leaked) {
			t.Fatalf("public state reveals %s", leaked)
		}
	}

	f.control("stop")
	f.api("POST", "/quizzes/"+f.quiz.ID+"/persons", map[string]string{"name": "Zu spät"}, 409, nil)
	f.uploadFields(map[string]string{"person_name": "Zelda Secret"}, 409)
	f.api("POST", "/quizzes/"+f.quiz.ID+"/persons/bulk", map[string]any{"names": []string{"Neu Eins"}}, 200, nil)
}
