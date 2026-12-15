package quiz

import (
	"net/http"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

type FinaleState struct {
	Revealed int  `json:"revealed"`
	Total    int  `json:"total"`
	Complete bool `json:"complete"`
}

type RoundResult struct {
	Round        int    `json:"round"`
	Status       string `json:"status"`
	Answered     bool   `json:"answered"`
	AnswerName   string `json:"answer_name,omitempty"`
	SolutionName string `json:"solution_name,omitempty"`
	Correct      *bool  `json:"correct"`
	Elapsed      *int64 `json:"elapsed_ms"`
	BasePoints   int    `json:"base_points"`
	BonusPoints  int    `json:"bonus_points"`
	Points       int    `json:"points"`
}

func (q *Quiz) answerPoints(r Round, a Answer) int {
	p := q.photo(r.ImageID)
	if r.Status != "revealed" || p == nil || p.PersonID != a.PersonID {
		return 0
	}
	seconds := r.BonusSeconds
	if seconds == 0 {
		seconds = q.BonusSeconds
	}
	if seconds == 0 {
		seconds = DefaultBonusSeconds
	}
	return points(a.Elapsed, seconds)
}

type SummaryRow struct {
	Rank    int    `json:"rank"`
	Name    string `json:"name"`
	Elapsed int64  `json:"elapsed_ms"`
	Points  int    `json:"points"`
}

type RoundSummary struct {
	Correct int          `json:"correct"`
	Total   int          `json:"total"`
	Top     []SummaryRow `json:"top"`
}

// SummaryTop is the number of fastest correct guesses a round overview lists.
const SummaryTop = 5

// summary lists the fastest correct guesses of one resolved round; equal times share a place.
func (q *Quiz) summary(r Round) *RoundSummary {
	s := &RoundSummary{Total: len(q.Participants), Top: []SummaryRow{}}
	for _, a := range r.Answers {
		pts := q.answerPoints(r, a)
		if pts == 0 {
			continue
		}
		name := ""
		for _, p := range q.Participants {
			if p.ID == a.PlayerID {
				name = p.Name
			}
		}
		if name == "" {
			continue
		}
		s.Correct++
		s.Top = append(s.Top, SummaryRow{Name: name, Elapsed: a.Elapsed, Points: pts})
	}
	sort.SliceStable(s.Top, func(i, j int) bool {
		a, b := s.Top[i], s.Top[j]
		if a.Elapsed != b.Elapsed {
			return a.Elapsed < b.Elapsed
		}
		return nameKey(a.Name) < nameKey(b.Name)
	})
	for i := range s.Top {
		s.Top[i].Rank = i + 1
		if i > 0 && s.Top[i].Elapsed == s.Top[i-1].Elapsed {
			s.Top[i].Rank = s.Top[i-1].Rank
		}
	}
	if len(s.Top) > SummaryTop {
		s.Top = s.Top[:SummaryTop]
	}
	return s
}

func (q *Quiz) resultVisible(id string) bool {
	return q.Phase == "finished" && slices.Contains(q.RevealedResults, id)
}

func (q *Quiz) revealNextResult() error {
	if q.Phase != "finished" {
		return problem(409, "Siegerehrung erst am Ende / awards start after the quiz ends")
	}
	rows := q.standings()
	rank := 0
	for _, row := range rows {
		if !q.resultVisible(row.ID) {
			rank = max(rank, row.Rank)
		}
	}
	if rank == 0 {
		return problem(409, "Alle Plätze sind aufgedeckt / all places are revealed")
	}
	for _, row := range rows {
		if row.Rank == rank && !q.resultVisible(row.ID) {
			q.RevealedResults = append(q.RevealedResults, row.ID)
		}
	}
	return nil
}

func (s *Server) viewer(q *Quiz, r *http.Request) (*Participant, error) {
	if strings.HasPrefix(r.URL.Path, "/moderate/") {
		if _, admin := s.adminSession(r); !admin {
			return nil, problem(401, "Admin-Anmeldung erforderlich / admin login required")
		}
		return nil, nil
	}
	player := q.player(r)
	if player == nil {
		return nil, problem(401, "Bitte beitreten / please join")
	}
	return player, nil
}

func (s *Server) resultDetails(w http.ResponseWriter, r *http.Request) error {
	q, err := s.snapshot(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	management := strings.HasPrefix(r.URL.Path, "/quizzes/") && s.adminAccess(r)
	if !management {
		if _, err := s.viewer(q, r); err != nil {
			return err
		}
	}
	id := r.PathValue("participant")
	exists := slices.ContainsFunc(q.Participants, func(p Participant) bool { return p.ID == id })
	if !exists || (!management && !q.resultVisible(id)) {
		return problem(404, "Ergebnis noch nicht freigegeben / result not revealed")
	}
	rows := make([]RoundResult, 0, len(q.Rounds))
	for i, round := range q.Rounds {
		row := RoundResult{Round: i + 1, Status: round.Status}
		if round.Status == "revealed" {
			p := q.photo(round.ImageID)
			if p == nil || q.person(p.PersonID) == nil {
				return problem(500, "Ungültige Bildzuordnung / invalid image assignment")
			}
			row.SolutionName = q.person(p.PersonID).Name
		}
		for _, answer := range round.Answers {
			if answer.PlayerID != id {
				continue
			}
			row.Answered, row.Elapsed = true, &answer.Elapsed
			if person := q.person(answer.PersonID); person != nil {
				row.AnswerName = person.Name
			}
			row.Points = q.answerPoints(round, answer)
			correct := row.Points > 0
			if round.Status == "revealed" {
				row.Correct = &correct
			}
			if correct {
				row.BasePoints, row.BonusPoints = 1000, row.Points-1000
			}
		}
		rows = append(rows, row)
	}
	s.json(w, 200, rows)
	return nil
}

func projectModerator(q *Quiz, now time.Time) PublicState {
	v := project(q, nil, now)
	if q.Phase == "lobby" {
		v.UncoveredImages = q.uncoveredImages()
	}
	if round := q.shown(); q.Phase != "finished" && round != nil && round.Status == "revealed" {
		v.OriginalURL = "/moderate/" + q.ID + "/original/" + round.Media
	}
	return v
}

func (s *Server) revealedOriginal(w http.ResponseWriter, r *http.Request) error {
	q, err := s.snapshot(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	round := q.shown()
	_, admin := s.adminSession(r)
	if !admin || q.Phase == "finished" || round == nil || round.Status != "revealed" || round.Media != r.PathValue("cap") {
		return problem(404, "Bild nicht freigegeben / image not revealed")
	}
	p := q.photo(round.ImageID)
	if p == nil {
		return problem(404, "Bild nicht gefunden / image not found")
	}
	return s.streamImage(w, r, filepath.Join(s.imageDir(q.ID), p.Original))
}
