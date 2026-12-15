package quiz

import (
	"bytes"
	"net/http"

	"github.com/daknoblo/quiz/internal/web"
)

func (s *Server) page(mode string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if mode == "moderate" {
			s.mu.Lock()
			_, ok := s.adminSession(r)
			s.mu.Unlock()
			if !ok {
				http.Redirect(w, r, "/admin", http.StatusSeeOther)
				return
			}
		}
		qid, view := r.PathValue("quiz"), mode
		if mode == "join" {
			// The page is identical for every ID; it only prefills the form, so it reveals nothing.
			qid, _ = normalizeShortID(r.PathValue("id"))
			view = "home"
		}
		lang := cookieValue(r, "quiz_language")
		if lang != "en" {
			lang = "de"
		}
		var buf bytes.Buffer
		if err := web.Page(lang, view, qid).Render(r.Context(), &buf); err != nil {
			s.fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := w.Write(buf.Bytes()); err != nil {
			s.log.Error("write page", "error", err)
		}
	}
}
