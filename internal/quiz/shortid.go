package quiz

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// The short quiz ID is typed by hand and read aloud: a Crockford-style base32
// alphabet without the easily confused 0, O, 1, I, L and U.
const (
	shortIDAlphabet = "23456789ABCDEFGHJKMNPQRSTVWXYZ"
	shortIDGroup    = 3
	shortIDLength   = 2 * shortIDGroup
)

// newShortID returns a random ID formatted as ABC-DEF.
func newShortID() string {
	limit := byte(256 - 256%len(shortIDAlphabet))
	var out strings.Builder
	var raw [1]byte
	for n := 0; n < shortIDLength; {
		_, _ = rand.Read(raw[:])
		if raw[0] >= limit {
			continue
		}
		if n == shortIDGroup {
			out.WriteByte('-')
		}
		out.WriteByte(shortIDAlphabet[int(raw[0])%len(shortIDAlphabet)])
		n++
	}
	return out.String()
}

// normalizeShortID accepts any case and ignores spaces and hyphens; the result is the canonical ABC-DEF form.
func normalizeShortID(input string) (string, bool) {
	var out strings.Builder
	n := 0
	for _, r := range strings.ToUpper(input) {
		if r == '-' || r == ' ' {
			continue
		}
		if n >= shortIDLength || r > 127 || !strings.ContainsRune(shortIDAlphabet, r) {
			return "", false
		}
		if n == shortIDGroup {
			out.WriteByte('-')
		}
		out.WriteRune(r)
		n++
	}
	return out.String(), n == shortIDLength
}

// IDByShort resolves a canonical short ID to the internal quiz ID.
func (s *Store) IDByShort(short string) (string, bool, error) {
	var id string
	err := s.db.QueryRow("SELECT id FROM quiz WHERE short_id=?", short).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

func (s *Store) shortIDTaken(short string) (bool, error) {
	var n int
	err := s.db.QueryRow("SELECT count(*) FROM quiz WHERE short_id=?", short).Scan(&n)
	return n > 0, err
}

func (s *Store) freshShortID() (string, error) {
	for {
		short := newShortID()
		taken, err := s.shortIDTaken(short)
		if err != nil || !taken {
			return short, err
		}
	}
}

// migrateShortIDs adds the short_id column and gives every existing quiz a unique ID.
func (s *Store) migrateShortIDs() error {
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM schema_version WHERE version=3").Scan(&count); err != nil || count != 0 {
		return err
	}
	quizzes, err := s.List()
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var hasColumn int
	if err := tx.QueryRow("SELECT count(*) FROM pragma_table_info('quiz') WHERE name='short_id'").Scan(&hasColumn); err != nil {
		return err
	}
	if hasColumn == 0 {
		if _, err := tx.Exec("ALTER TABLE quiz ADD COLUMN short_id TEXT"); err != nil {
			return err
		}
	}
	used := map[string]bool{}
	for _, q := range quizzes {
		if q.ShortID != "" {
			used[q.ShortID] = true
		}
	}
	for _, q := range quizzes {
		if q.ShortID == "" {
			for q.ShortID == "" || used[q.ShortID] {
				q.ShortID = newShortID()
			}
			used[q.ShortID] = true
		}
		data, err := json.Marshal(q)
		if err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE quiz SET data=?, short_id=? WHERE id=?", data, q.ShortID, q.ID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("CREATE UNIQUE INDEX IF NOT EXISTS quiz_short_id ON quiz(short_id)"); err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO schema_version VALUES (3)"); err != nil {
		return err
	}
	return tx.Commit()
}
