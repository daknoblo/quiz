package quiz

import (
	"net/http"
	"net/url"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

type QuizOverview struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Phase       string `json:"phase"`
	Open        bool   `json:"open"`
	ImageCount  int    `json:"image_count"`
	PersonCount int    `json:"person_count"`
	PlayerCount int    `json:"player_count"`
	MaxPlayers  int    `json:"max_players"`
	Joined      bool   `json:"joined"`
	PlayerName  string `json:"player_name,omitempty"`
}

func overview(q *Quiz, r *http.Request) QuizOverview {
	v := QuizOverview{ID: q.ID, Title: q.Title, Phase: q.Phase, Open: q.Open,
		ImageCount: len(q.Images), PersonCount: len(q.Persons),
		PlayerCount: len(q.Participants), MaxPlayers: MaxPlayers}
	if p := q.player(r); p != nil {
		v.Joined, v.PlayerName = true, p.Name
	}
	return v
}

func (s *Server) visibleQuiz(r *http.Request) (*Quiz, error) {
	q, err := s.snapshot(r.PathValue("quiz"))
	if err != nil {
		return nil, err
	}
	_, admin := s.adminSession(r)
	if !q.Open && q.player(r) == nil && !admin {
		return nil, problem(404, "Quiz nicht gefunden / quiz not found")
	}
	return q, nil
}

func (s *Server) quizOverview(w http.ResponseWriter, r *http.Request) error {
	q, err := s.visibleQuiz(r)
	if err != nil {
		return err
	}
	s.json(w, 200, overview(q, r))
	return nil
}

func (s *Server) quizQR(w http.ResponseWriter, r *http.Request) error {
	q, err := s.visibleQuiz(r)
	if err != nil {
		return err
	}
	origin := s.config.BaseURL
	if origin == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		origin = (&url.URL{Scheme: scheme, Host: r.Host}).String()
	}
	data, err := qrcode.Encode(origin+"/play/"+q.ID, qrcode.Medium, 256)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Disposition", `inline; filename="quiz-qr.png"`)
	if _, err := w.Write(data); err != nil {
		s.log.Error("write quiz QR", "error", err)
	}
	return nil
}

func (s *Server) moderatorControl(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	if err := q.control(r.PathValue("action"), time.Now()); err != nil {
		return err
	}
	if err := s.store.Save(q); err != nil {
		return err
	}
	s.publish(q)
	s.json(w, 200, project(q, nil, time.Now()))
	return nil
}
