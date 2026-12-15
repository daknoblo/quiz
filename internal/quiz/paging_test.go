package quiz

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func pagingQuiz(images int) *Quiz {
	q := &Quiz{QuizMeta: QuizMeta{ID: "q", Phase: "lobby"}, Persons: []Person{{ID: "a", Name: "Alice"}, {ID: "b", Name: "Bert"}},
		Participants: []Participant{{ID: "p", Name: "Player"}}}
	for i := range images {
		q.Images = append(q.Images, Photo{ID: fmt.Sprint("img", i), PersonID: "a", Order: i})
	}
	return q
}

func control(t *testing.T, q *Quiz, status int, actions ...string) {
	t.Helper()
	for _, action := range actions {
		err := q.control(action, time.Now())
		if status == 0 && err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		if status != 0 {
			e, ok := err.(*httpError)
			if !ok || e.status != status {
				t.Fatalf("%s: got %v, want status %d", action, err, status)
			}
		}
	}
}

func TestPagingBackAndForwardOnlyChangesTheView(t *testing.T) {
	q := pagingQuiz(3)
	control(t, q, 409, "back")
	control(t, q, 0, "start")
	control(t, q, 409, "back") // an open round is never left
	control(t, q, 0, "reveal")
	control(t, q, 409, "back") // no earlier picture yet
	control(t, q, 0, "next", "skip", "next", "reveal")
	q.Rounds[0].Answers = []Answer{{PlayerID: "p", PersonID: "a", Elapsed: 1000}}
	before := q.standings()
	current := q.Current

	control(t, q, 0, "back")
	if q.shown() != &q.Rounds[1] || !q.viewing() || q.Current != current || q.Phase != "revealed" {
		t.Fatal("back must show the previous round without touching the live one")
	}
	control(t, q, 0, "back")
	if q.shown() != &q.Rounds[0] {
		t.Fatal("repeated back must reach the first picture")
	}
	control(t, q, 409, "back", "reveal", "skip", "restart")
	control(t, q, 0, "next")
	if q.shown() != &q.Rounds[1] || q.ViewRound != q.Rounds[1].ID {
		t.Fatal("next in a review must step forward, not start a round")
	}
	control(t, q, 0, "next")
	if q.viewing() || q.ViewRound != "" || q.shown() != q.round() || len(q.Rounds) != 3 {
		t.Fatalf("stepping forward must end at the current round: %+v", q.QuizMeta)
	}
	if after := q.standings(); fmt.Sprint(before) != fmt.Sprint(after) {
		t.Fatalf("paging changed the ranking: %v vs %v", before, after)
	}
	control(t, q, 0, "next")
	if q.Phase != "finished" || len(q.Rounds) != 3 {
		t.Fatal("after the review the quiz continues with a new round or the awards")
	}
}

func TestPagingEndsWithStopAndResetAndHidesFutureRounds(t *testing.T) {
	q := pagingQuiz(4)
	control(t, q, 0, "start", "reveal", "next", "reveal", "next", "reveal", "back", "back")
	if q.shown() != &q.Rounds[0] {
		t.Fatal("expected the first round in view")
	}
	control(t, q, 0, "stop")
	if q.ViewRound != "" || q.Phase != "finished" {
		t.Fatal("stop must leave the review")
	}
	q = pagingQuiz(3)
	control(t, q, 0, "start", "reveal", "next", "reveal", "back")
	control(t, q, 0, "reset")
	if q.ViewRound != "" || len(q.Rounds) != 0 || q.Phase != "lobby" {
		t.Fatal("reset must clear the review")
	}
	// A stale or foreign view pointer never exposes the current or a later round.
	q = pagingQuiz(3)
	control(t, q, 0, "start", "reveal", "next")
	q.ViewRound = q.Current
	if q.viewing() || q.shown() != q.round() {
		t.Fatal("the current round is never a review")
	}
	q.ViewRound = "unknown"
	if q.viewing() || q.shown() != q.round() {
		t.Fatal("an unknown view must fall back to the current round")
	}
	control(t, q, 0, "reveal")
	if q.ViewRound != "" {
		t.Fatal("stale view pointer was kept")
	}
}

// threeRoundFixture plays image 0 (resolved), 1 (skipped) and 2 (resolved); the quiz is left on round 3, revealed.
func threeRoundFixture(t *testing.T) (*fixture, *http.Client, []Person) {
	t.Helper()
	f := newFixture(t)
	persons := f.quiz.Persons
	for i, p := range persons {
		f.upload(p, fmt.Sprintf("Begleittext %d", i+1))
	}
	player := f.openAndJoin("Player")
	loginAdmin(f)
	return f, player, persons
}

func moderatorState(f *fixture) PublicState {
	f.t.Helper()
	var v PublicState
	if err := json.Unmarshal(f.request(f.admin, "GET", "/moderate/"+f.quiz.ID+"/state", nil, nil, 200), &v); err != nil {
		f.t.Fatal(err)
	}
	return v
}

func TestRoundViewAcrossAllScreens(t *testing.T) {
	f, player, persons := threeRoundFixture(t)
	base := "/public/quizzes/" + f.quiz.ID
	f.control("start")
	first := f.state(player)
	f.request(player, "POST", base+"/answers", map[string]string{"round_id": first.RoundID, "choice": first.Options[0].Key}, nil, 200)
	f.control("reveal")
	f.control("next")
	f.control("skip")
	f.control("next")
	f.control("reveal")
	scores := func() string { return string(f.api("GET", "/quizzes/"+f.quiz.ID+"/results", nil, 200, nil)) }
	ranking := scores()

	events, err := player.Get(f.http.URL + base + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = events.Body.Close() }()
	scanner := bufio.NewScanner(events.Body)
	if _, err := readSSEState(scanner); err != nil {
		t.Fatal(err)
	}

	f.control("back")
	if f.quiz.ViewRound == "" || f.quiz.ViewRound == f.quiz.Current {
		t.Fatalf("management state lacks a separate view_round: %+v", f.quiz.QuizMeta)
	}
	raw, err := readSSEState(scanner)
	if err != nil {
		t.Fatal(err)
	}
	var live PublicState
	if err := json.Unmarshal(raw, &live); err != nil {
		t.Fatal(err)
	}
	// Round 2 was skipped: its review shows neither picture nor solution.
	if live.ViewRound == "" || live.Phase != "skipped" || live.RoundNo != 2 || live.ImageURL != "" || live.Reveal != nil || live.Summary != nil || live.FinalePending {
		t.Fatalf("SSE view of the skipped round: %+v", live)
	}
	assertNoLeak(t, raw, persons[1], true)
	assertNoLeak(t, raw, persons[2], true)
	mod := moderatorState(f)
	if mod.ViewRound != live.ViewRound || mod.OriginalURL != "" || mod.ImageURL != "" || mod.Reveal != nil {
		t.Fatalf("moderator view of the skipped round: %+v", mod)
	}
	modRaw := f.request(f.admin, "GET", "/moderate/"+f.quiz.ID+"/state", nil, nil, 200)
	assertNoLeak(t, modRaw, persons[1], true)
	assertNoLeak(t, modRaw, persons[2], true)

	f.control("back")
	first = f.state(player)
	if first.ViewRound == "" || first.Phase != "revealed" || first.RoundNo != 1 || first.Reveal == nil || first.Reveal.Name != persons[0].Name ||
		first.ImageURL == "" || first.Text != "Begleittext 1" || first.Summary == nil {
		t.Fatalf("review of the first round: %+v", first)
	}
	if first.Reveal.Answered != true || first.Reveal.AnswerName == "" {
		t.Fatal("participants must see their own result in the review")
	}
	f.request(player, "GET", first.ImageURL, nil, nil, 200)
	mod = moderatorState(f)
	if mod.OriginalURL == "" || mod.RoundNo != 1 {
		t.Fatalf("moderator review lacks the original: %+v", mod)
	}
	f.request(f.admin, "GET", mod.OriginalURL, nil, nil, 200)
	f.request(player, "GET", mod.OriginalURL, nil, nil, 404)
	modRaw = f.request(f.admin, "GET", "/moderate/"+f.quiz.ID+"/state", nil, nil, 200)
	assertNoLeak(t, modRaw, persons[2], true) // the future solution stays hidden
	assertNoLeak(t, f.request(player, "GET", base+"/state", nil, nil, 200), persons[2], true)

	// Participants must not guess in a review, and nothing but the view moves.
	f.request(player, "POST", base+"/answers", map[string]string{"round_id": first.RoundID, "choice": first.Options[1].Key}, nil, 409)
	f.api("POST", "/quizzes/"+f.quiz.ID+"/control/back", nil, 409, nil)
	for _, action := range []string{"reveal", "skip", "restart"} {
		f.api("POST", "/quizzes/"+f.quiz.ID+"/control/"+action, nil, 409, nil)
	}
	if got := scores(); got != ranking {
		t.Fatalf("paging changed the ranking:\n%s\n%s", got, ranking)
	}
	f.control("next")
	if skipped := f.state(player); skipped.Phase != "skipped" || skipped.RoundNo != 2 {
		t.Fatalf("forward from round 1: %+v", skipped)
	}
	f.control("next")
	back := f.state(player)
	if back.ViewRound != "" || back.RoundNo != 3 || back.Phase != "revealed" || back.Reveal == nil || back.Reveal.Name != persons[2].Name {
		t.Fatalf("forward must return to the current round: %+v", back)
	}
	f.request(player, "GET", first.ImageURL, nil, nil, 404)
	f.request(player, "POST", base+"/answers", map[string]string{"round_id": back.RoundID, "choice": back.Options[0].Key}, nil, 409)
	f.control("next")
	if state := f.state(player); state.Phase != "finished" || state.RoundNo != 3 {
		t.Fatalf("after the review the quiz continues: %+v", state)
	}
}

func TestOpenRoundNeverPagesAndHidesItsSolutionAfterReview(t *testing.T) {
	f, player, persons := threeRoundFixture(t)
	f.control("start")
	f.control("reveal")
	f.control("next")
	f.api("POST", "/quizzes/"+f.quiz.ID+"/control/back", nil, 409, nil)
	f.request(f.admin, "POST", "/moderate/"+f.quiz.ID+"/control/back", nil, nil, 403)
	f.control("skip")
	f.control("back")
	f.control("next")
	f.control("next")
	state := f.state(player)
	if state.Phase != "question" || state.RoundNo != 3 || state.ViewRound != "" {
		t.Fatalf("new round after the review: %+v", state)
	}
	assertNoLeak(t, f.request(player, "GET", "/public/quizzes/"+f.quiz.ID+"/state", nil, nil, 200), persons[2], true)
	f.request(player, "POST", "/public/quizzes/"+f.quiz.ID+"/answers", map[string]string{"round_id": state.RoundID, "choice": state.Options[0].Key}, nil, 200)
}

func TestPagingControlNeedsAdminAuthorization(t *testing.T) {
	f, player, _ := threeRoundFixture(t)
	f.control("start")
	f.control("reveal")
	f.control("next")
	f.control("reveal")
	f.request(player, "POST", "/moderate/"+f.quiz.ID+"/control/back", nil, nil, 401)
	f.request(testClient(t), "POST", "/api/v1/quizzes/"+f.quiz.ID+"/control/back", nil, nil, 401)
	f.request(testClient(t), "POST", "/api/v1/quizzes/"+f.quiz.ID+"/control/back", nil, map[string]string{"Authorization": "Bearer wrong"}, 401)
	if moderatorState(f).ViewRound != "" {
		t.Fatal("an unauthorized request paged the quiz")
	}
	f.control("back")
	if moderatorState(f).ViewRound == "" {
		t.Fatal("authorized paging failed")
	}
}

func TestViewRoundSurvivesRestart(t *testing.T) {
	f, _, _ := threeRoundFixture(t)
	f.control("start")
	f.control("reveal")
	f.control("next")
	f.control("reveal")
	f.control("back")
	second, err := OpenStore(f.app.config.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()
	saved, err := second.Get(f.quiz.ID)
	if err != nil || saved.ViewRound != saved.Rounds[0].ID || !saved.viewing() {
		t.Fatalf("review not persisted: %v %+v", err, saved.QuizMeta)
	}
}

func TestAdvanceIsSkipForOpenRoundsAndNextOtherwise(t *testing.T) {
	q := pagingQuiz(3)
	control(t, q, 409, "advance") // nothing to advance in the lobby
	control(t, q, 0, "start")
	q.Rounds[0].Answers = []Answer{{PlayerID: "p", PersonID: "a", Elapsed: 500}}
	control(t, q, 0, "advance")
	if q.Phase != "skipped" || q.Rounds[0].Status != "skipped" || len(q.Rounds) != 1 {
		t.Fatalf("an open round must be skipped: %s %+v", q.Phase, q.Rounds[0])
	}
	if got := q.standings(); got[0].Points != 0 || got[0].Hits != 0 || got[0].Attempts != 1 || got[0].TotalTime != 500 {
		t.Fatalf("skipping scores nothing but keeps the time: %+v", got)
	}
	control(t, q, 0, "advance")
	if q.Phase != "question" || len(q.Rounds) != 2 {
		t.Fatalf("a skipped round continues with the next one: %s", q.Phase)
	}
	control(t, q, 0, "reveal", "advance", "reveal", "back")
	if !q.viewing() {
		t.Fatal("expected a review")
	}
	control(t, q, 0, "advance")
	if q.viewing() || len(q.Rounds) != 3 || q.Phase != "revealed" {
		t.Fatalf("advance in a review steps forward only: %s %d", q.Phase, len(q.Rounds))
	}
	control(t, q, 0, "advance")
	if q.Phase != "finished" {
		t.Fatal("advance after the last picture opens the awards")
	}
	control(t, q, 409, "advance")
}
