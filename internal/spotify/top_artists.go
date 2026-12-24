package spotify

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sync"
	"time"

	spotifyapi "github.com/jaehnri/website-backend/pkg/spotify"
)

const (
	TopArtistsEndpoint = "https://api.spotify.com/v1/me/top/artists"

	// TopArtistsLifetime is for how long the top artists are reused. They barely
	// change from one day to the next.
	TopArtistsLifetime = 24 * time.Hour
)

// topArtists keeps the last answer from Spotify.
type topArtists struct {
	mutex     sync.Mutex
	names     []string
	fetchedAt time.Time
}

// HandleTopArtists receives an HTTP request and returns the names of the 10 artists
// I listened to the most in the last 4 weeks.
func (s *SpotifyClient) HandleTopArtists(w http.ResponseWriter, r *http.Request) {
	// Any website can read this: the data is public and there are no logins.
	w.Header().Set("Access-Control-Allow-Origin", "*")

	names, err := s.getTopArtists()
	if err != nil {
		http.Error(w, "failed to fetch top artists", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	encoder := json.NewEncoder(w)
	err = encoder.Encode(names)
	if err != nil {
		http.Error(w, "failed to encode json response", http.StatusInternalServerError)
		return
	}
}

func (s *SpotifyClient) getTopArtists() ([]string, error) {
	s.topArtists.mutex.Lock()
	defer s.topArtists.mutex.Unlock()

	if time.Since(s.topArtists.fetchedAt) < TopArtistsLifetime {
		return s.topArtists.names, nil
	}

	var response spotifyapi.TopArtistsResponse
	params := url.Values{"time_range": {"short_term"}, "limit": {"10"}}
	if err := s.call("GET", TopArtistsEndpoint, params, nil, &response); err != nil {
		return nil, err
	}

	// Not nil, so that no artists become [] instead of null.
	names := []string{}
	for _, artist := range response.Items {
		names = append(names, artist.Name)
	}

	s.topArtists.names, s.topArtists.fetchedAt = names, time.Now()
	return names, nil
}
