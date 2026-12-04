package quiz

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

type Server struct {
	config Config
	store  *Store
	log    *slog.Logger
}

func NewServer(c Config, store *Store, log *slog.Logger) *Server {
	return &Server{config: c, store: store, log: log}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.store.db.PingContext(r.Context()); err != nil {
			s.fail(w, err)
			return
		}
		s.json(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return s.security(mux)
}

func (s *Server) security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' blob:; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) json(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		s.log.Error("write JSON response", "error", err)
	}
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	var e *httpError
	if errors.As(err, &e) {
		s.json(w, e.status, map[string]string{"error": e.text})
		return
	}
	s.log.Error("request failed", "error", err)
	s.json(w, 500, map[string]string{"error": "Serverfehler / server error"})
}
