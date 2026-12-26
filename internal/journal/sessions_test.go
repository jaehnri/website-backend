package journal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// sendWithToken calls a handler like the writing page does.
func sendWithToken(t *testing.T, handler http.HandlerFunc, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/journal/login", nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	handler(w, r)

	// Without it, the writing page can't tell why it was refused.
	if w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("missing CORS header")
	}
	return w
}

func TestHandlePostLogin(t *testing.T) {
	tests := map[string]struct {
		googleToken string
		clientID    string
		wantStatus  int
	}{
		"me":                    {"me@gmail.com", "my-site", 200},
		"my other account":      {"me@work.com", "my-site", 200},
		"someone else":          {"someone@gmail.com", "my-site", 403},
		"e-mail isn't verified": {"unverified:me@gmail.com", "my-site", 401},
		"expired":               {"expired", "my-site", 401},
		"no token":              {"", "my-site", 401},
		"login isn't set up":    {"me@gmail.com", "", 401},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			j, b := newTestJournal()
			j.login.clientID = tt.clientID

			w := sendWithToken(t, j.HandlePostLogin, tt.googleToken)
			if w.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", w.Code, tt.wantStatus)
			}
			if _, saved := b.files[SessionsFile]; saved != (tt.wantStatus == 200) {
				t.Errorf("saved the session: %t", saved)
			}
		})
	}
}

func TestOnlyMe(t *testing.T) {
	later, earlier := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
	mine := session{hashToken("my-token"), "me@gmail.com", later}

	tests := map[string]struct {
		session    session
		token      string
		wantStatus int
	}{
		"logged in":               {mine, "my-token", 200},
		"wrong token":             {mine, "another-token", 401},
		"no token":                {mine, "", 401},
		"what's in the bucket":    {mine, mine.TokenHash, 401},
		"straight from Google":    {mine, "me@gmail.com", 401},
		"expired":                 {session{mine.TokenHash, "me@gmail.com", earlier}, "my-token", 401},
		"account isn't mine now":  {session{mine.TokenHash, "old@gmail.com", later}, "my-token", 401},
		"session without a token": {session{hashToken(""), "", later}, "", 401},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			j, b := newTestJournal()
			content, _ := json.Marshal([]session{tt.session})
			b.files[SessionsFile] = file{string(content), 1}

			called := false
			handler := j.OnlyMe(func(w http.ResponseWriter, r *http.Request) { called = true })

			w := sendWithToken(t, handler, tt.token)
			if w.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", w.Code, tt.wantStatus)
			}
			if called != (tt.wantStatus == 200) {
				t.Errorf("handler called: %t", called)
			}
		})
	}
}

func TestSessions(t *testing.T) {
	j, b := newTestJournal()
	page := j.OnlyMe(func(http.ResponseWriter, *http.Request) {})

	if w := sendWithToken(t, page, "anything"); w.Code != 401 {
		t.Errorf("before the first login: got status %d, want 401", w.Code)
	}

	logIn := func() string {
		answer := map[string]string{}
		w := sendWithToken(t, j.HandlePostLogin, "me@gmail.com")
		if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil {
			t.Fatal(err)
		}
		return answer["token"]
	}

	// Logging in on the phone doesn't log me out of the computer.
	computer, phone := logIn(), logIn()
	for _, token := range []string{computer, phone} {
		if w := sendWithToken(t, page, token); w.Code != 200 {
			t.Errorf("got status %d, want 200", w.Code)
		}
		if strings.Contains(b.files[SessionsFile].content, token) {
			t.Error("the token is in the bucket")
		}
	}
	if computer == phone {
		t.Error("both logins have the same token")
	}

	// The next login cleans up the sessions that expired.
	b.files[SessionsFile] = file{`[{"token_hash":"old","email":"me@gmail.com","expires_at":"2026-01-01T00:00:00Z"}]`, 1}
	logIn()
	if strings.Contains(b.files[SessionsFile].content, "old") {
		t.Error("kept an expired session")
	}
}

type brokenBucket struct{ bucket }

func (brokenBucket) read(context.Context, string) ([]byte, int64, error) {
	return nil, 0, errors.New("no internet")
}

// The writing page must not think that I have to log in again.
func TestOnlyMeWithoutBucket(t *testing.T) {
	j, _ := newTestJournal()
	j.bucket = brokenBucket{}

	page := j.OnlyMe(func(http.ResponseWriter, *http.Request) {})
	if w := sendWithToken(t, page, "my-token"); w.Code != 500 {
		t.Errorf("got status %d, want 500", w.Code)
	}
}
