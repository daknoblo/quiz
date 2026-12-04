package quiz

import (
	"strings"
	"testing"
)

func TestConfigValidation(t *testing.T) {
	c := Config{DataDir: t.TempDir(), AdminPassword: strings.Repeat("a", 16), APIToken: strings.Repeat("b", 32)}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, origin := range []string{"ftp://quiz.test", "https://quiz.test/path", "https://user:pass@quiz.test", "https://quiz.test?key=x"} {
		bad := c
		bad.BaseURL = origin
		if bad.Validate() == nil {
			t.Errorf("accepted origin %q", origin)
		}
	}
	c.APIToken = "short"
	if c.Validate() == nil {
		t.Fatal("accepted short API token")
	}
}
