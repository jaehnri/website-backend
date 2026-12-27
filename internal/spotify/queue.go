package spotify

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"time"
)

const (
	QueueEndpoint     = "https://api.spotify.com/v1/me/player/queue"
	PlaylistsEndpoint = "https://api.spotify.com/v1/playlists/"

	// PlaylistIDEnv has the ID of the playlist that keeps the songs visitors pick.
	// It's optional: without it, songs only go to the queue.
	PlaylistIDEnv = "PLAYLIST_ID_ENV"

	// PickLifetime is for how long a song still counts as picked by a visitor.
	PickLifetime = 3 * time.Hour
)

// spotifyID matches the IDs of songs and albums, such as 4iV5W9uYEdYUVa79Axb7Rh.
var spotifyID = regexp.MustCompile(`^[0-9A-Za-z]{22}$`)

type QueueRequest struct {
	ID string `json:"id"`
}

type QueueResponse struct {
	// Queued is false when the song only went to the playlist, which usually means
	// that I stopped listening before the visitor picked it.
	Queued bool `json:"queued"`
}

// HandleQueue receives a song in QueueRequest format, adds it to my queue and
// saves it in a playlist, so I can look back at what people picked.
func (s *SpotifyClient) HandleQueue(w http.ResponseWriter, r *http.Request) {
	// Any website can read the answer. CORS doesn't limit who can post.
	w.Header().Set("Access-Control-Allow-Origin", "*")

	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	var req QueueRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil || !spotifyID.MatchString(req.ID) {
		http.Error(w, "id must be the ID of a song", http.StatusBadRequest)
		return
	}

	// One can work without the other, so always try both.
	queueErr := s.addToQueue(req.ID)
	playlistErr := s.saveToPlaylist(req.ID)
	if queueErr != nil && playlistErr != nil {
		http.Error(w, "failed to add the song", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	encoder := json.NewEncoder(w)
	err = encoder.Encode(QueueResponse{Queued: queueErr == nil})
	if err != nil {
		http.Error(w, "failed to encode json response", http.StatusInternalServerError)
		return
	}
}

func (s *SpotifyClient) addToQueue(id string) error {
	err := s.call("POST", QueueEndpoint, url.Values{"uri": {"spotify:track:" + id}}, nil, nil)
	if err != nil {
		return err
	}

	s.picks.Store(id, time.Now())
	return nil
}

func (s *SpotifyClient) saveToPlaylist(id string) error {
	playlistID := os.Getenv(PlaylistIDEnv)
	if playlistID == "" {
		log.Printf("not saving the song to a playlist, %s isn't set", PlaylistIDEnv)
		return errors.New("no playlist to save to")
	}

	body := map[string][]string{"uris": {"spotify:track:" + id}}
	return s.call("POST", PlaylistsEndpoint+playlistID+"/items", nil, body, nil)
}

// pickedByVisitor tells if a song came from a visitor.
//
// This is best effort. Picks are only kept in memory, and Cloud Run stops an instance
// at most 15 minutes after its last request, with no guaranteed minimum. So a pick is:
//   - Usually remembered if the song comes on soon, or while someone has the site
//     open, since the page sends a request every 30 seconds.
//   - Forgotten if nobody visits for 15 minutes, after a deploy, or if Cloud Run
//     replaces the instance.
//
// When a pick is forgotten, the site just says "Now playing:". It doesn't affect the
// queue or the playlist.
//
// See https://docs.cloud.google.com/run/docs/container-contract#instance-shutdown.
func (s *SpotifyClient) pickedByVisitor(id string) bool {
	pickedAt, ok := s.picks.Load(id)
	return ok && time.Since(pickedAt.(time.Time)) < PickLifetime
}
