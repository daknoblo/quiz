package quiz

import (
	"bytes"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func loginAdmin(f *fixture) string {
	f.t.Helper()
	var info struct {
		CSRF string `json:"csrf"`
	}
	if err := json.Unmarshal(f.request(f.admin, "GET", "/admin/session", nil, nil, 200), &info); err != nil {
		f.t.Fatal(err)
	}
	data := f.request(f.admin, "POST", "/admin/login", map[string]string{"password": f.app.config.AdminPassword},
		map[string]string{"X-CSRF-Token": info.CSRF}, 200)
	if err := json.Unmarshal(data, &info); err != nil {
		f.t.Fatal(err)
	}
	return info.CSRF
}

func TestAdminMustJoinBeforeGuessing(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]bool{"open": true}, 200, &f.quiz)
	loginAdmin(f)
	base := "/public/quizzes/" + f.quiz.ID
	var info QuizOverview
	if err := json.Unmarshal(f.request(f.admin, "GET", base, nil, nil, 200), &info); err != nil {
		t.Fatal(err)
	}
	if info.Joined || info.PlayerName != "" || info.ImageCount != 1 || info.PersonCount != 3 {
		t.Fatalf("admin was incorrectly treated as participant: %+v", info)
	}
	f.request(f.admin, "GET", base+"/state", nil, nil, 401)
	f.request(f.admin, "GET", base+"/events", nil, nil, 401)
	f.request(f.admin, "POST", base+"/answers", map[string]string{}, nil, 401)
	page := f.request(f.admin, "GET", "/play/"+f.quiz.ID, nil, nil, 200)
	if !bytes.Contains(page, []byte(`id="player-name"`)) || bytes.Contains(page, []byte(`data-control=`)) {
		t.Fatal("participant link lacks name field or contains moderator controls")
	}
	f.request(f.admin, "POST", base+"/join", map[string]string{"name": "Admin Player", "pin": f.quiz.PIN}, nil, 200)
	f.control("start")
	state := f.state(f.admin)
	if state.OwnID == "" || state.OwnName != "Admin Player" {
		t.Fatal("named participation missing after join")
	}
	data := f.request(f.admin, "POST", base+"/answers",
		map[string]string{"round_id": state.RoundID, "choice": state.Options[0].Key}, nil, 200)
	if string(data) != "{\"saved\":true}\n" {
		t.Fatalf("guess was not saved: %s", data)
	}
}

func TestModeratorStateAndControlsDoNotFetchSolutionsOrOwnGuess(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "Ein altes Foto")
	player := f.openAndJoin("Player")
	csrf := loginAdmin(f)
	base := "/moderate/" + f.quiz.ID
	f.request(player, "GET", base+"/state", nil, nil, 401)
	f.request(player, "GET", base+"/events", nil, nil, 401)
	f.request(player, "POST", base+"/control/start", nil, nil, 401)
	f.request(f.admin, "POST", base+"/control/start", nil, nil, 403)
	data := f.request(f.admin, "POST", base+"/control/start", nil,
		map[string]string{"X-CSRF-Token": csrf}, 200)
	solution := f.quiz.Persons[0]
	assertNoLeak(t, data, solution, true)
	var state PublicState
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	if state.Phase != "question" || state.OwnID != "" || state.OwnChoice != "" || len(state.Options) != 3 {
		t.Fatalf("moderator is not observing the participant view: %+v", state)
	}
	// Even an admin with a separate participant cookie must not display their
	// selected answer when sharing the moderator view.
	f.request(f.admin, "POST", "/public/quizzes/"+f.quiz.ID+"/join", map[string]string{"name": "Admin Player", "pin": f.quiz.PIN}, nil, 200)
	f.control("restart")
	own := f.state(f.admin)
	f.request(f.admin, "POST", "/public/quizzes/"+f.quiz.ID+"/answers",
		map[string]string{"round_id": own.RoundID, "choice": own.Options[0].Key}, nil, 200)
	data = f.request(f.admin, "GET", base+"/state", nil, nil, 200)
	assertNoLeak(t, data, solution, true)
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	if state.OwnID != "" || state.OwnChoice != "" || state.OwnName != "" {
		t.Fatalf("moderation leaked the separate player's guess: %+v", state)
	}
	f.request(f.admin, "GET", "/present/"+f.quiz.ID, nil, nil, 404)
}

func TestQuizOverviewAndQRCodeShareExactJoinLink(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	base := "/public/quizzes/" + f.quiz.ID
	guest := testClient(t)
	f.request(guest, "GET", base, nil, nil, 404)
	f.request(guest, "GET", base+"/qr", nil, nil, 404)
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]bool{"open": true}, 200, &f.quiz)
	f.control("start")
	data := f.request(guest, "GET", base, nil, nil, 200)
	assertNoLeak(t, data, f.quiz.Persons[0], false)
	if bytes.Contains(data, []byte("image_url")) || bytes.Contains(data, []byte("options")) {
		t.Fatal("overview exposes the live picture or answer list before entering")
	}
	for _, origin := range []string{"", "https://quiz.example.org"} {
		f.app.mu.Lock()
		f.app.config.BaseURL = origin
		f.app.mu.Unlock()
		resp, err := guest.Get(f.http.URL + base + "/qr")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" ||
			!strings.Contains(resp.Header.Get("Cache-Control"), "no-store") {
			t.Fatalf("invalid QR response: %d %v", resp.StatusCode, resp.Header)
		}
		img, err := png.Decode(bytes.NewReader(raw))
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
			t.Fatalf("QR cannot be decoded: %v", err)
		}
		if origin == "" {
			origin = f.http.URL
		}
		if got, want := code.GetText(), origin+"/play/"+f.quiz.ID; got != want {
			t.Fatalf("QR target %q, want %q", got, want)
		}
	}
}
