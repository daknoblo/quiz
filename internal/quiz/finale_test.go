package quiz

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestPersonalRevealIncludesWrongGuessAndStoredTime(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	right := f.openAndJoin("Right Player")
	wrong := f.openAndJoin("Wrong Player")
	other := f.openAndJoin("Other Right")
	missed := f.openAndJoin("No Guess")
	rightID, wrongID, otherID := f.state(right).OwnID, f.state(wrong).OwnID, f.state(other).OwnID
	missedID := f.state(missed).OwnID
	csrf := loginAdmin(f)
	f.control("start")
	f.api("POST", "/quizzes/"+f.quiz.ID+"/control/reveal-result", nil, 409, nil)
	f.app.mu.Lock()
	q, err := f.app.store.Get(f.quiz.ID)
	if err == nil {
		q.round().Answers = []Answer{
			{PlayerID: rightID, PersonID: q.Images[0].PersonID, Elapsed: 1000},
			{PlayerID: otherID, PersonID: q.Images[0].PersonID, Elapsed: 2000},
			{PlayerID: wrongID, PersonID: q.Persons[1].ID, Elapsed: 750},
		}
		err = f.app.store.Save(q)
		if err == nil {
			f.app.publish(q)
		}
	}
	f.app.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if f.state(wrong).Reveal != nil {
		t.Fatal("result sent before reveal")
	}
	f.control("reveal")
	state := f.state(wrong)
	result := state.Reveal
	if result == nil || result.Correct || !result.Answered || result.AnswerName != f.quiz.Persons[1].Name ||
		result.Elapsed == nil || *result.Elapsed != 750 || result.Points != 0 {
		t.Fatalf("wrong guess/time not shown: %+v", result)
	}
	correct := f.state(right).Reveal
	if correct == nil || !correct.Correct || correct.Points != 1492 || correct.BasePoints != 1000 || correct.BonusPoints != 492 {
		t.Fatalf("incorrect point breakdown: %+v", correct)
	}
	noGuess := f.state(missed).Reveal
	if noGuess == nil || noGuess.Answered || noGuess.Elapsed != nil || noGuess.Correct {
		t.Fatal("missed guess confused with wrong/instant guess")
	}
	if !state.FinalePending || len(state.Standings) != 0 {
		t.Fatal("last-round standings spoil the finale")
	}
	f.control("next")
	state = f.state(right)
	if state.Finale == nil || state.Finale.Revealed != 0 || state.Finale.Total != 4 || state.Finale.Complete || len(state.Standings) != 0 {
		t.Fatalf("finale was not initially hidden: %+v", state)
	}
	base := "/public/quizzes/" + f.quiz.ID
	f.request(right, "GET", base+"/results/"+rightID, nil, nil, 404)
	f.request(right, "GET", base+"/results/"+wrongID, nil, nil, 404)
	f.request(right, "POST", "/moderate/"+f.quiz.ID+"/control/reveal-result", nil, nil, 401)
	response, err := right.Get(f.http.URL + base + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	scanner := bufio.NewScanner(response.Body)
	raw, err := readSSEState(scanner)
	if err != nil {
		t.Fatal(err)
	}
	var event PublicState
	if err := json.Unmarshal(raw, &event); err != nil || len(event.Standings) != 0 {
		t.Fatal("SSE exposed unrevealed standings")
	}
	modControl := func() PublicState {
		t.Helper()
		data := f.request(f.admin, "POST", "/moderate/"+f.quiz.ID+"/control/reveal-result", nil, map[string]string{"X-CSRF-Token": csrf}, 200)
		var v PublicState
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	state = modControl()
	if len(state.Standings) != 2 || state.Finale.Revealed != 2 {
		t.Fatal("tied last place was not revealed as a group")
	}
	for _, row := range state.Standings {
		if row.Rank != 3 || (row.ID != wrongID && row.ID != missedID) {
			t.Fatalf("higher place leaked early: %+v", row)
		}
		if row.ID == wrongID && (row.TotalTime != 750 || row.Time != 0 || row.Attempts != 1) {
			t.Fatal("wrong-guess time was discarded or used as ranking tie-breaker")
		}
	}
	raw, err = readSSEState(scanner)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &event); err != nil || len(event.Standings) != 2 {
		t.Fatal("SSE did not synchronize the unveiled group")
	}
	f.request(right, "GET", base+"/results/"+rightID, nil, nil, 404)
	var rounds []RoundResult
	if err := json.Unmarshal(f.request(right, "GET", base+"/results/"+wrongID, nil, nil, 200), &rounds); err != nil {
		t.Fatal(err)
	}
	if len(rounds) != 1 || rounds[0].Elapsed == nil || *rounds[0].Elapsed != 750 || rounds[0].Correct == nil || *rounds[0].Correct {
		t.Fatal("wrong guess details missing")
	}
	second, err := OpenStore(f.app.config.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()
	saved, err := second.Get(f.quiz.ID)
	if err != nil || len(saved.RevealedResults) != 2 {
		t.Fatalf("ceremony progress not persisted: %v", err)
	}
	foundWrongTime := false
	for _, answer := range saved.round().Answers {
		if answer.PlayerID == wrongID && answer.Elapsed == 750 {
			foundWrongTime = true
		}
	}
	if !foundWrongTime {
		t.Fatal("wrong-guess time was not persisted")
	}
	state = modControl()
	if len(state.Standings) != 3 || state.Finale.Complete {
		t.Fatal("second place unveiling failed")
	}
	state = modControl()
	if len(state.Standings) != 4 || !state.Finale.Complete || state.Standings[0].ID != rightID {
		t.Fatal("winner not revealed last")
	}
	f.api("POST", "/quizzes/"+f.quiz.ID+"/control/reveal-result", nil, 409, nil)
	f.control("reset")
	state = f.state(right)
	if state.Finale != nil || len(state.Standings) != 0 {
		t.Fatal("reset retained ceremony state")
	}
	f.request(right, "GET", base+"/results/"+wrongID, nil, nil, 404)
}

func TestModeratorOriginalRequiresResolvedCurrentRound(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	player := f.openAndJoin("Player")
	loginAdmin(f)
	f.control("start")
	before := f.state(player)
	original := "/moderate/" + f.quiz.ID + "/original/" + strings.TrimPrefix(before.ImageURL, "/media/")
	f.request(f.admin, "GET", original, nil, nil, 404)
	f.request(player, "GET", original, nil, nil, 404)
	var state PublicState
	if err := json.Unmarshal(f.request(f.admin, "GET", "/moderate/"+f.quiz.ID+"/state", nil, nil, 200), &state); err != nil {
		t.Fatal(err)
	}
	if state.OriginalURL != "" {
		t.Fatal("original URL sent before reveal")
	}
	f.control("reveal")
	if f.state(player).OriginalURL != "" {
		t.Fatal("participant received an original URL")
	}
	if err := json.Unmarshal(f.request(f.admin, "GET", "/moderate/"+f.quiz.ID+"/state", nil, nil, 200), &state); err != nil {
		t.Fatal(err)
	}
	if state.OriginalURL != original {
		t.Fatal("revealed moderator original missing")
	}
	f.request(f.admin, "GET", original, nil, nil, 200)
	f.request(player, "GET", original, nil, nil, 404)
	f.control("restart")
	f.request(f.admin, "GET", original, nil, nil, 404)
}

func TestShareTextCarriesPINOnlyForAdmins(t *testing.T) {
	f := newFixture(t)
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]any{"open": true, "pin": "0123", "title": "Team <Quiz> & Co"}, 200, &f.quiz)
	base := "/public/quizzes/" + f.quiz.ID
	link := f.http.URL + "/q/" + f.quiz.ShortID
	var share ShareInfo
	f.api("GET", "/quizzes/"+f.quiz.ID+"/share", nil, 200, &share)
	want := "Quiz: Team <Quiz> & Co\nLink: " + link + "\nQuiz-ID: " + f.quiz.ShortID + "\nPIN: 0123"
	if share.Text != want || share.PIN != "0123" || share.URL != link || share.ShortID != f.quiz.ShortID {
		t.Fatalf("admin share text:\n%s\nwant:\n%s", share.Text, want)
	}
	if !strings.Contains(share.HTML, `<a href="`+link+`">`) || !strings.Contains(share.HTML, "Team &lt;Quiz&gt; &amp; Co") ||
		strings.Contains(share.HTML, "<Quiz>") || !strings.Contains(share.HTML, "PIN: <strong>0123</strong>") {
		t.Fatalf("admin share HTML is not safe, clickable markup: %s", share.HTML)
	}
	f.request(f.admin, "GET", "/admin/api/quizzes/"+f.quiz.ID+"/share", nil, nil, 401)
	loginAdmin(f)
	f.request(f.admin, "GET", "/admin/api/quizzes/"+f.quiz.ID+"/share", nil, nil, 200)

	guest := testClient(t)
	f.request(guest, "GET", base+"/share", nil, nil, 404)
	player := f.openAndJoin("Player")
	for _, client := range []*http.Client{player, f.admin} {
		raw := f.request(client, "GET", base+"/share", nil, nil, 200)
		if bytes.Contains(raw, []byte("0123")) || bytes.Contains(raw, []byte(`"pin"`)) {
			t.Fatalf("public share leaked the PIN: %s", raw)
		}
		var public ShareInfo
		if err := json.Unmarshal(raw, &public); err != nil || strings.Contains(public.Text, "PIN") || !strings.Contains(public.Text, link) {
			t.Fatalf("public share text: %v %s", err, raw)
		}
	}
	// The link does not depend on the PIN, so rotating it keeps every shared link valid.
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]string{"pin": "0987"}, 200, &f.quiz)
	f.api("GET", "/quizzes/"+f.quiz.ID+"/share", nil, 200, &share)
	if share.URL != link || share.PIN != "0987" {
		t.Fatalf("share after PIN change: %+v", share)
	}
}

func TestOverviewCountsPlayersInsteadOfPhotoPersons(t *testing.T) {
	f := newFixture(t)
	var firstID string
	for i, name := range []string{"One", "Two", "Three", "Four", "Five"} {
		player := f.openAndJoin(name)
		state := f.state(player)
		if state.Total != i+1 {
			t.Fatal("state participant count is stale")
		}
		if i == 0 {
			firstID = state.OwnID
		}
	}
	var info QuizOverview
	guest := testClient(t)
	token := map[string]string{"Authorization": "Bearer " + f.app.config.APIToken}
	base := "/public/quizzes/" + f.quiz.ID
	if err := json.Unmarshal(f.request(guest, "GET", base, nil, token, 200), &info); err != nil {
		t.Fatal(err)
	}
	if info.PlayerCount != 5 || info.MaxPlayers != 30 || info.PersonCount != 3 {
		t.Fatalf("incorrect overview counts: %+v", info)
	}
	f.api("DELETE", "/quizzes/"+f.quiz.ID+"/participants/"+firstID, nil, 200, nil)
	if err := json.Unmarshal(f.request(guest, "GET", base, nil, token, 200), &info); err != nil || info.PlayerCount != 4 {
		t.Fatal("removed participant still counted")
	}
}

func TestSkippedRoundDetailsDoNotRevealSolution(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	player := f.openAndJoin("Player")
	f.control("start")
	state := f.state(player)
	f.request(player, "POST", "/public/quizzes/"+f.quiz.ID+"/answers", map[string]string{"round_id": state.RoundID, "choice": state.Options[0].Key}, nil, 200)
	f.control("skip")
	f.control("next")
	f.control("reveal-result")
	var rows []RoundResult
	data := f.request(player, "GET", "/public/quizzes/"+f.quiz.ID+"/results/"+state.OwnID, nil, nil, 200)
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].SolutionName != "" || rows[0].Correct != nil || rows[0].Points != 0 || rows[0].Elapsed == nil {
		t.Fatalf("skipped solution exposed or time lost: %s", data)
	}
}
