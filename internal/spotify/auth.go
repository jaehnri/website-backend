package spotify

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"

	"golang.org/x/oauth2"
)

const (
	ClientIDEnv     = "CLIENT_ID_ENV"
	ClientSecretEnv = "CLIENT_SECRET_ENV"
	RefreshTokenEnv = "REFRESH_TOKEN_ENV"

	TokenEndpoint = "https://accounts.spotify.com/api/token"

	// InvalidGrantError means that the refresh token expired or was revoked.
	// See https://developer.spotify.com/personal/documentation/web-api/concepts/refresh-tokens#when-a-refresh-fails.
	InvalidGrantError = "invalid_grant"
)

// newAuthenticatedClient returns an HTTP client that sends an access token with
// every request and refreshes it when it expires. The client is thread-safe.
func newAuthenticatedClient(ctx context.Context) *http.Client {
	config := &oauth2.Config{
		ClientID:     mustGetEnv(ClientIDEnv),
		ClientSecret: mustGetEnv(ClientSecretEnv),
		Endpoint: oauth2.Endpoint{
			TokenURL:  TokenEndpoint,
			AuthStyle: oauth2.AuthStyleInHeader,
		},
	}

	// Spotify expires refresh tokens 6 months after authorization.
	// See https://developer.spotify.com/personal/documentation/web-api/concepts/refresh-tokens#refresh-token-lifetime.
	token := &oauth2.Token{RefreshToken: mustGetEnv(RefreshTokenEnv)}

	return config.Client(ctx, token)
}

func mustGetEnv(name string) string {
	value, exists := os.LookupEnv(name)
	if !exists {
		log.Panicf("couldn't retrieve %s", name)
	}

	return value
}

// logRequestError logs why a request to Spotify failed, which includes failures
// to refresh the access token.
func logRequestError(err error) {
	log.Println("failed to send request to spotify:", err)

	var tokenError *oauth2.RetrieveError
	if errors.As(err, &tokenError) && tokenError.ErrorCode == InvalidGrantError {
		log.Println("refresh token expired or was revoked, see the README to get a new one")
	}
}
