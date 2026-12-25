package journal

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOnlyMe(t *testing.T) {
	tests := map[string]struct {
		token      string
		clientID   string
		wantStatus int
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
			j, _ := newTestJournal()
			j.login.clientID = tt.clientID

			called := false
			handler := j.OnlyMe(func(w http.ResponseWriter, r *http.Request) { called = true })

			r := httptest.NewRequest("PUT", "/journal/a", nil)
			if tt.token != "" {
				r.Header.Set("Authorization", "Bearer "+tt.token)
			}
			w := httptest.NewRecorder()
			handler(w, r)

			if w.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", w.Code, tt.wantStatus)
			}
			if called != (tt.wantStatus == 200) {
				t.Errorf("handler called: %t", called)
			}
			// Without it, the writing page can't tell why it was refused.
			if w.Header().Get("Access-Control-Allow-Origin") != "*" {
				t.Error("missing CORS header")
			}
		})
	}
}

func TestNewLogin(t *testing.T) {
	t.Setenv(AuthorEmailsEnv, "me@gmail.com, me@work.com,other@gmail.com")
	if emails := newLogin().emails; len(emails) != 3 || emails[1] != "me@work.com" {
		t.Errorf("got %q", emails)
	}

	t.Setenv(AuthorEmailsEnv, "")
	if emails := newLogin().emails; len(emails) != 0 {
		t.Errorf("got %q, want nobody", emails)
	}
}
