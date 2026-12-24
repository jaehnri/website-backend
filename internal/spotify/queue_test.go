package spotify

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

const (
	testSong         = "4iV5W9uYEdYUVa79Axb7Rh"
	testPlaylist     = PlaylistsEndpoint + "mine/items"
	testQueueCall    = "POST " + QueueEndpoint + "?uri=spotify%3Atrack%3A" + testSong
	testPlaylistCall = "POST " + testPlaylist + ` {"uris":["spotify:track:` + testSong + `"]}`
)

var testToken = answer{200, `{"access_token":"token","expires_in":3600}`}

// recorder is a fakeSpotify that remembers the API calls it gets.
type recorder struct {
	fakeSpotify
	calls []string
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.String() != TokenEndpoint {
		body := ""
		if req.Body != nil {
			content, _ := io.ReadAll(req.Body)
			body = " " + string(content)
		}
		r.calls = append(r.calls, strings.TrimSpace(req.Method+" "+req.URL.String()+body))
	}

	return r.fakeSpotify.RoundTrip(req)
}

func newTestClient(t *testing.T, spotify http.RoundTripper) *SpotifyClient {
	for _, name := range []string{ClientIDEnv, ClientSecretEnv, RefreshTokenEnv} {
		t.Setenv(name, "test")
	}

	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: spotify})
	return &SpotifyClient{httpClient: newAuthenticatedClient(ctx)}
}

func TestHandleQueue(t *testing.T) {
	added := `{"id":"` + testSong + `"}`

	tests := map[string]struct {
		method     string
		body       string
		playlistID string
		queue      answer
		playlist   answer
		wantStatus int
		wantBody   string
		wantCalls  []string
	}{
		"goes to the queue and the playlist": {
			"POST", added, "mine", answer{204, ""}, answer{201, `{"snapshot_id":"a"}`},
			200, `{"queued":true}`, []string{testQueueCall, testPlaylistCall},
		},
		"I'm not listening": {
			"POST", added, "mine", answer{404, `{"error":{"reason":"NO_ACTIVE_DEVICE"}}`}, answer{201, "{}"},
			200, `{"queued":false}`, []string{testQueueCall, testPlaylistCall},
		},
		"playlist fails": {
			"POST", added, "mine", answer{204, ""}, answer{403, "{}"},
			200, `{"queued":true}`, []string{testQueueCall, testPlaylistCall},
		},
		"no playlist": {
			"POST", added, "", answer{204, ""}, answer{},
			200, `{"queued":true}`, []string{testQueueCall},
		},
		"token has no permission": {
			"POST", added, "mine", answer{403, "{}"}, answer{403, "{}"},
			500, "failed to add the song", []string{testQueueCall, testPlaylistCall},
		},
		"not a song": {
			"POST", `{"id":"../../me"}`, "mine", answer{}, answer{},
			400, "id must be the ID of a song", nil,
		},
		"not JSON": {
			"POST", "hi", "mine", answer{}, answer{},
			400, "id must be the ID of a song", nil,
		},
		"not a POST": {
			"GET", "", "mine", answer{}, answer{},
			405, "Method Not Allowed", nil,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv(PlaylistIDEnv, tt.playlistID)
			spotify := &recorder{fakeSpotify: fakeSpotify{TokenEndpoint: testToken, QueueEndpoint: tt.queue, testPlaylist: tt.playlist}}
			client := newTestClient(t, spotify)

			response := httptest.NewRecorder()
			client.HandleQueue(response, httptest.NewRequest(tt.method, "/queue", strings.NewReader(tt.body)))

			if response.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", response.Code, tt.wantStatus)
			}
			if body := strings.TrimSpace(response.Body.String()); body != tt.wantBody {
				t.Errorf("got body %s, want %s", body, tt.wantBody)
			}
			if !slices.Equal(spotify.calls, tt.wantCalls) {
				t.Errorf("got calls %q, want %q", spotify.calls, tt.wantCalls)
			}
			if response.Header().Get("Access-Control-Allow-Origin") != "*" {
				t.Error("missing CORS header")
			}
		})
	}
}

func TestPickedByVisitor(t *testing.T) {
	playing := func(id string) answer {
		return answer{200, `{"is_playing":true,"item":{"id":"` + id + `","name":"New","artists":[{"name":"Someone"}]}}`}
	}
	spotify := fakeSpotify{TokenEndpoint: testToken, QueueEndpoint: {204, ""}}
	client := newTestClient(t, spotify)

	picked := func(id string) bool {
		spotify[CurrentlyPlayingEndpoint] = playing(id)
		song, err := client.getCurrentPlayingSong()
		if err != nil {
			t.Fatal(err)
		}
		return song.PickedByVisitor
	}

	if picked(testSong) {
		t.Error("song counts as picked before anyone picked it")
	}
	if err := client.addToQueue(testSong); err != nil {
		t.Fatal(err)
	}
	if !picked(testSong) {
		t.Error("song doesn't count as picked")
	}
	if picked("another") {
		t.Error("another song counts as picked")
	}
}

func TestHandleSearch(t *testing.T) {
	tests := map[string]struct {
		query      string
		spotify    answer
		wantStatus int
		wantBody   string
		wantCalls  []string
	}{
		"finds songs": {
			"q=men+i+trust", answer{200, `{"tracks":{"items":[
				{"id":"1","name":"Sugar","artists":[{"name":"Men I Trust"},{"name":"Someone"}],"external_urls":{"spotify":"https://open.spotify.com/track/1"}},
				{"id":"2","name":"No artist","artists":[]}]}}`},
			200, `[{"id":"1","song":"Sugar","artist":"Men I Trust","url":"https://open.spotify.com/track/1"}]`,
			[]string{"GET " + SearchEndpoint + "?limit=5&q=men+i+trust&type=track"},
		},
		"finds nothing": {
			"q=zzz", answer{200, `{"tracks":{"items":[]}}`},
			200, "[]", []string{"GET " + SearchEndpoint + "?limit=5&q=zzz&type=track"},
		},
		"Spotify fails": {
			"q=zzz", answer{429, "{}"},
			500, "failed to search for songs", []string{"GET " + SearchEndpoint + "?limit=5&q=zzz&type=track"},
		},
		"no query": {
			"q=+", answer{}, 400, "q must have between 1 and 250 characters", nil,
		},
		"query is too long": {
			"q=" + strings.Repeat("a", 251), answer{}, 400, "q must have between 1 and 250 characters", nil,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			spotify := &recorder{fakeSpotify: fakeSpotify{TokenEndpoint: testToken, SearchEndpoint: tt.spotify}}
			client := newTestClient(t, spotify)

			response := httptest.NewRecorder()
			client.HandleSearch(response, httptest.NewRequest("GET", "/search?"+tt.query, nil))

			if response.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", response.Code, tt.wantStatus)
			}
			if body := strings.TrimSpace(response.Body.String()); body != tt.wantBody {
				t.Errorf("got body %s, want %s", body, tt.wantBody)
			}
			if !slices.Equal(spotify.calls, tt.wantCalls) {
				t.Errorf("got calls %q, want %q", spotify.calls, tt.wantCalls)
			}
			if origin := response.Header().Get("Access-Control-Allow-Origin"); origin != SiteOrigin {
				t.Errorf("%q can read this, want only my site", origin)
			}
		})
	}
}
