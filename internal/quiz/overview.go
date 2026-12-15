package quiz

import (
	"html"
	"net/http"
	"net/url"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

type QuizOverview struct {
	ID           string `json:"id"`
	ShortID      string `json:"short_id"`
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
	JoinURL      string `json:"join_url"`
}

func (s *Server) overview(q *Quiz, r *http.Request) QuizOverview {
	v := QuizOverview{ID: q.ID, ShortID: q.ShortID, Title: q.Title, Phase: q.Phase, Open: q.Open,
		ImageCount: len(q.Images), PersonCount: len(q.Persons),
		PlayerCount: len(q.Participants), MaxPlayers: MaxPlayers,
		BonusSeconds: q.BonusSeconds, JoinURL: s.joinURL(r, q)}
	if p := q.player(r); p != nil {
		v.Joined, v.PlayerName = true, p.Name
	}
	return v
}

// visibleQuiz admits only admins and participants of the quiz. Everyone else
// gets the same 404 as for an unknown quiz, so nothing about a quiz is public.
func (s *Server) visibleQuiz(r *http.Request) (*Quiz, error) {
	q, err := s.snapshot(r.PathValue("quiz"))
	if err != nil {
		return nil, err
	}
	if q.player(r) == nil && !s.adminAccess(r) {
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
	// Whole-sized modules keep the code sharp when it is enlarged.
	data, err := qrcode.Encode(s.joinURL(r, q), qrcode.Medium, -8)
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

// joinURL is the direct link. It carries the short ID only, never the PIN.
func (s *Server) joinURL(r *http.Request, q *Quiz) string {
	origin := s.config.BaseURL
	if origin == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		origin = (&url.URL{Scheme: scheme, Host: r.Host}).String()
	}
	return origin + "/q/" + q.ShortID
}

// ShareInfo is what the share dialog shows and copies. PIN is set for admins only.
type ShareInfo struct {
	Title   string `json:"title"`
	ShortID string `json:"short_id"`
	URL     string `json:"url"`
	PIN     string `json:"pin,omitempty"`
	Text    string `json:"text"`
	HTML    string `json:"html"`
}

func shareInfo(title, shortID, link, pin string) ShareInfo {
	text := "Quiz: " + title + "\nLink: " + link + "\nQuiz-ID: " + shortID
	markup := "<p>Quiz: <strong>" + html.EscapeString(title) + "</strong><br>Link: <a href=\"" + html.EscapeString(link) + "\">" +
		html.EscapeString(link) + "</a><br>Quiz-ID: <strong>" + shortID + "</strong>"
	if pin != "" {
		text += "\nPIN: " + pin
		markup += "<br>PIN: <strong>" + html.EscapeString(pin) + "</strong>"
	}
	return ShareInfo{Title: title, ShortID: shortID, URL: link, PIN: pin, Text: text, HTML: markup + "</p>"}
}

// adminShare includes the PIN; it is only routed under the authenticated management API.
func (s *Server) adminShare(w http.ResponseWriter, r *http.Request) error {
	q, err := s.snapshot(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	s.json(w, 200, shareInfo(q.Title, q.ShortID, s.joinURL(r, q), q.PIN))
	return nil
}

// publicShare serves participants and the moderator view; it never contains the PIN.
func (s *Server) publicShare(w http.ResponseWriter, r *http.Request) error {
	q, err := s.visibleQuiz(r)
	if err != nil {
		return err
	}
	s.json(w, 200, shareInfo(q.Title, q.ShortID, s.joinURL(r, q), ""))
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
