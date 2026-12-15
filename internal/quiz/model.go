package quiz

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxPlayers = 30
	MaxUpload  = 12 << 20
)

type QuizMeta struct {
	ID      string `json:"id"`
	ShortID string `json:"short_id"`
	Title   string `json:"title"`
	Open    bool   `json:"open"`
	Phase   string `json:"phase"`
	Current string `json:"current_round,omitempty"`
	// ViewRound is set while the moderator pages back: the earlier, already resolved round all screens show.
	ViewRound       string   `json:"view_round,omitempty"`
	PIN             string   `json:"pin"`
	BonusSeconds    int      `json:"bonus_seconds"`
	ContentOrder    []string `json:"content_order"`
	RevealedResults []string `json:"revealed_results,omitempty"`
}

type Quiz struct {
	QuizMeta
	Persons      []Person      `json:"persons"`
	Images       []Photo       `json:"images"`
	Participants []Participant `json:"participants"`
	Rounds       []Round       `json:"rounds"`
}

type Person struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Choice string `json:"choice"`
}

type Photo struct {
	ID       string    `json:"id"`
	PersonID string    `json:"person_id"`
	Text     string    `json:"text"`
	Order    int       `json:"order"`
	Original string    `json:"-"`
	Rendered string    `json:"-"`
	Thumb    string    `json:"-"`
	Stickers []Sticker `json:"stickers"`
	Warning  bool      `json:"name_warning"`
}

// MarshalJSON adds the derived sticker_count, so list clients need not count.
func (p Photo) MarshalJSON() ([]byte, error) {
	type plain Photo
	return json.Marshal(struct {
		plain
		StickerCount int `json:"sticker_count"`
	}{plain(p), len(p.Stickers)})
}

// uncoveredImages counts pictures that would be shown to players without any sticker.
func (q *Quiz) uncoveredImages() int {
	n := 0
	for _, p := range q.Images {
		if len(p.Stickers) == 0 {
			n++
		}
	}
	return n
}

type Sticker struct {
	ID   string  `json:"id"`
	Kind string  `json:"kind"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Size float64 `json:"size"`
}

type Participant struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	TokenHash    string `json:"-"`
	BlockedRound string `json:"blocked_round,omitempty"`
}

type Round struct {
	ID           string   `json:"id"`
	ImageID      string   `json:"image_id"`
	Status       string   `json:"status"`
	Started      int64    `json:"started_at"`
	Media        string   `json:"-"`
	Answers      []Answer `json:"answers"`
	BonusSeconds int      `json:"bonus_seconds"`
}

type Answer struct {
	PlayerID string `json:"participant_id"`
	PersonID string `json:"person_id"`
	Elapsed  int64  `json:"elapsed_ms"`
}

type Standing struct {
	Rank        int    `json:"rank"`
	ID          string `json:"participant_id"`
	Name        string `json:"name"`
	Points      int    `json:"points"`
	Hits        int    `json:"hits"`
	Time        int64  `json:"time_ms"`
	TotalTime   int64  `json:"total_time_ms"`
	Attempts    int    `json:"attempts"`
	BasePoints  int    `json:"base_points"`
	BonusPoints int    `json:"bonus_points"`
}

func newID() string {
	var b [24]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never returns an error on supported Go platforms.
	return hex.EncodeToString(b[:])
}

func tokenHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func validName(s string, max int) bool {
	if s == "" || strings.TrimSpace(s) != s || utf8.RuneCountInString(s) > max {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !strings.ContainsRune(" .'-_()", r) {
			return false
		}
	}
	return true
}

func points(elapsed int64, seconds int) int {
	duration := float64(seconds * 1000)
	bonus := 500 * (1 - math.Min(math.Max(float64(elapsed), 0), duration)/duration)
	return 1000 + int(math.Round(bonus))
}

func (q *Quiz) round() *Round {
	for i := range q.Rounds {
		if q.Rounds[i].ID == q.Current {
			return &q.Rounds[i]
		}
	}
	return nil
}

func (q *Quiz) roundIndex(id string) int {
	for i := range q.Rounds {
		if q.Rounds[i].ID == id {
			return i
		}
	}
	return -1
}

// shown is the round every screen displays: the earlier round while paging
// back, otherwise the current one. Paging back never reaches the current round or later ones.
func (q *Quiz) shown() *Round {
	if q.ViewRound != "" {
		if i, current := q.roundIndex(q.ViewRound), q.roundIndex(q.Current); i >= 0 && i < current {
			return &q.Rounds[i]
		}
	}
	return q.round()
}

func (q *Quiz) viewing() bool {
	r := q.shown()
	return q.ViewRound != "" && r != nil && r.ID == q.ViewRound && r.ID != q.Current
}

func (q *Quiz) photo(id string) *Photo {
	for i := range q.Images {
		if q.Images[i].ID == id {
			return &q.Images[i]
		}
	}
	return nil
}

func (q *Quiz) person(id string) *Person {
	for i := range q.Persons {
		if q.Persons[i].ID == id {
			return &q.Persons[i]
		}
	}
	return nil
}

func (q *Quiz) standings() []Standing {
	result := make([]Standing, 0, len(q.Participants))
	for _, p := range q.Participants {
		row := Standing{ID: p.ID, Name: p.Name}
		for _, r := range q.Rounds {
			if r.Status != "revealed" && r.Status != "skipped" {
				continue
			}
			for _, a := range r.Answers {
				if a.PlayerID == p.ID {
					row.Attempts++
					row.TotalTime += a.Elapsed
					if awarded := q.answerPoints(r, a); awarded > 0 {
						row.Hits++
						row.Points += awarded
						row.Time += a.Elapsed
					}
				}
			}
		}
		row.BasePoints = row.Hits * 1000
		row.BonusPoints = row.Points - row.BasePoints
		result = append(result, row)
	}
	sort.SliceStable(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if a.Hits != b.Hits {
			return a.Hits > b.Hits
		}
		if a.Points != b.Points {
			return a.Points > b.Points
		}
		if a.Time != b.Time {
			return a.Time < b.Time
		}
		return a.ID < b.ID
	})
	for i := range result {
		result[i].Rank = i + 1
		if i > 0 && result[i].Hits == result[i-1].Hits && result[i].Points == result[i-1].Points && result[i].Time == result[i-1].Time {
			result[i].Rank = result[i-1].Rank
		}
	}
	return result
}

// pageBack shows the previous round again, resolved and read-only. It is only
// possible between rounds, so no guessing participant is ever cut off from an open round.
func (q *Quiz) pageBack() error {
	if q.Phase == "finished" || q.round() == nil || (!q.viewing() && q.Phase != "revealed" && q.Phase != "skipped") {
		return problem(409, "Zurück nur nach Auflösen oder Überspringen / go back only after the round is resolved or skipped")
	}
	index := q.roundIndex(q.shown().ID)
	if index <= 0 {
		return problem(409, "Kein vorheriges Bild / no previous picture")
	}
	q.ViewRound = q.Rounds[index-1].ID
	return nil
}

// pageForward steps toward the current round; reaching it leaves the review.
func (q *Quiz) pageForward() {
	index := q.roundIndex(q.ViewRound) + 1
	if index >= q.roundIndex(q.Current) {
		q.ViewRound = ""
		return
	}
	q.ViewRound = q.Rounds[index].ID
}

func (q *Quiz) editable() bool { return q.Phase == "lobby" }

func (q *Quiz) control(action string, now time.Time) error {
	q.defaults()
	if !q.viewing() {
		q.ViewRound = ""
	}
	r := q.round()
	// "advance" is what the moderator's next-picture button does: skip an open
	// round, otherwise step forward through a review, otherwise start the next round.
	if action == "advance" {
		action = "next"
		if !q.viewing() && r != nil && r.Status == "question" && q.Phase == "question" {
			action = "skip"
		}
	}
	switch action {
	case "reveal-result":
		return q.revealNextResult()
	case "reset":
		q.Phase, q.Current, q.ViewRound, q.Rounds = "lobby", "", "", []Round{}
		q.RevealedResults = nil
		for i := range q.Participants {
			q.Participants[i].BlockedRound = ""
		}
	case "restart":
		if r == nil {
			return problem(409, "Keine Runde zum Neustarten / no round to restart")
		}
		if q.viewing() {
			return problem(409, "Erst zur aktuellen Runde zurückkehren / return to the current round first")
		}
		r.ID, r.Media, r.Started = newID(), newID(), now.UnixMilli()
		r.Status, r.Answers, r.BonusSeconds = "question", []Answer{}, q.BonusSeconds
		q.Current, q.Phase = r.ID, "question"
		q.RevealedResults = nil
	case "back":
		return q.pageBack()
	case "start", "next":
		if action == "next" && q.viewing() {
			q.pageForward()
			return nil
		}
		if action == "start" && q.Phase != "lobby" {
			return problem(409, "Quiz wurde bereits gestartet / quiz already started")
		}
		if action == "next" && (r == nil || (r.Status != "revealed" && r.Status != "skipped") || q.Phase == "finished") {
			return problem(409, "Erst auflösen oder überspringen / reveal or skip first")
		}
		if len(q.Persons) < 2 || len(q.Images) == 0 {
			return problem(409, "Mindestens zwei Personen und ein Bild / need two persons and one image")
		}
		index := len(q.Rounds)
		if index >= len(q.Images) {
			q.Phase = "finished"
			q.RevealedResults = nil
			return nil
		}
		sort.Slice(q.Images, func(i, j int) bool { return q.Images[i].Order < q.Images[j].Order })
		q.Rounds = append(q.Rounds, Round{ID: newID(), ImageID: q.Images[index].ID,
			Status: "question", Started: now.UnixMilli(), Media: newID(), Answers: []Answer{}, BonusSeconds: q.BonusSeconds})
		q.Current = q.Rounds[len(q.Rounds)-1].ID
		q.Phase = "question"
	case "reveal", "skip":
		if q.viewing() {
			return problem(409, "Erst zur aktuellen Runde zurückkehren / return to the current round first")
		}
		if r == nil || r.Status != "question" || q.Phase != "question" {
			return problem(409, "Keine aktive Runde / no active round")
		}
		r.Status, q.Phase = "revealed", "revealed"
		if action == "skip" {
			r.Status, q.Phase = "skipped", "skipped"
		}
	case "stop":
		if q.Phase == "finished" {
			return problem(409, "Quiz bereits beendet / quiz already finished")
		}
		if r != nil && r.Status == "question" {
			r.Status = "skipped"
		}
		q.Phase = "finished"
		q.ViewRound = ""
		q.RevealedResults = nil
	default:
		return problem(400, "Unbekannte Aktion / unknown action")
	}
	return nil
}
