package quiz

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type Choice struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type Reveal struct {
	Name        string `json:"name"`
	Correct     bool   `json:"correct"`
	Answered    bool   `json:"answered"`
	AnswerName  string `json:"answer_name,omitempty"`
	Elapsed     *int64 `json:"elapsed_ms"`
	BasePoints  int    `json:"base_points"`
	BonusPoints int    `json:"bonus_points"`
	Points      int    `json:"points"`
}

// PublicState is a whitelist, never a marshaled Quiz/Photo/Round. In particular
// the roster keys are independent of internal person IDs and carry no solution marker.
type PublicState struct {
	QuizID            string   `json:"quiz_id"`
	Title             string   `json:"title"`
	Phase             string   `json:"phase"`
	ServerTime        int64    `json:"server_time"`
	RoundID           string   `json:"round_id,omitempty"`
	RoundNo           int      `json:"round_no"`
	RoundCount        int      `json:"round_count"`
	StartedAt         int64    `json:"started_at,omitempty"`
	ImageURL          string   `json:"image_url,omitempty"`
	Text              string   `json:"text,omitempty"`
	Options           []Choice `json:"options"`
	Players           []string `json:"players"`
	Guessed           int      `json:"guessed"`
	Total             int      `json:"total"`
	OwnChoice         string   `json:"own_choice,omitempty"`
	OwnID             string   `json:"own_id,omitempty"`
	OwnName           string   `json:"own_name,omitempty"`
	BonusSeconds      int      `json:"bonus_seconds"`
	WaitingForRelease bool     `json:"waiting_for_release"`
	Reveal            *Reveal  `json:"reveal,omitempty"`
	// Summary is the short overview of the shown, resolved round; there is no running total before the awards.
	Summary *RoundSummary `json:"summary,omitempty"`
	// ViewRound is set while the moderator pages back; the state then shows that earlier round, read-only.
	ViewRound     string       `json:"view_round,omitempty"`
	Standings     []Standing   `json:"standings"`
	OriginalURL   string       `json:"original_url,omitempty"`
	Finale        *FinaleState `json:"finale,omitempty"`
	FinalePending bool         `json:"finale_pending"`
	// UncoveredImages is set for the moderator in the lobby only: pictures without stickers.
	UncoveredImages int `json:"uncovered_images,omitempty"`
}

func playerCookie(qid string) string { return "quiz_player_" + qid }

func (q *Quiz) player(r *http.Request) *Participant {
	token := cookieValue(r, playerCookie(q.ID))
	if token == "" {
		return nil
	}
	hash := tokenHash(token)
	for i := range q.Participants {
		if equalSecret(q.Participants[i].TokenHash, hash) {
			return &q.Participants[i]
		}
	}
	return nil
}

func project(q *Quiz, player *Participant, now time.Time) PublicState {
	v := PublicState{QuizID: q.ID, Title: q.Title, Phase: q.Phase, ServerTime: now.UnixMilli(),
		RoundNo: len(q.Rounds), RoundCount: len(q.Images), Options: []Choice{}, Players: []string{},
		Total: len(q.Participants), Standings: []Standing{}}
	v.BonusSeconds = q.BonusSeconds
	for _, p := range q.Persons {
		v.Options = append(v.Options, Choice{Key: p.Choice, Name: p.Name})
	}
	collator := collate.New(language.German, collate.IgnoreCase)
	sort.Slice(v.Options, func(i, j int) bool {
		return collator.CompareString(v.Options[i].Name, v.Options[j].Name) < 0
	})
	for _, p := range q.Participants {
		v.Players = append(v.Players, p.Name)
	}
	if player != nil {
		v.OwnID = player.ID
		v.OwnName = player.Name
	}
	r := q.shown()
	if player != nil && r != nil && player.BlockedRound == q.Current {
		if q.Phase != "finished" {
			v.Phase, v.WaitingForRelease = "lobby", true
		}
		r = nil
	}
	viewing := r != nil && q.viewing()
	if r != nil {
		if viewing {
			v.Phase, v.ViewRound, v.RoundNo = r.Status, r.ID, q.roundIndex(r.ID)+1
		}
		if r.BonusSeconds > 0 {
			v.BonusSeconds = r.BonusSeconds
		}
		v.RoundID, v.StartedAt, v.Guessed = r.ID, r.Started, len(r.Answers)
		p := q.photo(r.ImageID)
		if p != nil && (r.Status == "question" || r.Status == "revealed") && q.Phase != "finished" {
			v.ImageURL, v.Text = "/media/"+r.Media, p.Text
		}
		for _, a := range r.Answers {
			if player != nil && a.PlayerID == player.ID {
				if person := q.person(a.PersonID); person != nil {
					v.OwnChoice = person.Choice
				}
			}
		}
		if r.Status == "revealed" && p != nil {
			if solution := q.person(p.PersonID); solution != nil {
				v.Reveal = &Reveal{Name: solution.Name}
				for _, answer := range r.Answers {
					if player == nil || answer.PlayerID != player.ID {
						continue
					}
					v.Reveal.Answered, v.Reveal.Elapsed = true, &answer.Elapsed
					if person := q.person(answer.PersonID); person != nil {
						v.Reveal.AnswerName = person.Name
					}
					v.Reveal.Points = q.answerPoints(*r, answer)
					v.Reveal.Correct = v.Reveal.Points > 0
					if v.Reveal.Correct {
						v.Reveal.BasePoints, v.Reveal.BonusPoints = 1000, v.Reveal.Points-1000
					}
				}
			}
			if q.Phase != "finished" {
				v.Summary = q.summary(*r)
			}
		}
	}
	v.FinalePending = !viewing && (q.Phase == "revealed" || q.Phase == "skipped") && len(q.Rounds) >= len(q.Images)
	if q.Phase == "finished" {
		v.Finale = &FinaleState{Total: len(q.Participants)}
		for _, row := range q.standings() {
			if q.resultVisible(row.ID) {
				v.Standings = append(v.Standings, row)
				v.Finale.Revealed++
			}
		}
		v.Finale.Complete = v.Finale.Revealed == v.Finale.Total
	}
	return v
}

// Failed joins are budgeted per client and typed ID, per client overall and per
// quiz. Only failures count; successful joins and reloads never consume budget.
const (
	joinFailuresPerQuizIP = 30
	joinFailuresPerIP     = 60
	joinFailuresPerQuiz   = 200
	joinWindow            = 10 * time.Minute
	joinQuizWindow        = time.Hour
)

var errJoinRejected = problem(403, "Quiz-ID oder PIN ungültig / invalid quiz ID or PIN")

func (s *Server) join(w http.ResponseWriter, r *http.Request) error {
	if !s.sameOrigin(r) {
		return problem(403, "Ungültiger Ursprung / invalid origin")
	}
	var body struct {
		ID   string `json:"id"`
		PIN  string `json:"pin"`
		Name string `json:"name"`
	}
	if err := decode(r, &body); err != nil {
		return err
	}
	ip := s.clientKey(r)
	short, wellFormed := normalizeShortID(body.ID)
	ipKey, quizIPKey, quizKey := "joinip:"+ip, "joinquizip:"+short+":"+ip, "joinquiz:"+short
	if !wellFormed {
		quizIPKey, quizKey = "", ""
	}
	// Locks apply before the credentials are evaluated, otherwise a locked client could keep guessing.
	for _, lock := range []struct {
		key string
		max int
	}{{ipKey, joinFailuresPerIP}, {quizIPKey, joinFailuresPerQuizIP}, {quizKey, joinFailuresPerQuiz}} {
		if wait, locked := s.blocked(lock.key, lock.max); locked {
			retryAfter(w, wait)
			return problem(429, "Zu viele Fehlversuche; bitte später erneut versuchen / too many failed attempts; try again later")
		}
	}
	var q *Quiz
	if wellFormed {
		id, found, err := s.store.IDByShort(short)
		if err != nil {
			return err
		}
		if found {
			if q, err = s.snapshot(id); err != nil {
				return err
			}
		}
	}
	// Unknown ID and wrong PIN take the same path and produce the same answer.
	pin := ""
	if q != nil {
		pin = q.PIN
	}
	if !equalSecret(body.PIN, pin) || q == nil || !validPIN(body.PIN) {
		s.strike(ipKey, joinWindow, false)
		if wellFormed {
			s.strike(quizIPKey, joinWindow, false)
			s.strike(quizKey, joinQuizWindow, q != nil)
		}
		return errJoinRejected
	}
	if player := q.player(r); player != nil {
		s.json(w, 200, map[string]any{"saved": true, "quiz": q.ID})
		return nil
	}
	if !q.Open || q.Phase == "finished" {
		return problem(403, "Quiz geschlossen / quiz closed")
	}
	if !validName(body.Name, 40) {
		return problem(400, "Name: 1–40 Buchstaben/Ziffern, Leerzeichen oder .'-_() / invalid name")
	}
	for _, p := range q.Participants {
		if nameKey(p.Name) == nameKey(body.Name) {
			return problem(409, "Name bereits vergeben; ursprünglichen Browser verwenden / name already taken")
		}
	}
	if len(q.Participants) >= MaxPlayers {
		return problem(409, "Quiz ist voll (30) / quiz is full (30)")
	}
	token := newID()
	player := Participant{ID: newID(), Name: body.Name, TokenHash: tokenHash(token)}
	if q.round() != nil {
		player.BlockedRound = q.Current
	}
	if err := s.store.AddParticipant(q.ID, player); err != nil {
		return err
	}
	q.Participants = append(q.Participants, player)
	s.cookie(w, playerCookie(q.ID), token, 30*24*3600, false)
	s.publish(q)
	s.json(w, 200, map[string]any{"saved": true, "quiz": q.ID})
	return nil
}

func (s *Server) state(qid string, r *http.Request) (*PublicState, error) {
	q, err := s.snapshot(qid)
	if err != nil {
		return nil, err
	}
	player, err := s.viewer(q, r)
	if err != nil {
		return nil, err
	}
	v := s.viewerState(q, player, r)
	return &v, nil
}

func (s *Server) viewerState(q *Quiz, player *Participant, r *http.Request) PublicState {
	var v PublicState
	if strings.HasPrefix(r.URL.Path, "/moderate/") {
		v = projectModerator(q, time.Now())
	} else {
		v = project(q, player, time.Now())
	}
	return v
}

func (s *Server) publicState(w http.ResponseWriter, r *http.Request) error {
	v, err := s.state(r.PathValue("quiz"), r)
	if err == nil {
		s.json(w, 200, v)
	}
	return err
}

func (s *Server) answer(w http.ResponseWriter, r *http.Request) error {
	if !s.sameOrigin(r) {
		return problem(403, "Ungültiger Ursprung / invalid origin")
	}
	q, err := s.snapshot(r.PathValue("quiz"))
	if err != nil {
		return err
	}
	player := q.player(r)
	if player == nil {
		return problem(401, "Bitte beitreten / please join")
	}
	if !s.allow("answer:"+player.ID, 10, time.Second) {
		w.Header().Set("Retry-After", "1")
		return problem(429, "Zu viele Tipps / too many guesses")
	}
	var body struct {
		RoundID   string          `json:"round_id"`
		Choice    string          `json:"choice"`
		Timestamp json.RawMessage `json:"timestamp,omitempty"`
	}
	if err := decode(r, &body); err != nil {
		return err
	}
	round := q.round()
	if q.Phase != "question" || q.ViewRound != "" || round == nil || round.Status != "question" || round.ID != body.RoundID || player.BlockedRound == round.ID {
		return problem(409, "Runde nicht aktiv / round is not active")
	}
	personID := ""
	for _, p := range q.Persons {
		if p.Choice == body.Choice {
			personID = p.ID
		}
	}
	if personID == "" {
		return problem(400, "Ungültige Auswahl / invalid choice")
	}
	a := Answer{PlayerID: player.ID, PersonID: personID, Elapsed: max(0, time.Now().UnixMilli()-round.Started)}
	if err := s.store.SaveAnswer(round.ID, a); err != nil {
		return err
	}
	replaced := false
	for i := range round.Answers {
		if round.Answers[i].PlayerID == player.ID {
			round.Answers[i], replaced = a, true
		}
	}
	if !replaced {
		round.Answers = append(round.Answers, a)
	}
	s.publish(q)
	// Deliberately byte-identical for correct, incorrect and changed guesses.
	s.json(w, 200, map[string]bool{"saved": true})
	return nil
}

func (s *Server) media(w http.ResponseWriter, r *http.Request) error {
	var qid string
	if err := s.store.db.QueryRow("SELECT quiz_id FROM round WHERE media=?", r.PathValue("cap")).Scan(&qid); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return problem(404, "Bild nicht gefunden / image not found")
		}
		return err
	}
	q, err := s.snapshot(qid)
	if err != nil {
		return err
	}
	round := q.shown()
	_, admin := s.adminSession(r)
	player := q.player(r)
	if round == nil || round.Media != r.PathValue("cap") ||
		(round.Status != "question" && round.Status != "revealed") ||
		((player == nil || player.BlockedRound == q.Current) && !admin) {
		return problem(404, "Bild nicht gefunden / image not found")
	}
	p := q.photo(round.ImageID)
	if p == nil {
		return problem(404, "Bild nicht gefunden / image not found")
	}
	return s.streamImage(w, r, filepath.Join(s.imageDir(q.ID), p.Rendered))
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	qid := r.PathValue("quiz")
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	_, err := s.state(qid, r)
	key := tokenHash(cookieValue(r, playerCookie(qid)))
	limit := 2
	if strings.HasPrefix(r.URL.Path, "/moderate/") {
		key, limit = tokenHash(cookieValue(r, "quiz_admin")), 8
	}
	if err == nil && (s.streams[key] >= limit || len(s.watchers[qid]) >= 96) {
		err = problem(429, "Zu viele Live-Verbindungen / too many live connections")
	}
	if err != nil {
		s.mu.Unlock()
		s.fail(w, err)
		return
	}
	s.streams[key]++
	if s.watchers[qid] == nil {
		s.watchers[qid] = map[chan struct{}]struct{}{}
	}
	s.watchers[qid][ch] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.watchers[qid], ch)
		if len(s.watchers[qid]) == 0 {
			delete(s.watchers, qid)
		}
		s.streams[key]--
		if s.streams[key] == 0 {
			delete(s.streams, key)
		}
		s.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	control := http.NewResponseController(w)
	write := func(event, data string) error {
		if err := control.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "%s%s\n\n", event, data); err != nil {
			return err
		}
		return control.Flush()
	}
	send := func() error {
		s.mu.Lock()
		v, err := s.state(qid, r)
		s.mu.Unlock()
		if err != nil {
			_ = write("event: revoked\ndata: ", "{}")
			return err
		}
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return write("event: state\ndata: ", string(data))
	}
	if err := send(); err != nil {
		s.log.Debug("SSE initial state ended", "error", err)
		return
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			if err := send(); err != nil {
				s.log.Debug("SSE ended", "error", err)
				return
			}
		case <-ticker.C:
			// Recheck authorization on heartbeat, including removed participants.
			s.mu.Lock()
			_, err := s.state(qid, r)
			s.mu.Unlock()
			if err != nil {
				_ = write("event: revoked\ndata: ", "{}")
				return
			}
			now := time.Now()
			if err := write(": heartbeat ", now.UTC().Format(time.RFC3339)+"\nevent: heartbeat\ndata: "+fmt.Sprint(now.UnixMilli())); err != nil {
				return
			}
		}
	}
}
