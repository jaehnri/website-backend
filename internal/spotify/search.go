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

	// MaxResults is how many results fit on a phone, above its keyboard. Up to MaxAlbums
	// of them are albums.
	MaxResults = 5
	MaxAlbums  = 2

	// MinAlbumLength leaves out the singles, which are also albums for Spotify.
	MinAlbumLength = 4
)

// FoundSong is a song or an album that matches a search.
type FoundSong struct {
	ID      string `json:"id"`
	Song    string `json:"song"` // Or the name of the album
	Artist  string `json:"artist"`
	URL     string `json:"url"`
	IsAlbum bool   `json:"is_album,omitempty"`
}

// HandleSearch receives an HTTP request such as /search?q=slowdive and returns songs
// and albums in FoundSong format.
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
	// Asks for up to 10 songs and 10 albums, because many of those albums can be singles
	params := url.Values{"q": {query}, "type": {"track,album"}, "limit": {"10"}}
	if err := s.call("GET", SearchEndpoint, params, nil, &response); err != nil {
		return nil, err
	}

	var albums []FoundSong
	for _, album := range response.Albums.Items {
		if len(albums) < MaxAlbums && album.TotalTracks >= MinAlbumLength && len(album.Artists) > 0 {
			albums = append(albums, FoundSong{
				ID:      album.ID,
				Song:    album.Name,
				Artist:  album.Artists[0].Name,
				URL:     album.ExternalURLs.Spotify,
				IsAlbum: true,
			})
		}
	}

	// Not nil, so that no results become [] instead of null.
	songs := []FoundSong{}
	for _, track := range response.Tracks.Items {
		if len(songs) < MaxResults-len(albums) && len(track.Artists) > 0 {
			songs = append(songs, FoundSong{
				ID:     track.ID,
				Song:   track.Name,
				Artist: track.Artists[0].Name,
				URL:    track.ExternalURLs.Spotify,
			})
		}
	}

	return append(songs, albums...), nil
}
