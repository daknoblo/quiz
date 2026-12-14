package quiz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/daknoblo/quiz/internal/web"
)

type Server struct {
	config    Config
	store     *Store
	log       *slog.Logger
	mu        sync.Mutex
	sessions  map[string]session
	limits    map[string]bucket
	watchers  map[string]map[chan struct{}]struct{}
	streams   map[string]int
	snapshots map[string]*Quiz
}

func NewServer(c Config, store *Store, log *slog.Logger) *Server {
	return &Server{config: c, store: store, log: log, sessions: map[string]session{},
		limits: map[string]bucket{}, watchers: map[string]map[chan struct{}]struct{}{}, streams: map[string]int{}, snapshots: map[string]*Quiz{}}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /assets/", http.FileServer(http.FS(web.Assets)))
	mux.Handle("GET /assets/stickers/{kind}", s.endpoint(s.stickerImage))
	mux.HandleFunc("GET /{$}", s.page("home"))
	mux.HandleFunc("GET /admin", s.page("admin"))
	mux.HandleFunc("GET /admin/quizzes/{quiz}", s.page("admin"))
	mux.HandleFunc("GET /play/{quiz}", s.page("play"))
	mux.HandleFunc("GET /moderate/{quiz}", s.page("moderate"))
	mux.Handle("GET /moderate/{quiz}/state", s.locked(s.endpoint(s.publicState)))
	mux.Handle("GET /moderate/{quiz}/original/{cap}", s.locked(s.endpoint(s.revealedOriginal)))
	mux.Handle("GET /moderate/{quiz}/results/{participant}", s.locked(s.endpoint(s.resultDetails)))
	mux.HandleFunc("GET /moderate/{quiz}/events", s.events)
	mux.Handle("POST /moderate/{quiz}/control/{action}", s.locked(s.auth(s.endpoint(s.moderatorControl), false)))
	manage := s.manageRoutes()
	mux.Handle("/api/v1/", s.locked(s.auth(http.StripPrefix("/api/v1", manage), true)))
	mux.Handle("/admin/api/", s.locked(s.auth(http.StripPrefix("/admin/api", manage), false)))
	mux.Handle("GET /admin/session", s.locked(http.HandlerFunc(s.sessionInfo)))
	mux.Handle("POST /admin/login", s.locked(http.HandlerFunc(s.login)))
	mux.Handle("POST /admin/logout", s.locked(s.auth(http.HandlerFunc(s.logout), false)))
	mux.Handle("GET /public/quizzes", s.locked(s.endpoint(s.publicList)))
	mux.Handle("GET /public/quizzes/{quiz}", s.locked(s.endpoint(s.quizOverview)))
	mux.Handle("GET /public/quizzes/{quiz}/qr", s.locked(s.endpoint(s.quizQR)))
	mux.Handle("GET /public/quizzes/{quiz}/share", s.locked(s.endpoint(s.shareQuiz)))
	mux.Handle("GET /public/quizzes/{quiz}/results/{participant}", s.locked(s.endpoint(s.resultDetails)))
	mux.Handle("POST /public/quizzes/{quiz}/join", s.locked(s.endpoint(s.join)))
	mux.Handle("GET /public/quizzes/{quiz}/state", s.locked(s.endpoint(s.publicState)))
	mux.Handle("POST /public/quizzes/{quiz}/answers", s.locked(s.endpoint(s.answer)))
	mux.HandleFunc("GET /public/quizzes/{quiz}/events", s.events)
	mux.Handle("GET /media/{cap}", s.locked(s.endpoint(s.media)))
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
		r.Body = http.MaxBytesReader(w, r.Body, MaxUpload+(1<<20))
		next.ServeHTTP(w, r)
	})
}

type lockKey struct{}

// lease lets a handler give up the global lock before it streams a response.
type lease struct {
	once sync.Once
	mu   *sync.Mutex
}

func (l *lease) release() { l.once.Do(l.mu.Unlock) }

// unlock releases the global lock early; the handler must not touch shared state afterwards.
func (s *Server) unlock(r *http.Request) {
	if l, ok := r.Context().Value(lockKey{}).(*lease); ok {
		l.release()
	}
}

// locked serializes access to the in-memory state. The request body is read
// before the lock is taken so a slow client cannot stall everyone else.
func (s *Server) locked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(64 << 10)
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/images") {
			limit = MaxUpload + 1<<20
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
		if err != nil {
			s.fail(w, problem(413, "Anfrage zu groß oder unvollständig / request too large or incomplete"))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		s.mu.Lock()
		l := &lease{mu: &s.mu}
		defer l.release()
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), lockKey{}, l)))
	})
}

// streamImage opens the file while the lock is held, then releases the lock
// and sends the file, so a slow reader never blocks other requests.
func (s *Server) streamImage(w http.ResponseWriter, r *http.Request, path string) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return problem(404, "Bild nicht gefunden / image not found")
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	s.unlock(r)
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Disposition", `inline; filename="image.png"`)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Minute))
	http.ServeContent(w, r, "image.png", info.ModTime(), f)
	return nil
}

func (s *Server) notify(qid string) {
	delete(s.snapshots, qid)
	for ch := range s.watchers[qid] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (s *Server) publish(q *Quiz) {
	s.notify(q.ID)
	s.snapshots[q.ID] = q
}

func (s *Server) snapshot(qid string) (*Quiz, error) {
	if q := s.snapshots[qid]; q != nil {
		return q, nil
	}
	q, err := s.store.Get(qid)
	if err == nil {
		s.snapshots[qid] = q
	}
	return q, err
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
