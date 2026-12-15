package quiz

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fixture struct {
	t     *testing.T
	app   *Server
	http  *httptest.Server
	admin *http.Client
	quiz  Quiz
}

func testClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, Timeout: 5 * time.Second}
}

func TestPublicHeaderAndTabUseEmbeddedLogo(t *testing.T) {
	f := newFixture(t)
	guest := testClient(t)
	for _, path := range []string{"/", "/admin", "/play/" + f.quiz.ID} {
		page := f.request(guest, "GET", path, nil, nil, http.StatusOK)
		if !bytes.Contains(page, []byte(`rel="icon" href="/assets/logo.svg" type="image/svg+xml"`)) ||
			!bytes.Contains(page, []byte(`class="brand-logo" src="/assets/logo.svg"`)) {
			t.Fatalf("%s does not use the logo in both the header and browser tab", path)
		}
	}
	response, err := guest.Get(f.http.URL + "/assets/logo.svg")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || mediaType != "image/svg+xml" || response.StatusCode != http.StatusOK {
		t.Fatalf("logo is not served as a public SVG image: status=%d type=%q error=%v", response.StatusCode, mediaType, err)
	}
	var logo struct {
		XMLName xml.Name
		ViewBox string `xml:"viewBox,attr"`
	}
	if err := xml.NewDecoder(response.Body).Decode(&logo); err != nil {
		t.Fatal(err)
	}
	if logo.XMLName.Space != "http://www.w3.org/2000/svg" || logo.XMLName.Local != "svg" || logo.ViewBox == "" {
		t.Fatalf("logo is not a scalable SVG: %+v", logo)
	}
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	cfg := Config{DataDir: t.TempDir(), AdminPassword: strings.Repeat("a", 16), APIToken: strings.Repeat("b", 32),
		TrustedProxies: DefaultTrustedProxies(), ClientIPHeader: DefaultClientIPHeader}
	store, err := OpenStore(cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	app := NewServer(cfg, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	server := httptest.NewServer(app.Handler())
	f := &fixture{t: t, app: app, http: server, admin: testClient(t)}
	t.Cleanup(func() {
		server.CloseClientConnections()
		server.Close()
		_ = store.Close()
	})
	f.api("POST", "/quizzes", map[string]string{"title": "Team Quiz"}, 201, &f.quiz)
	f.api("POST", "/quizzes/"+f.quiz.ID+"/persons/bulk", map[string]any{"names": []string{"Zelda Secret", "Alice Example", "Bert Example"}}, 200, &f.quiz)
	return f
}

func (f *fixture) request(client *http.Client, method, path string, body any, headers map[string]string, status int) []byte {
	f.t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			f.t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, f.http.URL+path, reader)
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		f.t.Fatal(err)
	}
	if resp.StatusCode != status {
		f.t.Fatalf("%s %s: got %d want %d: %s", method, path, resp.StatusCode, status, data)
	}
	return data
}

func (f *fixture) api(method, path string, body any, status int, out any) []byte {
	f.t.Helper()
	data := f.request(f.admin, method, "/api/v1"+path, body,
		map[string]string{"Authorization": "Bearer " + f.app.config.APIToken}, status)
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			f.t.Fatal(err)
		}
	}
	return data
}

func sourceJPEG(t *testing.T, metadata string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 100, 80))
	for y := range 80 {
		for x := range 100 {
			img.Set(x, y, color.RGBA{R: uint8(x * 2), G: uint8(y * 3), B: 100, A: 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	exif := append([]byte("Exif\x00\x00"), []byte(metadata)...)
	segment := []byte{0xff, 0xe1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:], uint16(len(exif)+2))
	return append(append(append(bytes.Clone(b.Bytes()[:2]), segment...), exif...), b.Bytes()[2:]...)
}

func (f *fixture) upload(person Person, text string) {
	f.t.Helper()
	f.uploadData(person, text, sourceJPEG(f.t, person.Name+" "+person.ID+" embedded EXIF preview GPS"))
}

func (f *fixture) uploadData(person Person, text string, raw []byte) {
	f.t.Helper()
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	file, err := form.CreateFormFile("file", person.Name+".jpg")
	if err != nil {
		f.t.Fatal(err)
	}
	_, _ = file.Write(raw)
	_ = form.WriteField("person_id", person.ID)
	_ = form.WriteField("text", text)
	if err := form.Close(); err != nil {
		f.t.Fatal(err)
	}
	req, err := http.NewRequest("POST", f.http.URL+"/api/v1/quizzes/"+f.quiz.ID+"/images", &b)
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+f.app.config.APIToken)
	resp, err := f.admin.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		f.t.Fatalf("upload: %d %s", resp.StatusCode, data)
	}
	if err := json.Unmarshal(data, &f.quiz); err != nil {
		f.t.Fatal(err)
	}
}

func TestMaximumUploadWithoutTemporaryDirectory(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "unavailable"))
	f := newFixture(t)
	data := make([]byte, MaxUpload)
	copy(data, sourceJPEG(t, "maximum upload"))
	f.uploadData(f.quiz.Persons[0], "No temporary files", data)
	if len(f.quiz.Images) != 1 {
		t.Fatalf("got %d images, want 1", len(f.quiz.Images))
	}
}

// join sends the credentials the home page sends: the short ID, the PIN and a name.
func (f *fixture) join(client *http.Client, name, pin string, status int) []byte {
	f.t.Helper()
	return f.joinWith(client, f.quiz.ShortID, name, pin, nil, status)
}

func (f *fixture) joinWith(client *http.Client, id, name, pin string, headers map[string]string, status int) []byte {
	f.t.Helper()
	return f.request(client, "POST", "/public/join", map[string]string{"id": id, "name": name, "pin": pin}, headers, status)
}

func (f *fixture) openAndJoin(name string) *http.Client {
	f.t.Helper()
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]bool{"open": true}, 200, &f.quiz)
	client := testClient(f.t)
	f.join(client, name, f.quiz.PIN, 200)
	return client
}

func (f *fixture) state(client *http.Client) PublicState {
	f.t.Helper()
	data := f.request(client, "GET", "/public/quizzes/"+f.quiz.ID+"/state", nil, nil, 200)
	var state PublicState
	if err := json.Unmarshal(data, &state); err != nil {
		f.t.Fatal(err)
	}
	return state
}

func (f *fixture) control(action string) {
	f.t.Helper()
	f.api("POST", "/quizzes/"+f.quiz.ID+"/control/"+action, nil, 200, &f.quiz)
}

func TestAPIAuthAndAdminCSRF(t *testing.T) {
	f := newFixture(t)
	f.request(f.admin, "GET", "/api/v1/quizzes", nil, nil, 401)
	f.request(f.admin, "GET", "/api/v1/quizzes", nil, map[string]string{"Authorization": "Bearer wrong"}, 401)
	var info struct {
		Authenticated bool   `json:"authenticated"`
		CSRF          string `json:"csrf"`
	}
	data := f.request(f.admin, "GET", "/admin/session", nil, nil, 200)
	if err := json.Unmarshal(data, &info); err != nil {
		t.Fatal(err)
	}
	f.request(f.admin, "POST", "/admin/login", map[string]string{"password": f.app.config.AdminPassword}, nil, 403)
	data = f.request(f.admin, "POST", "/admin/login", map[string]string{"password": f.app.config.AdminPassword},
		map[string]string{"X-CSRF-Token": info.CSRF}, 200)
	if err := json.Unmarshal(data, &info); err != nil || !info.Authenticated {
		t.Fatalf("login: %v %s", err, data)
	}
	f.request(f.admin, "POST", "/admin/api/quizzes", map[string]string{"title": "CSRF"}, nil, 403)
	f.request(f.admin, "POST", "/admin/api/quizzes", map[string]string{"title": "CSRF"},
		map[string]string{"X-CSRF-Token": info.CSRF, "Origin": "https://evil.test"}, 403)
	f.request(f.admin, "POST", "/admin/api/quizzes", map[string]string{"title": "Allowed"},
		map[string]string{"X-CSRF-Token": info.CSRF}, 201)
	f.request(f.admin, "POST", "/admin/logout", nil, map[string]string{"X-CSRF-Token": info.CSRF}, 200)
	f.request(f.admin, "GET", "/admin/api/quizzes", nil, nil, 401)
}

func TestLoginLockout(t *testing.T) {
	f := newFixture(t)
	var info struct {
		CSRF string `json:"csrf"`
	}
	if err := json.Unmarshal(f.request(f.admin, "GET", "/admin/session", nil, nil, 200), &info); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		f.request(f.admin, "POST", "/admin/login", map[string]string{"password": "wrong"},
			map[string]string{"X-CSRF-Token": info.CSRF}, 401)
	}
	f.request(f.admin, "POST", "/admin/login", map[string]string{"password": f.app.config.AdminPassword},
		map[string]string{"X-CSRF-Token": info.CSRF}, 429)
}

func TestJoinIdentityCapacityAndLateJoin(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	client := f.openAndJoin("Player")
	original := f.state(client).OwnID
	f.join(testClient(t), "player", f.quiz.PIN, 409)
	f.join(client, "Other", f.quiz.PIN, 200)
	if got := f.state(client).OwnID; got != original {
		t.Fatal("reload changed identity")
	}
	f.control("start")
	for i := 1; i < MaxPlayers; i++ {
		late := testClient(t)
		f.join(late, fmt.Sprintf("Player %d", i), f.quiz.PIN, 200)
		if state := f.state(late); state.Phase != "lobby" || !state.WaitingForRelease || state.ImageURL != "" {
			t.Fatal("late join bypassed the next-round lobby")
		}
	}
	f.join(testClient(t), "Overflow", f.quiz.PIN, 409)
	f.api("DELETE", "/quizzes/"+f.quiz.ID+"/participants/"+original, nil, 200, nil)
	f.request(client, "GET", "/public/quizzes/"+f.quiz.ID+"/state", nil, nil, 401)
}

func TestAnswersUseLastServerTimeAndLockAfterReveal(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	client := f.openAndJoin("Player")
	f.control("start")
	f.app.mu.Lock()
	q, err := f.app.store.Get(f.quiz.ID)
	if err == nil {
		q.round().Started = time.Now().Add(-65 * time.Second).UnixMilli()
		err = f.app.store.Save(q)
		delete(f.app.snapshots, q.ID)
	}
	f.app.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	state := f.state(client)
	path := "/public/quizzes/" + f.quiz.ID + "/answers"
	body := map[string]any{"round_id": state.RoundID, "choice": f.quiz.Persons[1].Choice, "timestamp": 0}
	wrong := f.request(client, "POST", path, body, nil, 200)
	body["choice"] = f.quiz.Persons[0].Choice
	correct := f.request(client, "POST", path, body, nil, 200)
	if !bytes.Equal(wrong, correct) {
		t.Fatalf("correctness oracle: %s != %s", wrong, correct)
	}
	f.api("GET", "/quizzes/"+f.quiz.ID, nil, 200, &f.quiz)
	a := f.quiz.round().Answers[0]
	if a.Elapsed < 65000 || len(f.quiz.round().Answers) != 1 {
		t.Fatalf("last server time not used: %+v", a)
	}
	f.control("reveal")
	f.request(client, "POST", path, body, nil, 409)
	resolved := f.state(client)
	if resolved.Reveal == nil || !resolved.Reveal.Correct || resolved.Reveal.Points != 1000 || !resolved.FinalePending {
		t.Fatalf("incorrect reveal: %+v", resolved)
	}
}

func TestCookieSecurity(t *testing.T) {
	f := newFixture(t)
	f.app.config.BaseURL = "https://quiz.example"
	response := httptest.NewRecorder()
	f.app.cookie(response, "quiz_admin", "token", 3600, true)
	c := response.Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("unsafe admin cookie: %+v", c)
	}
	response = httptest.NewRecorder()
	f.app.cookie(response, playerCookie(f.quiz.ID), "token", 3600, false)
	c = response.Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unsafe player cookie: %+v", c)
	}
	u, _ := url.Parse(f.http.URL)
	for _, cookie := range testClient(t).Jar.Cookies(u) {
		if cookie.Name == "quiz_admin" {
			t.Fatal("session crossed browser boundary")
		}
	}
}

type stalledWriter struct {
	header  http.Header
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (w *stalledWriter) Header() http.Header { return w.header }
func (w *stalledWriter) WriteHeader(int)     {}
func (w *stalledWriter) Write(p []byte) (int, error) {
	w.once.Do(func() { close(w.entered) })
	<-w.release
	return len(p), nil
}

func (f *fixture) requireResponsive(handler http.Handler) {
	f.t.Helper()
	done := make(chan int, 1)
	go func() {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/session", nil))
		done <- rec.Code
	}()
	select {
	case code := <-done:
		if code != 200 {
			f.t.Fatalf("status %d", code)
		}
	case <-time.After(2 * time.Second):
		f.t.Fatal("a stalled client blocks all other requests")
	}
}

func TestStalledRequestBodyDoesNotBlockOtherRequests(t *testing.T) {
	f := newFixture(t)
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]bool{"open": true}, 200, &f.quiz)
	handler := f.app.Handler()
	body, stall := io.Pipe()
	defer func() { _ = stall.Close() }()
	go func() {
		req := httptest.NewRequest("POST", "/public/join", body)
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}()
	time.Sleep(100 * time.Millisecond)
	f.requireResponsive(handler)
}

func TestStalledImageReaderDoesNotBlockOtherRequests(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	player := f.openAndJoin("Anna")
	f.control("start")
	media := f.state(player).ImageURL
	base, _ := url.Parse(f.http.URL)
	req := httptest.NewRequest("GET", media, nil)
	for _, c := range player.Jar.Cookies(base) {
		req.AddCookie(c)
	}
	w := &stalledWriter{header: http.Header{}, entered: make(chan struct{}), release: make(chan struct{})}
	defer close(w.release)
	handler := f.app.Handler()
	go handler.ServeHTTP(w, req)
	select {
	case <-w.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("image was not sent")
	}
	f.requireResponsive(handler)
}

// editQuiz changes the stored quiz directly, e.g. to set exact answer times.
func (f *fixture) editQuiz(fn func(q *Quiz)) {
	f.t.Helper()
	f.app.mu.Lock()
	defer f.app.mu.Unlock()
	q, err := f.app.store.Get(f.quiz.ID)
	if err == nil {
		fn(q)
		if err = f.app.store.Save(q); err == nil {
			f.app.publish(q)
		}
	}
	if err != nil {
		f.t.Fatal(err)
	}
}
