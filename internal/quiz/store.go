package quiz

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

type Store struct{ db *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS schema_version (version INTEGER PRIMARY KEY);
INSERT OR IGNORE INTO schema_version VALUES (1);
CREATE TABLE IF NOT EXISTS quiz (id TEXT PRIMARY KEY, data BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS person (
 id TEXT PRIMARY KEY, quiz_id TEXT NOT NULL REFERENCES quiz(id) ON DELETE CASCADE,
 data BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS image (
 id TEXT PRIMARY KEY, quiz_id TEXT NOT NULL REFERENCES quiz(id) ON DELETE CASCADE,
 person_id TEXT NOT NULL REFERENCES person(id), data BLOB NOT NULL,
 original TEXT NOT NULL, rendered TEXT NOT NULL, thumb TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS sticker (
 id TEXT PRIMARY KEY, image_id TEXT NOT NULL REFERENCES image(id) ON DELETE CASCADE,
 data BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS participant (
 id TEXT PRIMARY KEY, quiz_id TEXT NOT NULL REFERENCES quiz(id) ON DELETE CASCADE,
 name_key TEXT NOT NULL, token_hash TEXT NOT NULL UNIQUE, data BLOB NOT NULL,
 UNIQUE(quiz_id, name_key));
CREATE TABLE IF NOT EXISTS round (
 id TEXT PRIMARY KEY, quiz_id TEXT NOT NULL REFERENCES quiz(id) ON DELETE CASCADE,
 image_id TEXT NOT NULL REFERENCES image(id), media TEXT NOT NULL, data BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS answer (
 round_id TEXT NOT NULL REFERENCES round(id) ON DELETE CASCADE,
 participant_id TEXT NOT NULL REFERENCES participant(id) ON DELETE CASCADE,
 person_id TEXT NOT NULL REFERENCES person(id), data BLOB NOT NULL,
 PRIMARY KEY(round_id, participant_id));
CREATE INDEX IF NOT EXISTS person_quiz ON person(quiz_id);
CREATE INDEX IF NOT EXISTS image_quiz ON image(quiz_id);
CREATE INDEX IF NOT EXISTS participant_quiz ON participant(quiz_id);
CREATE INDEX IF NOT EXISTS round_quiz ON round(quiz_id);
CREATE UNIQUE INDEX IF NOT EXISTS round_media ON round(media);
`

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "quiz.sqlite"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA foreign_keys=ON; PRAGMA journal_mode=WAL; PRAGMA temp_store=MEMORY; PRAGMA busy_timeout=5000;" + schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	store := &Store{db: db}
	if err := store.migrateSettings(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate quiz settings: %w", err)
	}
	if err := store.migrateShortIDs(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate short quiz IDs: %w", err)
	}
	if err := store.migrateContentOrder(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate content order: %w", err)
	}
	return store, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) AddParticipant(qid string, p Participant) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO participant(id,quiz_id,name_key,token_hash,data) VALUES (?,?,?,?,?)",
		p.ID, qid, nameKey(p.Name), p.TokenHash, data)
	return err
}

func (s *Store) SaveAnswer(roundID string, a Answer) error {
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO answer(round_id,participant_id,person_id,data) VALUES (?,?,?,?)
ON CONFLICT(round_id,participant_id) DO UPDATE SET person_id=excluded.person_id,data=excluded.data`,
		roundID, a.PlayerID, a.PersonID, data)
	return err
}

func (s *Store) List() ([]QuizMeta, error) {
	rows, err := s.db.Query("SELECT data FROM quiz ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := []QuizMeta{}
	for rows.Next() {
		var data []byte
		var q QuizMeta
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &q); err != nil {
			return nil, err
		}
		result = append(result, q)
	}
	return result, rows.Err()
}

func loadRows[T any](db *sql.DB, query string, args ...any) ([]T, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := []T{}
	for rows.Next() {
		var data []byte
		var value T
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &value); err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

func (s *Store) Get(id string) (*Quiz, error) {
	var raw []byte
	if err := s.db.QueryRow("SELECT data FROM quiz WHERE id=?", id).Scan(&raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, problem(404, "Quiz nicht gefunden / quiz not found")
		}
		return nil, err
	}
	q := &Quiz{}
	if err := json.Unmarshal(raw, &q.QuizMeta); err != nil {
		return nil, err
	}
	var err error
	if q.Persons, err = loadRows[Person](s.db, "SELECT data FROM person WHERE quiz_id=?", id); err != nil {
		return nil, err
	}
	if q.Images, err = loadRows[Photo](s.db, "SELECT data FROM image WHERE quiz_id=?", id); err != nil {
		return nil, err
	}
	for i := range q.Images {
		p := &q.Images[i]
		if err = s.db.QueryRow("SELECT original,rendered,thumb FROM image WHERE id=?", p.ID).Scan(&p.Original, &p.Rendered, &p.Thumb); err != nil {
			return nil, err
		}
		if p.Stickers, err = loadRows[Sticker](s.db, "SELECT data FROM sticker WHERE image_id=? ORDER BY rowid", p.ID); err != nil {
			return nil, err
		}
	}
	if q.Participants, err = loadRows[Participant](s.db, "SELECT data FROM participant WHERE quiz_id=?", id); err != nil {
		return nil, err
	}
	for i := range q.Participants {
		p := &q.Participants[i]
		if err = s.db.QueryRow("SELECT token_hash FROM participant WHERE id=?", p.ID).Scan(&p.TokenHash); err != nil {
			return nil, err
		}
	}
	if q.Rounds, err = loadRows[Round](s.db, "SELECT data FROM round WHERE quiz_id=? ORDER BY rowid", id); err != nil {
		return nil, err
	}
	for i := range q.Rounds {
		r := &q.Rounds[i]
		if r.BonusSeconds == 0 {
			r.BonusSeconds = q.BonusSeconds
		}
		if err = s.db.QueryRow("SELECT media FROM round WHERE id=?", r.ID).Scan(&r.Media); err != nil {
			return nil, err
		}
		if r.Answers, err = loadRows[Answer](s.db, "SELECT data FROM answer WHERE round_id=?", r.ID); err != nil {
			return nil, err
		}
	}
	q.syncContent()
	return q, nil
}

func (s *Store) Save(q *Quiz) (err error) {
	q.defaults()
	if q.ShortID == "" {
		if q.ShortID, err = s.freshShortID(); err != nil {
			return err
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	exec := func(query string, value any, args ...any) error {
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		_, err = tx.Exec(query, append(args, data)...)
		return err
	}
	// All mutations run under Server.mu. Replacing the small aggregate in one
	// transaction keeps answers, round transitions and identities atomic.
	for _, table := range []string{"answer", "round", "sticker", "image", "participant", "person"} {
		var query string
		switch table {
		case "answer":
			query = "DELETE FROM answer WHERE round_id IN (SELECT id FROM round WHERE quiz_id=?)"
		case "sticker":
			query = "DELETE FROM sticker WHERE image_id IN (SELECT id FROM image WHERE quiz_id=?)"
		default:
			query = "DELETE FROM " + table + " WHERE quiz_id=?"
		}
		if _, err = tx.Exec(query, q.ID); err != nil {
			return err
		}
	}
	if err = exec("INSERT INTO quiz(id,short_id,data) VALUES (?,?,?) ON CONFLICT(id) DO UPDATE SET data=excluded.data", q.QuizMeta, q.ID, q.ShortID); err != nil {
		return err
	}
	for _, p := range q.Persons {
		if err = exec("INSERT INTO person(id,quiz_id,data) VALUES (?,?,?)", p, p.ID, q.ID); err != nil {
			return err
		}
	}
	for _, p := range q.Images {
		stickers := p.Stickers
		p.Stickers = nil
		if err = exec("INSERT INTO image(id,quiz_id,person_id,original,rendered,thumb,data) VALUES (?,?,?,?,?,?,?)", p, p.ID, q.ID, p.PersonID, p.Original, p.Rendered, p.Thumb); err != nil {
			return err
		}
		for _, sticker := range stickers {
			if err = exec("INSERT INTO sticker(id,image_id,data) VALUES (?,?,?)", sticker, sticker.ID, p.ID); err != nil {
				return err
			}
		}
	}
	for _, p := range q.Participants {
		if err = exec("INSERT INTO participant(id,quiz_id,name_key,token_hash,data) VALUES (?,?,?,?,?)", p, p.ID, q.ID, nameKey(p.Name), p.TokenHash); err != nil {
			return err
		}
	}
	for _, r := range q.Rounds {
		answers := r.Answers
		r.Answers = nil
		if err = exec("INSERT INTO round(id,quiz_id,image_id,media,data) VALUES (?,?,?,?,?)", r, r.ID, q.ID, r.ImageID, r.Media); err != nil {
			return err
		}
		for _, a := range answers {
			if err = exec("INSERT INTO answer(round_id,participant_id,person_id,data) VALUES (?,?,?,?)", a, r.ID, a.PlayerID, a.PersonID); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) Delete(id string) error {
	// Delete dependent rounds first: images and persons are deliberately RESTRICTed.
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, query := range []string{
		"DELETE FROM round WHERE quiz_id=?",
		"DELETE FROM image WHERE quiz_id=?",
		"DELETE FROM quiz WHERE id=?",
	} {
		if _, err := tx.Exec(query, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
