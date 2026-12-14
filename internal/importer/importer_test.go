package importer

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/daknoblo/quiz/internal/quiz"
)

func importerServer(t *testing.T) (string, *quiz.Store, string) {
	t.Helper()
	store, err := quiz.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("x", 32)
	app := quiz.NewServer(quiz.Config{DataDir: t.TempDir(), APIToken: token, AdminPassword: strings.Repeat("y", 16)},
		store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	server := httptest.NewServer(app.Handler())
	t.Cleanup(func() { server.Close(); _ = store.Close() })
	return server.URL, store, token
}

func writeFixture(t *testing.T, dir, manifest string, validImage bool) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "quiz.yaml"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if validImage {
		if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 20, 20))); err != nil {
			t.Fatal(err)
		}
	} else {
		data.WriteString("not an image")
	}
	if err := os.WriteFile(filepath.Join(dir, "photo.png"), data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestImportWholeQuiz(t *testing.T) {
	server, store, token := importerServer(t)
	dir := t.TempDir()
	writeFixture(t, dir, `title: Import Test
open: true
pin: "0123"
bonus_seconds: 30
persons:
  - Alice Example
  - Bert Example
images:
  - file: photo.png
    person: Zelda Secret
    text: Ein altes Foto
    stickers:
      - kind: smile
        x: 0.5
        y: 0.4
        size: 0.5
  - file: photo.png
    person: Alice Example
`, true)
	res, err := Import(context.Background(), dir, server, token)
	if err != nil {
		t.Fatal(err)
	}
	q, err := store.Get(res.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[2-9A-HJKMNP-TV-Z]{3}-[2-9A-HJKMNP-TV-Z]{3}$`).MatchString(res.ShortID) || res.ShortID != q.ShortID || res.PIN != "0123" {
		t.Fatalf("result lacks short ID or PIN: %+v", res)
	}
	if !q.Open || q.PIN != "0123" || q.BonusSeconds != 30 || len(q.Persons) != 3 || len(q.Images) != 2 || len(q.Images[0].Stickers) != 1 ||
		q.Images[0].Order != 0 || q.Images[1].Order != 1 {
		data, _ := json.Marshal(q)
		t.Fatalf("incomplete import: %s", data)
	}
}

func TestFailedImportRollsBackQuiz(t *testing.T) {
	server, store, token := importerServer(t)
	dir := t.TempDir()
	writeFixture(t, dir, `title: Broken Import
persons: [Alice, Bert]
images:
  - file: photo.png
    person: Alice
`, false)
	if _, err := Import(context.Background(), dir, server, token); err == nil {
		t.Fatal("invalid image accepted")
	}
	quizzes, err := store.List()
	if err != nil || len(quizzes) != 0 {
		t.Fatalf("failed import left quiz behind: %+v %v", quizzes, err)
	}
}

func TestImportRejectsPathEscapeBeforeNetwork(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "import")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "", true)
	writeFixture(t, dir, `title: Path Escape
persons: [Alice, Bert]
images:
  - file: ../photo.png
    person: Alice
`, true)
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer server.Close()
	if _, err := Import(context.Background(), dir, server.URL, strings.Repeat("x", 32)); err == nil {
		t.Fatal("path traversal accepted")
	}
	if called {
		t.Fatal("network request made before manifest validation")
	}
}

func TestImportExtraNamesAreAnswerOptionsOnly(t *testing.T) {
	server, store, token := importerServer(t)
	dir := t.TempDir()
	writeFixture(t, dir, `title: Extra Names
extra_names:
  - Carla Example
  - alice example
persons:
  - Bert Example
images:
  - file: photo.png
    person: Alice Example
`, true)
	res, err := Import(context.Background(), dir, server, token)
	if err != nil {
		t.Fatal(err)
	}
	q, err := store.Get(res.ID)
	if err != nil {
		t.Fatal(err)
	}
	// "alice example" and the picture's "Alice Example" are one person; the others only answer options.
	names := map[string]string{}
	for _, p := range q.Persons {
		names[p.ID] = strings.ToLower(p.Name)
	}
	if len(q.Persons) != 3 || len(q.Images) != 1 || names[q.Images[0].PersonID] != "alice example" {
		data, _ := json.Marshal(q)
		t.Fatalf("unexpected import: %s", data)
	}
}
