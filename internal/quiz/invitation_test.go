package quiz

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func sharedInvitation(t *testing.T, f *fixture, id string) (string, string) {
	t.Helper()
	var share struct {
		URL string `json:"url"`
	}
	f.api("GET", "/quizzes/"+id+"/share", nil, 200, &share)
	link, err := url.Parse(share.URL)
	if err != nil {
		t.Fatal(err)
	}
	fragment, err := url.ParseQuery(link.Fragment)
	if err != nil {
		t.Fatal(err)
	}
	token := fragment.Get("invite")
	if fragment.Has("pin") || len(token) != 43 {
		t.Fatalf("PIN was not concealed: %s", share.URL)
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		t.Fatal("invitation is not an opaque authenticator")
	}
	return share.URL, token
}

func TestOpaqueInvitationJoinsWithoutSendingPIN(t *testing.T) {
	f := newFixture(t)
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]any{"open": true, "pin": "0123"}, 200, &f.quiz)
	link, token := sharedInvitation(t, f, f.quiz.ID)
	repeat, _ := sharedInvitation(t, f, f.quiz.ID)
	if repeat != link {
		t.Fatal("unchanged invitation churns between requests")
	}
	player := testClient(t)
	body := f.request(player, "POST", "/public/quizzes/"+f.quiz.ID+"/join",
		map[string]string{"name": "Invited Player", "invite": token}, nil, 200)
	if string(body) != "{\"saved\":true}\n" || f.state(player).OwnID == "" {
		t.Fatal("opaque invitation did not join")
	}
	f.request(testClient(t), "POST", "/public/quizzes/"+f.quiz.ID+"/join",
		map[string]string{"name": "Manual Player", "pin": "0123"}, nil, 200)
	var public QuizOverview
	if err := json.Unmarshal(f.request(testClient(t), "GET", "/public/quizzes/"+f.quiz.ID, nil, nil, 200), &public); err != nil {
		t.Fatal(err)
	}
	if public.JoinURL != "" || public.CanSharePIN {
		t.Fatal("anonymous viewer received an invitation")
	}
}

func TestInvitationCannotBeTamperedWithOrReusedForAnotherQuiz(t *testing.T) {
	f := newFixture(t)
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]any{"open": true, "pin": "0123"}, 200, &f.quiz)
	_, token := sharedInvitation(t, f, f.quiz.ID)
	tampered := "A" + token[1:]
	if tampered == token {
		tampered = "B" + token[1:]
	}
	f.request(testClient(t), "POST", "/public/quizzes/"+f.quiz.ID+"/join",
		map[string]string{"name": "Tampered", "invite": tampered}, nil, 410)
	var other Quiz
	f.api("POST", "/quizzes", map[string]string{"title": "Another quiz", "pin": "0123"}, 201, &other)
	f.api("PUT", "/quizzes/"+other.ID, map[string]bool{"open": true}, 200, nil)
	f.request(testClient(t), "POST", "/public/quizzes/"+other.ID+"/join",
		map[string]string{"name": "Cross Quiz", "invite": token}, nil, 410)
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]string{"pin": "9876"}, 200, &f.quiz)
	_, replacement := sharedInvitation(t, f, f.quiz.ID)
	if replacement == token {
		t.Fatal("PIN rotation did not invalidate invitation")
	}
	f.request(testClient(t), "POST", "/public/quizzes/"+f.quiz.ID+"/join",
		map[string]string{"name": "Old Invitation", "invite": token}, nil, 410)
	f.request(testClient(t), "POST", "/public/quizzes/"+f.quiz.ID+"/join",
		map[string]string{"name": "New Invitation", "invite": replacement}, nil, 200)
	f.app.mu.Lock()
	f.app.config.APIToken = strings.Repeat("c", 32)
	f.app.mu.Unlock()
	f.request(testClient(t), "POST", "/public/quizzes/"+f.quiz.ID+"/join",
		map[string]string{"name": "Old Key", "invite": replacement}, nil, 410)
	_, current := sharedInvitation(t, f, f.quiz.ID)
	f.request(testClient(t), "POST", "/public/quizzes/"+f.quiz.ID+"/join",
		map[string]string{"name": "Current Key", "invite": current}, nil, 200)
}

func TestInvalidInvitationsAreRateLimited(t *testing.T) {
	f := newFixture(t)
	f.api("PUT", "/quizzes/"+f.quiz.ID, map[string]bool{"open": true}, 200, &f.quiz)
	_, token := sharedInvitation(t, f, f.quiz.ID)
	for range 10 {
		f.request(testClient(t), "POST", "/public/quizzes/"+f.quiz.ID+"/join",
			map[string]string{"name": "Bad Invitation", "invite": "invalid"}, nil, 410)
	}
	f.request(testClient(t), "POST", "/public/quizzes/"+f.quiz.ID+"/join",
		map[string]string{"name": "Locked", "invite": token}, nil, 429)
}
