package spotify

// Expected response for https://api.spotify.com/v1/me/top/artists.
// See https://developer.spotify.com/documentation/web-api/reference/get-users-top-artists-and-tracks.
type TopArtistsResponse struct {
	Items []Artist `json:"items"`
}
