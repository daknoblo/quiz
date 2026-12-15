package quiz

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"
)

func summaryQuiz(n int) *Quiz {
	q := &Quiz{QuizMeta: QuizMeta{ID: "q", BonusSeconds: 60}, Persons: []Person{{ID: "a", Name: "Alice"}, {ID: "b", Name: "Bert"}},
		Images: []Photo{{ID: "img", PersonID: "a"}}}
	for i := range n {
		q.Participants = append(q.Participants, Participant{ID: fmt.Sprint("p", i), Name: fmt.Sprintf("Player %02d", i)})
	}
	return q
}

func TestRoundSummaryListsFastestFiveCorrectGuesses(t *testing.T) {
	q := summaryQuiz(9)
	r := Round{ImageID: "img", Status: "revealed", Answers: []Answer{
		{PlayerID: "p0", PersonID: "b", Elapsed: 100}, // faster, but wrong
		{PlayerID: "p1", PersonID: "a", Elapsed: 5000},
		{PlayerID: "p2", PersonID: "a", Elapsed: 1234},
		{PlayerID: "p3", PersonID: "a", Elapsed: 9000},
		{PlayerID: "p4", PersonID: "a", Elapsed: 2000},
		{PlayerID: "p5", PersonID: "a", Elapsed: 7000},
		{PlayerID: "p6", PersonID: "a", Elapsed: 8000},
	}}
	s := q.summary(r)
	if s.Correct != 6 || s.Total != 9 || len(s.Top) != SummaryTop {
		t.Fatalf("counts: %+v", s)
	}
	want := []string{"Player 02", "Player 04", "Player 01", "Player 05", "Player 06"}
	for i, row := range s.Top {
		if row.Name != want[i] || row.Rank != i+1 || row.Points != q.answerPoints(r, Answer{PersonID: "a", Elapsed: row.Elapsed}) {
			t.Fatalf("row %d: %+v", i, row)
		}
	}
	if s.Top[0].Points != 1490 {
		t.Fatalf("round points: %+v", s.Top[0])
	}
}

func TestRoundSummaryFewerThanFiveAndNobodyCorrect(t *testing.T) {
	q := summaryQuiz(4)
	two := q.summary(Round{ImageID: "img", Status: "revealed", Answers: []Answer{
		{PlayerID: "p1", PersonID: "a", Elapsed: 3000}, {PlayerID: "p0", PersonID: "a", Elapsed: 1000}, {PlayerID: "p2", PersonID: "b", Elapsed: 10}}})
	if two.Correct != 2 || two.Total != 4 || len(two.Top) != 2 || two.Top[0].Name != "Player 00" {
		t.Fatalf("fewer than five: %+v", two)
	}
	none := q.summary(Round{ImageID: "img", Status: "revealed", Answers: []Answer{{PlayerID: "p2", PersonID: "b", Elapsed: 10}}})
	if none.Correct != 0 || none.Total != 4 || none.Top == nil || len(none.Top) != 0 {
		t.Fatalf("nobody correct must be an empty list, not null: %+v", none)
	}
	if raw, _ := json.Marshal(none); !bytes.Contains(raw, []byte(`"top":[]`)) {
		t.Fatalf("top serialized as %s", raw)
	}
	if empty := q.summary(Round{ImageID: "img", Status: "revealed"}); empty.Correct != 0 || len(empty.Top) != 0 {
		t.Fatal("round without guesses")
	}
}

func TestRoundSummaryTiesShareThePlaceAndAreOrderedByName(t *testing.T) {
	q := summaryQuiz(8)
	q.Participants[3].Name, q.Participants[1].Name = "alpha", "Zorro"
	r := Round{ImageID: "img", Status: "revealed", Answers: []Answer{
		{PlayerID: "p0", PersonID: "a", Elapsed: 500},
		{PlayerID: "p1", PersonID: "a", Elapsed: 2000},
		{PlayerID: "p2", PersonID: "a", Elapsed: 2000},
		{PlayerID: "p3", PersonID: "a", Elapsed: 2000},
		{PlayerID: "p4", PersonID: "a", Elapsed: 2500},
		{PlayerID: "p5", PersonID: "a", Elapsed: 2500},
		{PlayerID: "p6", PersonID: "a", Elapsed: 2500},
	}}
	s := q.summary(r)
	names, ranks := []string{}, []int{}
	for _, row := range s.Top {
		names, ranks = append(names, row.Name), append(ranks, row.Rank)
	}
	if fmt.Sprint(names) != "[Player 00 alpha Player 02 Zorro Player 04]" || fmt.Sprint(ranks) != "[1 2 2 2 5]" || s.Correct != 7 {
		t.Fatalf("ties: %v %v %+v", names, ranks, s)
	}
	if again := q.summary(r); fmt.Sprint(again.Top) != fmt.Sprint(s.Top) {
		t.Fatal("the order of equal times must be stable")
	}
}

func TestRoundSummaryReplacesRunningStandings(t *testing.T) {
	f, player, _ := threeRoundFixture(t)
	other := testClient(t)
	f.join(other, "Other", f.quiz.PIN, 200)
	f.control("start")
	ids := map[string]string{"Player": f.state(player).OwnID, "Other": f.state(other).OwnID}
	f.editQuiz(func(q *Quiz) {
		q.round().Answers = []Answer{{PlayerID: ids["Player"], PersonID: q.Images[0].PersonID, Elapsed: 4321},
			{PlayerID: ids["Other"], PersonID: q.Persons[1].ID, Elapsed: 100}}
	})
	if v := f.state(player); v.Summary != nil || len(v.Standings) != 0 {
		t.Fatal("summary before the reveal")
	}
	if raw := f.request(player, "GET", "/public/quizzes/"+f.quiz.ID+"/state", nil, nil, 200); bytes.Contains(raw, []byte(`"summary"`)) {
		t.Fatal("summary key sent before the reveal")
	}
	f.control("reveal")
	for name, client := range map[string]PublicState{"player": f.state(player), "other": f.state(other), "moderator": moderatorState(f)} {
		if len(client.Standings) != 0 || client.Finale != nil {
			t.Fatalf("%s still sees a running total: %+v", name, client.Standings)
		}
		s := client.Summary
		if s == nil || s.Correct != 1 || s.Total != 2 || len(s.Top) != 1 || s.Top[0].Name != "Player" || s.Top[0].Elapsed != 4321 || s.Top[0].Points != 1464 {
			t.Fatalf("%s summary: %+v", name, s)
		}
	}
	if own := f.state(other).Reveal; own == nil || own.Correct || !own.Answered || own.Points != 0 || *own.Elapsed != 100 {
		t.Fatalf("a wrong guess still shows the own result: %+v", own)
	}
	if own := f.state(player).Reveal; own == nil || !own.Correct || own.Points != 1464 || *own.Elapsed != 4321 {
		t.Fatalf("the own result is missing: %+v", own)
	}
	f.control("next")
	f.control("skip")
	if v := f.state(player); v.Summary != nil || len(v.Standings) != 0 {
		t.Fatal("a skipped round has no overview and no total")
	}
	f.control("next")
	f.control("reveal")
	f.control("next")
	if v := f.state(player); v.Summary != nil || v.Finale == nil {
		t.Fatal("the awards replace the round overview")
	}
}
