package journal

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"

	"google.golang.org/api/idtoken"
)

const (
	// GoogleClientIDEnv is how Google knows my site. It isn't a secret.
	GoogleClientIDEnv = "GOOGLE_CLIENT_ID_ENV"

	// AuthorEmailsEnv has the Google accounts that can write, separated by commas.
	AuthorEmailsEnv = "AUTHOR_EMAILS_ENV"
)

// login recognizes me by my Google account. There are no sessions, because Cloud Run
// can forget them at any time. Instead, the writing page sends the token that it got
// from Google with every request. Tokens last for 1 hour.
type login struct {
	clientID string
	emails   []string

	// validate is idtoken.Validate, except in tests.
	validate func(ctx context.Context, token, clientID string) (*idtoken.Payload, error)
}

// newLogin doesn't fail without the variables. In that case, nobody can write.
func newLogin() *login {
	return &login{
		clientID: os.Getenv(GoogleClientIDEnv),
		emails:   strings.FieldsFunc(os.Getenv(AuthorEmailsEnv), func(c rune) bool { return c == ',' || c == ' ' }),
		validate: idtoken.Validate,
	}
}

// getEmail returns the e-mail of the account that a token belongs to.
// See https://developers.google.com/identity/gsi/web/guides/verify-google-id-token.
func (l *login) getEmail(ctx context.Context, token string) (string, error) {
	// Validate would accept tokens that were made for other sites.
	if l.clientID == "" {
		return "", errors.New(GoogleClientIDEnv + " isn't set")
	}

	// This checks that the token comes from Google, is for my site and didn't expire.
	payload, err := l.validate(ctx, token, l.clientID)
	if err != nil {
		return "", err
	}

	email, _ := payload.Claims["email"].(string)
	verified, _ := payload.Claims["email_verified"].(bool)
	if !verified {
		return "", errors.New("the e-mail isn't verified")
	}

	return email, nil
}

// OnlyMe refuses requests that don't come from my Google accounts.
func (j *Journal) OnlyMe(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Any website can try, but only the writing page has the token.
		w.Header().Set("Access-Control-Allow-Origin", "*")

		email, err := j.login.getEmail(r.Context(), strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if err != nil {
			log.Println("refused a login:", err)
			http.Error(w, "log in first", http.StatusUnauthorized)
			return
		}
		if !slices.Contains(j.login.emails, email) {
			log.Println("refused a login: the e-mail isn't in", AuthorEmailsEnv)
			http.Error(w, "only the author can do this", http.StatusForbidden)
			return
		}

		handler(w, r)
	}
}

// HandleGetLogin returns what the writing page needs to show Google's button.
func (j *Journal) HandleGetLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")

	if j.login.clientID == "" {
		http.Error(w, "the login isn't set up, see the README", http.StatusServiceUnavailable)
		return
	}

	writeJSON(w, map[string]string{"client_id": j.login.clientID})
}

// HandleGetAuthor tells the writing page whether the account that logged in can write.
func (j *Journal) HandleGetAuthor(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// HandlePreflight answers what browsers ask before sending a token to another website.
// See https://developer.mozilla.org/en-US/docs/Glossary/Preflight_request.
func HandlePreflight(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
	w.Header().Set("Access-Control-Max-Age", "86400")
	w.WriteHeader(http.StatusNoContent)
}
