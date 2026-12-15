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
	m.HandleFunc("GET /stats", s.endpoint(s.stats))
	m.HandleFunc("POST /quizzes", s.endpoint(s.createQuiz))
	m.HandleFunc("GET /quizzes/{quiz}", s.endpoint(s.getQuiz))
	m.HandleFunc("GET /quizzes/{quiz}/share", s.endpoint(s.adminShare))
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
	m.HandleFunc("PUT /quizzes/{quiz}/content/order", s.endpoint(s.orderImages))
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
	m.HandleFunc("GET /quizzes/{quiz}/report", s.endpoint(s.report))
	m.HandleFunc("GET /quizzes/{quiz}/report.pdf", s.endpoint(s.reportPDF))
	m.HandleFunc("GET /quizzes/{quiz}/participants", s.endpoint(s.listParticipants))
	m.HandleFunc("DELETE /quizzes/{quiz}/participants/{participant}", s.endpoint(s.removeParticipant))
	return m
}

type mutation struct {
	q                 *Quiz
	created, obsolete []string
	// respond replaces the plain quiz response; it runs after the quiz was saved.
	respond func() any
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
	if m.respond != nil {
		s.json(w, 200, m.respond())
		return nil
	}
	s.json(w, 200, q)
	return nil
}

// checkGrowth decides whether images or answer options may be added now. In the
// lobby and between rounds the addition only affects later rounds; while a round
// is open, new answer options would change that round and are refused.
func (q *Quiz) checkGrowth(newOption bool) error {
	switch q.Phase {
	case "lobby", "revealed", "skipped":
		return nil
	case "question":
		if newOption {
			return problem(409, "Neue Antwortoptionen erst nach Auflösen oder Überspringen der laufenden Runde / new answer options only after the current round is resolved or skipped")
		}
		return nil
	}
	return problem(409, "Quiz beendet, nichts mehr hinzufügbar / quiz finished, nothing can be added")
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

// PersonView adds the derived picture count, so clients see who is an answer option only.
type PersonView struct {
	Person
	ImageCount int  `json:"image_count"`
	HasImage   bool `json:"has_image"`
}

func (q *Quiz) personViews() []PersonView {
	counts := map[string]int{}
	for _, p := range q.Images {
		counts[p.PersonID]++
	}
	views := make([]PersonView, 0, len(q.Persons))
	for _, p := range q.Persons {
		views = append(views, PersonView{Person: p, ImageCount: counts[p.ID], HasImage: counts[p.ID] > 0})
	}
	return views
}

func (s *Server) listPersons(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err == nil {
		s.json(w, 200, q.personViews())
	}
	return err
}

func (s *Server) getPerson(w http.ResponseWriter, r *http.Request) error {
	q, err := s.store.Get(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	for _, view := range q.personViews() {
		if view.ID == r.PathValue("person") {
			s.json(w, 200, view)
			return nil
		}
	}
	return problem(404, "Person nicht gefunden / person not found")
}

// personsAdded is the quiz plus what a persons request created or skipped.
type personsAdded struct {
	*Quiz
	Created []Person `json:"created"`
	Skipped []string `json:"skipped"`
}

func (q *Quiz) personByName(name string) *Person {
	for i := range q.Persons {
		if nameKey(q.Persons[i].Name) == nameKey(name) {
			return &q.Persons[i]
		}
	}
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
	bulk := strings.HasSuffix(r.URL.Path, "/bulk")
	return s.change(w, r, false, func(m *mutation) error {
		if len(names) == 0 || len(names) > 200 {
			return problem(400, "1–200 Personen erforderlich / need 1–200 persons")
		}
		result := &personsAdded{Quiz: m.q, Created: []Person{}, Skipped: []string{}}
		var added []Person
		for _, name := range names {
			name = strings.TrimSpace(name)
			if !validName(name, 80) {
				return problem(400, "Ungültiger Personenname / invalid person name")
			}
			if m.q.personByName(name) != nil || slices.ContainsFunc(added, func(p Person) bool { return nameKey(p.Name) == nameKey(name) }) {
				if !bulk {
					return problem(409, "Personenname bereits vorhanden / duplicate person name")
				}
				result.Skipped = append(result.Skipped, name)
				continue
			}
			added = append(added, Person{ID: newID(), Choice: newID(), Name: name})
		}
		if len(added) > 0 {
			if len(m.q.Persons)+len(added) > 200 {
				return problem(400, "Maximal 200 Personen / maximum 200 persons")
			}
			if err := m.q.checkGrowth(true); err != nil {
				return err
			}
		}
		m.q.Persons = append(m.q.Persons, added...)
		result.Created = append(result.Created, added...)
		m.respond = func() any { return result }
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
		if len(m.q.imagesOf(id)) > 0 {
			if r.URL.Query().Get("with_images") != "1" {
				return problem(409, "Person hat Bilder; zum Löschen von Person und Bildern ?with_images=1 angeben, zum Behalten nur die Bilder löschen / person has pictures; confirm with ?with_images=1 to delete the person and their pictures, or delete just the pictures")
			}
			m.dropImages(func(p Photo) bool { return p.PersonID == id })
		}
		m.q.Persons = slices.DeleteFunc(m.q.Persons, func(p Person) bool { return p.ID == id })
		return nil
	})
}

func (q *Quiz) imagesOf(person string) []Photo {
	return slices.DeleteFunc(slices.Clone(q.Images), func(p Photo) bool { return p.PersonID != person })
}

// dropImages removes matching images with their files and keeps the order gapless.
func (m *mutation) dropImages(match func(Photo) bool) {
	for _, p := range m.q.Images {
		if match(p) {
			m.obsolete = append(m.obsolete, p.Original, p.Rendered, p.Thumb)
			m.q.ContentOrder = slices.DeleteFunc(m.q.ContentOrder, func(id string) bool { return id == p.ID })
		}
	}
	m.q.Images = slices.DeleteFunc(m.q.Images, match)
	sort.Slice(m.q.Images, func(i, j int) bool { return m.q.Images[i].Order < m.q.Images[j].Order })
	for i := range m.q.Images {
		m.q.Images[i].Order = i
	}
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

// imageAdded is the quiz plus the new picture and the person it belongs to.
type imageAdded struct {
	*Quiz
	ImageID       string `json:"image_id"`
	PersonID      string `json:"person_id"`
	PersonCreated bool   `json:"person_created"`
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
	return s.change(w, r, false, func(m *mutation) error {
		personID, name, text := r.FormValue("person_id"), strings.TrimSpace(r.FormValue("person_name")), r.FormValue("text")
		if (personID == "") == (name == "") || utf8.RuneCountInString(text) > 2000 {
			return problem(400, "Genau eines von person_id oder person_name sowie gültiger Text erforderlich / exactly one of person_id or person_name and a valid text required")
		}
		created := false
		if name != "" {
			if existing := m.q.personByName(name); existing != nil {
				personID = existing.ID
			} else if !validName(name, 80) {
				return problem(400, "Ungültiger Personenname / invalid person name")
			} else {
				created = true
			}
		} else if m.q.person(personID) == nil {
			return problem(400, "Person ungültig / invalid person")
		}
		if err := m.q.checkGrowth(created); err != nil {
			return err
		}
		if len(m.q.Images) >= 200 || created && len(m.q.Persons) >= 200 {
			return problem(400, "Maximal 200 Bilder bzw. Personen / maximum 200 images or persons")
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
		if created {
			personID = newID()
			m.q.Persons = append(m.q.Persons, Person{ID: personID, Choice: newID(), Name: name})
		}
		p.PersonID, p.Text, p.Order = personID, text, len(m.q.Images)
		m.q.ContentOrder = append(m.q.ContentOrder, p.ID)
		m.q.Images = append(m.q.Images, p)
		m.respond = func() any { return &imageAdded{Quiz: m.q, ImageID: p.ID, PersonID: personID, PersonCreated: created} }
		return nil
	})
}

// orderImages serves PUT images/order and PUT content/order. The order only
// covers images; IDs of people without an image, as sent by clients written for
// the former shared order, are ignored.
func (s *Server) orderImages(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decode(r, &body); err != nil {
		return err
	}
	return s.change(w, r, true, func(m *mutation) error {
		bare := m.q.withoutImage()
		ids := slices.DeleteFunc(slices.Clone(body.IDs), func(id string) bool { return bare[id] })
		if len(ids) != len(m.q.Images) {
			return problem(400, "Vollständige Bildreihenfolge erforderlich / need full image order")
		}
		seen := map[string]bool{}
		for order, id := range ids {
			p := m.q.photo(id)
			if p == nil || seen[id] {
				return problem(400, "Ungültige Bildreihenfolge / invalid image order")
			}
			seen[id], p.Order = true, order
		}
		m.q.ContentOrder = ids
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
		id := r.PathValue("image")
		if m.q.photo(id) == nil {
			return problem(404, "Bild nicht gefunden / image not found")
		}
		// The person stays as a plain answer option.
		m.dropImages(func(p Photo) bool { return p.ID == id })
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
	return s.streamImage(w, r, filepath.Join(s.imageDir(q.ID), name))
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
		rendered, thumb, err := s.rerender(m.q.ID, p)
		if err != nil {
			return err
		}
		m.created = append(m.created, rendered, thumb)
		m.obsolete = append(m.obsolete, p.Rendered, p.Thumb)
		p.Rendered, p.Thumb = rendered, thumb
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
