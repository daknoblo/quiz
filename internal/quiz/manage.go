package quiz

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type endpoint func(http.ResponseWriter, *http.Request) error

func (s *Server) endpoint(fn endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			s.fail(w, err)
		}
	}
}

func (s *Server) manageRoutes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /quizzes", s.endpoint(s.listQuizzes))
	m.HandleFunc("POST /quizzes", s.endpoint(s.createQuiz))
	m.HandleFunc("GET /quizzes/{quiz}", s.endpoint(s.getQuiz))
	m.HandleFunc("GET /quizzes/{quiz}/share", s.endpoint(s.shareQuiz))
	m.HandleFunc("GET /quizzes/{quiz}/qr", s.endpoint(s.quizQR))
	m.HandleFunc("PUT /quizzes/{quiz}", s.endpoint(s.updateQuiz))
	m.HandleFunc("DELETE /quizzes/{quiz}", s.endpoint(s.deleteQuiz))
	m.HandleFunc("GET /quizzes/{quiz}/persons", s.endpoint(s.listPersons))
	m.HandleFunc("GET /quizzes/{quiz}/persons/{person}", s.endpoint(s.getPerson))
	m.HandleFunc("POST /quizzes/{quiz}/persons", s.endpoint(s.addPersons))
	m.HandleFunc("POST /quizzes/{quiz}/persons/bulk", s.endpoint(s.addPersons))
	m.HandleFunc("PUT /quizzes/{quiz}/persons/{person}", s.endpoint(s.updatePerson))
	m.HandleFunc("DELETE /quizzes/{quiz}/persons/{person}", s.endpoint(s.deletePerson))
	m.HandleFunc("GET /quizzes/{quiz}/images", s.endpoint(s.listImages))
	m.HandleFunc("GET /quizzes/{quiz}/images/{image}", s.endpoint(s.getImage))
	m.HandleFunc("POST /quizzes/{quiz}/images", s.endpoint(s.addImage))
	m.HandleFunc("PUT /quizzes/{quiz}/images/order", s.endpoint(s.orderImages))
	m.HandleFunc("PUT /quizzes/{quiz}/content/order", s.endpoint(s.orderContent))
	m.HandleFunc("POST /quizzes/{quiz}/content/shuffle", s.endpoint(s.shuffleContent))
	m.HandleFunc("PUT /quizzes/{quiz}/images/{image}", s.endpoint(s.updateImage))
	m.HandleFunc("DELETE /quizzes/{quiz}/images/{image}", s.endpoint(s.deleteImage))
	m.HandleFunc("GET /quizzes/{quiz}/images/{image}/original", s.endpoint(s.adminImage))
	m.HandleFunc("GET /quizzes/{quiz}/images/{image}/thumbnail", s.endpoint(s.adminImage))
	m.HandleFunc("GET /quizzes/{quiz}/images/{image}/stickers", s.endpoint(s.listStickers))
	m.HandleFunc("GET /quizzes/{quiz}/images/{image}/stickers/{sticker}", s.endpoint(s.getSticker))
	m.HandleFunc("PUT /quizzes/{quiz}/images/{image}/stickers", s.endpoint(s.changeStickers))
	m.HandleFunc("POST /quizzes/{quiz}/images/{image}/stickers", s.endpoint(s.changeStickers))
	m.HandleFunc("PUT /quizzes/{quiz}/images/{image}/stickers/{sticker}", s.endpoint(s.changeStickers))
	m.HandleFunc("DELETE /quizzes/{quiz}/images/{image}/stickers/{sticker}", s.endpoint(s.changeStickers))
	m.HandleFunc("POST /quizzes/{quiz}/control/{action}", s.endpoint(s.controlQuiz))
	m.HandleFunc("GET /quizzes/{quiz}/results", s.endpoint(s.results))
	m.HandleFunc("GET /quizzes/{quiz}/results/{participant}", s.endpoint(s.resultDetails))
	m.HandleFunc("GET /quizzes/{quiz}/participants", s.endpoint(s.listParticipants))
	m.HandleFunc("DELETE /quizzes/{quiz}/participants/{participant}", s.endpoint(s.removeParticipant))
	return m
}

type mutation struct {
	q                 *Quiz
	created, obsolete []string
}

func (s *Server) change(w http.ResponseWriter, r *http.Request, editing bool, fn func(*mutation) error) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	if editing && !q.editable() {
		return problem(409, "Inhalte nach Quizstart gesperrt / content locked after start")
	}
	m := &mutation{q: q}
	saved := false
	defer func() {
		if !saved {
			if err := s.removeFiles(q.ID, m.created); err != nil {
				s.log.Error("clean failed image mutation", "error", err, "quiz", q.ID)
			}
		}
	}()
	if err := fn(m); err != nil {
		return err
	}
	updateWarnings(q)
	if err := s.store.Save(q); err != nil {
		return err
	}
	saved = true
	s.publish(q)
	if err := s.removeFiles(q.ID, m.obsolete); err != nil {
		return err
	}
	s.json(w, 200, q)
	return nil
}

func updateWarnings(q *Quiz) {
	for i := range q.Images {
		p := &q.Images[i]
		p.Warning = false
		if person := q.person(p.PersonID); person != nil {
			text := strings.ToLower(p.Text)
			for _, name := range strings.Fields(person.Name) {
				if strings.Contains(text, strings.ToLower(name)) {
					p.Warning = true
				}
			}
		}
	}
}

func validTitle(title string) bool {
	return strings.TrimSpace(title) == title && utf8.RuneCountInString(title) >= 1 && utf8.RuneCountInString(title) <= 120 &&
		!strings.ContainsAny(title, "\r\n\x00")
}

func (s *Server) listQuizzes(w http.ResponseWriter, _ *http.Request) error {
	list, err := s.store.List()
	if err == nil {
		s.json(w, 200, list)
	}
	return err
}

func (s *Server) createQuiz(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Title        string `json:"title"`
		PIN          string `json:"pin"`
		BonusSeconds *int   `json:"bonus_seconds"`
	}
	if err := decode(r, &body); err != nil {
		return err
	}
	if !validTitle(body.Title) {
		return problem(400, "Titel: 1–120 Zeichen / title: 1–120 characters")
	}
	if body.PIN != "" && !validPIN(body.PIN) || body.BonusSeconds != nil && (*body.BonusSeconds < 1 || *body.BonusSeconds > 600) {
		return problem(400, "PIN: vier Ziffern; Bonuszeit: 1–600 Sekunden / PIN: four digits; bonus duration: 1–600 seconds")
	}
	seconds := DefaultBonusSeconds
	if body.BonusSeconds != nil {
		seconds = *body.BonusSeconds
	}
	q := &Quiz{QuizMeta: QuizMeta{ID: newID(), Title: body.Title, Phase: "lobby", PIN: body.PIN, BonusSeconds: seconds},
		Persons: []Person{}, Images: []Photo{}, Participants: []Participant{}, Rounds: []Round{}}
	if err := s.store.Save(q); err != nil {
		return err
	}
	s.json(w, 201, q)
	return nil
}

func (s *Server) getQuiz(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err == nil {
		sort.Slice(q.Images, func(i, j int) bool { return q.Images[i].Order < q.Images[j].Order })
		updateWarnings(q)
		s.json(w, 200, q)
	}
	return err
}

func (s *Server) updateQuiz(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Title        *string `json:"title"`
		Open         *bool   `json:"open"`
		PIN          *string `json:"pin"`
		BonusSeconds *int    `json:"bonus_seconds"`
	}
	if err := decode(r, &body); err != nil {
		return err
	}
	if body.Title == nil && body.Open == nil && body.PIN == nil && body.BonusSeconds == nil {
		return problem(400, "Titel oder Öffnungsstatus erforderlich / title or open required")
	}
	return s.change(w, r, false, func(m *mutation) error {
		if body.PIN != nil {
			if !validPIN(*body.PIN) {
				return problem(400, "PIN muss aus vier Ziffern bestehen / PIN must contain four digits")
			}
			m.q.PIN = *body.PIN
		}
		if body.BonusSeconds != nil {
			if *body.BonusSeconds < 1 || *body.BonusSeconds > 600 {
				return problem(400, "Bonuszeit: 1–600 Sekunden / bonus duration: 1–600 seconds")
			}
			if !m.q.editable() && *body.BonusSeconds != m.q.BonusSeconds {
				return problem(409, "Bonuszeit nur vor dem Start ändern / change bonus duration before starting")
			}
			m.q.BonusSeconds = *body.BonusSeconds
		}
		if body.Title != nil {
			if !validTitle(*body.Title) {
				return problem(400, "Ungültiger Titel / invalid title")
			}
			m.q.Title = *body.Title
		}
		if body.Open != nil {
			m.q.Open = *body.Open
		}
		return nil
	})
}

func (s *Server) deleteQuiz(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	if r.URL.Query().Get("confirm") != q.ID {
		return problem(400, "Löschen mit confirm=<quiz-id> bestätigen / confirm deletion")
	}
	if err := s.store.Delete(q.ID); err != nil {
		return err
	}
	s.notify(q.ID)
	if err := os.RemoveAll(s.imageDir(q.ID)); err != nil {
		return err
	}
	s.json(w, 200, map[string]bool{"deleted": true})
	return nil
}

func (s *Server) listPersons(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err == nil {
		s.json(w, 200, q.Persons)
	}
	return err
}

func (s *Server) getPerson(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	p := q.person(r.PathValue("person"))
	if p == nil {
		return problem(404, "Person nicht gefunden / person not found")
	}
	s.json(w, 200, p)
	return nil
}

func (s *Server) addPersons(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name  string   `json:"name"`
		Names []string `json:"names"`
	}
	if err := decode(r, &body); err != nil {
		return err
	}
	names := body.Names
	if body.Name != "" {
		names = append(names, body.Name)
	}
	return s.change(w, r, true, func(m *mutation) error {
		if len(names) == 0 || len(m.q.Persons)+len(names) > 200 {
			return problem(400, "1–200 Personen erforderlich / need 1–200 persons")
		}
		for _, name := range names {
			if !validName(name, 80) {
				return problem(400, "Ungültiger Personenname / invalid person name")
			}
			for _, old := range m.q.Persons {
				if nameKey(old.Name) == nameKey(name) {
					return problem(409, "Personenname bereits vorhanden / duplicate person name")
				}
			}
			m.q.Persons = append(m.q.Persons, Person{ID: newID(), Choice: newID(), Name: name})
		}
		return nil
	})
}

func (s *Server) updatePerson(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name string `json:"name"`
	}
	if err := decode(r, &body); err != nil {
		return err
	}
	return s.change(w, r, true, func(m *mutation) error {
		p := m.q.person(r.PathValue("person"))
		if p == nil {
			return problem(404, "Person nicht gefunden / person not found")
		}
		if !validName(body.Name, 80) {
			return problem(400, "Ungültiger Name / invalid name")
		}
		for _, old := range m.q.Persons {
			if old.ID != p.ID && nameKey(old.Name) == nameKey(body.Name) {
				return problem(409, "Name bereits vorhanden / duplicate name")
			}
		}
		p.Name = body.Name
		return nil
	})
}

func (s *Server) deletePerson(w http.ResponseWriter, r *http.Request) error {
	return s.change(w, r, true, func(m *mutation) error {
		id := r.PathValue("person")
		if m.q.person(id) == nil {
			return problem(404, "Person nicht gefunden / person not found")
		}
		for _, p := range m.q.Images {
			if p.PersonID == id {
				return problem(409, "Person ist einem Bild zugeordnet / person still assigned to image")
			}
		}
		m.q.Persons = slices.DeleteFunc(m.q.Persons, func(p Person) bool { return p.ID == id })
		return nil
	})
}

func (s *Server) listImages(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err == nil {
		sort.Slice(q.Images, func(i, j int) bool { return q.Images[i].Order < q.Images[j].Order })
		updateWarnings(q)
		s.json(w, 200, q.Images)
	}

	return err
}

func (s *Server) getImage(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	updateWarnings(q)
	p := q.photo(r.PathValue("image"))
	if p == nil {
		return problem(404, "Bild nicht gefunden / image not found")
	}
	s.json(w, 200, p)
	return nil
}

func (s *Server) addImage(w http.ResponseWriter, r *http.Request) error {
	if err := r.ParseMultipartForm(MaxUpload + (1 << 20)); err != nil {
		return problem(413, "Upload zu groß oder ungültig / invalid or oversized upload")
	}
	if r.MultipartForm != nil {
		defer func() {
			if err := r.MultipartForm.RemoveAll(); err != nil {
				s.log.Error("remove temporary upload", "error", err)
			}
		}()
	}
	return s.change(w, r, true, func(m *mutation) error {
		if len(m.q.Images) >= 200 {
			return problem(400, "Maximal 200 Bilder / maximum 200 images")
		}
		person, text := r.FormValue("person_id"), r.FormValue("text")
		if m.q.person(person) == nil || utf8.RuneCountInString(text) > 2000 {
			return problem(400, "Person oder Text ungültig / invalid person or text")
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			return problem(400, "Bild fehlt / image file required")
		}
		defer func() { _ = file.Close() }()
		p, files, err := s.uploadImage(m.q.ID, file)
		m.created = append(m.created, files...)
		if err != nil {
			return err
		}
		p.PersonID, p.Text, p.Order = person, text, len(m.q.Images)
		if index := slices.Index(m.q.ContentOrder, person); index >= 0 {
			m.q.ContentOrder[index] = p.ID
		} else {
			m.q.ContentOrder = append(m.q.ContentOrder, p.ID)
		}
		m.q.Images = append(m.q.Images, p)
		return nil
	})
}

func (s *Server) orderImages(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decode(r, &body); err != nil {
		return err
	}
	return s.change(w, r, true, func(m *mutation) error {
		if len(body.IDs) != len(m.q.Images) {
			return problem(400, "Vollständige Bildreihenfolge erforderlich / need full image order")
		}
		seen := map[string]bool{}
		for order, id := range body.IDs {
			p := m.q.photo(id)
			if p == nil || seen[id] {
				return problem(400, "Ungültige Bildreihenfolge / invalid image order")
			}
			seen[id], p.Order = true, order
		}
		order := slices.Clone(body.IDs)
		for _, id := range m.q.ContentOrder {
			if m.q.person(id) != nil {
				order = append(order, id)
			}
		}
		m.q.ContentOrder = order
		return nil
	})
}

func (s *Server) orderContent(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decode(r, &body); err != nil {
		return err
	}
	return s.change(w, r, true, func(m *mutation) error {
		if len(body.IDs) != len(m.q.ContentOrder) {
			return problem(400, "Vollständige Eintragsreihenfolge erforderlich / full content order required")
		}
		seen := map[string]bool{}
		for _, id := range body.IDs {
			if !slices.Contains(m.q.ContentOrder, id) || seen[id] {
				return problem(400, "Ungültige Reihenfolge / invalid content order")
			}
			seen[id] = true
		}
		m.q.ContentOrder = slices.Clone(body.IDs)
		return nil
	})
}

func (s *Server) shuffleContent(w http.ResponseWriter, r *http.Request) error {
	return s.change(w, r, true, func(m *mutation) error {
		return randomizeOrder(m.q.ContentOrder)
	})
}

func (s *Server) updateImage(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		PersonID string `json:"person_id"`
		Text     string `json:"text"`
	}
	if err := decode(r, &body); err != nil {
		return err
	}
	return s.change(w, r, true, func(m *mutation) error {
		p := m.q.photo(r.PathValue("image"))
		if p == nil {
			return problem(404, "Bild nicht gefunden / image not found")
		}
		if m.q.person(body.PersonID) == nil || utf8.RuneCountInString(body.Text) > 2000 {
			return problem(400, "Person oder Text ungültig / invalid person or text")
		}
		p.PersonID, p.Text = body.PersonID, body.Text
		return nil
	})
}

func (s *Server) deleteImage(w http.ResponseWriter, r *http.Request) error {
	return s.change(w, r, true, func(m *mutation) error {
		p := m.q.photo(r.PathValue("image"))
		if p == nil {
			return problem(404, "Bild nicht gefunden / image not found")
		}
		m.obsolete = append(m.obsolete, p.Original, p.Rendered, p.Thumb)
		person := p.PersonID
		index := slices.Index(m.q.ContentOrder, p.ID)
		m.q.Images = slices.DeleteFunc(m.q.Images, func(p Photo) bool { return p.ID == r.PathValue("image") })
		hasImage := slices.ContainsFunc(m.q.Images, func(p Photo) bool { return p.PersonID == person })
		if index >= 0 && !hasImage {
			m.q.ContentOrder[index] = person
		}
		sort.Slice(m.q.Images, func(i, j int) bool { return m.q.Images[i].Order < m.q.Images[j].Order })
		for i := range m.q.Images {
			m.q.Images[i].Order = i
		}
		return nil
	})
}

func (s *Server) adminImage(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	p := q.photo(r.PathValue("image"))
	if p == nil {
		return problem(404, "Bild nicht gefunden / image not found")
	}
	name := p.Original
	if strings.HasSuffix(r.URL.Path, "/thumbnail") {
		name = p.Thumb
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Disposition", `inline; filename="image.png"`)
	http.ServeFile(w, r, filepath.Join(s.imageDir(q.ID), name))
	return nil
}

func (s *Server) listStickers(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err != nil {
		return err
	}

	p := q.photo(r.PathValue("image"))
	if p == nil {
		return problem(404, "Bild nicht gefunden / image not found")
	}
	s.json(w, 200, p.Stickers)
	return nil
}

func (s *Server) getSticker(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	p := q.photo(r.PathValue("image"))
	if p == nil {
		return problem(404, "Bild nicht gefunden / image not found")
	}
	for _, sticker := range p.Stickers {
		if sticker.ID == r.PathValue("sticker") {
			s.json(w, 200, sticker)
			return nil
		}
	}
	return problem(404, "Sticker nicht gefunden / sticker not found")
}

func (s *Server) changeStickers(w http.ResponseWriter, r *http.Request) error {
	return s.change(w, r, true, func(m *mutation) error {
		p := m.q.photo(r.PathValue("image"))
		if p == nil {
			return problem(404, "Bild nicht gefunden / image not found")
		}
		id := r.PathValue("sticker")
		switch {
		case id == "" && r.Method == "PUT":
			var body struct {
				Stickers []Sticker `json:"stickers"`
			}
			if err := decode(r, &body); err != nil {
				return err
			}
			if body.Stickers == nil {
				return problem(400, "Sticker-Array erforderlich / stickers array required")
			}
			p.Stickers = body.Stickers
			for i := range p.Stickers {
				p.Stickers[i].ID = newID()
			}
		case id == "" && r.Method == "POST":
			var body Sticker
			if err := decode(r, &body); err != nil {
				return err
			}
			body.ID = newID()
			p.Stickers = append(p.Stickers, body)
		default:
			index := slices.IndexFunc(p.Stickers, func(v Sticker) bool { return v.ID == id })
			if index < 0 {
				return problem(404, "Sticker nicht gefunden / sticker not found")
			}
			if r.Method == "DELETE" {
				p.Stickers = slices.Delete(p.Stickers, index, index+1)
			} else {
				var body Sticker
				if err := decode(r, &body); err != nil {
					return err
				}
				body.ID = id
				p.Stickers[index] = body
			}
		}
		if len(p.Stickers) > 32 {
			return problem(400, "Maximal 32 Sticker / maximum 32 stickers")
		}
		for _, sticker := range p.Stickers {
			if !validSticker(sticker) {
				return problem(400, "Ungültiger Sticker / invalid sticker")
			}
		}
		name, err := s.rerender(m.q.ID, p)
		if err != nil {
			return err
		}
		m.created = append(m.created, name)
		m.obsolete = append(m.obsolete, p.Rendered)
		p.Rendered = name
		return nil
	})
}

func (s *Server) controlQuiz(w http.ResponseWriter, r *http.Request) error {
	return s.change(w, r, false, func(m *mutation) error {
		return m.q.control(r.PathValue("action"), time.Now())
	})
}

func (s *Server) results(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err == nil {
		s.json(w, 200, q.standings())
	}
	return err
}

func (s *Server) listParticipants(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err == nil {
		s.json(w, 200, q.Participants)
	}
	return err
}

func (s *Server) removeParticipant(w http.ResponseWriter, r *http.Request) error {
	return s.change(w, r, false, func(m *mutation) error {
		id := r.PathValue("participant")
		index := slices.IndexFunc(m.q.Participants, func(p Participant) bool { return p.ID == id })
		if index < 0 {
			return problem(404, "Teilnehmer nicht gefunden / participant not found")
		}
		m.q.Participants = slices.Delete(m.q.Participants, index, index+1)
		m.q.RevealedResults = slices.DeleteFunc(m.q.RevealedResults, func(revealed string) bool { return revealed == id })
		for i := range m.q.Rounds {
			m.q.Rounds[i].Answers = slices.DeleteFunc(m.q.Rounds[i].Answers, func(a Answer) bool { return a.PlayerID == id })
		}
		return nil
	})
}
