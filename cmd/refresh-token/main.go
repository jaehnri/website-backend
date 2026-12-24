// refresh-token signs in to Spotify and prints a new refresh token.
//
// Spotify expires refresh tokens 6 months after authorization, so this has to
// run again before that. Instructions go to stderr and only the token goes to
// stdout, so that it can be captured:
//
//	TOKEN=$(make refresh-token)
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/jaehnri/website-backend/internal/spotify"
)

const (
	address = "127.0.0.1:8888"

	// redirectURI must be listed in the app settings in the Spotify dashboard.
	// Spotify accepts http for loopback IPs only, and rejects "localhost".
	redirectURI = "http://" + address + "/callback"

	authorizeEndpoint = "https://accounts.spotify.com/authorize"
	scopes            = "user-read-currently-playing user-read-recently-played " +
		"user-modify-playback-state playlist-modify-public playlist-modify-private " +
		"user-top-read"
)

func main() {
	log.SetFlags(0)

	clientID, clientSecret := os.Getenv(spotify.ClientIDEnv), os.Getenv(spotify.ClientSecretEnv)
	if clientID == "" || clientSecret == "" {
		log.Fatalf("set %s and %s first", spotify.ClientIDEnv, spotify.ClientSecretEnv)
	}

	code, err := authorize(clientID)
	if err != nil {
		log.Fatalln("failed to get authorization code:", err)
	}

	refreshToken, err := redeem(clientID, clientSecret, code)
	if err != nil {
		log.Fatalln("failed to redeem authorization code:", err)
	}

	fmt.Println(refreshToken)
}

// authorize waits for the user to approve the app in the browser and returns the
// authorization code that Spotify sends back.
func authorize(clientID string) (string, error) {
	// state proves that a callback belongs to the sign-in started here.
	state := rand.Text()
	callback := make(chan url.Values, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != state {
			http.Error(w, "unexpected state", http.StatusBadRequest)
			return
		}

		fmt.Fprintln(w, "Got it. Go back to the terminal.")
		callback <- r.URL.Query()
	})

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return "", err
	}

	server := &http.Server{Handler: mux}
	go server.Serve(listener)
	defer server.Shutdown(context.Background())

	query := url.Values{
		"response_type": {"code"},
		"client_id":     {clientID},
		"scope":         {scopes},
		"redirect_uri":  {redirectURI},
		"state":         {state},
	}
	log.Printf("Open this URL and approve:\n\n%s?%s\n\n", authorizeEndpoint, query.Encode())

	answer := <-callback
	if answer.Get("code") == "" {
		return "", errors.New(answer.Get("error"))
	}

	return answer.Get("code"), nil
}

// redeem exchanges an authorization code for a refresh token.
func redeem(clientID, clientSecret, code string) (string, error) {
	form := url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirectURI},
	}

	req, err := http.NewRequest("POST", spotify.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(clientID, clientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("spotify returned %s: %s", resp.Status, body)
	}

	var token struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &token); err != nil {
		return "", err
	}

	return token.RefreshToken, nil
}
