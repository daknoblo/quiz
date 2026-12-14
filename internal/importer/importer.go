package importer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Sticker struct {
	Kind string  `yaml:"kind" json:"kind"`
	X    float64 `yaml:"x" json:"x"`
	Y    float64 `yaml:"y" json:"y"`
	Size float64 `yaml:"size" json:"size"`
}

type Picture struct {
	File     string    `yaml:"file"`
	Person   string    `yaml:"person"`
	Text     string    `yaml:"text"`
	Stickers []Sticker `yaml:"stickers"`
}

type Manifest struct {
	Title        string    `yaml:"title"`
	Open         bool      `yaml:"open"`
	Persons      []string  `yaml:"persons"`
	ExtraNames   []string  `yaml:"extra_names"`
	Images       []Picture `yaml:"images"`
	PIN          string    `yaml:"pin"`
	BonusSeconds *int      `yaml:"bonus_seconds"`
}

type remoteQuiz struct {
	ID      string `json:"id"`
	ShortID string `json:"short_id"`
	PIN     string `json:"pin"`
	Persons []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"persons"`
	Images []struct {
		ID string `json:"id"`
	} `json:"images"`
}

type client struct {
	base, token string
	http        *http.Client
}

func (c client) send(ctx context.Context, method, path, contentType string, body io.Reader) (remoteQuiz, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+"/api/v1"+path, body)
	if err != nil {
		return remoteQuiz{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", contentType)
	resp, err := c.http.Do(req)
	if err != nil {
		return remoteQuiz{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return remoteQuiz{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var result struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(data, &result); err != nil {
			return remoteQuiz{}, fmt.Errorf("API %s %s: HTTP %d (invalid error JSON)", method, path, resp.StatusCode)
		}
		return remoteQuiz{}, fmt.Errorf("API %s %s: HTTP %d: %s", method, path, resp.StatusCode, result.Error)
	}
	var result remoteQuiz
	if err := json.Unmarshal(data, &result); err != nil {
		return remoteQuiz{}, fmt.Errorf("API response: %w", err)
	}
	return result, nil
}

func (c client) json(ctx context.Context, method, path string, body any) (remoteQuiz, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return remoteQuiz{}, err
	}
	return c.send(ctx, method, path, "application/json", bytes.NewReader(data))
}

func readManifest(root *os.Root) (Manifest, error) {
	f, err := root.Open("quiz.yaml")
	if err != nil {
		return Manifest{}, err
	}
	defer func() { _ = f.Close() }()
	stat, err := f.Stat()
	if err != nil {
		return Manifest{}, err
	}
	if stat.Size() > 1<<20 {
		return Manifest{}, errors.New("quiz.yaml exceeds 1 MiB")
	}
	d := yaml.NewDecoder(io.LimitReader(f, 1<<20))
	d.KnownFields(true)
	var m Manifest
	if err := d.Decode(&m); err != nil {
		return m, err
	}
	if err := d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return m, errors.New("quiz.yaml must contain exactly one YAML document")
	}
	if strings.TrimSpace(m.Title) == "" || len(m.Images) == 0 || len(m.Images) > 200 {
		return m, errors.New("quiz.yaml needs title and 1–200 images")
	}
	seen := map[string]bool{}
	people := []string{}
	// persons and extra_names are both answer options; picture persons are added implicitly.
	for _, name := range slices.Concat(m.Persons, m.ExtraNames, imageNames(m.Images)) {
		if key := strings.ToLower(strings.TrimSpace(name)); !seen[key] {
			seen[key] = true
			people = append(people, strings.TrimSpace(name))
		}
	}
	m.Persons = people
	if len(people) < 2 || len(people) > 200 {
		return m, errors.New("quiz.yaml needs 2–200 unique persons")
	}
	for _, image := range m.Images {
		if strings.TrimSpace(image.Person) == "" || image.File == "" {
			return m, errors.New("each image needs file and person")
		}
		f, err := root.Open(image.File)
		if err != nil {
			return m, fmt.Errorf("image %q: %w", image.File, err)
		}
		stat, statErr := f.Stat()
		_ = f.Close()
		if statErr != nil {
			return m, statErr
		}
		if !stat.Mode().IsRegular() || stat.Size() > 12<<20 {
			return m, fmt.Errorf("image %q must be a regular file of at most 12 MiB", image.File)
		}
	}
	return m, nil
}

func imageNames(images []Picture) []string {
	names := make([]string, 0, len(images))
	for _, image := range images {
		names = append(names, image.Person)
	}
	return names
}

// Result identifies the created quiz: the internal ID for the API and the short ID and PIN participants need.
type Result struct{ ID, ShortID, PIN string }

func Import(ctx context.Context, dir, baseURL, token string) (res Result, err error) {
	var id string
	u, parseErr := url.Parse(baseURL)
	if parseErr != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return Result{}, errors.New("server URL must be an http(s) origin")
	}
	if len(token) < 32 {
		return Result{}, errors.New("QUIZ_API_TOKEN must contain at least 32 bytes")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = root.Close() }()
	m, err := readManifest(root)
	if err != nil {
		return Result{}, err
	}
	c := client{base: strings.TrimRight(baseURL, "/"), token: token, http: &http.Client{Timeout: 60 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return errors.New("API redirects are not allowed") }}}
	settings := map[string]any{"title": m.Title}
	if m.PIN != "" {
		settings["pin"] = m.PIN
	}
	if m.BonusSeconds != nil {
		settings["bonus_seconds"] = *m.BonusSeconds
	}
	q, err := c.json(ctx, "POST", "/quizzes", settings)
	if err != nil {
		return Result{}, err
	}
	id, created := q.ID, q
	if id == "" {
		return Result{}, errors.New("API returned no quiz ID")
	}
	defer func() {
		if err != nil {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			defer cancel()
			_, cleanupErr := c.json(cleanup, "DELETE", "/quizzes/"+id+"?confirm="+id, nil)
			if cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("cleanup failed for quiz %s: %w", id, cleanupErr))
			}
		}
	}()
	q, err = c.json(ctx, "POST", "/quizzes/"+id+"/persons/bulk", map[string]any{"names": m.Persons})
	if err != nil {
		return Result{ID: id}, err
	}
	uploaded := []string{}
	seenImages := map[string]bool{}
	for _, picture := range m.Images {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		file, openErr := root.Open(picture.File)
		if openErr != nil {
			return Result{ID: id}, openErr
		}
		part, partErr := form.CreateFormFile("file", "image")
		if partErr == nil {
			_, partErr = io.Copy(part, io.LimitReader(file, (12<<20)+1))
		}
		_ = file.Close()
		if partErr != nil {
			return Result{ID: id}, partErr
		}
		if err := form.WriteField("person_name", picture.Person); err != nil {
			return Result{ID: id}, err
		}
		if err := form.WriteField("text", picture.Text); err != nil {
			return Result{ID: id}, err
		}
		if err := form.Close(); err != nil {
			return Result{ID: id}, err
		}
		q, err = c.send(ctx, "POST", "/quizzes/"+id+"/images", form.FormDataContentType(), &body)
		if err != nil {
			return Result{ID: id}, err
		}
		imageID := ""
		for _, image := range q.Images {
			if !seenImages[image.ID] {
				if imageID != "" {
					return Result{ID: id}, errors.New("upload returned multiple new images")
				}
				imageID = image.ID
			}
		}
		if imageID == "" {
			return Result{ID: id}, errors.New("upload returned no new image")
		}
		seenImages[imageID] = true
		uploaded = append(uploaded, imageID)
		if len(picture.Stickers) > 0 {
			_, err = c.json(ctx, "PUT", "/quizzes/"+id+"/images/"+imageID+"/stickers",
				map[string]any{"stickers": picture.Stickers})
			if err != nil {
				return Result{ID: id}, err
			}
			if _, err = c.json(ctx, "PUT", "/quizzes/"+id+"/images/order", map[string]any{"ids": uploaded}); err != nil {
				return Result{ID: id}, err
			}
		}
	}
	if m.Open {
		_, err = c.json(ctx, "PUT", "/quizzes/"+id, map[string]bool{"open": true})
	}
	return Result{ID: id, ShortID: created.ShortID, PIN: created.PIN}, err
}
