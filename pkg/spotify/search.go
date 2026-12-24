package spotify

// Expected response for https://api.spotify.com/v1/search?type=track.
// See https://developer.spotify.com/documentation/web-api/reference/search.
type SearchResponse struct {
	Tracks struct {
		Items []FoundTrack `json:"items"`
	} `json:"tracks"`
}

// FoundTrack represents a song that matches a search.
type FoundTrack struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Artists []Artist `json:"artists"`

	ExternalURLs struct {
		Spotify string `json:"spotify"`
	} `json:"external_urls"`
}
