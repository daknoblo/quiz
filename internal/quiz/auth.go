package quiz

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type session struct {
	CSRF    string
	Expires time.Time
}

type bucket struct {
	Count int
	Until time.Time
}

func equalSecret(a, b string) bool {
	ah, bh := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ah[:], bh[:]) == 1
}

func decode(r *http.Request, dst any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return problem(400, "Ungültiges JSON / invalid JSON")
	}
	if err := d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return problem(400, "Zusätzliche JSON-Daten / trailing JSON")
	}
	return nil
}

func (s *Server) cookie(w http.ResponseWriter, name, value string, age int, strict bool) {
	mode := http.SameSiteLaxMode
	if strict {
		mode = http.SameSiteStrictMode
	}
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: age, HttpOnly: true,
		Secure: strings.HasPrefix(s.config.BaseURL, "https://"), SameSite: mode,
	})
}

func cookieValue(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Server) adminSession(r *http.Request) (session, bool) {
	v, ok := s.sessions[tokenHash(cookieValue(r, "quiz_admin"))]
	return v, ok && v.Expires.After(time.Now())
}

func (s *Server) adminAccess(r *http.Request) bool {
	if _, ok := s.adminSession(r); ok {
		return true
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && equalSecret(token, s.config.APIToken)
}

func (s *Server) sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // Non-browser clients have no ambient cross-origin credentials.
	}
	expected := s.config.BaseURL
	if expected == "" {
		proto := "http"
		if r.TLS != nil {
			proto = "https"
		}
		expected = proto + "://" + r.Host
	}
	return origin == expected
}

func (s *Server) allow(key string, max int, window time.Duration) bool {
	now := time.Now()
	b := s.limits[key]
	if !b.Until.After(now) {
		if len(s.limits) >= maxLimitEntries {
			for key, old := range s.limits {
				if !old.Until.After(now) {
					delete(s.limits, key)
				}
			}
			if len(s.limits) >= maxLimitEntries {
				return false
			}
		}
		b = bucket{Until: now.Add(window)}
	}
	if b.Count >= max {
		return false
	}
	b.Count++
	s.limits[key] = b
	return true
}

const maxLimitEntries = 8192

// blocked reports whether key has used up max strikes in its current window and,
// if so, how long the window lasts.
func (s *Server) blocked(key string, max int) (time.Duration, bool) {
	b := s.limits[key]
	wait := time.Until(b.Until)
	return wait, wait > 0 && b.Count >= max
}

// strike records one failure. Entries that must never be dropped (essential)
// ignore the table size limit; others are skipped while the table is full.
func (s *Server) strike(key string, window time.Duration, essential bool) {
	now := time.Now()
	b, exists := s.limits[key]
	if !b.Until.After(now) {
		if !exists && !essential && len(s.limits) >= maxLimitEntries {
			for old, v := range s.limits {
				if !v.Until.After(now) {
					delete(s.limits, old)
				}
			}
			if len(s.limits) >= maxLimitEntries {
				return
			}
		}
		b = bucket{Until: now.Add(window)}
	}
	b.Count++
	s.limits[key] = b
}

func retryAfter(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
}

func (s *Server) auth(next http.Handler, api bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, message := 401, "Anmeldung erforderlich / authentication required"
		if strings.Contains(r.URL.Path, "/images/") && (strings.HasSuffix(r.URL.Path, "/original") || strings.HasSuffix(r.URL.Path, "/thumbnail")) {
			status, message = 404, "Bild nicht gefunden / image not found"
		}
		if api {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || !equalSecret(token, s.config.APIToken) {
				if status == 401 {
					w.Header().Set("WWW-Authenticate", "Bearer")
				}
				s.fail(w, problem(status, message))
				return
			}
		} else {
			session, ok := s.adminSession(r)
			if !ok {
				s.fail(w, problem(status, message))
				return
			}
			if r.Method != "GET" && r.Method != "HEAD" &&
				(!s.sameOrigin(r) || !equalSecret(r.Header.Get("X-CSRF-Token"), session.CSRF)) {
				s.fail(w, problem(403, "CSRF-Prüfung fehlgeschlagen / CSRF check failed"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) sessionInfo(w http.ResponseWriter, r *http.Request) {
	if sess, ok := s.adminSession(r); ok {
		s.json(w, 200, map[string]any{"authenticated": true, "csrf": sess.CSRF})
		return
	}
	nonce := cookieValue(r, "quiz_login")
	if len(nonce) != 48 {
		nonce = newID()
		s.cookie(w, "quiz_login", nonce, 900, true)
	}
	s.json(w, 200, map[string]any{"authenticated": false, "csrf": nonce})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	nonce := cookieValue(r, "quiz_login")
	if nonce == "" || !s.sameOrigin(r) || !equalSecret(nonce, r.Header.Get("X-CSRF-Token")) {
		s.fail(w, problem(403, "CSRF-Prüfung fehlgeschlagen / CSRF check failed"))
		return
	}
	key := "login:" + s.clientKey(r)
	if !s.allow(key, 5, 15*time.Minute) {
		w.Header().Set("Retry-After", "900")
		s.fail(w, problem(429, "Anmeldung 15 Minuten gesperrt / login locked for 15 minutes"))
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := decode(r, &body); err != nil {
		s.fail(w, err)
		return
	}
	if !equalSecret(body.Password, s.config.AdminPassword) {
		s.fail(w, problem(401, "Anmeldung fehlgeschlagen / login failed"))
		return
	}
	delete(s.limits, key)
	for id, sess := range s.sessions {
		if !sess.Expires.After(time.Now()) {
			delete(s.sessions, id)
		}
	}
	if len(s.sessions) >= 100 {
		s.fail(w, problem(429, "Zu viele Admin-Sitzungen / too many admin sessions"))
		return
	}
	token := newID()
	sess := session{CSRF: newID(), Expires: time.Now().Add(8 * time.Hour)}
	s.sessions[tokenHash(token)] = sess
	s.cookie(w, "quiz_admin", token, 8*3600, true)
	s.cookie(w, "quiz_login", "", -1, true)
	s.json(w, 200, map[string]any{"authenticated": true, "csrf": sess.CSRF})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	delete(s.sessions, tokenHash(cookieValue(r, "quiz_admin")))
	s.cookie(w, "quiz_admin", "", -1, true)
	s.json(w, 200, map[string]bool{"saved": true})
}
