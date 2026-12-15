package quiz

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var shortIDFormat = regexp.MustCompile(`^[2-9A-HJKMNP-TV-Z]{3}-[2-9A-HJKMNP-TV-Z]{3}$`)

func clientAt(ip string) map[string]string { return map[string]string{DefaultClientIPHeader: ip} }

func testIP(n int) string { return fmt.Sprintf("203.0.113.%d", n) }

func openQuiz(f *fixture, pin string) {
	f.t.Helper()
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]any{"open": true, "pin": pin}, 200, &f.quiz)
}

func TestShortIDFormatAndNormalization(t *testing.T) {
	seen := map[string]bool{}
	for range 5000 {
		id := newShortID()
		if !shortIDFormat.MatchString(id) || strings.ContainsAny(id, "01OILU") {
			t.Fatalf("bad short ID %q", id)
		}
		seen[id] = true
	}
	if len(seen) < 4990 {
		t.Fatalf("short IDs repeat suspiciously often: %d distinct of 5000", len(seen))
	}
	for _, in := range []string{"abc-def", "ABCDEF", " abc def ", "a-b-c-d-e-f", "Abc-Def"} {
		if got, ok := normalizeShortID(in); !ok || got != "ABC-DEF" {
			t.Errorf("normalize(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "ABC-DE", "ABC-DEFG", "ABC-DE0", "ABC-DEO", "ABC-DE1", "ABC-DEI", "ABC-DEL", "ABC-DEU", "ÄBC-DEF", strings.Repeat("A", 500)} {
		if got, ok := normalizeShortID(in); ok {
			t.Errorf("normalize(%q) accepted as %q", in, got)
		}
	}
}

func TestMigrationGivesExistingQuizzesUniqueShortIDs(t *testing.T) {
	dir := t.TempDir()
	legacy, err := sql.Open("sqlite", filepath.Join(dir, "quiz.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	// A database written before short IDs existed: no short_id column at all.
	_, err = legacy.Exec(`CREATE TABLE schema_version (version INTEGER PRIMARY KEY);
INSERT INTO schema_version VALUES (1),(2);
CREATE TABLE quiz (id TEXT PRIMARY KEY, data BLOB NOT NULL);`)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 40 {
		_, err = legacy.Exec("INSERT INTO quiz(id,data) VALUES (?,?)", fmt.Sprintf("old%d", i),
			fmt.Sprintf(`{"id":"old%d","title":"Legacy %d","phase":"lobby","pin":"0123","bonus_seconds":60}`, i, i))
		if err != nil {
			t.Fatal(err)
		}
	}
	_ = legacy.Close()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	list, err := store.List()
	if err != nil || len(list) != 40 {
		t.Fatalf("list after migration: %d, %v", len(list), err)
	}
	ids := map[string]string{}
	for _, q := range list {
		if !shortIDFormat.MatchString(q.ShortID) {
			t.Fatalf("quiz %s has no valid short ID: %q", q.ID, q.ShortID)
		}
		if other, dup := ids[q.ShortID]; dup {
			t.Fatalf("quizzes %s and %s share %s", q.ID, other, q.ShortID)
		}
		ids[q.ShortID] = q.ID
		if id, found, err := store.IDByShort(q.ShortID); err != nil || !found || id != q.ID {
			t.Fatalf("lookup of %s: %q %v %v", q.ShortID, id, found, err)
		}
	}
	if _, found, err := store.IDByShort("ZZZ-ZZZ"); found || err != nil {
		t.Fatalf("unknown ID resolved: %v %v", found, err)
	}
	// Re-opening keeps the assigned IDs; saving keeps them too.
	q, err := store.Get("old3")
	if err != nil {
		t.Fatal(err)
	}
	before := q.ShortID
	if err := store.Save(q); err != nil {
		t.Fatal(err)
	}
	_ = store.Close()
	store, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	if q, err = store.Get("old3"); err != nil || q.ShortID != before {
		t.Fatalf("short ID changed across restart: %q -> %q (%v)", before, q.ShortID, err)
	}
	fresh := &Quiz{QuizMeta: QuizMeta{ID: newID(), Title: "New", Phase: "lobby"}}
	if err := store.Save(fresh); err != nil || !shortIDFormat.MatchString(fresh.ShortID) || ids[fresh.ShortID] != "" {
		t.Fatalf("new quiz short ID %q: %v", fresh.ShortID, err)
	}
}

func TestAPIAnswersCarryShortID(t *testing.T) {
	f := newFixture(t)
	if !shortIDFormat.MatchString(f.quiz.ShortID) {
		t.Fatalf("created quiz lacks short ID: %q", f.quiz.ShortID)
	}
	var list []QuizMeta
	f.api("GET", "/quizzes", nil, 200, &list)
	var got Quiz
	f.api("GET", "/quizzes/"+f.quiz.ID, nil, 200, &got)
	if len(list) != 1 || list[0].ShortID != f.quiz.ShortID || got.ShortID != f.quiz.ShortID || got.ID == got.ShortID {
		t.Fatalf("short ID missing from API answers: %+v %+v", list, got.QuizMeta)
	}
	var other Quiz
	f.api("POST", "/quizzes", map[string]string{"title": "Second"}, 201, &other)
	if other.ShortID == f.quiz.ShortID || !shortIDFormat.MatchString(other.ShortID) {
		t.Fatalf("short IDs must be unique: %q %q", other.ShortID, f.quiz.ShortID)
	}
}

func TestJoinRequiresShortIDAndPIN(t *testing.T) {
	f := newFixture(t)
	openQuiz(f, "0123")
	guest := testClient(t)
	wrongPIN := f.join(guest, "Player", "9999", 403)
	unknownID := f.joinWith(guest, "ZZZ-ZZZ", "Player", "0123", nil, 403)
	if !bytes.Equal(wrongPIN, unknownID) {
		t.Fatalf("unknown ID and wrong PIN are distinguishable:\n%s\n%s", wrongPIN, unknownID)
	}
	f.join(guest, "Player", "", 403)
	f.joinWith(guest, "", "Player", "0123", nil, 403)
	f.joinWith(guest, f.quiz.ID, "Player", "0123", nil, 403)
	f.joinWith(guest, f.quiz.ShortID, "Player", "01234", nil, 403)
	f.request(guest, "POST", "/public/join", map[string]string{"id": f.quiz.ShortID, "pin": "0123", "name": "Player", "invite": "x"}, nil, 400)
	for i, id := range []string{strings.ToLower(f.quiz.ShortID), strings.ReplaceAll(f.quiz.ShortID, "-", ""), " " + f.quiz.ShortID + " "} {
		client := testClient(t)
		body := f.joinWith(client, id, fmt.Sprintf("Player %d", i), "0123", nil, 200)
		var result struct {
			Saved bool   `json:"saved"`
			Quiz  string `json:"quiz"`
		}
		if err := json.Unmarshal(body, &result); err != nil || !result.Saved || result.Quiz != f.quiz.ID {
			t.Fatalf("join with %q: %s", id, body)
		}
		if f.state(client).OwnID == "" {
			t.Fatalf("join with %q created no participation", id)
		}
	}
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]bool{"open": false}, 200, &f.quiz)
	f.join(testClient(t), "Late", "0123", 403)
	if raw := f.request(guest, "GET", "/public/quizzes/"+f.quiz.ID+"/state", nil, nil, 401); bytes.Contains(raw, []byte("join_url")) {
		t.Fatal("state mentions invitation links")
	}
}

func TestStateNeverContainsJoinLinks(t *testing.T) {
	f := newFixture(t)
	player := f.openAndJoin("Player")
	raw := f.request(player, "GET", "/public/quizzes/"+f.quiz.ID+"/state", nil, nil, 200)
	for _, forbidden := range []string{"join_url", "invite", f.quiz.ShortID, "pin"} {
		if bytes.Contains(bytes.ToLower(raw), []byte(forbidden)) {
			t.Fatalf("participant state contains %q: %s", forbidden, raw)
		}
	}
}

func TestOnlyTheFailingClientIsLockedOut(t *testing.T) {
	f := newFixture(t)
	openQuiz(f, "0123")
	for range joinFailuresPerQuizIP {
		f.joinWith(testClient(t), f.quiz.ShortID, "Guesser", "9999", clientAt(testIP(1)), 403)
	}
	// The failing client stays locked, even with the right PIN ...
	locked := testClient(t)
	f.joinWith(locked, f.quiz.ShortID, "Guesser", "0123", clientAt(testIP(1)), 429)
	f.request(locked, "GET", "/public/quizzes/"+f.quiz.ID+"/state", nil, nil, 401)
	// ... while everybody else, here a neighbour and a client in the same /24, joins normally.
	f.joinWith(testClient(t), f.quiz.ShortID, "Neighbour", "0123", clientAt(testIP(2)), 200)
	f.joinWith(testClient(t), f.quiz.ShortID, "Quiet", "0123", nil, 200)
	// A lock for this quiz does not lock the same client out of other quizzes.
	var other Quiz
	f.api("POST", "/quizzes", map[string]any{"title": "Other", "pin": "4321", "bonus_seconds": 30}, 201, &other)
	f.api("PUT", "/quizzes/"+other.ID, map[string]bool{"open": true}, 200, nil)
	f.joinWith(testClient(t), other.ShortID, "Elsewhere", "4321", clientAt(testIP(1)), 200)
}

func TestSharedNATJoinsThirtyPlayersDespiteTypos(t *testing.T) {
	f := newFixture(t)
	openQuiz(f, "0123")
	office := clientAt("198.51.100.20")
	clients := make([]*http.Client, MaxPlayers)
	typos := 0
	for i := range clients {
		clients[i] = testClient(t)
		if i%3 == 0 { // a typo in the PIN or the ID before the right one
			f.joinWith(clients[i], f.quiz.ShortID, "x", "0124", office, 403)
			f.joinWith(clients[i], "ZZZ-ZZ"+string(shortIDAlphabet[i%len(shortIDAlphabet)]), "x", "0123", office, 403)
			typos += 2
		}
		f.joinWith(clients[i], f.quiz.ShortID, fmt.Sprintf("Colleague %d", i), "0123", office, 200)
	}
	if typos >= joinFailuresPerIP {
		t.Fatalf("test does not model a plausible office: %d typos", typos)
	}
	// Reloading and rejoining with the saved cookie consumes nothing.
	for range 3 {
		for i, client := range clients {
			f.joinWith(client, f.quiz.ShortID, fmt.Sprintf("Colleague %d", i), "0123", office, 200)
		}
	}
	if f.state(clients[0]).Total != MaxPlayers {
		t.Fatal("not all colleagues joined")
	}
	f.app.mu.Lock()
	counted := f.app.limits["joinquizip:"+f.quiz.ShortID+":198.51.100.20"].Count
	f.app.mu.Unlock()
	if counted != typos/2 {
		t.Fatalf("only failures may be counted, got %d for %d wrong PINs", counted, typos/2)
	}
}

func TestEnumerationIsThrottledPerClientAndAnswersAreUniform(t *testing.T) {
	f := newFixture(t)
	openQuiz(f, "0123")
	scanner := clientAt(testIP(30))
	for i := range joinFailuresPerIP {
		id := fmt.Sprintf("%c%c%c-ZZZ", shortIDAlphabet[i%30], shortIDAlphabet[(i/30)%30], shortIDAlphabet[(i/7)%30])
		if id == f.quiz.ShortID {
			continue
		}
		f.joinWith(testClient(t), id, "Scanner", "0123", scanner, 403)
	}
	// Once throttled, the real ID gets the same answer as any other, even with the right PIN.
	real := f.joinWith(testClient(t), f.quiz.ShortID, "Scanner", "0123", scanner, 429)
	unknown := f.joinWith(testClient(t), "QQQ-QQQ", "Scanner", "0123", scanner, 429)
	if !bytes.Equal(real, unknown) {
		t.Fatal("throttled answers differ between known and unknown IDs")
	}
	// A typed ID that does not exist is throttled exactly like one that does.
	for range joinFailuresPerQuizIP {
		f.joinWith(testClient(t), "RRR-RRR", "Guesser", "0000", clientAt(testIP(31)), 403)
	}
	f.joinWith(testClient(t), "RRR-RRR", "Guesser", "0000", clientAt(testIP(31)), 429)
	f.joinWith(testClient(t), f.quiz.ShortID, "Other", "0123", clientAt(testIP(32)), 200)
}

func TestManyClientsCannotGuessPINsWithoutQuizWideLimit(t *testing.T) {
	f := newFixture(t)
	openQuiz(f, "0123")
	var other Quiz
	f.api("POST", "/quizzes", map[string]any{"title": "Other", "pin": "4321"}, 201, &other)
	f.api("PUT", "/quizzes/"+other.ID, map[string]bool{"open": true}, 200, nil)
	// Every address stays far below its own budget, but together they exhaust the quiz.
	for i := range joinFailuresPerQuiz {
		f.joinWith(testClient(t), f.quiz.ShortID, "Botnet", "9999", clientAt(fmt.Sprintf("198.51.100.%d", i%100+1)), 403)
	}
	f.joinWith(testClient(t), f.quiz.ShortID, "Honest", "0123", clientAt(testIP(77)), 429)
	f.joinWith(testClient(t), other.ShortID, "Elsewhere", "4321", clientAt(testIP(77)), 200)
}

func TestFullRateLimitTableStillEnforcesQuizWideLimit(t *testing.T) {
	f := newFixture(t)
	openQuiz(f, "0123")
	f.app.mu.Lock()
	until := time.Now().Add(time.Hour)
	for i := range maxLimitEntries {
		f.app.limits[fmt.Sprintf("occupied:%d", i)] = bucket{Until: until}
	}
	f.app.mu.Unlock()
	for i := range joinFailuresPerQuiz {
		f.joinWith(testClient(t), f.quiz.ShortID, "Botnet", "9999", clientAt(fmt.Sprintf("198.51.100.%d", i%100+1)), 403)
	}
	f.joinWith(testClient(t), f.quiz.ShortID, "Honest", "0123", clientAt(testIP(78)), 429)
}

func TestProxyHeaderIsIgnoredUnlessProxyIsTrusted(t *testing.T) {
	f := newFixture(t)
	openQuiz(f, "0123")
	f.app.mu.Lock()
	f.app.config.TrustedProxies = nil
	f.app.mu.Unlock()
	// Without a trusted proxy a client cannot dodge its budget by inventing addresses.
	for i := range joinFailuresPerQuizIP {
		f.joinWith(testClient(t), f.quiz.ShortID, "Spoofer", "9999", clientAt(testIP(i+1)), 403)
	}
	f.joinWith(testClient(t), f.quiz.ShortID, "Spoofer", "0123", clientAt(testIP(200)), 429)
}

func TestAdminLoginLockIsPerClient(t *testing.T) {
	f := newFixture(t)
	attempt := func(ip, password string, status int) {
		t.Helper()
		client := testClient(t)
		var info struct {
			CSRF string `json:"csrf"`
		}
		if err := json.Unmarshal(f.request(client, "GET", "/admin/session", nil, clientAt(ip), 200), &info); err != nil {
			t.Fatal(err)
		}
		f.request(client, "POST", "/admin/login", map[string]string{"password": password},
			map[string]string{"X-CSRF-Token": info.CSRF, DefaultClientIPHeader: ip}, status)
	}
	for range 5 {
		attempt(testIP(40), "wrong", 401)
	}
	attempt(testIP(40), f.app.config.AdminPassword, 429)
	attempt(testIP(41), f.app.config.AdminPassword, 200)
}

func TestClientAddress(t *testing.T) {
	trusted := func(spec string) *Server {
		proxies, err := ParseTrustedProxies(spec)
		if err != nil {
			t.Fatal(err)
		}
		return &Server{config: Config{TrustedProxies: proxies, ClientIPHeader: DefaultClientIPHeader}}
	}
	for _, tc := range []struct {
		name, trust, remote string
		headers             map[string]string
		want                string
	}{
		{"proxy on loopback", "", "127.0.0.1:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "203.0.113.9"},
		{"proxy in docker network", "", "172.18.0.3:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "203.0.113.9"},
		{"proxy in 10/8", "", "10.1.2.3:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "203.0.113.9"},
		{"proxy in 192.168/16", "", "192.168.1.2:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "203.0.113.9"},
		{"IPv6 ULA proxy", "", "[fd12:3456::2]:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "203.0.113.9"},
		{"IPv6 loopback proxy", "", "[::1]:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "203.0.113.9"},
		{"IPv4-mapped proxy", "", "[::ffff:172.18.0.3]:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "203.0.113.9"},
		{"IPv6 client keeps its address", "", "127.0.0.1:5000", map[string]string{"Cf-Connecting-Ip": "2001:db8::7"}, "2001:db8::7"},
		{"public peer cannot name a client", "", "198.51.100.7:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "198.51.100.7"},
		{"public IPv6 peer cannot either", "", "[2001:db8::1]:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "2001:db8::1"},
		{"no header", "", "127.0.0.1:5000", nil, "127.0.0.1"},
		{"garbage header", "", "127.0.0.1:5000", map[string]string{"Cf-Connecting-Ip": "not-an-ip"}, "127.0.0.1"},
		{"empty header", "", "127.0.0.1:5000", map[string]string{"Cf-Connecting-Ip": " "}, "127.0.0.1"},
		{"list in header", "", "127.0.0.1:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9, 198.51.100.1"}, "127.0.0.1"},
		{"host and port in header", "", "127.0.0.1:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9:80"}, "127.0.0.1"},
		{"zone in header", "", "127.0.0.1:5000", map[string]string{"Cf-Connecting-Ip": "fe80::1%eth0"}, "127.0.0.1"},
		{"X-Forwarded-For is never used", "", "127.0.0.1:5000", map[string]string{"X-Forwarded-For": "203.0.113.9", "X-Real-Ip": "203.0.113.9"}, "127.0.0.1"},
		{"proxies disabled", "none", "127.0.0.1:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "127.0.0.1"},
		{"explicit proxy list", "198.51.100.0/24", "198.51.100.7:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "203.0.113.9"},
		{"explicit list excludes private peers", "198.51.100.0/24", "10.0.0.1:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "10.0.0.1"},
		{"single proxy address", "10.0.0.9", "10.0.0.9:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "203.0.113.9"},
		{"loopback keyword only", "loopback", "10.0.0.1:5000", map[string]string{"Cf-Connecting-Ip": "203.0.113.9"}, "10.0.0.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := http.NewRequest("GET", "/", nil)
			r.RemoteAddr = tc.remote
			for k, v := range tc.headers {
				r.Header.Set(k, v)
			}
			if got, ok := trusted(tc.trust).clientAddr(r); !ok || got.String() != tc.want {
				t.Fatalf("client address %v (%v), want %s", got, ok, tc.want)
			}
		})
	}
	s := trusted("")
	r, _ := http.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("CF-Connecting-IP", "2001:db8:1:2:aaaa::1")
	first := s.clientKey(r)
	r.Header.Set("CF-Connecting-IP", "2001:db8:1:2:bbbb::9")
	if second := s.clientKey(r); first != second || first != "2001:db8:1:2::/64" {
		t.Fatalf("IPv6 clients in one /64 must share a key: %q %q", first, second)
	}
	s.config.ClientIPHeader = ""
	if addr, _ := s.clientAddr(r); addr.String() != "127.0.0.1" {
		t.Fatal("disabled header still used")
	}
}

func TestClientIPConfiguration(t *testing.T) {
	for _, bad := range []string{"example.com", "10.0.0.0/33", "loopback,nonsense"} {
		if _, err := ParseTrustedProxies(bad); err == nil {
			t.Errorf("accepted trusted proxies %q", bad)
		}
	}
	if proxies, err := ParseTrustedProxies("none"); err != nil || len(proxies) != 0 {
		t.Fatalf("none: %v %v", proxies, err)
	}
	if proxies, err := ParseTrustedProxies(""); err != nil || len(proxies) != len(DefaultTrustedProxies()) {
		t.Fatalf("default: %v %v", proxies, err)
	}
	for in, want := range map[string]string{"": "CF-Connecting-IP", "none": "", "x-real-ip": "X-Real-Ip"} {
		if got, err := ParseClientIPHeader(in); err != nil || got != want {
			t.Errorf("header %q: %q %v", in, got, err)
		}
	}
	if _, err := ParseClientIPHeader("bad header:"); err == nil {
		t.Error("accepted invalid header name")
	}
	t.Setenv("QUIZ_ADMIN_PASSWORD", strings.Repeat("a", 16))
	t.Setenv("QUIZ_API_TOKEN", strings.Repeat("b", 32))
	c, err := ConfigFromEnv()
	if err != nil || c.ClientIPHeader != "CF-Connecting-IP" || len(c.TrustedProxies) != len(DefaultTrustedProxies()) {
		t.Fatalf("image defaults need no configuration: %+v %v", c, err)
	}
	t.Setenv("QUIZ_TRUSTED_PROXIES", "bogus")
	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("bad QUIZ_TRUSTED_PROXIES accepted")
	}
}

func TestDirectLinkPrefillsOnlyTheID(t *testing.T) {
	f := newFixture(t)
	openQuiz(f, "0123")
	f.openAndJoin("Player")
	guest := testClient(t)
	page := f.request(guest, "GET", "/q/"+f.quiz.ShortID, nil, nil, 200)
	if !bytes.Contains(page, []byte(`value="`+f.quiz.ShortID+`"`)) || !bytes.Contains(page, []byte(`data-quiz="`+f.quiz.ShortID+`"`)) {
		t.Fatal("direct link does not prefill the quiz ID")
	}
	for _, secret := range []string{f.quiz.PIN, f.quiz.Title, f.quiz.ID} {
		if bytes.Contains(page, []byte(secret)) {
			t.Fatalf("direct link page contains %q", secret)
		}
	}
	lower := f.request(guest, "GET", "/q/"+strings.ToLower(strings.ReplaceAll(f.quiz.ShortID, "-", "")), nil, nil, 200)
	if !bytes.Equal(lower, page) {
		t.Fatal("ID is not case- and hyphen-insensitive in the direct link")
	}
	// Existing and unknown IDs are indistinguishable: the page never asks the database.
	unknown := f.request(guest, "GET", "/q/ZZZ-ZZZ", nil, nil, 200)
	if !bytes.Equal(bytes.ReplaceAll(unknown, []byte("ZZZ-ZZZ"), []byte(f.quiz.ShortID)), page) {
		t.Fatal("direct link page differs for unknown quizzes")
	}
	garbage := f.request(guest, "GET", "/q/%3Cscript%3E", nil, nil, 200)
	if bytes.Contains(garbage, []byte("<script>")) || bytes.Contains(garbage, []byte(`data-quiz="`)) && !bytes.Contains(garbage, []byte(`data-quiz=""`)) {
		t.Fatal("malformed ID was reflected into the page")
	}
	if bytes.Contains(f.request(guest, "GET", "/", nil, nil, 200), []byte(`value="`+f.quiz.ShortID)) {
		t.Fatal("home page prefilled")
	}
}

func TestNothingIsListedOrRevealedWithoutIDAndPIN(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "caption")
	openQuiz(f, "0123")
	f.openAndJoin("Player")
	guest := testClient(t)
	base := "/public/quizzes/" + f.quiz.ID
	for _, path := range []string{"/public/quizzes", "/public/quizzes/", base, base + "/qr", base + "/share", base + "/state", base + "/events",
		"/moderate/" + f.quiz.ID + "/state", "/api/v1/quizzes", "/admin/api/quizzes", "/public/quizzes/" + f.quiz.ShortID, "/public/quizzes/" + f.quiz.ShortID + "/qr"} {
		status := 404
		if strings.Contains(path, "state") || strings.Contains(path, "events") || strings.HasPrefix(path, "/api") || strings.HasPrefix(path, "/admin") {
			status = 401
		}
		raw := f.request(guest, "GET", path, nil, nil, status)
		for _, secret := range []string{f.quiz.Title, f.quiz.ShortID, f.quiz.ID, "player_count", `"title"`} {
			if bytes.Contains(raw, []byte(secret)) {
				t.Fatalf("%s reveals %q: %s", path, secret, raw)
			}
		}
	}
	for _, path := range []string{"/", "/play/" + f.quiz.ID, "/q/" + f.quiz.ShortID, "/admin"} {
		raw := f.request(guest, "GET", path, nil, nil, 200)
		if bytes.Contains(raw, []byte(f.quiz.Title)) || bytes.Contains(raw, []byte("quiz-list")) || bytes.Contains(raw, []byte("Geöffnete Quiz")) {
			t.Fatalf("%s lists or names quizzes", path)
		}
	}
	// Admins with the token still see everything via the management API.
	f.api("GET", "/quizzes", nil, 200, nil)
	f.request(f.admin, "GET", "/public/quizzes", nil, map[string]string{"Authorization": "Bearer " + f.app.config.APIToken}, 404)
}
