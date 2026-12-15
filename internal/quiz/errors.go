package quiz

import (
	"strings"
)

type httpError struct {
	status int
	text   string
}

func (e *httpError) Error() string          { return e.text }
func problem(status int, text string) error { return &httpError{status, text} }
func nameKey(s string) string               { return strings.ToLower(strings.TrimSpace(s)) }
