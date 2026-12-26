package spotify

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jaehnri/website-backend/internal/email"
)

const testAlbum = "6J7rw7NELJUCThPbAfyLIE"

func TestHandleAlbum(t *testing.T) {
	found := answer{200, `{"name":"Oncle <b>Jazz</b>","total_tracks":24,"artists":[{"name":"Men I Trust"},{"name":"Someone"}],
		"images":[{"url":"https://i.scdn.co/image/big"},{"url":"https://i.scdn.co/image/small"}],
		"external_urls":{"spotify":"https://open.spotify.com/album/` + testAlbum + `"}}`}

	tests := map[string]struct {
		body       string
		album      answer
		key        string
		wantStatus int
		wantBody   string
		wantEmails int
	}{
		"goes to my e-mail":  {`{"id":"` + testAlbum + `"}`, found, "my-key", 200, `{"queued":false}`, 1},
		"no such album":      {`{"id":"` + testAlbum + `"}`, answer{404, "{}"}, "my-key", 500, "failed to save the album", 0},
		"wrong key":          {`{"id":"` + testAlbum + `"}`, found, "another-key", 500, "failed to save the album", 0},
		"e-mails aren't set": {`{"id":"` + testAlbum + `"}`, found, "", 500, "failed to save the album", 0},
		"not an album":       {`{"id":"../me"}`, answer{}, "my-key", 400, "id must be the ID of an album", 0},
		"not JSON":           {"hi", answer{}, "my-key", 400, "id must be the ID of an album", 0},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var emails []struct{ From, To, Subject, HTML string }
			resend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer my-key" {
					http.Error(w, "wrong key", http.StatusUnauthorized)
					return
				}
				emails = append(emails, struct{ From, To, Subject, HTML string }{})
				if err := json.NewDecoder(r.Body).Decode(&emails[len(emails)-1]); err != nil {
					t.Error(err)
				}
			}))
			defer resend.Close()

			client := newTestClient(t, fakeSpotify{TokenEndpoint: testToken, AlbumsEndpoint + testAlbum: tt.album})
			client.email = &email.Sender{Key: tt.key, Receiver: "me@gmail.com", Endpoint: resend.URL}

			response := httptest.NewRecorder()
			client.HandleAlbum(response, httptest.NewRequest("POST", "/albums", strings.NewReader(tt.body)))

			if response.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", response.Code, tt.wantStatus)
			}
			if body := strings.TrimSpace(response.Body.String()); body != tt.wantBody {
				t.Errorf("got body %s, want %s", body, tt.wantBody)
			}
			if response.Header().Get("Access-Control-Allow-Origin") != "*" {
				t.Error("missing CORS header")
			}

			if len(emails) != tt.wantEmails {
				t.Fatalf("got %d e-mails, want %d", len(emails), tt.wantEmails)
			}
			for _, got := range emails {
				if got.To != "me@gmail.com" || got.Subject != "someone recommended Oncle <b>Jazz</b> to you!!" {
					t.Errorf("got %q to %s", got.Subject, got.To)
				}
				for _, part := range []string{"Men I Trust - Oncle &lt;b&gt;Jazz&lt;/b&gt;", `src="https://i.scdn.co/image/big"`, `href="https://open.spotify.com/album/` + testAlbum + `"`} {
					if !strings.Contains(got.HTML, part) {
						t.Errorf("%q isn't in %s", part, got.HTML)
					}
				}
			}
		})
	}
}
