package quiz

import (
	"strings"
	"testing"
	"time"
)

func TestScoringHitsBeforeSpeed(t *testing.T) {
	q := Quiz{QuizMeta: QuizMeta{Phase: "lobby"}, Persons: []Person{{ID: "person"}},
		Images:       []Photo{{ID: "image", PersonID: "person"}},
		Participants: []Participant{{ID: "slow", Name: "Slow"}, {ID: "fast", Name: "Fast"}}}
	for i := range 4 {
		r := Round{ImageID: "image", Status: "revealed", Answers: []Answer{{PlayerID: "slow", PersonID: "person", Elapsed: 61000}}}
		if i < 3 {
			r.Answers = append(r.Answers, Answer{PlayerID: "fast", PersonID: "person", Elapsed: 0})
		}
		q.Rounds = append(q.Rounds, r)
	}
	got := q.standings()
	if got[0].ID != "slow" || got[0].Points != 4000 || got[1].Points != 4500 {
		t.Fatalf("hits must beat faster fewer hits: %+v", got)
	}
	for _, tc := range []struct {
		ms   int64
		want int
	}{{0, 1500}, {30000, 1250}, {60000, 1000}, {90000, 1000}} {
		if got := points(tc.ms, DefaultBonusSeconds); got != tc.want {
			t.Errorf("points(%d)=%d want %d", tc.ms, got, tc.want)
		}
	}
}

func TestRoundStateMachine(t *testing.T) {
	q := Quiz{QuizMeta: QuizMeta{Phase: "lobby"},
		Persons: []Person{{ID: "a"}, {ID: "b"}}, Images: []Photo{{ID: "image", PersonID: "a"}}}
	if !q.editable() || q.person("a") == nil || q.person("missing") != nil {
		t.Fatal("invalid fixture")
	}
	now := time.Now()
	if err := q.control("reveal", now); err == nil {
		t.Fatal("revealed without round")
	}
	if err := q.control("start", now); err != nil {
		t.Fatal(err)
	}
	if q.round().Started != now.UnixMilli() || q.round().Media == "" || q.editable() {
		t.Fatal("start failed")
	}
	if err := q.control("next", now); err == nil {
		t.Fatal("advanced without reveal")
	}
	if err := q.control("reveal", now); err != nil {
		t.Fatal(err)
	}
	if err := q.control("reveal", now); err == nil {
		t.Fatal("double reveal")
	}
	if err := q.control("next", now); err != nil || q.Phase != "finished" {
		t.Fatalf("finish: %v, %s", err, q.Phase)
	}
}

func TestNameValidation(t *testing.T) {
	for _, name := range []string{"<script>", "x\nx", "", " spaced", strings.Repeat("a", 41)} {
		if validName(name, 40) {
			t.Errorf("accepted %q", name)
		}
	}
	if !validName("Jörg O'Neil", 40) {
		t.Fatal("rejected international name")
	}
}
