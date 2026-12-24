package spotify

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	spotifyapi "github.com/jaehnri/website-backend/pkg/spotify"
)

const (
	SearchEndpoint = "https://api.spotify.com/v1/search"

	// MaxQueryLength comes from Spotify, which rejects anything longer.
	// See https://developer.spotify.com/documentation/web-api/reference/search.
	MaxQueryLength = 250

	// SiteOrigin is the only website that can use the search. The address has to match
	// exactly, so the search doesn't work when the site runs on localhost.
	SiteOrigin = "https://www.joaohenri.io"
)

// FoundSong is a song that matches a search.
type FoundSong struct {
	ID     string `json:"id"`
	Song   string `json:"song"`
	Artist string `json:"artist"`
	URL    string `json:"url"`
}

// HandleSearch receives an HTTP request such as /search?q=slowdive and returns up
// to 5 songs in FoundSong format.
func (s *SpotifyClient) HandleSearch(w http.ResponseWriter, r *http.Request) {
	// Only my site can read this, since Spotify's API isn't meant to be open to everyone.
	// See https://developer.spotify.com/terms. CORS stops other websites, but not scripts.
	w.Header().Set("Access-Control-Allow-Origin", SiteOrigin)

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" || utf8.RuneCountInString(query) > MaxQueryLength {
		http.Error(w, "q must have between 1 and 250 characters", http.StatusBadRequest)
		return
	}

	songs, err := s.search(query)
	if err != nil {
		http.Error(w, "failed to search for songs", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	encoder := json.NewEncoder(w)
	err = encoder.Encode(songs)
	if err != nil {
		http.Error(w, "failed to encode json response", http.StatusInternalServerError)
		return
	}
}

func (s *SpotifyClient) search(query string) ([]FoundSong, error) {
	var response spotifyapi.SearchResponse
	params := url.Values{"q": {query}, "type": {"track"}, "limit": {"5"}}
	if err := s.call("GET", SearchEndpoint, params, nil, &response); err != nil {
		return nil, err
	}

	// Not nil, so that no results become [] instead of null.
	songs := []FoundSong{}
	for _, track := range response.Tracks.Items {
		if len(track.Artists) == 0 {
			continue
		}

		songs = append(songs, FoundSong{
			ID:     track.ID,
			Song:   track.Name,
			Artist: track.Artists[0].Name,
			URL:    track.ExternalURLs.Spotify,
		})
	}

	return songs, nil
}
