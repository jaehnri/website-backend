package spotify

// Expected response for https://accounts.spotify.com/api/token in the refresh token flow.
// See https://developer.spotify.com/documentation/web-api/tutorials/refreshing-tokens.
type RefreshTokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

// Expected response for https://accounts.spotify.com/api/token when the refresh fails.
// See https://developer.spotify.com/personal/documentation/web-api/concepts/refresh-tokens#when-a-refresh-fails.
type TokenErrorResponse struct {
	Error string `json:"error"`
}
