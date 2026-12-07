package quiz

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"
	"slices"
	"sort"
)

const DefaultBonusSeconds = 60

func validPIN(pin string) bool {
	if len(pin) != 4 {
		return false
	}
	for _, digit := range pin {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func newPIN() string {
	var raw [2]byte
	for {
		_, _ = rand.Read(raw[:])
		n := binary.BigEndian.Uint16(raw[:])
		if n < 60000 {
			return fmt.Sprintf("%04d", n%10000)
		}
	}
}

func (q *Quiz) defaults() {
	if q.PIN == "" {
		q.PIN = newPIN()
	}
	if q.BonusSeconds == 0 {
		q.BonusSeconds = DefaultBonusSeconds
	}
	q.syncContent()
}

func (q *Quiz) syncContent() {
	available := map[string]bool{}
	assigned := map[string]bool{}
	sort.SliceStable(q.Images, func(i, j int) bool { return q.Images[i].Order < q.Images[j].Order })
	fallback := make([]string, 0, len(q.Images)+len(q.Persons))
	for _, p := range q.Images {
		available[p.ID], assigned[p.PersonID] = true, true
		fallback = append(fallback, p.ID)
	}
	for _, p := range q.Persons {
		if !assigned[p.ID] {
			available[p.ID] = true
			fallback = append(fallback, p.ID)
		}
	}
	order := make([]string, 0, len(available))
	for _, id := range append(slices.Clone(q.ContentOrder), fallback...) {
		if available[id] {
			order = append(order, id)
			delete(available, id)
		}
	}
	q.ContentOrder = order
	index := 0
	for _, id := range order {
		if p := q.photo(id); p != nil {
			p.Order = index
			index++
		}
	}
	sort.SliceStable(q.Images, func(i, j int) bool { return q.Images[i].Order < q.Images[j].Order })
}

func (s *Store) migrateSettings() error {
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM schema_version WHERE version=2").Scan(&count); err != nil || count != 0 {
		return err
	}
	quizzes, err := s.List()
	if err != nil {
		return err
	}
	for i := range quizzes {
		q, err := s.Get(quizzes[i].ID)
		if err != nil {
			return err
		}
		q.defaults()
		quizzes[i] = q.QuizMeta
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range quizzes {
		if q.PIN == "" {
			q.PIN = newPIN()
		}
		if q.BonusSeconds == 0 {
			q.BonusSeconds = DefaultBonusSeconds
		}
		data, err := json.Marshal(q)
		if err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE quiz SET data=? WHERE id=?", data, q.ID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("INSERT INTO schema_version VALUES (2)"); err != nil {
		return err
	}
	return tx.Commit()
}

func randomizeOrder(ids []string) error {
	if len(ids) < 2 {
		return problem(409, "Mindestens zwei Einträge zum Mischen / need at least two entries")
	}
	before := slices.Clone(ids)
	for {
		for i := len(ids) - 1; i > 0; i-- {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
			if err != nil {
				return err
			}
			j := int(n.Int64())
			ids[i], ids[j] = ids[j], ids[i]
		}
		if !slices.Equal(ids, before) {
			return nil
		}
	}
}
