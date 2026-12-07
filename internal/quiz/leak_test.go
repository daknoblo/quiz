package quiz

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func assertNoLeak(t *testing.T, data []byte, solution Person, jsonState bool) {
	t.Helper()
	if jsonState {
		var payload map[string]json.RawMessage
		if err := json.Unmarshal(data, &payload); err != nil {
			t.Fatal(err)
		}
		// E6 intentionally publishes ALL names. Only that explicit, unmarked roster
		// is allowed; internal solution IDs are never public, including in the roster.
		var options []Choice
		if err := json.Unmarshal(payload["options"], &options); err != nil {
			t.Fatal(err)
		}
		if len(options) != 3 || options[0].Name != "Alice Example" || options[1].Name != "Bert Example" ||
			options[2].Name != "Zelda Secret" {
			t.Fatalf("missing, reordered or solution-dependent roster: %+v", options)
		}
		for _, option := range options {
			if option.Key == solution.ID || option.Key == "" {
				t.Fatal("roster exposes internal person identity")
			}
		}
		if bytes.Contains(data, []byte(solution.ID)) {
			t.Fatal("internal solution ID present in raw state")
		}
		delete(payload, "options")
		var err error
		data, err = json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, needle := range []string{solution.Name, solution.ID, "Exif", "GPS", "embedded EXIF preview"} {
		if bytes.Contains(bytes.ToLower(data), bytes.ToLower([]byte(needle))) {
			t.Fatalf("leaked %q in participant response", needle)
		}
	}
}

func readSSEState(scanner *bufio.Scanner) ([]byte, error) {
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data: ") {
			return []byte(strings.TrimPrefix(line, "data: ")), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}

func TestNoSolutionLeakAcrossParticipantResponses(t *testing.T) {
	f := newFixture(t)
	solution := f.quiz.Persons[0]
	f.upload(solution, "Ein altes Foto aus dem Familienalbum.")
	imageID := f.quiz.Images[0].ID
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/images/"+imageID+"/stickers",
		map[string]any{"stickers": []Sticker{{Kind: "smile", X: .5, Y: .5, Size: .7}}}, 200, &f.quiz)
	player := f.openAndJoin("Player")
	f.control("start")
	for _, path := range []string{"/", "/play/" + f.quiz.ID, "/public/quizzes",
		"/assets/app.js", "/assets/app.css", "/assets/theme.js", "/assets/logo.svg"} {
		resp, err := player.Get(f.http.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("response %s: %d %v", path, resp.StatusCode, err)
		}
		assertNoLeak(t, raw, solution, false)
		assertNoLeak(t, []byte(fmt.Sprint(resp.Header)), solution, false)
	}
	stateRaw := f.request(player, "GET", "/public/quizzes/"+f.quiz.ID+"/state", nil, nil, 200)
	assertNoLeak(t, stateRaw, solution, true)
	var state PublicState
	if err := json.Unmarshal(stateRaw, &state); err != nil {
		t.Fatal(err)
	}
	resp, err := player.Get(f.http.URL + "/public/quizzes/" + f.quiz.ID + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	scanner := bufio.NewScanner(resp.Body)
	event, err := readSSEState(scanner)
	if err != nil {
		t.Fatal(err)
	}
	assertNoLeak(t, event, solution, true)
	path := "/public/quizzes/" + f.quiz.ID + "/answers"
	body := map[string]string{"round_id": state.RoundID, "choice": f.quiz.Persons[1].Choice}
	wrong := f.request(player, "POST", path, body, nil, 200)
	assertNoLeak(t, wrong, solution, false)
	body["choice"] = solution.Choice
	correct := f.request(player, "POST", path, body, nil, 200)
	assertNoLeak(t, correct, solution, false)
	if !bytes.Equal(wrong, correct) {
		t.Fatal("correct/incorrect guess responses differ")
	}
	event, err = readSSEState(scanner)
	if err != nil {
		t.Fatal(err)
	}
	assertNoLeak(t, event, solution, true)
	raw := f.request(player, "GET", state.ImageURL, nil, nil, 200)
	assertNoLeak(t, raw, solution, false)
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, alpha := img.At(50, 40).RGBA()
	r, g, b, _ := img.At(50, 20).RGBA()
	if alpha != 65535 || r != 65535 || g != 205*257 || b != 40*257 {
		t.Fatal("sticker is not opaque and flattened")
	}
	if raw[25] != 2 {
		t.Fatalf("PNG must be opaque RGB, got color type %d", raw[25])
	}
	for pos := 8; pos+12 <= len(raw); {
		size := int(binary.BigEndian.Uint32(raw[pos : pos+4]))
		kind := string(raw[pos+4 : pos+8])
		if kind != "IHDR" && kind != "IDAT" && kind != "IEND" {
			t.Fatalf("unexpected PNG metadata chunk: %s", kind)
		}
		pos += 12 + size
	}
	// A second, differently solved image must keep exactly the same roster.
	f.control("reveal")
	revealed := f.state(player)
	if revealed.Reveal == nil || revealed.Reveal.Name != solution.Name {
		t.Fatal("solution not sent after reveal")
	}
	if !revealed.Reveal.Correct || revealed.Reveal.Points < 1000 {
		t.Fatal("revealed answer not counted")
	}
}

func TestFutureOriginalAndExpiredImageURLsDenied(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	f.upload(f.quiz.Persons[1], "")
	player := f.openAndJoin("Player")
	f.control("start")
	first := f.state(player)
	f.app.mu.Lock()
	q, err := f.app.store.Get(f.quiz.ID)
	if err != nil {
		f.app.mu.Unlock()
		t.Fatal(err)
	}
	future := Round{ID: newID(), ImageID: q.Images[1].ID, Media: newID(), Status: "planned"}
	q.Rounds = append(q.Rounds, future)
	err = f.app.store.Save(q)
	delete(f.app.snapshots, q.ID)
	f.app.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	f.request(player, "GET", "/media/"+future.Media, nil, nil, 404)
	p := q.Images[0]
	for path, status := range map[string]int{
		"/admin/api/quizzes/" + q.ID + "/images/" + p.ID + "/original":  404,
		"/admin/api/quizzes/" + q.ID + "/images/" + p.ID + "/thumbnail": 404,
		"/api/v1/quizzes/" + q.ID + "/images/" + p.ID + "/original":     404,
		"/data/images/" + q.ID + "/" + p.Original:                       404,
		"/images/" + p.ID:      404,
		"/media/" + p.ID:       404,
		"/media/" + p.Original: 404,
	} {
		f.request(player, "GET", path, nil, nil, status)
	}
	f.request(testClient(t), "GET", first.ImageURL, nil, nil, 404)
	f.app.mu.Lock()
	q.Rounds = q.Rounds[:1]
	err = f.app.store.Save(q)
	delete(f.app.snapshots, q.ID)
	f.app.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	f.control("reveal")
	f.request(player, "GET", first.ImageURL, nil, nil, 200)
	f.control("next")
	f.request(player, "GET", first.ImageURL, nil, nil, 404)
	second := f.state(player)
	if first.ImageURL == second.ImageURL || !slicesEqualChoices(first.Options, second.Options) {
		t.Fatal("media reused or roster changed with solution")
	}
	f.request(player, "POST", "/public/quizzes/"+q.ID+"/answers",
		map[string]string{"round_id": first.RoundID, "choice": first.Options[0].Key}, nil, 409)
}

func slicesEqualChoices(a, b []Choice) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestQuizDeletionRemovesAllFilesAndRows(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	f.openAndJoin("Player")
	f.control("start")
	f.api("DELETE", "/quizzes/"+f.quiz.ID, nil, 400, nil)
	f.api("DELETE", "/quizzes/"+f.quiz.ID+"?confirm="+f.quiz.ID, nil, 200, nil)
	if _, err := os.Stat(filepath.Join(f.app.config.DataDir, "images", f.quiz.ID)); !os.IsNotExist(err) {
		t.Fatalf("image directory remains: %v", err)
	}
	for _, table := range []string{"quiz", "person", "image", "sticker", "participant", "round", "answer"} {
		var count int
		if err := f.app.store.db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s residual data: %d, %v", table, count, err)
		}
	}
}

func TestThirtySSEClientsAndSimultaneousGuesses(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]bool{"open": true}, 200, &f.quiz)
	clients := make([]*http.Client, 30)
	for i := range clients {
		clients[i] = testClient(t)
		clients[i].Timeout = 15 * time.Second
		f.request(clients[i], "POST", "/public/quizzes/"+f.quiz.ID+"/join",
			map[string]string{"name": fmt.Sprintf("Player %d", i), "pin": f.quiz.PIN}, nil, 200)
	}
	f.control("start")
	state := f.state(clients[0])
	var wg sync.WaitGroup
	ready, results, fire := make(chan error, 30), make(chan error, 30), make(chan struct{})
	for _, client := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := client.Get(f.http.URL + "/public/quizzes/" + f.quiz.ID + "/events")
			if err != nil {
				ready <- err
				return
			}
			defer func() { _ = resp.Body.Close() }()
			scanner := bufio.NewScanner(resp.Body)
			_, err = readSSEState(scanner)
			ready <- err
			if err != nil {
				return
			}
			<-fire
			data, _ := json.Marshal(map[string]string{"round_id": state.RoundID, "choice": state.Options[0].Key})
			answer, err := client.Post(f.http.URL+"/public/quizzes/"+f.quiz.ID+"/answers", "application/json", bytes.NewReader(data))
			if err != nil {
				results <- err
				return
			}
			_, _ = io.Copy(io.Discard, answer.Body)
			_ = answer.Body.Close()
			if answer.StatusCode != 200 {
				results <- fmt.Errorf("answer status %d", answer.StatusCode)
				return
			}
			for {
				raw, err := readSSEState(scanner)
				if err != nil {
					results <- err
					return
				}
				var snapshot PublicState
				if err := json.Unmarshal(raw, &snapshot); err != nil {
					results <- err
					return
				}
				if snapshot.Guessed == 30 {
					results <- nil
					return
				}
			}
		}()
	}
	for range clients {
		if err := <-ready; err != nil {
			t.Fatal(err)
		}
	}
	close(fire)
	for range clients {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
	f.api("GET", "/quizzes/"+f.quiz.ID, nil, 200, &f.quiz)
	earliest, latest := int64(1<<63-1), int64(0)
	for _, a := range f.quiz.round().Answers {
		earliest, latest = min(earliest, a.Elapsed), max(latest, a.Elapsed)
	}
	if len(f.quiz.round().Answers) != 30 || latest-earliest >= 1000 {
		t.Fatalf("30 guesses must arrive in one second window: count=%d spread=%d ms", len(f.quiz.round().Answers), latest-earliest)
	}
}

func TestSSEHeartbeatEveryFifteenSeconds(t *testing.T) {
	f := newFixture(t)
	player := f.openAndJoin("Player")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	player.Timeout = 20 * time.Second
	req, err := http.NewRequestWithContext(ctx, "GET", f.http.URL+"/public/quizzes/"+f.quiz.ID+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	resp, err := player.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		if strings.HasPrefix(scanner.Text(), ": heartbeat ") {
			elapsed := time.Since(start)
			if elapsed < 14*time.Second || elapsed > 19*time.Second {
				t.Fatalf("heartbeat interval %s", elapsed)
			}
			return
		}
	}
	t.Fatalf("no heartbeat: %v", scanner.Err())
}
