package journal

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	// SessionsFile has the browsers where I'm logged in. They can't be in memory, because
	// Cloud Run can forget it at any time. Deleting this file logs me out everywhere.
	SessionsFile = "journal/sessions.json"

	// SessionDuration is how long a browser stays logged in.
	SessionDuration = 30 * 24 * time.Hour
)

// session is a browser where I'm logged in.
type session struct {
	// TokenHash is enough to recognize the token, but not to log in. Only the browser
	// has the token itself.
	TokenHash string `json:"token_hash"`

	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *session) hasExpired() bool {
	return time.Now().After(s.ExpiresAt)
}

// HandlePostLogin exchanges a token from Google, which only lasts for 1 hour, for one that
// lasts for 30 days. The writing page keeps it like a cookie. A real one wouldn't work in
// every browser, because the backend isn't in the same domain as the site.
// See https://developer.mozilla.org/en-US/docs/Web/Privacy/Guides/Third-party_cookies.
func (j *Journal) HandlePostLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")

	email, err := j.login.getEmail(r.Context(), getToken(r))
	if err != nil {
		log.Println("refused a login:", err)
		http.Error(w, "the login isn't valid", http.StatusUnauthorized)
		return
	}
	if !slices.Contains(j.login.emails, email) {
		log.Println("refused a login: the e-mail isn't in", AuthorEmailsEnv)
		http.Error(w, "only the author can log in", http.StatusForbidden)
		return
	}

	token := rand.Text()
	err = changeList(r.Context(), j.bucket, SessionsFile, func(sessions []*session) []*session {
		sessions = slices.DeleteFunc(sessions, (*session).hasExpired)
		return append(sessions, &session{
			TokenHash: hashToken(token),
			Email:     email,
			ExpiresAt: time.Now().Add(SessionDuration),
		})
	})
	if err != nil {
		log.Println("failed to save a login:", err)
		http.Error(w, "failed to save the login", http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]string{"token": token})
}

// OnlyMe refuses requests from browsers where I'm not logged in.
func (j *Journal) OnlyMe(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Any website can try, but only the writing page has the token.
		w.Header().Set("Access-Control-Allow-Origin", "*")

		sessions, _, err := readList[*session](r.Context(), j.bucket, SessionsFile)
		if err != nil {
			log.Println("failed to check a login:", err)
			http.Error(w, "failed to check the login", http.StatusInternalServerError)
			return
		}

		tokenHash := hashToken(getToken(r))
		isMine := func(s *session) bool {
			return s.TokenHash == tokenHash && !s.hasExpired() && slices.Contains(j.login.emails, s.Email)
		}
		if !slices.ContainsFunc(sessions, isMine) {
			http.Error(w, "log in first", http.StatusUnauthorized)
			return
		}

		handler(w, r)
	}
}

func getToken(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

func hashToken(token string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(token)))
}
