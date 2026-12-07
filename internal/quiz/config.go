package quiz

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Addr, DataDir, AdminPassword, APIToken, BaseURL string
}

func ConfigFromEnv() (Config, error) {
	c := Config{
		Addr: os.Getenv("QUIZ_ADDR"), DataDir: os.Getenv("QUIZ_DATA_DIR"),
		AdminPassword: os.Getenv("QUIZ_ADMIN_PASSWORD"), APIToken: os.Getenv("QUIZ_API_TOKEN"),
		BaseURL: strings.TrimRight(os.Getenv("QUIZ_BASE_URL"), "/"),
	}
	if c.Addr == "" {
		c.Addr = ":8080"
	}
	if c.DataDir == "" {
		c.DataDir = "/appdata"
	}
	return c, c.Validate()
}

func (c Config) Validate() error {
	if len(c.AdminPassword) < 16 || len(c.APIToken) < 32 {
		return errors.New("QUIZ_ADMIN_PASSWORD needs at least 16 bytes; QUIZ_API_TOKEN needs at least 32 bytes")
	}
	if c.AdminPassword == c.APIToken {
		return errors.New("admin password and API token must differ")
	}
	if c.BaseURL != "" {
		u, err := url.Parse(c.BaseURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
			u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			return errors.New("QUIZ_BASE_URL must be an http(s) origin without path")
		}
	}
	if c.DataDir == "" || filepath.Clean(c.DataDir) == string(filepath.Separator) {
		return errors.New("QUIZ_DATA_DIR must be a dedicated application directory")
	}
	return nil
}
