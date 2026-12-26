package spotify

// Album represents an album in a search, and it's also the expected response for
// https://api.spotify.com/v1/albums/{id}.
// See https://developer.spotify.com/documentation/web-api/reference/get-an-album.
type Album struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Artists     []Artist `json:"artists"`
	TotalTracks int      `json:"total_tracks"`

	// Images has the cover in a few sizes, from the biggest to the smallest.
	Images []struct {
		URL string `json:"url"`
	} `json:"images"`

	ExternalURLs ExternalURLs `json:"external_urls"`
}
