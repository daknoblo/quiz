package quiz

import (
	"bytes"
	"net/http"

	"github.com/daknoblo/quiz/internal/web"
)

func (s *Server) page(mode string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if mode == "moderate" || mode == "present" {
			s.mu.Lock()
			_, ok := s.adminSession(r)
			s.mu.Unlock()
			if !ok {
				http.Redirect(w, r, "/admin", http.StatusSeeOther)
				return
			}
		}
		lang := cookieValue(r, "quiz_language")
		if lang != "en" {
			lang = "de"
		}
		var buf bytes.Buffer
		if err := web.Page(lang, mode, r.PathValue("quiz")).Render(r.Context(), &buf); err != nil {
			s.fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := w.Write(buf.Bytes()); err != nil {
			s.log.Error("write page", "error", err)
		}
	}
}
