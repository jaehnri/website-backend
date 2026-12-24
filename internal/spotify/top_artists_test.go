package spotify

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHandleTopArtists(t *testing.T) {
	spotify := &recorder{fakeSpotify: fakeSpotify{TokenEndpoint: testToken}}
	client := newTestClient(t, spotify)
	call := "GET " + TopArtistsEndpoint + "?limit=10&time_range=short_term"

	// The steps run in order and share the client, to check what it remembers.
	steps := []struct {
		name       string
		spotify    answer
		wantStatus int
		wantBody   string
		wantCalls  []string
	}{
		{
			"Spotify fails", answer{403, "{}"},
			500, "failed to fetch top artists", []string{call},
		},
		{
			"asks again after a failure", answer{200, `{"items":[{"name":"Men I Trust"},{"name":"The Marías"}]}`},
			200, `["Men I Trust","The Marías"]`, []string{call},
		},
		{
			"remembers the answer", answer{500, "{}"},
			200, `["Men I Trust","The Marías"]`, nil,
		},
	}

	for _, step := range steps {
		spotify.fakeSpotify[TopArtistsEndpoint] = step.spotify
		spotify.calls = nil

		response := httptest.NewRecorder()
		client.HandleTopArtists(response, httptest.NewRequest("GET", "/top-artists", nil))

		if response.Code != step.wantStatus {
			t.Errorf("%s: got status %d, want %d", step.name, response.Code, step.wantStatus)
		}
		if body := strings.TrimSpace(response.Body.String()); body != step.wantBody {
			t.Errorf("%s: got body %s, want %s", step.name, body, step.wantBody)
		}
		if !slices.Equal(spotify.calls, step.wantCalls) {
			t.Errorf("%s: got calls %q, want %q", step.name, spotify.calls, step.wantCalls)
		}
		if response.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Errorf("%s: missing CORS header", step.name)
		}
	}

	// A day later, it asks again.
	client.topArtists.fetchedAt = time.Now().Add(-TopArtistsLifetime)
	spotify.fakeSpotify[TopArtistsEndpoint] = answer{200, `{"items":[]}`}
	if names, err := client.getTopArtists(); err != nil || names == nil || len(names) != 0 {
		t.Errorf("got %q and %v a day later, want an empty list", names, err)
	}
}
