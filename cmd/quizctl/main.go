package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/daknoblo/quiz/internal/importer"
)

func main() {
	defaultURL := os.Getenv("QUIZ_BASE_URL")
	if defaultURL == "" {
		defaultURL = "http://localhost:8080"
	}
	dir := flag.String("dir", ".", "folder containing quiz.yaml and images")
	server := flag.String("url", defaultURL, "quiz server origin")
	flag.Parse()
	res, err := importer.Import(context.Background(), *dir, *server, os.Getenv("QUIZ_API_TOKEN"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	origin := strings.TrimRight(*server, "/")
	fmt.Printf("Quiz angelegt: %s/admin/quizzes/%s\n", origin, res.ID)
	fmt.Printf("Quiz-ID: %s\nPIN: %s\nLink: %s/q/%s\n", res.ShortID, res.PIN, origin, res.ShortID)
}
