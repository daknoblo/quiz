package quiz

import (
	"net/http"
	"net/url"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

type QuizOverview struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Phase        string `json:"phase"`
	Open         bool   `json:"open"`
	ImageCount   int    `json:"image_count"`
	PersonCount  int    `json:"person_count"`
	PlayerCount  int    `json:"player_count"`
	MaxPlayers   int    `json:"max_players"`
	Joined       bool   `json:"joined"`
	PlayerName   string `json:"player_name,omitempty"`
	BonusSeconds int    `json:"bonus_seconds"`
	PINRequired  bool   `json:"pin_required"`
	JoinURL      string `json:"join_url,omitempty"`
	CanSharePIN  bool   `json:"can_share_pin"`
}

func (s *Server) overview(q *Quiz, r *http.Request) QuizOverview {
	v := QuizOverview{ID: q.ID, Title: q.Title, Phase: q.Phase, Open: q.Open,
		ImageCount: len(q.Images), PersonCount: len(q.Persons),
		PlayerCount: len(q.Participants), MaxPlayers: MaxPlayers}
	v.BonusSeconds, v.PINRequired = q.BonusSeconds, true
	if p := q.player(r); p != nil {
		v.Joined, v.PlayerName = true, p.Name
	}
	v.CanSharePIN = s.adminAccess(r) || q.player(r) != nil
	if v.CanSharePIN {
		v.JoinURL = s.joinURL(r, q, true)
	}
	return v
}

func (s *Server) visibleQuiz(r *http.Request) (*Quiz, error) {
	q, err := s.snapshot(r.PathValue("quiz"))
	if err != nil {
		return nil, err
	}
	admin := s.adminAccess(r)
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
	s.json(w, 200, s.overview(q, r))
	return nil
}

func (s *Server) quizQR(w http.ResponseWriter, r *http.Request) error {
	q, err := s.visibleQuiz(r)
	if err != nil {
		return err
	}
	withPIN := r.URL.Query().Get("include_pin") == "1"
	if withPIN {
		if !s.adminAccess(r) && q.player(r) == nil {
			return problem(403, "PIN-QR erst nach Beitritt / PIN QR requires quiz participation")
		}
	}
	// Whole-sized modules stay sharp as invitation URLs increase QR density.
	data, err := qrcode.Encode(s.joinURL(r, q, withPIN), qrcode.Medium, -8)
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

func (s *Server) joinURL(r *http.Request, q *Quiz, withPIN bool) string {
	origin := s.config.BaseURL
	if origin == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		origin = (&url.URL{Scheme: scheme, Host: r.Host}).String()
	}
	link := origin + "/play/" + q.ID
	if withPIN {
		link += "#invite=" + s.invitation(q)
	}
	return link
}

func (s *Server) shareQuiz(w http.ResponseWriter, r *http.Request) error {
	q, err := s.snapshot(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	if !s.adminAccess(r) && q.player(r) == nil {
		return problem(403, "Einladungslink erst nach Beitritt / invitation requires quiz participation")
	}
	s.json(w, 200, map[string]string{"url": s.joinURL(r, q, true)})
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
	s.json(w, 200, s.viewerState(q, nil, r))
	return nil
}
