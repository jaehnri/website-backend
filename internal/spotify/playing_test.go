package spotify

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

type answer struct {
	status int
	body   string
}

// fakeSpotify maps Spotify endpoints to canned answers.
type fakeSpotify map[string]answer

func (f fakeSpotify) RoundTrip(req *http.Request) (*http.Response, error) {
	endpoint, _, _ := strings.Cut(req.URL.String(), "?")

	return &http.Response{
		StatusCode: f[endpoint].status,
		Status:     http.StatusText(f[endpoint].status),
		Body:       io.NopCloser(strings.NewReader(f[endpoint].body)),
	}, nil
}

func TestHandleNowPlaying(t *testing.T) {
	token := answer{200, `{"access_token":"token","expires_in":3600}`}
	lastPlayed := answer{200, `{"items":[{"track":{"name":"Old","artists":[{"name":"Someone"}],"duration_ms":9,"external_urls":{"spotify":"https://open.spotify.com/track/old"}}}]}`}

	tests := map[string]struct {
		spotify    fakeSpotify
		wantStatus int
		wantBody   string
	}{
		"song is playing": {
			fakeSpotify{TokenEndpoint: token, CurrentlyPlayingEndpoint: {200, `{"is_playing":true,"progress_ms":1,"item":{"name":"New","artists":[{"name":"Someone"}],"duration_ms":9,"external_urls":{"spotify":"https://open.spotify.com/track/new"}}}`}},
			200, `{"is_playing":true,"progress_ms":1,"song_duration_ms":9,"song":"New","artist":"Someone","url":"https://open.spotify.com/track/new"}`,
		},
		"nothing is playing": {
			fakeSpotify{TokenEndpoint: token, CurrentlyPlayingEndpoint: {204, ""}, LastPlayedSongEndpoint: lastPlayed},
			200, `{"is_playing":false,"progress_ms":9,"song_duration_ms":9,"song":"Old","artist":"Someone","url":"https://open.spotify.com/track/old"}`,
		},
		"ad is playing": {
			fakeSpotify{TokenEndpoint: token, CurrentlyPlayingEndpoint: {200, `{"is_playing":true,"item":null}`}, LastPlayedSongEndpoint: lastPlayed},
			200, `{"is_playing":false,"progress_ms":9,"song_duration_ms":9,"song":"Old","artist":"Someone","url":"https://open.spotify.com/track/old"}`,
		},
		"nothing was ever played": {
			fakeSpotify{TokenEndpoint: token, CurrentlyPlayingEndpoint: {204, ""}, LastPlayedSongEndpoint: {200, `{"items":[]}`}},
			500, "failed to fetch current playing song",
		},
		"refresh token expired": {
			fakeSpotify{TokenEndpoint: {400, `{"error":"invalid_grant"}`}, CurrentlyPlayingEndpoint: {401, `{"error":{"status":401}}`}},
			500, "failed to fetch current playing song",
		},
		"API rejects the request": {
			fakeSpotify{TokenEndpoint: token, CurrentlyPlayingEndpoint: {403, `{"error":{"status":403}}`}},
			500, "failed to fetch current playing song",
		},
	}

	for _, name := range []string{ClientIDEnv, ClientSecretEnv, RefreshTokenEnv} {
		t.Setenv(name, "test")
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: tt.spotify})
			client := &SpotifyClient{httpClient: newAuthenticatedClient(ctx)}

			recorder := httptest.NewRecorder()
			client.HandleNowPlaying(recorder, httptest.NewRequest("GET", "/now-playing", nil))

			if recorder.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", recorder.Code, tt.wantStatus)
			}
			if body := strings.TrimSpace(recorder.Body.String()); body != tt.wantBody {
				t.Errorf("got body %s, want %s", body, tt.wantBody)
			}
			if recorder.Header().Get("Access-Control-Allow-Origin") != "*" {
				t.Error("missing CORS header")
			}
		})
	}
}
