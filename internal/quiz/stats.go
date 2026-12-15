package quiz

import (
	"github.com/daknoblo/quiz/internal/buildinfo"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
)

// Stats summarizes all quizzes and what they occupy on disk.
type Stats struct {
	Quizzes      int    `json:"quizzes"`
	NotStarted   int    `json:"not_started"`
	Running      int    `json:"running"`
	Finished     int    `json:"finished"`
	Persons      int    `json:"persons"`
	Images       int    `json:"images"`
	Participants int    `json:"participants"`
	Rounds       int    `json:"rounds"`
	Answers      int    `json:"answers"`
	ImageFiles   int    `json:"image_files"`
	ImageBytes   int64  `json:"image_bytes"`
	DatabaseSize int64  `json:"database_bytes"`
	TotalBytes   int64  `json:"total_bytes"`
	Version      string `json:"version"`
	Channel      string `json:"channel"`
	Commit       string `json:"commit,omitempty"`
}

type rowCounts struct{ Persons, Images, Participants, Rounds, Answers int }

func (s *Store) counts() (c rowCounts, err error) {
	err = s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM person), (SELECT COUNT(*) FROM image), (SELECT COUNT(*) FROM participant),
		(SELECT COUNT(*) FROM round), (SELECT COUNT(*) FROM answer)`).Scan(&c.Persons, &c.Images, &c.Participants, &c.Rounds, &c.Answers)
	return c, err
}

// diskUsage adds up the picture files and the database with its write-ahead log.
func diskUsage(dir string) (files int, images, database int64) {
	_ = filepath.WalkDir(filepath.Join(dir, "images"), func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			files++
			images += info.Size()
		}
		return nil
	})
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if info, err := os.Stat(filepath.Join(dir, "quiz.sqlite"+suffix)); err == nil {
			database += info.Size()
		}
	}
	return files, images, database
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) error {
	list, err := s.store.List()
	if err != nil {
		return err
	}
	c, err := s.store.counts()
	if err != nil {
		return err
	}
	s.unlock(r)
	out := Stats{Quizzes: len(list), Persons: c.Persons, Images: c.Images, Participants: c.Participants, Rounds: c.Rounds, Answers: c.Answers}
	for _, q := range list {
		switch q.Phase {
		case "lobby":
			out.NotStarted++
		case "finished":
			out.Finished++
		default:
			out.Running++
		}
	}
	out.ImageFiles, out.ImageBytes, out.DatabaseSize = diskUsage(s.config.DataDir)
	out.TotalBytes = out.ImageBytes + out.DatabaseSize
	out.Version, out.Channel, out.Commit = buildinfo.Version, buildinfo.Channel, buildinfo.Short()
	s.json(w, 200, out)
	return nil
}
