package quiz

import (
	"testing"
)

func TestStorePersistenceAndCascade(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	q := &Quiz{QuizMeta: QuizMeta{ID: newID(), Title: "Team", Phase: "question", Current: "round"},
		Persons: []Person{{ID: "person", Name: "Person"}},
		Images: []Photo{{ID: "photo", PersonID: "person", Original: "original.png", Rendered: "rendered.png",
			Stickers: []Sticker{{ID: "sticker", Kind: "smile", X: .5, Y: .5, Size: .2}}}},
		Participants: []Participant{{ID: "player", Name: "Player", TokenHash: tokenHash("secret")}},
		Rounds: []Round{{ID: "round", ImageID: "photo", Media: "capability", Status: "question",
			Answers: []Answer{{PlayerID: "player", PersonID: "person", Elapsed: 1234}}}}}
	if err := s.Save(q); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	restored, err := s.Get(q.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.round().Media != "capability" || restored.Participants[0].TokenHash != tokenHash("secret") ||
		restored.Images[0].Original != "original.png" || len(restored.Images[0].Stickers) != 1 ||
		restored.round().Answers[0].Elapsed != 1234 {
		t.Fatalf("aggregate not restored: %+v", restored)
	}
	restored.Participants[0].Name = "Changed"
	if err := s.Save(restored); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(q.ID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"quiz", "person", "image", "sticker", "participant", "round", "answer"} {
		var count int
		if err := s.db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != 0 {
			t.Errorf("%s count=%d, err=%v", table, count, err)
		}
	}
}
