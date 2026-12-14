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

// syncContent keeps ContentOrder a permutation of the image IDs. People without an
// image are only answer options and never part of the order; IDs left over from
// the former shared order are dropped while the images keep their relative order.
func (q *Quiz) syncContent() {
	sort.SliceStable(q.Images, func(i, j int) bool { return q.Images[i].Order < q.Images[j].Order })
	available := make(map[string]bool, len(q.Images))
	fallback := make([]string, 0, len(q.Images))
	for _, p := range q.Images {
		available[p.ID] = true
		fallback = append(fallback, p.ID)
	}
	order := make([]string, 0, len(q.Images))
	for _, id := range append(slices.Clone(q.ContentOrder), fallback...) {
		if available[id] {
			order = append(order, id)
			delete(available, id)
		}
	}
	q.ContentOrder = order
	for index, id := range order {
		q.photo(id).Order = index
	}
	sort.SliceStable(q.Images, func(i, j int) bool { return q.Images[i].Order < q.Images[j].Order })
}

// withoutImage lists the people no picture is assigned to.
func (q *Quiz) withoutImage() map[string]bool {
	result := make(map[string]bool, len(q.Persons))
	for _, person := range q.Persons {
		result[person.ID] = true
	}
	for _, p := range q.Images {
		delete(result, p.PersonID)
	}
	return result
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
		return problem(409, "Mindestens zwei Bilder zum Mischen / need at least two images")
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

// migrateContentOrder removes people without an image from the stored order.
func (s *Store) migrateContentOrder() error {
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM schema_version WHERE version=4").Scan(&count); err != nil || count != 0 {
		return err
	}
	quizzes, err := s.List()
	if err != nil {
		return err
	}
	for _, meta := range quizzes {
		q, err := s.Get(meta.ID)
		if err != nil {
			return err
		}
		if err := s.Save(q); err != nil {
			return err
		}
	}
	_, err = s.db.Exec("INSERT INTO schema_version VALUES (4)")
	return err
}
